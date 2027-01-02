package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The compile check runs in a child process on a shared Cloud Run instance
// (512 MiB, concurrency 80). Unbounded, one heavy package exceeds the instance
// limit, Cloud Run kills the whole container, and the publisher sees a bare
// HTTP 503 with no reason (#1811: crew_core and crew_lab, seven kills in three
// days). These caps stop the child first so the request can say why.
const (
	// checkRSSHeadroom is what the check leaves under the instance's memory
	// limit for the server and the tarball held in memory. The cap itself is
	// derived from the limit at startup (instanceRSSCap) so it follows the
	// terraform setting: a hardcoded 384 MiB outlived the move to 1 GiB
	// (2026-11-02, sunholo/celestial@0.6.0 refused at 384 MiB on a 1 GiB box).
	checkRSSHeadroom uint64 = 128 << 20
	// fallbackRSSCap applies only when no memory limit is readable (a dev
	// machine); it is the cap for the original 512 MiB instance.
	fallbackRSSCap uint64 = 384 << 20
	// checkWallCap stays under the 300 s request timeout so the refusal is
	// delivered before Cloud Run abandons the request.
	checkWallCap = 200 * time.Second
	rssPollEvery = 100 * time.Millisecond
	// pipeDrainDelay is how long a finished or killed child's output pipes may
	// stay open. Killing a child does not kill the children it started, and one
	// that inherited the pipe would otherwise hold the request until it exits.
	pipeDrainDelay = 2 * time.Second
)

// childLimits are the kill deadlines of the children that compile or verify
// uploaded source, and how a check's memory is read.
type childLimits struct {
	check   time.Duration
	verify  time.Duration
	strict  time.Duration // all files of one package together
	readRSS rssReader
}

// limits is a variable so tests can shorten the deadlines. verify stops itself
// at verifyWallCap, but only between modules; its deadline is for a module that
// never finishes, so it leaves room for a slow last one.
var limits = childLimits{check: checkWallCap, verify: checkWallCap, strict: checkWallCap, readRSS: procRSS}

// budgetError reports a child stopped for exceeding the validator's budget.
type budgetError struct {
	command  string
	resource string // "memory" or "time"
	limit    string
	observed string
	stats    checkStats
}

func (e *budgetError) Error() string {
	return fmt.Sprintf("`%s` exceeded the registry validator's %s budget (%s; observed %s) and was stopped.",
		e.command, e.resource, e.limit, e.observed)
}

// rssReader returns a process's resident set size in bytes, or false when it
// cannot be read (the process exited, or the platform has no /proc).
type rssReader func(pid int) (uint64, bool)

// procRSS reads VmRSS from /proc/<pid>/status (Linux, which is what Cloud Run runs).
func procRSS(pid int) (uint64, bool) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, false
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "VmRSS:"))
		if len(fields) == 0 {
			return 0, false
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, false
		}
		return kb << 10, true
	}
	return 0, false
}

// boundedSpec says where and within what limits a child runs.
type boundedSpec struct {
	dir     string
	wall    time.Duration
	rssCap  uint64
	readRSS rssReader // nil: memory is neither sampled nor capped
	env     []string  // nil: inherit the validator's environment
	// combined puts stderr into stdout, in the order it was written.
	combined bool
}

// checkStats is what a child cost. peakRSS is the highest sample, so it can miss
// a short spike; it is 0 when no sample was taken.
type checkStats struct {
	peakRSS uint64
	wall    time.Duration
}

type boundedResult struct {
	stdout, stderr []byte
	stats          checkStats
}

// runBounded runs name+args under spec. A child that passes the memory or time
// cap is killed and reported as a *budgetError; any other failure is returned as
// the plain run error. The result is valid in every case.
func runBounded(spec boundedSpec, name string, args ...string) (boundedResult, error) {
	over := func(resource, limit, observed string, stats checkStats) error {
		command := strings.Join(append([]string{name}, args...), " ")
		command = strings.ReplaceAll(command, spec.dir+string(os.PathSeparator), "")
		return &budgetError{command: command, resource: resource, limit: limit, observed: observed, stats: stats}
	}
	if spec.wall <= 0 { // several children share one deadline and it has passed
		return boundedResult{}, over("time", "shared by all files of the package", "none left", checkStats{})
	}
	ctx, cancel := context.WithTimeout(context.Background(), spec.wall)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = spec.dir
	cmd.Env = spec.env
	cmd.WaitDelay = pipeDrainDelay
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if spec.combined {
		cmd.Stderr = &stdout
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return boundedResult{}, err
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	ticker := time.NewTicker(rssPollEvery)
	defer ticker.Stop()
	var peak uint64
	result := func() boundedResult {
		return boundedResult{stdout: stdout.Bytes(), stderr: stderr.Bytes(), stats: checkStats{peakRSS: peak, wall: time.Since(start)}}
	}
	for {
		select {
		case err := <-done:
			res := result()
			if err != nil && ctx.Err() == context.DeadlineExceeded {
				err = over("time", spec.wall.String(), "still running at the cap", res.stats)
			}
			return res, err
		case <-ticker.C:
			if spec.readRSS == nil {
				continue
			}
			rss, ok := spec.readRSS(cmd.Process.Pid)
			if !ok {
				continue
			}
			if rss > peak {
				peak = rss
			}
			if rss > spec.rssCap {
				_ = cmd.Process.Kill()
				<-done
				res := result()
				return res, over("memory", mib(spec.rssCap), mib(peak), res.stats)
			}
		}
	}
}

// memLimitSources are tried in order; the first that yields a finite limit wins.
// cgroup v2, cgroup v1, then MemTotal (Cloud Run gen1 runs under gVisor, which
// reports the instance limit as MemTotal and may expose no cgroup files).
var memLimitSources = []struct {
	path  string
	parse func([]byte) (uint64, bool)
}{
	{"/sys/fs/cgroup/memory.max", parseCgroupBytes},
	{"/sys/fs/cgroup/memory/memory.limit_in_bytes", parseCgroupBytes},
	{"/proc/meminfo", parseMemTotal},
}

// cgroupUnlimited: cgroup v1 reports "no limit" as a page-rounded max int64.
const cgroupUnlimited uint64 = 1 << 62

func parseCgroupBytes(b []byte) (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64) // "max" fails here
	if err != nil || v == 0 || v >= cgroupUnlimited {
		return 0, false
	}
	return v, true
}

func parseMemTotal(b []byte) (uint64, bool) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 2 && f[0] == "MemTotal:" {
			kb, err := strconv.ParseUint(f[1], 10, 64)
			if err != nil || kb == 0 {
				return 0, false
			}
			return kb << 10, true
		}
	}
	return 0, false
}

// instanceMemLimit returns the instance's memory limit and the file it was read
// from, or false when none is readable.
func instanceMemLimit(readFile func(string) ([]byte, error)) (uint64, string, bool) {
	for _, src := range memLimitSources {
		b, err := readFile(src.path)
		if err != nil {
			continue
		}
		if limit, ok := src.parse(b); ok {
			return limit, src.path, true
		}
	}
	return 0, "", false
}

const noLimitSource = "no readable memory limit; fallback"

// instanceRSSCap returns the check's memory cap and where the limit came from.
func instanceRSSCap(readFile func(string) ([]byte, error)) (uint64, string) {
	limit, path, ok := instanceMemLimit(readFile)
	if !ok {
		return fallbackRSSCap, noLimitSource
	}
	return rssCapForLimit(limit), fmt.Sprintf("%s limit %s", path, mib(limit))
}

// rssCapForLimit leaves checkRSSHeadroom under limit, or a quarter of it on an
// instance too small for the fixed headroom.
func rssCapForLimit(limit uint64) uint64 {
	if limit <= 2*checkRSSHeadroom {
		return limit / 4 * 3
	}
	return limit - checkRSSHeadroom
}

func mib(b uint64) string { return fmt.Sprintf("%d MiB", b>>20) }

// asBudgetError reports whether err is a validator budget refusal.
func asBudgetError(err error) (*budgetError, bool) {
	var be *budgetError
	ok := errors.As(err, &be)
	return be, ok
}

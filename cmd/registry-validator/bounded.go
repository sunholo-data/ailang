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
)

// checkRSSCap is set once in main from instanceRSSCap, before serving.
var checkRSSCap = fallbackRSSCap

// budgetError reports a child stopped for exceeding the validator's budget.
type budgetError struct {
	cmd      string // human-readable command label, e.g. "ailang check --package ."
	resource string // "memory" or "time"
	limit    string
	observed string
}

func (e *budgetError) Error() string {
	label := e.cmd
	if label == "" {
		label = "ailang check --package ."
	}
	return fmt.Sprintf("`%s` exceeded the registry validator's %s budget (%s; observed %s) and was stopped. "+
		"The package itself may be valid: measure locally with a cold cache — "+
		"`AILANG_NO_CACHE=1 /usr/bin/time -l ailang check --package .` — and report the numbers to AILANG core.",
		label, e.resource, e.limit, e.observed)
}

func formatCmdLabel(name string, args []string) string {
	if name == "ailang" && len(args) > 0 {
		switch args[0] {
		case "verify":
			return "ailang verify --package ."
		case "check":
			for _, a := range args[1:] {
				if a == "--strict-bytecode" {
					return "ailang check --strict-bytecode"
				}
				if a == "--package" {
					return "ailang check --package ."
				}
			}
			return "ailang check"
		case "--version":
			return "ailang --version"
		}
	}
	return name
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

// runBounded runs name+args in dir and returns its combined output. A child that
// passes rssCap or wall is killed and reported as a *budgetError; any other
// failure is returned as the plain run error.
func runBounded(dir string, rssCap uint64, wall time.Duration, readRSS rssReader, name string, args ...string) ([]byte, error) {
	return runBoundedCombinedCtx(context.Background(), dir, rssCap, wall, readRSS, name, args...)
}

// runBoundedCombinedCtx runs name+args with combined stdout/stderr, enforcing
// parent context cancellation, wall-clock cap, and RSS cap.
func runBoundedCombinedCtx(parent context.Context, dir string, rssCap uint64, wall time.Duration, readRSS rssReader, name string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := runBoundedProcess(parent, dir, rssCap, wall, readRSS, &out, &out, name, args...)
	return out.Bytes(), err
}

// runBoundedSplitCtx runs name+args with separate stdout and stderr buffers,
// enforcing parent context cancellation, wall-clock cap, and RSS cap.
func runBoundedSplitCtx(parent context.Context, dir string, rssCap uint64, wall time.Duration, readRSS rssReader, name string, args ...string) ([]byte, []byte, error) {
	var stdout, stderr bytes.Buffer
	err := runBoundedProcess(parent, dir, rssCap, wall, readRSS, &stdout, &stderr, name, args...)
	return stdout.Bytes(), stderr.Bytes(), err
}

// boundedWaitDelay bounds how long cmd.Wait waits for leaked stdout/stderr FDs
// after a child is killed (e.g. if a grandchild solver inherited the pipe).
const boundedWaitDelay = 2 * time.Second

func runBoundedProcess(parent context.Context, dir string, rssCap uint64, wall time.Duration, readRSS rssReader, stdout, stderr *bytes.Buffer, name string, args ...string) error {
	if parent == nil {
		parent = context.Background()
	}
	if err := parent.Err(); err != nil {
		return err
	}
	cmdLabel := formatCmdLabel(name, args)
	if wall <= 0 {
		return &budgetError{cmd: cmdLabel, resource: "time", limit: wall.String(), observed: "budget exhausted before start"}
	}

	ctx, cancel := context.WithTimeout(parent, wall)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = boundedWaitDelay
	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	ticker := time.NewTicker(rssPollEvery)
	defer ticker.Stop()
	var peak uint64
	for {
		select {
		case err := <-done:
			if parent.Err() != nil {
				return parent.Err()
			}
			if ctx.Err() == context.DeadlineExceeded {
				return &budgetError{cmd: cmdLabel, resource: "time", limit: wall.String(), observed: "still running at the cap"}
			}
			return err
		case <-ticker.C:
			if readRSS == nil {
				continue
			}
			rss, ok := readRSS(cmd.Process.Pid)
			if !ok {
				continue
			}
			if rss > peak {
				peak = rss
			}
			if rss > rssCap {
				_ = cmd.Process.Kill()
				<-done
				return &budgetError{cmd: cmdLabel, resource: "memory", limit: mib(rssCap), observed: mib(peak)}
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

// instanceRSSCap returns the check's memory cap and where the limit came from.
func instanceRSSCap(readFile func(string) ([]byte, error)) (uint64, string) {
	for _, src := range memLimitSources {
		b, err := readFile(src.path)
		if err != nil {
			continue
		}
		if limit, ok := src.parse(b); ok {
			return rssCapForLimit(limit), fmt.Sprintf("%s limit %s", src.path, mib(limit))
		}
	}
	return fallbackRSSCap, "no readable memory limit; fallback"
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

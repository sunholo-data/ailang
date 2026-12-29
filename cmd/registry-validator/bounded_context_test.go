package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func requireShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh children; the validator runs on Linux")
	}
}

func meminfo1GiB() func(string) ([]byte, error) {
	return fakeFS(map[string]string{"/sys/fs/cgroup/memory.max": "1073741824\n"})
}

func TestChildEnv_ReplacesInheritedLimitAndKeepsTheRest(t *testing.T) {
	in := []string{"PATH=/bin", "GOMEMLIMIT=1GiB", "HOME=/root", "GOMEMLIMIT=off", "GOMEMLIMIT_NOTE=kept"}
	got := childEnv(in, 832<<20)
	want := []string{"PATH=/bin", "HOME=/root", "GOMEMLIMIT_NOTE=kept", "GOMEMLIMIT=832MiB"}
	if !slices.Equal(got, want) {
		t.Fatalf("childEnv = %q, want %q", got, want)
	}
}

func TestNewCheckBudget_PacesBelowTheCap(t *testing.T) {
	b, err := newCheckBudget(meminfo1GiB())
	if err != nil {
		t.Fatal(err)
	}
	if b.rssCap != 896<<20 || b.goMemLimit != 832<<20 || b.instanceLimit != 1<<30 {
		t.Fatalf("budget = %+v, want cap 896 MiB, GOMEMLIMIT 832 MiB, limit 1 GiB", b)
	}

	unknown, err := newCheckBudget(fakeFS(nil))
	if err != nil {
		t.Fatal(err)
	}
	if unknown.rssCap != fallbackRSSCap || unknown.instanceLimit != 0 {
		t.Fatalf("no readable limit: %+v", unknown)
	}
}

// cap - margin is unsigned: a tiny cap must be refused, never wrap round into
// an enormous limit or pace the child at almost nothing.
func TestNewCheckBudget_TinyInstanceIsAnError(t *testing.T) {
	for _, limit := range []string{"1048576", "67108864", "134217728"} {
		b, err := newCheckBudget(fakeFS(map[string]string{"/sys/fs/cgroup/memory.max": limit}))
		if err == nil {
			t.Errorf("limit %s: want an error, got %+v", limit, b)
		}
	}
}

func TestRunBounded_ChildSeesItsEnv(t *testing.T) {
	requireShell(t)
	t.Setenv("GOMEMLIMIT", "7MiB")
	res, err := runBounded(boundedSpec{
		dir: t.TempDir(), wall: 10 * time.Second, env: childEnv(os.Environ(), 832<<20),
	}, "sh", "-c", `echo "$GOMEMLIMIT"`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(res.stdout)); got != "832MiB" {
		t.Fatalf("child saw GOMEMLIMIT=%q", got)
	}
}

func TestRunBounded_ReportsPeakAndWall(t *testing.T) {
	requireShell(t)
	samples := []uint64{100 << 20, 300 << 20, 200 << 20}
	i := 0
	rising := func(int) (uint64, bool) {
		v := samples[min(i, len(samples)-1)]
		i++
		return v, true
	}
	res, err := runBounded(boundedSpec{dir: t.TempDir(), rssCap: 1 << 30, wall: 10 * time.Second, readRSS: rising}, "sleep", "0.6")
	if err != nil {
		t.Fatal(err)
	}
	if res.stats.peakRSS != 300<<20 {
		t.Errorf("peak = %s, want 300 MiB (the highest sample, not the last)", mib(res.stats.peakRSS))
	}
	if res.stats.wall < 500*time.Millisecond || res.stats.wall > 8*time.Second {
		t.Errorf("wall = %v, want about 0.6s", res.stats.wall)
	}
}

// An RSS that was never read is unknown. It must stay zero, not become a guess.
func TestRunBounded_UnsampledPeakStaysZero(t *testing.T) {
	requireShell(t)
	none := func(int) (uint64, bool) { return 0, false }
	res, err := runBounded(boundedSpec{dir: t.TempDir(), rssCap: 1 << 30, wall: 10 * time.Second, readRSS: none}, "sleep", "0.3")
	if err != nil || res.stats.peakRSS != 0 {
		t.Fatalf("peak = %d, err = %v", res.stats.peakRSS, err)
	}
}

func TestRunBounded_SpentWallIsABudgetRefusal(t *testing.T) {
	_, err := runBounded(boundedSpec{dir: t.TempDir(), wall: -time.Second}, "echo", "never")
	if be, ok := asBudgetError(err); !ok || be.resource != "time" {
		t.Fatalf("want a time budgetError, got %v", err)
	}
}

// Killing the child does not kill its children. One that inherited the output
// pipe must not hold the request until it exits.
func TestRunBounded_GrandchildHoldingThePipeDoesNotBlock(t *testing.T) {
	requireShell(t)
	start := time.Now()
	_, err := runBounded(boundedSpec{dir: t.TempDir(), wall: 200 * time.Millisecond}, "sh", "-c", "sleep 30 & wait")
	if _, ok := asBudgetError(err); !ok {
		t.Fatalf("want a budgetError, got %v", err)
	}
	if d := time.Since(start); d > pipeDrainDelay+5*time.Second {
		t.Fatalf("returned after %v", d)
	}
}

func testBudget() checkBudget {
	return checkBudget{
		rssCap: 896 << 20, goMemLimit: 832 << 20, instanceLimit: 1 << 30,
		source: "/sys/fs/cgroup/memory.max limit 1024 MiB",
	}
}

func TestCheckRefusal_NamesTheWholeEnvironment(t *testing.T) {
	r := &checkRefusal{
		budgetError: &budgetError{
			command: checkCommand, resource: "memory", limit: "896 MiB", observed: "903 MiB",
			stats: checkStats{peakRSS: 903 << 20, wall: 41200 * time.Millisecond},
		},
		budget: testBudget(),
		host:   checkHost{goos: "linux", goarch: "amd64", gomaxprocs: 2, version: "v1.8.0"},
	}
	msg := r.Error()
	for _, want := range []string{
		"memory budget (896 MiB; observed 903 MiB)",
		"/sys/fs/cgroup/memory.max limit 1024 MiB",
		"GOMEMLIMIT=832MiB",
		"peak RSS 903 MiB", "sampled every 100ms", "wall 41.2s",
		"linux/amd64", "GOMAXPROCS=2", "v1.8.0",
		"--platform linux/amd64", "--cpus 2", "--memory 1024m",
		"-e GOMEMLIMIT=832MiB", "-e AILANG_NO_CACHE=1", ":/src:ro", "ailang lock", "validator:v1.8.0",
		"#check-budgets",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "/usr/bin/time") {
		t.Errorf("still advises a measurement that cannot be compared:\n%s", msg)
	}
	if be, ok := asBudgetError(r); !ok || be.resource != "memory" {
		t.Errorf("a refusal must still be a budgetError")
	}
}

// What is not known is said to be unknown; no value is made up for it.
func TestCheckRefusal_SaysWhatItDoesNotKnow(t *testing.T) {
	b := testBudget()
	b.instanceLimit, b.source = 0, "no readable memory limit; fallback"
	r := &checkRefusal{
		budgetError: &budgetError{command: checkCommand, resource: "time", limit: "3m20s", observed: "still running at the cap"},
		budget:      b,
		host:        checkHost{goos: "linux", goarch: "amd64", gomaxprocs: 2, version: "dev"},
	}
	msg := r.Error()
	for _, want := range []string{"time budget (3m20s", "peak RSS not sampled", "instance limit unknown", `"dev"`} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in:\n%s", want, msg)
		}
	}
	for _, not := range []string{"docker run", "--memory", "0 MiB"} {
		if strings.Contains(msg, not) {
			t.Errorf("must not contain %q:\n%s", not, msg)
		}
	}
}

// fakeAilang puts a shell script named ailang first on PATH.
func fakeAilang(t *testing.T, script string) {
	t.Helper()
	requireShell(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ailang"), []byte("#!/bin/sh\n"+script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func setLimits(t *testing.T, l childLimits) {
	t.Helper()
	old := limits
	limits = l
	t.Cleanup(func() { limits = old })
}

// Every child that compiles or verifies uploaded source has a kill deadline: a
// file that makes the compiler loop must not hold a request for ever.
func TestEveryUploadChildIsKilledAtItsDeadline(t *testing.T) {
	fakeAilang(t, "exec sleep 30\n")
	short := 300 * time.Millisecond
	setLimits(t, childLimits{check: short, verify: short, strict: short, readRSS: procRSS})
	bare := t.TempDir()
	writeFile(t, bare, "a.ail", "module a\n")
	writeFile(t, bare, "b.ail", "module b\n")

	cases := map[string]func() string{
		"bare-file check": func() string {
			_, _, _, err := runAilangCheck(bare)
			if _, ok := asBudgetError(err); !ok {
				t.Errorf("bare-file check: want a budgetError, got %v", err)
				return ""
			}
			return err.Error()
		},
		"verify": func() string {
			_, err := runAilangVerify(bare)
			if err == nil {
				t.Error("verify: want an error")
				return ""
			}
			return err.Error()
		},
		"strict-bytecode": func() string {
			res := runAilangStrictBytecode(bare)
			if res.OK {
				t.Error("strict-bytecode: a stopped check reported OK")
			}
			return res.Error
		},
	}
	for name, run := range cases {
		start := time.Now()
		msg := run()
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: returned after %v", name, d)
		}
		if !strings.Contains(msg, "time budget") {
			t.Errorf("%s: %q does not name the time budget", name, msg)
		}
	}
}

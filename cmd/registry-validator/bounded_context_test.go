package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/pkg"
)

func TestCheckEnv_PacesUnderTheCap(t *testing.T) {
	env, limit, err := checkEnv([]string{"PATH=/bin", "GOMEMLIMIT=1GiB", "HOME=/h", "GOMEMLIMIT=2GiB"}, 896<<20)
	if err != nil {
		t.Fatal(err)
	}
	if limit != "832MiB" {
		t.Errorf("limit = %q, want 832MiB", limit)
	}
	if want := []string{"PATH=/bin", "HOME=/h", "GOMEMLIMIT=832MiB"}; !slices.Equal(env, want) {
		t.Errorf("env = %q, want %q", env, want)
	}
}

// cap - margin must not wrap around into an enormous limit, nor leave the
// collector a limit it can only thrash under.
func TestCheckEnv_TinyCapIsAnError(t *testing.T) {
	for _, rssCap := range []uint64{0, 1 << 20, checkGCMargin, 2*checkGCMargin - 1} {
		if env, limit, err := checkEnv(nil, rssCap); err == nil {
			t.Errorf("cap %d: want an error, got env %q limit %q", rssCap, env, limit)
		}
	}
	if _, limit, err := checkEnv(nil, 2*checkGCMargin); err != nil || limit != "64MiB" {
		t.Errorf("cap 128 MiB: limit %q, err %v", limit, err)
	}
}

func TestRunBounded_ReportsStats(t *testing.T) {
	// Success and a plain failure both carry what was sampled.
	for _, script := range []string{"sleep 0.4", "sleep 0.4; exit 3"} {
		_, stats, err := runBounded(t.TempDir(), nil, 1<<30, 10*time.Second, fixedRSS(77<<20), "sh", "-c", script)
		if (err != nil) != strings.Contains(script, "exit") {
			t.Fatalf("%q: err = %v", script, err)
		}
		if stats.peakRSS != 77<<20 {
			t.Errorf("%q: peakRSS = %d", script, stats.peakRSS)
		}
		if stats.wall < 400*time.Millisecond || stats.wall > 10*time.Second {
			t.Errorf("%q: wall = %v", script, stats.wall)
		}
	}
	// An unreadable RSS stays zero: it is never made up.
	noRSS := func(int) (uint64, bool) { return 0, false }
	if _, stats, err := runBounded(t.TempDir(), nil, 1<<30, 10*time.Second, noRSS, "sleep", "0.3"); err != nil || stats.peakRSS != 0 {
		t.Errorf("unsampled: peakRSS = %d, err %v", stats.peakRSS, err)
	}
}

func TestBudgetError_StatesItsEnvironment(t *testing.T) {
	ctx := budgetContext{
		rssCap: 896 << 20, capSource: "/sys/fs/cgroup/memory.max limit 1024 MiB", instanceLimit: 1 << 30,
		platform: "linux/amd64", gomaxprocs: 2, gcLimit: "832MiB", build: "v1.8.0",
	}
	memory := &budgetError{resource: "memory", limit: "896 MiB", observed: "903 MiB",
		stats: checkStats{peakRSS: 903 << 20, wall: 41200 * time.Millisecond}, ctx: ctx}
	overtime := &budgetError{resource: "time", limit: "3m20s", observed: "still running at the cap",
		stats: checkStats{wall: 200 * time.Second}, ctx: ctx}

	shared := []string{
		"cap 896 MiB", "/sys/fs/cgroup/memory.max", "instance limit 1024 MiB", "linux/amd64",
		"GOMAXPROCS=2", "GOMEMLIMIT=832MiB", "every 100ms", "gVisor", "#check-budgets",
		"docker run --rm --platform linux/amd64 --cpus 2 --memory 1024m -e GOMEMLIMIT=832MiB -e AILANG_NO_CACHE=1",
		validatorImage + ":v1.8.0",
	}
	for _, c := range []struct {
		err  *budgetError
		want []string
	}{
		{memory, append([]string{"memory budget (896 MiB; observed 903 MiB)", "sampled peak 903 MiB", "wall 41.2s"}, shared...)},
		{overtime, append([]string{"time budget (3m20s; ", "peak not sampled", "wall 3m20s"}, shared...)},
	} {
		msg := c.err.Error()
		for _, want := range c.want {
			if !strings.Contains(msg, want) {
				t.Errorf("%s refusal lacks %q:\n%s", c.err.resource, want, msg)
			}
		}
	}
}

// Unknowns are named as unknown; a tag is never guessed.
func TestBudgetError_UnknownsAreSaid(t *testing.T) {
	msg := (&budgetError{resource: "memory", ctx: budgetContext{rssCap: fallbackRSSCap, capSource: "fallback", build: "dev"}}).Error()
	for _, want := range []string{"instance limit unavailable", "build dev is not a release"} {
		if !strings.Contains(msg, want) {
			t.Errorf("refusal lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, validatorImage+":") {
		t.Errorf("refusal names an image tag that does not exist:\n%s", msg)
	}
}

// fakeAilang puts a stand-in `ailang` first on PATH. Its package check records
// the GOMEMLIMIT it was given and lives long enough to be sampled.
func fakeAilang(t *testing.T) (seenLimit string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script; the validator runs on Linux")
	}
	dir := t.TempDir()
	seenLimit = filepath.Join(dir, "gomemlimit")
	script := `#!/bin/sh
case "$1 $2" in
"check --package") printf %s "$GOMEMLIMIT" >"` + seenLimit + `"; exec sleep 0.5 ;;
"--version ") echo "AILANG v0.0.0-test" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ailang"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return seenLimit
}

func withCheckBudget(t *testing.T, rssCap uint64, readRSS rssReader) {
	t.Helper()
	oldCap, oldReader := checkRSSCap, checkRSSReader
	checkRSSCap, checkRSSReader = rssCap, readRSS
	t.Cleanup(func() { checkRSSCap, checkRSSReader = oldCap, oldReader })
}

func TestPublish_BanksCheckCost(t *testing.T) {
	seenLimit := fakeAilang(t)
	withCheckBudget(t, 896<<20, fixedRSS(240<<20))

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", w.Code, w.Body.String())
	}
	var meta pkg.PackageMetadata
	if err := json.Unmarshal(w.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Validation.CheckPeakRSS != 240<<20 {
		t.Errorf("check_peak_rss = %d, want %d", meta.Validation.CheckPeakRSS, 240<<20)
	}
	if meta.Validation.CheckWallMS < 500 {
		t.Errorf("check_wall_ms = %d, want at least the child's 500", meta.Validation.CheckWallMS)
	}
	if got, err := os.ReadFile(seenLimit); err != nil || string(got) != "832MiB" {
		t.Errorf("the check child saw GOMEMLIMIT=%q (%v), want 832MiB", got, err)
	}
}

// Records from before the cost fields still decode, and an unmeasured check
// writes none.
func TestValidationResult_CheckCost(t *testing.T) {
	in := pkg.ValidationResult{Compiles: true, CheckPeakRSS: 251658240, CheckWallMS: 52300}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"check_peak_rss":251658240`, `"check_wall_ms":52300`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("record lacks %s: %s", want, data)
		}
	}
	var out pkg.ValidationResult
	if err := json.Unmarshal(data, &out); err != nil || out != in {
		t.Errorf("round trip = %+v, %v", out, err)
	}

	var old pkg.ValidationResult
	if err := json.Unmarshal([]byte(`{"compiles":true,"contracts_total":2}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.CheckPeakRSS != 0 || old.CheckWallMS != 0 || old.ContractsTotal != 2 {
		t.Errorf("old record = %+v", old)
	}
	if data, _ := json.Marshal(old); strings.Contains(string(data), "check_") {
		t.Errorf("unmeasured cost was written: %s", data)
	}
}

// `ailang publish` prints the response body as it arrives, still JSON, so the
// command in it must not contain anything JSON escapes.
func TestPublish_BudgetRefusalReachesThePublisherIntact(t *testing.T) {
	fakeAilang(t)
	withCheckBudget(t, 896<<20, fixedRSS(903<<20))

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("code = %d, want 422: %s", w.Code, w.Body.String())
	}
	if msg := errBody(t, w); !strings.Contains(w.Body.String(), msg) {
		t.Errorf("the refusal is escaped on the wire:\n%s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "GOMEMLIMIT=832MiB") {
		t.Errorf("refusal lacks its environment:\n%s", w.Body.String())
	}
}

// A cap too small to pace is the validator's fault, not the package's.
func TestPublish_UnusableBudgetIs500(t *testing.T) {
	fakeAilang(t)
	withCheckBudget(t, 1<<20, fixedRSS(1<<10))

	w := postFixtureTarball(t, &validator{}, "flat_self_import", nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("code = %d, want 500: %s", w.Code, w.Body.String())
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

// makeCountingZ3Shim creates an executable wrapper around realZ3 that
// increments countFile on every solver invocation (arguments containing -smt2;
// --version probes are forwarded without incrementing the solve count).
func makeCountingZ3Shim(t *testing.T, realZ3 string) (shimPath, countFile string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell shim test skipped on Windows")
	}
	dir := t.TempDir()
	countFile = filepath.Join(dir, "solve-count.txt")
	shimPath = filepath.Join(dir, "z3-shim.sh")
	script := fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do
  if [ "$arg" = "-smt2" ]; then
    echo 1 >> %q
    break
  fi
done
exec %q "$@"
`, countFile, realZ3)
	if err := os.WriteFile(shimPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write z3 shim: %v", err)
	}
	return shimPath, countFile
}

func readShimSolveCount(t *testing.T, countFile string) int {
	t.Helper()
	data, err := os.ReadFile(countFile)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatalf("read count file: %v", err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return 0
	}
	return len(strings.Split(trimmed, "\n"))
}

func resetShimSolveCount(t *testing.T, countFile string) {
	t.Helper()
	_ = os.Remove(countFile)
}

func runAilangWithEnv(t *testing.T, bin string, extraEnv []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), extraEnv...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

type verifyCacheJSONReport struct {
	Outcome        string `json:"outcome"`
	Obligations    int    `json:"obligations"`
	Verified       int    `json:"verified"`
	Counterexample int    `json:"counterexample"`
	Inconclusive   int    `json:"inconclusive"`
	Skipped        int    `json:"skipped"`
	Errors         int    `json:"errors"`
	Uncontracted   int    `json:"uncontracted"`
	Cached         int    `json:"cached"`
	Results        []struct {
		Function   string `json:"function"`
		Status     string `json:"status"`
		ReasonCode string `json:"reason_code"`
		Duration   int64  `json:"duration"`
		Cached     bool   `json:"cached"`
	} `json:"results"`
}

// TestVerifyCache_WarmRunSpawnsZeroZ3AndPreservesVerdicts verifies AC-2 and
// AC-3 from M-VERIFY-RESULT-CACHE: a warm re-run spawns 0 Z3 solve processes,
// marks every solved function cached, and produces identical verdicts and
// original banked durations.
func TestVerifyCache_WarmRunSpawnsZeroZ3AndPreservesVerdicts(t *testing.T) {
	realZ3, err := smt.FindZ3()
	if err != nil {
		t.Skip("Z3 not installed")
	}
	bin := buildAilang(t)
	shimPath, countFile := makeCountingZ3Shim(t, realZ3)
	stateDir := t.TempDir()

	fixtureDir := t.TempDir()
	fixturePath := filepath.Join(fixtureDir, "mod.ail")
	src := `module cache_e2e

export pure func clampPos(x: int) -> int
  ensures { result >= 0 }
{
  if x < 0 then 0 else x
}

export pure func brokenInc(x: int) -> int
  requires { x >= 0 }
  ensures { result > x + 1 }
{
  x + 1
}
`
	if err := os.WriteFile(fixturePath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	env := []string{
		statedir.EnvVar + "=" + stateDir,
		config.EnvZ3Path + "=" + shimPath,
		config.EnvVerifyCache + "=on",
	}

	// Run 1: cold — must invoke Z3.
	coldOut, coldErr, coldCode := runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	coldSolves := readShimSolveCount(t, countFile)
	if coldSolves < 2 {
		t.Fatalf("cold run spawned %d Z3 solves, want >= 2 (stderr: %s)", coldSolves, coldErr)
	}
	var coldRep verifyCacheJSONReport
	if err := json.Unmarshal([]byte(coldOut), &coldRep); err != nil {
		t.Fatalf("parse cold JSON: %v\nstdout:\n%s", err, coldOut)
	}
	if coldRep.Cached != 0 {
		t.Errorf("cold run cached = %d, want 0", coldRep.Cached)
	}

	// Run 2: warm — must spawn ZERO Z3 solves and produce identical verdicts.
	resetShimSolveCount(t, countFile)
	warmOut, warmErr, warmCode := runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	warmSolves := readShimSolveCount(t, countFile)
	if warmSolves != 0 {
		t.Fatalf("warm run spawned %d Z3 solves, want 0 (stderr: %s)", warmSolves, warmErr)
	}
	if warmCode != coldCode {
		t.Fatalf("exit code mismatch: warm=%d cold=%d", warmCode, coldCode)
	}
	var warmRep verifyCacheJSONReport
	if err := json.Unmarshal([]byte(warmOut), &warmRep); err != nil {
		t.Fatalf("parse warm JSON: %v\nstdout:\n%s", err, warmOut)
	}
	if warmRep.Outcome != coldRep.Outcome ||
		warmRep.Obligations != coldRep.Obligations ||
		warmRep.Verified != coldRep.Verified ||
		warmRep.Counterexample != coldRep.Counterexample ||
		warmRep.Inconclusive != coldRep.Inconclusive ||
		warmRep.Skipped != coldRep.Skipped ||
		warmRep.Errors != coldRep.Errors {
		t.Fatalf("verdict mismatch:\nwarm=%+v\ncold=%+v", warmRep, coldRep)
	}
	if warmRep.Cached != 2 {
		t.Errorf("warm cached count = %d, want 2", warmRep.Cached)
	}
	if len(warmRep.Results) != len(coldRep.Results) {
		t.Fatalf("results len warm=%d cold=%d", len(warmRep.Results), len(coldRep.Results))
	}
	for i := range coldRep.Results {
		c, w := coldRep.Results[i], warmRep.Results[i]
		if c.Function != w.Function || c.Status != w.Status || c.ReasonCode != w.ReasonCode {
			t.Errorf("result[%d] mismatch: warm=%+v cold=%+v", i, w, c)
		}
		if !w.Cached {
			t.Errorf("result[%d] (%s) expected cached=true on warm run", i, w.Function)
		}
		if w.Duration != c.Duration {
			t.Errorf("result[%d] (%s) duration = %d, want preserved original %d", i, w.Function, w.Duration, c.Duration)
		}
	}

	// Human output on warm cache must show (cached) marker.
	resetShimSolveCount(t, countFile)
	humanOut, _, _ := runAilangWithEnv(t, bin, env, "verify", fixturePath)
	if got := readShimSolveCount(t, countFile); got != 0 {
		t.Errorf("human warm run spawned %d Z3 solves, want 0", got)
	}
	if !strings.Contains(humanOut, "(cached)") {
		t.Errorf("human warm output missing (cached) marker:\n%s", humanOut)
	}

	// AILANG_VERIFY_CACHE=off must bypass the warm cache and run Z3 again.
	resetShimSolveCount(t, countFile)
	offEnv := []string{
		statedir.EnvVar + "=" + stateDir,
		config.EnvZ3Path + "=" + shimPath,
		config.EnvVerifyCache + "=off",
	}
	_, _, _ = runAilangWithEnv(t, bin, offEnv, "verify", "--json", fixturePath)
	if got := readShimSolveCount(t, countFile); got < 2 {
		t.Errorf("AILANG_VERIFY_CACHE=off spawned %d Z3 solves, want >= 2", got)
	}
}

// TestVerifyCache_CalleeInvalidation verifies AC-4: changing a callee's
// contract OR body invalidates the caller's cache entry, while editing an
// unrelated sibling function leaves the caller cached.
func TestVerifyCache_CalleeInvalidation(t *testing.T) {
	realZ3, err := smt.FindZ3()
	if err != nil {
		t.Skip("Z3 not installed")
	}
	bin := buildAilang(t)
	shimPath, countFile := makeCountingZ3Shim(t, realZ3)
	stateDir := t.TempDir()
	fixtureDir := t.TempDir()
	fixturePath := filepath.Join(fixtureDir, "callee_inval.ail")

	writeSrc := func(calleeRequires, calleeBody, calleeEnsures, unrelatedEnsures string) {
		t.Helper()
		src := fmt.Sprintf(`module callee_inval

export pure func goodCallee(x: int) -> int
  requires { %s }
  ensures { %s }
{
  %s
}

export pure func caller(x: int) -> int
  requires { x >= 0 }
  ensures { result >= 1 }
{
  goodCallee(x)
}

export pure func unrelated(x: int) -> int
  requires { x >= 0 }
  ensures { %s }
{
  x + 1
}
`, calleeRequires, calleeEnsures, calleeBody, unrelatedEnsures)
		if err := os.WriteFile(fixturePath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	env := []string{
		statedir.EnvVar + "=" + stateDir,
		config.EnvZ3Path + "=" + shimPath,
		config.EnvVerifyCache + "=on",
	}

	// Warm baseline: goodCallee requires x >= 0, returns x + 1, caller verifies.
	writeSrc("x >= 0", "x + 1", "result >= 1", "result >= 1")
	out, _, code := runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	if code != 0 {
		t.Fatalf("baseline verify failed (code=%d):\n%s", code, out)
	}

	// Subtest 1: edit only unrelated -> caller stays cached (cache HIT).
	resetShimSolveCount(t, countFile)
	writeSrc("x >= 0", "x + 1", "result >= 1", "result >= 0")
	out, _, _ = runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	var rep verifyCacheJSONReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("parse JSON (unrelated edit): %v\n%s", err, out)
	}
	byName := map[string]struct {
		status string
		cached bool
	}{}
	for _, r := range rep.Results {
		byName[r.Function] = struct {
			status string
			cached bool
		}{r.Status, r.Cached}
	}
	if !byName["caller"].cached {
		t.Errorf("caller should stay cached when only unrelated changed: %+v", byName)
	}
	if byName["unrelated"].cached {
		t.Errorf("unrelated should miss cache after its contract changed: %+v", byName)
	}

	// Subtest 2: change ONLY goodCallee's requires contract (x >= 0 -> x >= 5,
	// same body) -> caller's call-site obligation must MISS cache and fail with
	// a counterexample.
	resetShimSolveCount(t, countFile)
	writeSrc("x >= 5", "x + 1", "result >= 1", "result >= 0")
	out, _, code = runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	if solves := readShimSolveCount(t, countFile); solves == 0 {
		t.Fatalf("changing callee contract spawned 0 Z3 solves; want > 0")
	}
	if code == 0 {
		t.Fatalf("expected verify failure after tightening callee requires, got exit 0:\n%s", out)
	}
	var repContract verifyCacheJSONReport
	if err := json.Unmarshal([]byte(out), &repContract); err != nil {
		t.Fatalf("parse JSON (callee contract edit): %v\n%s", err, out)
	}
	for _, r := range repContract.Results {
		if r.Function == "caller" {
			if r.Cached {
				t.Errorf("caller must NOT hit cache after callee requires contract changed")
			}
			if r.Status != "counterexample" {
				t.Errorf("caller status = %q, want counterexample after callee requires tightened", r.Status)
			}
		}
	}

	// Subtest 3: restore callee requires (x >= 0) and change ONLY goodCallee's
	// body (x + 1 -> x, same ensures result >= 0) -> caller's ensures (result >= 1)
	// must MISS cache and FAIL with a counterexample.
	resetShimSolveCount(t, countFile)
	writeSrc("x >= 0", "x", "result >= 0", "result >= 0")
	out, _, code = runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	if solves := readShimSolveCount(t, countFile); solves == 0 {
		t.Fatalf("changing callee body spawned 0 Z3 solves; want > 0")
	}
	if code == 0 {
		t.Fatalf("expected verify failure when callee body breaks caller ensures, got exit 0:\n%s", out)
	}
	var repBody verifyCacheJSONReport
	if err := json.Unmarshal([]byte(out), &repBody); err != nil {
		t.Fatalf("parse JSON (callee body edit): %v\n%s", err, out)
	}
	for _, r := range repBody.Results {
		if r.Function == "caller" {
			if r.Cached {
				t.Errorf("caller must NOT hit cache after callee body changed")
			}
			if r.Status != "counterexample" {
				t.Errorf("caller status = %q, want counterexample after callee body changed (solves=%s)",
					r.Status, strconv.Itoa(readShimSolveCount(t, countFile)))
			}
		}
	}

	// Subtest 4: ai-check shares the same verify cache warmed by verify.
	writeSrc("x >= 0", "x + 1", "result >= 1", "result >= 0")
	_, _, _ = runAilangWithEnv(t, bin, env, "verify", "--json", fixturePath)
	resetShimSolveCount(t, countFile)
	aiOut, aiErr, aiCode := runAilangWithEnv(t, bin, env, "ai-check", fixturePath)
	if aiCode != 0 {
		t.Fatalf("ai-check failed (code=%d): stdout=%s stderr=%s", aiCode, aiOut, aiErr)
	}
	if solves := readShimSolveCount(t, countFile); solves != 0 {
		t.Errorf("warm ai-check spawned %d Z3 solves, want 0", solves)
	}
	var aiPayload struct {
		Verify struct {
			Verified int `json:"verified"`
			Cached   int `json:"cached"`
		} `json:"verify"`
	}
	if err := json.Unmarshal([]byte(aiOut), &aiPayload); err != nil {
		t.Fatalf("parse ai-check JSON: %v\n%s", err, aiOut)
	}
	if aiPayload.Verify.Verified != 3 || aiPayload.Verify.Cached != 3 {
		t.Errorf("ai-check verify = %+v, want verified=3 cached=3", aiPayload.Verify)
	}
}

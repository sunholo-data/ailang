package smt

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/verification"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

func TestVerifyCache_WallClockTimeoutNeverCached(t *testing.T) {
	timeoutRes := &SolverResult{
		Status:     StatusUnknown,
		ReasonCode: verification.SolverTimeout,
		Error:      "solver timeout",
	}
	if isCacheableSolverResult(timeoutRes) {
		t.Fatal("wall-clock SolverTimeout must NOT be cached")
	}

	// Deterministic rlimit unknown (SolverUnknown) IS cacheable because rlimit
	// is embedded in the SMT script hashed into ScriptSHA256.
	rlimitRes := &SolverResult{
		Status:     StatusUnknown,
		ReasonCode: verification.SolverUnknown,
	}
	if !isCacheableSolverResult(rlimitRes) {
		t.Fatal("deterministic SolverUnknown (e.g. rlimit) should remain cacheable")
	}

	// Legacy cached wall-clock timeout entries must not hydrate on lookup.
	stale := &VerifyCacheEntry{
		Schema:     VerifyCacheSchema,
		Key:        "abc",
		Status:     "unknown",
		ReasonCode: verification.SolverTimeout,
		Error:      "solver timeout",
	}
	if _, ok := solverResultFromEntry(stale, ""); ok {
		t.Fatal("stale cached SolverTimeout entry must not hydrate")
	}

	if runtime.GOOS == "windows" {
		return
	}
	// End-to-end solveCached check: wall-clock timeout is never cached, while
	// deterministic rlimit unknown IS cached and keyed by the rlimit in script.
	dir := t.TempDir()
	t.Setenv(statedir.EnvVar, filepath.Join(dir, "state"))
	t.Setenv(config.EnvVerifyCache, "on")

	countFile := filepath.Join(dir, "calls.log")
	timeoutZ3 := filepath.Join(dir, "fake-z3-timeout.sh")
	timeoutBin := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"Z3 version 4.99.0 - fake\"; exit 0; fi\necho x >> " + countFile + "\necho timeout\n"
	if err := os.WriteFile(timeoutZ3, []byte(timeoutBin), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "(set-logic ALL)\n(declare-const $p_x Int)\n(assert (> $p_x 0))\n(check-sat)\n"
	cfg := SolverConfig{Z3Path: timeoutZ3, Timeout: 2 * time.Second}
	r1, err := solveCached(script, cfg)
	if err != nil || r1.ReasonCode != verification.SolverTimeout || r1.Cached {
		t.Fatalf("r1 = (%+v, %v), want uncached SolverTimeout", r1, err)
	}
	r2, err := solveCached(script, cfg)
	if err != nil || r2.ReasonCode != verification.SolverTimeout || r2.Cached {
		t.Fatalf("r2 = (%+v, %v), want uncached SolverTimeout on repeat call", r2, err)
	}
	calls, err := os.ReadFile(countFile)
	if err != nil || len(calls) < 4 { // two lines of "x\n"
		t.Fatalf("expected 2 real invocations for uncached wall-clock timeout, got %q (%v)", string(calls), err)
	}

	// Deterministic rlimit unknown IS cached, and changing rlimit changes the key.
	rlimitZ3 := filepath.Join(dir, "fake-z3-rlimit.sh")
	rlimitBin := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"Z3 version 4.99.0 - fake\"; exit 0; fi\necho unknown\n"
	if err := os.WriteFile(rlimitZ3, []byte(rlimitBin), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgRL := SolverConfig{Z3Path: rlimitZ3, Timeout: 2 * time.Second}
	sRL1 := "(set-option :rlimit 100)\n(set-option :print-success false)\n" + script
	sRL2 := "(set-option :rlimit 200)\n(set-option :print-success false)\n" + script
	u1, err := solveCached(sRL1, cfgRL)
	if err != nil || u1.Status != StatusUnknown || u1.Cached {
		t.Fatalf("u1 = (%+v, %v), want uncached StatusUnknown", u1, err)
	}
	u2, err := solveCached(sRL1, cfgRL)
	if err != nil || u2.Status != StatusUnknown || !u2.Cached {
		t.Fatalf("u2 = (%+v, %v), want cached StatusUnknown for identical rlimit script", u2, err)
	}
	u3, err := solveCached(sRL2, cfgRL)
	if err != nil || u3.Status != StatusUnknown || u3.Cached {
		t.Fatalf("u3 = (%+v, %v), want cache miss when rlimit changes", u3, err)
	}
}

func TestSolve_RLimitWithZ3(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 unavailable")
	}
	nlScript := `(set-option :rlimit 1)
(set-option :print-success false)
(set-logic ALL)
(declare-const $p_a Int)
(declare-const $p_b Int)
(assert (> (* $p_a $p_b) 100))
(assert (< (* $p_a $p_a) (* $p_b $p_b)))
(check-sat)
(get-model)
`
	res, err := solveChecked(nlScript, DefaultSolverConfig())
	if err != nil {
		t.Fatalf("solveChecked rlimit=1 error: %v", err)
	}
	if res.Status != StatusUnknown {
		t.Fatalf("rlimit=1 status = %v, want StatusUnknown (raw=%q, err=%q)", res.Status, res.RawOutput, res.Error)
	}
	if res.ReasonCode != verification.SolverUnknown {
		t.Fatalf("rlimit=1 reason_code = %q, want %q", res.ReasonCode, verification.SolverUnknown)
	}

	satScript := `(set-option :rlimit 500000)
(set-option :print-success false)
(set-logic ALL)
(declare-const $p_a Int)
(assert (> $p_a 0))
(check-sat)
(get-model)
`
	res2, err := solveChecked(satScript, DefaultSolverConfig())
	if err != nil {
		t.Fatalf("solveChecked rlimit=500000 error: %v", err)
	}
	if res2.Status != StatusCounterexample {
		t.Fatalf("rlimit=500000 status = %v, want StatusCounterexample (raw=%q, err=%q)", res2.Status, res2.RawOutput, res2.Error)
	}
}

func TestIntent_LowValueFilters(t *testing.T) {
	if !decimalsCloseWithin1Pct("100.0", "100.5") {
		t.Error("100.0 vs 100.5 (0.5%) should be suppressed as <1% difference")
	}
	if decimalsCloseWithin1Pct("2.0", "3.0") {
		t.Error("2.0 vs 3.0 (33%) must NOT be suppressed")
	}
	if !isTextLayoutOnly(`"hello  world"`, `"hello world"`) {
		t.Error("whitespace-only string difference should be suppressed")
	}
	if isTextLayoutOnly(`"hello"`, `"goodbye"`) {
		t.Error("semantic string difference must NOT be suppressed")
	}
}

func TestIntent_SubstSExprRespectsShadowing(t *testing.T) {
	exprs, err := ParseSExprs(`(and (>= result $p_a) (let ((result 0)) (= result 0)))`)
	if err != nil || len(exprs) != 1 {
		t.Fatalf("ParseSExprs: %v", err)
	}
	got := substSExpr(exprs[0], "result", "$intent_r1").String()
	want := `(and (>= $intent_r1 $p_a) (let ((result 0)) (= result 0)))`
	if got != want {
		t.Fatalf("substSExpr = %s, want %s", got, want)
	}
}

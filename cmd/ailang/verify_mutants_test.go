package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

func writeTempMutantFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func writeTempManifest(t *testing.T, dir, name string, m MutantManifest) string {
	t.Helper()
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	return writeTempMutantFixture(t, dir, name, string(data))
}

func defaultMutantTestOpts() verifyMutantsOptions {
	return verifyMutantsOptions{
		Timeout:        5 * time.Second,
		RecursiveDepth: 2,
		IntModel:       verification.IntModelUnbounded,
		RelaxModules:   true,
	}
}

func TestVerifyMutants_KilledByProof(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	dir := t.TempDir()
	src := `module test/mut_proof

export pure func clampNonNeg(x: int) -> int
  ensures { result >= 0 }
{
  if x < 0 then 0 else x
}
`
	writeTempMutantFixture(t, dir, "clamp.ail", src)
	mp := writeTempManifest(t, dir, "clamp.json", MutantManifest{
		Source: "clamp.ail",
		Mutants: []MutantEntry{
			{
				ID:       "neg-clamp",
				Function: "clampNonNeg",
				Find:     "then 0",
				Replace:  "then -1",
				Bug:      "returns negative on negative input",
			},
		},
	})

	rep := runMutantsGate([]string{mp}, defaultMutantTestOpts())
	if !rep.Passed {
		b, _ := json.MarshalIndent(rep, "", "  ")
		t.Fatalf("expected gate to pass, got:\n%s", string(b))
	}
	mr := rep.Manifests[0]
	if mr.Summary.KilledByProof != 1 || mr.Summary.Survived != 0 || mr.Summary.Invalid != 0 {
		t.Fatalf("unexpected summary: %+v", mr.Summary)
	}
	if len(mr.Mutants) != 1 || mr.Mutants[0].Status != "KILLED" || mr.Mutants[0].KilledBy != "proof" {
		t.Fatalf("expected KILLED by proof, got: %+v", mr.Mutants)
	}
	if len(mr.Mutants[0].Counterexample) == 0 {
		t.Errorf("expected non-empty counterexample bindings, got empty")
	}
}

func TestVerifyMutants_KilledByTest(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	dir := t.TempDir()
	// Weak contract only bounds result to [28, 31], so mutating Feb 28 -> 31
	// still verifies under Z3, but the inline test catches it.
	src := `module test/mut_test

export pure func daysInMonth(m: int) -> int
  requires { m >= 1 && m <= 12 }
  ensures { result >= 28 && result <= 31 }
  tests [
    (2, 28)
  ]
{
  if m == 2 then 28 else 30
}
`
	writeTempMutantFixture(t, dir, "days.ail", src)
	mp := writeTempManifest(t, dir, "days.json", MutantManifest{
		Source: "days.ail",
		Mutants: []MutantEntry{
			{
				ID:       "feb-31",
				Function: "daysInMonth",
				Find:     "then 28",
				Replace:  "then 31",
				Bug:      "gives February 31 days",
			},
		},
	})

	rep := runMutantsGate([]string{mp}, defaultMutantTestOpts())
	if !rep.Passed {
		b, _ := json.MarshalIndent(rep, "", "  ")
		t.Fatalf("expected gate to pass (killed by test), got:\n%s", string(b))
	}
	mr := rep.Manifests[0]
	if mr.Summary.KilledByTest != 1 || mr.Summary.KilledByProof != 0 {
		t.Fatalf("expected 1 test kill, got summary: %+v", mr.Summary)
	}
	if len(mr.Mutants[0].FailedTests) == 0 {
		t.Errorf("expected failed_tests to be populated, got empty")
	}
}

func TestVerifyMutants_SurvivorFailsAndExpectFailSelfTest(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	dir := t.TempDir()
	// Weak contract AND no tests: Feb 31 survives!
	src := `module test/mut_survive

export pure func daysInMonth(m: int) -> int
  requires { m >= 1 && m <= 12 }
  ensures { result >= 28 && result <= 31 }
{
  if m == 2 then 28 else 30
}
`
	writeTempMutantFixture(t, dir, "days_weak.ail", src)
	mutant := MutantEntry{
		ID:       "feb-31",
		Function: "daysInMonth",
		Find:     "then 28",
		Replace:  "then 31",
		Bug:      "gives February 31 days",
	}

	mpPass := writeTempManifest(t, dir, "expect_pass.json", MutantManifest{
		Source:  "days_weak.ail",
		Mutants: []MutantEntry{mutant},
	})
	repPass := runMutantsGate([]string{mpPass}, defaultMutantTestOpts())
	if repPass.Passed {
		t.Fatalf("expected gate to FAIL on survivor, got passed=true")
	}
	if repPass.Manifests[0].Summary.Survived != 1 {
		t.Fatalf("expected 1 survivor, got %+v", repPass.Manifests[0].Summary)
	}

	mpFail := writeTempManifest(t, dir, "expect_fail.json", MutantManifest{
		Source:  "days_weak.ail",
		Expect:  "fail",
		Mutants: []MutantEntry{mutant},
	})
	repFail := runMutantsGate([]string{mpFail}, defaultMutantTestOpts())
	if !repFail.Passed {
		t.Fatalf("expected expect=fail self-test manifest to PASS, got passed=false")
	}
	if repFail.Manifests[0].RawPassed {
		t.Fatalf("expected raw_passed=false for expect=fail manifest")
	}
}

func TestVerifyMutants_ContractNeverMutatedAndInvalidCounts(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	dir := t.TempDir()
	src := `module test/mut_invalid

export pure func bump(x: int) -> int
  requires { x >= 100 }
  ensures { result >= 101 }
{
  let a = x + 1 in
  let b = x + 1 in
  a
}
`
	writeTempMutantFixture(t, dir, "bump.ail", src)
	mp := writeTempManifest(t, dir, "bump.json", MutantManifest{
		Source: "bump.ail",
		Mutants: []MutantEntry{
			{
				ID:       "contract-only-token",
				Function: "bump",
				Find:     "100", // only exists in requires, NOT in body!
				Replace:  "0",
				Bug:      "attempts to mutate requires clause",
			},
			{
				ID:       "ambiguous-find",
				Function: "bump",
				Find:     "x + 1", // appears twice in body
				Replace:  "x - 1",
				Bug:      "ambiguous match",
			},
			{
				ID:       "missing-find",
				Function: "bump",
				Find:     "999",
				Replace:  "0",
				Bug:      "not present",
			},
		},
	})

	rep := runMutantsGate([]string{mp}, defaultMutantTestOpts())
	if rep.Passed {
		t.Fatalf("expected gate to FAIL on INVALID mutants")
	}
	mr := rep.Manifests[0]
	if mr.Summary.Invalid != 3 {
		t.Fatalf("expected 3 INVALID mutants, got %+v (mutants=%+v)", mr.Summary, mr.Mutants)
	}
	for _, m := range mr.Mutants {
		if m.Status != "INVALID" {
			t.Errorf("mutant %s: expected INVALID, got %s (%s)", m.ID, m.Status, m.Detail)
		}
	}
}

func TestVerifyMutants_EquivalentAndCoverageGate(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	dir := t.TempDir()
	src := `module test/mut_equiv

export pure func addPos(a: int, b: int) -> int
  requires { a >= 0 && b >= 0 }
  ensures { result == a + b }
{
  a + b
}

export pure func idPos(x: int) -> int
  requires { x >= 0 }
  ensures { result == x }
{
  x
}
`
	writeTempMutantFixture(t, dir, "equiv.ail", src)

	// 1. Equivalent mutant survives AND non-equivalent mutant kills addPos,
	//    but idPos has NO non-equivalent mutant -> fails coverage gate!
	mpUncovered := writeTempManifest(t, dir, "uncovered.json", MutantManifest{
		Source: "equiv.ail",
		Mutants: []MutantEntry{
			{
				ID:       "add-minus",
				Function: "addPos",
				Find:     "a + b",
				Replace:  "a - b",
				Bug:      "subtracts instead of adding",
			},
			{
				ID:         "add-commute",
				Function:   "addPos",
				Find:       "a + b",
				Replace:    "b + a",
				Bug:        "commutes addition",
				Equivalent: true,
				Reason:     "addition is commutative",
			},
		},
	})
	repUncovered := runMutantsGate([]string{mpUncovered}, defaultMutantTestOpts())
	if repUncovered.Passed {
		t.Fatalf("expected gate to FAIL due to uncovered verified function idPos")
	}
	mr := repUncovered.Manifests[0]
	if mr.Summary.EquivalentSurvived != 1 {
		t.Fatalf("expected 1 equivalent_survived, got %+v", mr.Summary)
	}
	if len(mr.UncoveredVerifiedFunctions) != 1 || mr.UncoveredVerifiedFunctions[0] != "idPos" {
		t.Fatalf("expected uncovered [idPos], got %v", mr.UncoveredVerifiedFunctions)
	}

	// 2. Falsely marked equivalent mutant that actually gets killed -> fails!
	mpFalseEquiv := writeTempManifest(t, dir, "false_equiv.json", MutantManifest{
		Source: "equiv.ail",
		Mutants: []MutantEntry{
			{
				ID:         "add-minus-wrong-equiv",
				Function:   "addPos",
				Find:       "a + b",
				Replace:    "a - b",
				Bug:        "wrongly claimed equivalent",
				Equivalent: true,
				Reason:     "bogus claim",
			},
			{
				ID:       "id-inc",
				Function: "idPos",
				Find:     "x",
				Replace:  "x + 1",
				Bug:      "off by one",
			},
		},
	})
	repFalseEquiv := runMutantsGate([]string{mpFalseEquiv}, defaultMutantTestOpts())
	if repFalseEquiv.Passed {
		t.Fatalf("expected gate to FAIL when equivalent mutant is killed")
	}
	if repFalseEquiv.Manifests[0].Summary.EquivalentKilled != 1 {
		t.Fatalf("expected 1 equivalent_killed, got %+v", repFalseEquiv.Manifests[0].Summary)
	}
}

package smt_test

import (
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

func findCaveat(r smt.VerifyResult, kind string) (smt.Caveat, bool) {
	for _, c := range r.Caveats {
		if c.Kind == kind {
			return c, true
		}
	}
	return smt.Caveat{}, false
}

func countCaveat(r smt.VerifyResult, kind string) int {
	n := 0
	for _, c := range r.Caveats {
		if c.Kind == kind {
			n++
		}
	}
	return n
}

func assertHonestVacuousDetail(t *testing.T, detail string) {
	t.Helper()
	lower := strings.ToLower(detail)
	if !strings.Contains(lower, "covers no inputs") {
		t.Errorf("vacuous caveat detail %q must say the proof covers no inputs", detail)
	}
	if !strings.Contains(lower, "solver") {
		t.Errorf("vacuous caveat detail %q must scope the claim to the solver's model", detail)
	}
	for _, forbidden := range []string{
		"no such input exists",
		"none exist",
		"impossible at run time",
		"impossible at runtime",
		"cannot be called",
	} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("vacuous caveat detail %q must not claim %q", detail, forbidden)
		}
	}
}

// TestVacuousCaveat_TST_INTENT_01 checks that a verified function with
// unsatisfiable requires carries CaveatVacuous while keeping Status "verified",
// and that satisfiable or requires-free functions do not carry CaveatVacuous.
func TestVacuousCaveat_TST_INTENT_01(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	src := `module vac_unit

export pure func pay(amount: int) -> int ! {}
  requires { amount > 100, amount < 50 }
  ensures { result == 7 }
{
  0
}

export pure func okPos(x: int) -> int ! {}
  requires { x > 0 }
  ensures { result > 0 }
{
  x
}

export pure func noReq(x: int) -> int ! {}
  ensures { result == x }
{
  x
}

export pure func badEns(x: int) -> int ! {}
  requires { x > 0 }
  ensures { result < 0 }
{
  x
}
`
	res, mods := compileForExercise(t, src)
	report := smt.Verify(res.Artifacts.Core, res.Artifacts.AST, mods, smt.VerifyOptions{
		CoreTI:  res.Artifacts.CoreTI,
		Timeout: 5 * time.Second,
	})

	byFunc := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		byFunc[r.Function] = r
	}

	pay := byFunc["pay"]
	if pay.Status != "verified" {
		t.Fatalf("pay status = %q, want verified (status must stay unchanged)", pay.Status)
	}
	vac, ok := findCaveat(pay, smt.CaveatVacuous)
	if !ok {
		t.Fatalf("pay caveats = %+v, want %q caveat", pay.Caveats, smt.CaveatVacuous)
	}
	assertHonestVacuousDetail(t, vac.Detail)

	for _, name := range []string{"okPos", "noReq"} {
		r := byFunc[name]
		if r.Status != "verified" {
			t.Errorf("%s status = %q, want verified", name, r.Status)
		}
		if _, has := findCaveat(r, smt.CaveatVacuous); has {
			t.Errorf("%s unexpectedly carries vacuous caveat: %+v", name, r.Caveats)
		}
	}

	bad := byFunc["badEns"]
	if bad.Status != "counterexample" {
		t.Errorf("badEns status = %q, want counterexample", bad.Status)
	}
	if _, has := findCaveat(bad, smt.CaveatVacuous); has {
		t.Errorf("badEns unexpectedly carries vacuous caveat: %+v", bad.Caveats)
	}
}

// TestVacuousCaveat_FloatAndIntWrap_TST_INTENT_14 checks that vacuous proofs
// caused by exact-Real / exact-Int solver models (where runtime rounding or
// wrapping still admits inputs) carry CaveatVacuous with wording that says the
// proof covers no inputs without claiming no runtime input exists.
func TestVacuousCaveat_FloatAndIntWrap_TST_INTENT_14(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	src := `module fl_unit

export pure func big(x: float) -> int ! {}
  requires { x + 1.0 == x }
  ensures { result == 7 }
{
  0
}

export pure func wrap(x: int) -> int ! {}
  requires { x + 1 < x }
  ensures { result == 7 }
{
  0
}
`
	res, mods := compileForExercise(t, src)
	for _, intModel := range []string{verification.IntModelUnbounded, verification.IntModelInt64} {
		t.Run(intModel, func(t *testing.T) {
			report := smt.Verify(res.Artifacts.Core, res.Artifacts.AST, mods, smt.VerifyOptions{
				CoreTI:   res.Artifacts.CoreTI,
				Timeout:  5 * time.Second,
				IntModel: intModel,
			})
			byFunc := make(map[string]smt.VerifyResult, len(report.Results))
			for _, r := range report.Results {
				byFunc[r.Function] = r
			}
			for _, name := range []string{"big", "wrap"} {
				r := byFunc[name]
				if r.Status != "verified" {
					t.Fatalf("%s (%s): status = %q, want verified", name, intModel, r.Status)
				}
				vac, ok := findCaveat(r, smt.CaveatVacuous)
				if !ok {
					t.Fatalf("%s (%s): caveats = %+v, want %q caveat", name, intModel, r.Caveats, smt.CaveatVacuous)
				}
				assertHonestVacuousDetail(t, vac.Detail)
			}
		})
	}
}

// TestSearchRequiresInputs_TypedStatusAndExtraAssertions checks the shared
// search helper's typed outcomes, satisfiability-only mode (MaxInputs == 0),
// and ExtraAssertions hook (used by S3).
func TestSearchRequiresInputs_TypedStatusAndExtraAssertions(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 not available")
	}
	src := `module search_shared

export pure func bounded(x: int) -> int ! {}
  requires { x >= 0 && x <= 10 }
  ensures { result >= 0 }
{
  x
}

export pure func impossible(x: int) -> int ! {}
  requires { x > 100, x < 50 }
  ensures { result == 7 }
{
  0
}
`
	res, mods := compileForExercise(t, src)
	opts := smt.VerifyOptions{
		CoreTI:  res.Artifacts.CoreTI,
		Timeout: 5 * time.Second,
	}

	t.Run("sat_probe_max_zero", func(t *testing.T) {
		got := smt.SearchRequiresInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "bounded", smt.InputSearchOptions{MaxInputs: 0})
		if got.Status != smt.InputSearchFound {
			t.Fatalf("status = %v (reason=%q), want InputSearchFound", got.Status, got.Reason)
		}
		if len(got.Inputs) != 0 {
			t.Fatalf("MaxInputs=0 extracted %d inputs, want 0", len(got.Inputs))
		}
	})

	t.Run("unsat_probe_max_zero", func(t *testing.T) {
		got := smt.SearchRequiresInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "impossible", smt.InputSearchOptions{MaxInputs: 0})
		if got.Status != smt.InputSearchUnsat {
			t.Fatalf("status = %v (reason=%q), want InputSearchUnsat", got.Status, got.Reason)
		}
		if !strings.Contains(got.Reason, "unsatisfiable") {
			t.Fatalf("reason = %q, want mention of unsatisfiable", got.Reason)
		}
	})

	t.Run("extra_assertions_narrow", func(t *testing.T) {
		got := smt.SearchRequiresInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "bounded", smt.InputSearchOptions{
			MaxInputs:       3,
			ExtraAssertions: []string{"(assert (> " + smt.ParamRenamePrefix + "x 7))"},
		})
		if got.Status != smt.InputSearchFound || len(got.Inputs) != 3 {
			t.Fatalf("status=%v len=%d reason=%q, want Found with 3 inputs (8,9,10)", got.Status, len(got.Inputs), got.Reason)
		}
		for _, args := range got.Inputs {
			v := args[0].Literal.(*ast.Literal).Value.(int)
			if v <= 7 || v > 10 {
				t.Errorf("got x=%d, want 8 <= x <= 10", v)
			}
		}
	})

	t.Run("extra_assertions_unsat", func(t *testing.T) {
		got := smt.SearchRequiresInputs(res.Artifacts.Core, res.Artifacts.AST, mods, opts, "bounded", smt.InputSearchOptions{
			MaxInputs:       1,
			ExtraAssertions: []string{"(assert (< " + smt.ParamRenamePrefix + "x 0))"},
		})
		if got.Status != smt.InputSearchUnsat {
			t.Fatalf("status = %v (reason=%q), want InputSearchUnsat", got.Status, got.Reason)
		}
	})
}

// TestAddVacuousCaveat_Idempotent ensures calling AddVacuousCaveat twice never
// duplicates the caveat and never alters Status.
func TestAddVacuousCaveat_Idempotent(t *testing.T) {
	vr := smt.VerifyResult{Function: "pay", Status: "verified"}
	vr = smt.AddVacuousCaveat(vr)
	vr = smt.AddVacuousCaveat(vr)
	if vr.Status != "verified" {
		t.Fatalf("status = %q, want verified", vr.Status)
	}
	if n := countCaveat(vr, smt.CaveatVacuous); n != 1 {
		t.Fatalf("vacuous caveat count = %d, want 1 (%+v)", n, vr.Caveats)
	}
}

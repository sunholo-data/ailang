package smt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/verification"
)

// S7 (M-VERIFY-SOUNDNESS-COVERAGE M1) & M-VERIFY-SYMBOL-IDENTITY Stage 2:
// callee bodies used to be looked up by bare name, so two loaded modules
// defining the same name forced a refusal (or proved the wrong function).
// With module-qualified function symbols ($f_<module>.<name>), each module's
// definition, contract, signature, and private helpers stay distinct.
func verifyCalleeIdentityFixture(t *testing.T, name string) map[string]smt.VerifyResult {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("a", name+".ail"))
	if err != nil {
		t.Fatal(err)
	}
	report, _ := verifySource(t, filepath.Join("a", name+".ail"), string(src))
	out := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		out[r.Function] = r
	}
	return out
}

func verifyMultiModule(t *testing.T, files map[string]string, mainRel string) map[string]smt.VerifyResult {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	src := files[mainRel]
	report, _ := verifySource(t, mainRel, src)
	out := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		out[r.Function] = r
	}
	return out
}

func TestCalleeIdentityNeverBindsAnotherModulesFunction(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("testdata", "callee_identity"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	cases := []struct {
		fixture, function, wantStatus, reasonHas string
	}{
		// a/bad.clamp0 = x - 1: the contract is false.
		{"two_imports", "usesBad", "counterexample", ""},
		// Module-qualified symbols ($f_a/good.clamp0 vs $f_a/bad.clamp0) let
		// usesGood prove a/good.clamp0 without colliding with a/bad.clamp0.
		{"two_imports", "usesGood", "verified", ""},
		// The checked module's own clamp0 is the one called.
		{"local_shadow", "usesLocal", "verified", ""},
		// Module-qualified symbols bind a/bad.clamp0 ($f_a/bad.clamp0) rather
		// than the local clamp0 ($f_clamp0), catching the violation.
		{"local_shadow", "usesImported", "counterexample", ""},
		// A parameter named like a top-level function is not a call.
		{"param_shadow", "pick", "verified", ""},
	}
	for _, tc := range cases {
		t.Run(tc.fixture+"/"+tc.function, func(t *testing.T) {
			// Repeat: the original bug was nondeterministic (Go map iteration).
			for i := 0; i < 5; i++ {
				got := verifyCalleeIdentityFixture(t, tc.fixture)[tc.function]
				if got.Status != tc.wantStatus {
					t.Fatalf("run %d: %s.%s status = %q (reason %q), want %q", i, tc.fixture, tc.function, got.Status, got.Reason, tc.wantStatus)
				}
				if tc.reasonHas != "" && !strings.Contains(got.Reason, tc.reasonHas) {
					t.Fatalf("%s.%s reason %q does not name %q", tc.fixture, tc.function, got.Reason, tc.reasonHas)
				}
			}
		})
	}
}

// TST-VSI-07 (M-VERIFY-SYMBOL-IDENTITY Stage 2): two modules sharing a function
// name never skip a contract and never let the verifier bind the other module's
// body, contract, signature, or private helper.
func TestQualifiedFunctions_SharedNameAcrossModules(t *testing.T) {
	t.Run("both_same_name_imports_in_one_function", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/good.ail": `module q/good
export pure func clamp0(x: int) -> int = if x < 0 then 0 else x
`,
			"q/bad.ail": `module q/bad
export pure func clamp0(x: int) -> int = x - 1
`,
			"q/top.ail": `module q/top
import q/good (clamp0 as goodClamp)
import q/bad (clamp0 as badClamp)

export pure func goodOnly(x: int) -> int
  ensures { result >= 0 }
{ goodClamp(x) }

export pure func badOnly(x: int) -> int
  ensures { result >= 0 }
{ badClamp(x) }

export pure func bothDistinct(x: int) -> int
  requires { x >= 0 }
  ensures { result == 1 }
{ goodClamp(x) - badClamp(x) }

export pure func falselyEqual(x: int) -> bool
  ensures { result == true }
{ goodClamp(x) == badClamp(x) }
`,
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{
			"goodOnly":     "verified",
			"badOnly":      "counterexample",
			"bothDistinct": "verified",
			"falselyEqual": "counterexample",
		})
	})

	t.Run("transitive_private_helpers_with_same_name", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/left.ail": `module q/left
pure func helper(x: int) -> int = x + 1
export pure func step(x: int) -> int = helper(x)
`,
			"q/right.ail": `module q/right
pure func helper(x: int) -> int = x - 1
export pure func step(x: int) -> int = helper(x)
`,
			"q/top.ail": `module q/top
import q/left as L
import q/right as R

export pure func diffIsTwo(x: int) -> int
  ensures { result == 2 }
{ L.step(x) - R.step(x) }

export pure func sameIsFalse(x: int) -> bool
  ensures { result == true }
{ L.step(x) == R.step(x) }
`,
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{
			"diffIsTwo":   "verified",
			"sameIsFalse": "counterexample",
		})
	})

	t.Run("self_name_calls_other_module_without_false_recursion", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/good.ail": "module q/good\nexport pure func clamp0(x: int) -> int = if x < 0 then 0 else x\n",
			"q/wrap_good.ail": `module q/wrap_good
import q/good (clamp0 as goodClamp)
export pure func clamp0(x: int) -> int
  ensures { result >= 0 }
{ goodClamp(x) }
`,
		}, "q/wrap_good.ail")
		requireStatuses(t, res, map[string]string{"clamp0": "verified"})
		if got := res["clamp0"].BoundedDepth; got != 0 {
			t.Errorf("wrap_good.clamp0 BoundedDepth = %d, want 0", got)
		}
		resBad := verifyMultiModule(t, map[string]string{
			"q/bad.ail": "module q/bad\nexport pure func clamp0(x: int) -> int = x - 1\n",
			"q/wrap_bad.ail": `module q/wrap_bad
import q/bad (clamp0 as badClamp)
export pure func clamp0(x: int) -> int
  ensures { result >= 0 }
{ badClamp(x) }
`,
		}, "q/wrap_bad.ail")
		requireStatuses(t, resBad, map[string]string{"clamp0": "counterexample"})
	})

	t.Run("shared_name_callees_with_requires", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/req_a.ail": "module q/req_a\nexport pure func check(x: int) -> int\n  requires { x > 0 }\n{ x }\n",
			"q/req_b.ail": "module q/req_b\nexport pure func check(x: int) -> int\n  requires { x < 0 }\n{ 0 - x }\n",
			"q/top.ail": `module q/top
import q/req_a as A
import q/req_b as B
export pure func bothOk(x: int) -> int
  requires { x > 0 }
  ensures { result > 0 }
{ A.check(x) + B.check(0 - x) }
export pure func breaksB(x: int) -> int
  requires { x > 0 }
  ensures { result == 0 }
{ A.check(x) + B.check(x) }
`,
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{"bothOk": "verified", "breaksB": "counterexample"})
		if got := res["breaksB"].ReasonCode; got != verification.RequiresViolation {
			t.Errorf("breaksB ReasonCode = %q, want %q", got, verification.RequiresViolation)
		}
	})

	t.Run("shared_name_recursive_callees_by_contract", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/rec_a.ail": "module q/rec_a\nexport pure func walk(n: int) -> int\n  ensures { result >= 0 }\n{ if n <= 0 then 0 else walk(n - 1) + 1 }\n",
			"q/rec_b.ail": "module q/rec_b\nexport pure func walk(n: int) -> int\n  ensures { result <= 0 }\n{ if n <= 0 then 0 else walk(n - 1) - 1 }\n",
			"q/top.ail": `module q/top
import q/rec_a as A
import q/rec_b as B
export pure func diffNonNeg(n: int) -> int
  ensures { result >= 0 }
{ A.walk(n) - B.walk(n) }
export pure func wrongSign(n: int) -> int
  ensures { result > 0 }
{ B.walk(n) }
`,
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{"diffNonNeg": "verified", "wrongSign": "counterexample"})
	})

	t.Run("shared_name_concrete_not_poisoned_by_polymorphic_sibling", func(t *testing.T) {
		// Polymorphic module sorts before concrete module alphabetically.
		res := verifyMultiModule(t, map[string]string{
			"q/a_poly.ail": "module q/a_poly\nexport pure func tag[a](x: a) -> a = x\n",
			"q/z_ok.ail":   "module q/z_ok\nexport pure func tag(x: int) -> int = x + 1\n",
			"q/top.ail":    "module q/top\nimport q/a_poly as PolyMod\nimport q/z_ok as OkMod\nexport pure func usesConcrete(x: int) -> int\n  ensures { result == x + 1 }\n{ OkMod.tag(x) }\n",
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{"usesConcrete": "verified"})
	})

	t.Run("shared_name_unrolled_recursive_callees", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/u1.ail":  "module q/u1\nexport pure func down(n: int) -> int = if n <= 0 then 0 else down(n - 1) + 1\n",
			"q/u2.ail":  "module q/u2\nexport pure func down(n: int) -> int = if n <= 0 then 0 else down(n - 1) + 2\n",
			"q/top.ail": "module q/top\nimport q/u1 as U1\nimport q/u2 as U2\nexport pure func checkSmall(n: int) -> int\n  requires { n >= 0 && n <= 2 }\n  ensures { result == n }\n{ U2.down(n) - U1.down(n) }\n",
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{"checkSmall": "verified"})
	})

	t.Run("shared_name_callees_in_contracts", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/lo.ail":  "module q/lo\nexport pure func bound() -> int = 0\n",
			"q/hi.ail":  "module q/hi\nexport pure func bound() -> int = 10\n",
			"q/top.ail": "module q/top\nimport q/lo as Lo\nimport q/hi as Hi\nexport pure func clamp(x: int) -> int\n  ensures { result >= Lo.bound() && result <= Hi.bound() }\n{ if x < Lo.bound() then Lo.bound() else if x > Hi.bound() then Hi.bound() else x }\n",
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{"clamp": "verified"})
	})

	t.Run("unicode_qualified_functions", func(t *testing.T) {
		res := verifyMultiModule(t, map[string]string{
			"q/uni.ail": "module q/uni\nexport pure func hé(x: int) -> int = x + 1\n",
			"q/top.ail": "module q/top\nimport q/uni as U\npure func hé(x: int) -> int = x + 2\nexport pure func compare(x: int) -> int\n  ensures { result == 1 }\n{ hé(x) - U.hé(x) }\n",
		}, "q/top.ail")
		requireStatuses(t, res, map[string]string{"compare": "verified"})
	})
}

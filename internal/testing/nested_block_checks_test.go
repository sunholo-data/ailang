package testing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nestedFixtureOnDisk copies a testdata/assert fixture into a temp dir (the
// harness writes next to the source) and returns its path.
func nestedFixtureOnDisk(t *testing.T, fixture string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "assert", fixture))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), fixture)
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestNestedBlockChecks_FailOnTheVM is #614 on the bytecode engine. The
// evaluator verdicts are pinned by TestNamedTest_AssertFixtures. A nested check
// halts through `unreachable`; the VM must report that as the test's failure
// — the body RAN on the VM — not as a fallback to the evaluator, and
// --strict-bytecode must not turn it into an engine failure.
func TestNestedBlockChecks_FailOnTheVM(t *testing.T) {
	failing := []string{
		"nested_block_if_arm.ail",
		"nested_block_bare.ail",
		"nested_block_depth2_match.ail",
		"nested_block_depth3_let.ail",
		"nested_block_lambda.ail",
		"nested_block_letpattern.ail",
		"nested_block_debug_lambda.ail",
	}
	for _, strict := range []bool{false, true} {
		mode := "bytecode"
		if strict {
			mode = "strict-bytecode"
		}
		for _, fixture := range failing {
			t.Run(mode+"/"+fixture, func(t *testing.T) {
				res := runEngine(t, nestedFixtureOnDisk(t, fixture), true, strict, 0)
				if res.FailedTests != 1 || res.PassedTests != 0 {
					t.Fatalf("want 0 passed / 1 failed, got %d/%d", res.PassedTests, res.FailedTests)
				}
				errText := firstFailureError(res)
				if !strings.HasPrefix(errText, "test check failed: `") {
					t.Fatalf("failed for the wrong reason: %s", errText)
				}
				if res.Engine.VMBodies != 1 || res.Engine.FallbackBodies != 0 || res.Engine.StrictFailures != 0 {
					t.Fatalf("want the body to run on the VM with no fallback, got %+v", res.Engine)
				}
			})
		}
		t.Run(mode+"/nested_block_all_pass.ail", func(t *testing.T) {
			res := runEngine(t, nestedFixtureOnDisk(t, "nested_block_all_pass.ail"), true, strict, 0)
			if res.PassedTests != 1 || res.FailedTests != 0 {
				t.Fatalf("want 1 passed, got %d/%d: %s", res.PassedTests, res.FailedTests, firstFailureError(res))
			}
			if res.Engine.VMBodies != 1 || res.Engine.FallbackBodies != 0 {
				t.Fatalf("want the body to run on the VM with no fallback, got %+v", res.Engine)
			}
		})
	}
}

// TestNestedBlockChecks_PerBodyPath covers the per-body harness path, which
// the fixtures above never reach: they compile as one batch. A second test
// that does not type-check breaks the batch, so each body compiles alone. The
// nested check must still fail with its own message on the evaluator, and on
// the VM count as a body that ran there.
func TestNestedBlockChecks_PerBodyPath(t *testing.T) {
	src := "module m\n\nexport pure func add_one(n: int) -> int { n + 1 }\n\n" +
		"test \"nested\" {\n  if true then {\n    add_one(1) == 99;\n    add_one(1) == 2\n  } else false\n}\n\n" +
		"test \"breaks the batch\" {\n  add_one(\"x\") == 2\n}\n"
	for _, bytecode := range []bool{false, true} {
		res := runEngine(t, writeEngineSource(t, "m.ail", src), bytecode, false, 0)
		var nested *TestResult
		for i := range res.Tests {
			if res.Tests[i].Name == "nested" {
				nested = &res.Tests[i]
			}
		}
		if nested == nil || nested.Status != StatusFail || !strings.HasPrefix(nested.Error, "test check failed: `") {
			t.Fatalf("bytecode=%v: want the nested check's own failure, got %+v", bytecode, nested)
		}
		if bytecode && res.Engine.VMBodies != 1 {
			t.Fatalf("the nested check's halt must count as a VM run, got %+v", res.Engine)
		}
	}
}

// TestNestedChecks_LocalBinderCannotCapture: the harness re-parses a test
// body, which drops ResolveAsBuiltin from the nested check's `unreachable`.
// A local binder of that name would then capture it and a false check would
// pass. Every binder form is refused, on both engines, and `ailang check`
// agrees (internal/pipeline/check_bodies_test.go).
func TestNestedChecks_LocalBinderCannotCapture(t *testing.T) {
	binders := map[string]string{
		"let":           "  let unreachable = \\s. ();\n",
		"lambda param":  "  let g = \\unreachable. 1;\n",
		"let pattern":   "  let (unreachable, z) = (1, 2);\n",
		"letrec":        "  let k = letrec unreachable = \\n. n in 1;\n",
		"match pattern": "  let m = match Some(1) { Some(unreachable) => unreachable, None => 0 };\n",
		"record pun":    "  let { unreachable } = { unreachable: \\s. () };\n",
	}
	for name, binder := range binders {
		src := "module m\n\nexport pure func add_one(n: int) -> int { n + 1 }\n\n" +
			"test \"t\" {\n" + binder + "  if true then {\n    add_one(1) == 99;\n    add_one(1) == 2\n  } else false\n}\n"
		for _, bytecode := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				res := runEngine(t, writeEngineSource(t, "m.ail", src), bytecode, false, 0)
				if res.FailedTests != 1 {
					t.Fatalf("a binder named unreachable let the false check pass (bytecode=%v)", bytecode)
				}
				if errText := firstFailureError(res); !strings.Contains(errText, "may not bind `unreachable`") {
					t.Fatalf("want the reserved-binder refusal, got: %s", errText)
				}
			})
		}
	}
	// Control: the same binder with no nested check is not refused.
	ok := "module m\n\ntest \"t\" {\n  let unreachable = 1;\n  unreachable == 1\n}\n"
	if res := runEngine(t, writeEngineSource(t, "m.ail", ok), false, false, 0); res.PassedTests != 1 {
		t.Fatalf("a body with no nested check must not be refused: %s", firstFailureError(res))
	}
}

// TestHarnessPrintsInterpolationsHygienically: the harness used to print an
// interpolation's synthesized show() as a call, so a local `show` captured
// every hole: `let show = \x. "1"; "${2}" == "1"` PASSED. It is now printed
// as an interpolation, which re-parses to the builtin.
func TestHarnessPrintsInterpolationsHygienically(t *testing.T) {
	cases := map[string]string{
		"lone hole":  `"${2}" == "1"`,
		"with text":  `"a${2}" == "a1"`,
		"nested":     `"${"x${2}"}" == "x1"`,
		"in a block": `if true then { "${2}" == "1" } else false`,
	}
	for name, check := range cases {
		src := "module m\n\ntest \"t\" {\n  let show = \\x. \"1\";\n  " + check + "\n}\n"
		for _, bytecode := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				res := runEngine(t, writeEngineSource(t, "m.ail", src), bytecode, false, 0)
				if res.FailedTests != 1 || !strings.Contains(firstFailureError(res), "expected true, got false") {
					t.Fatalf("a local show captured an interpolation hole (bytecode=%v): %d passed, %s",
						bytecode, res.PassedTests, firstFailureError(res))
				}
			})
		}
	}
	// The joins are marked too (#2533): a local concat_String must not
	// capture them once the harness re-parses the body.
	join := "module m\n\ntest \"t\" {\n  let concat_String = func(a: string, b: string) -> string { \"X\" };\n  \"a${2}\" == \"a2\"\n}\n"
	for _, bytecode := range []bool{false, true} {
		if res := runEngine(t, writeEngineSource(t, "m.ail", join), bytecode, false, 0); res.PassedTests != 1 {
			t.Fatalf("a local concat_String captured an interpolation join (bytecode=%v): %s", bytecode, firstFailureError(res))
		}
	}
}

// TestNestedChecks_UnreadableHoleUnderLocalShow: a hole the lexer cannot read
// back (a brace or quote spelled as an escape two holes deep) is printed in
// call form. That runs correctly when nothing in scope can capture the call,
// and is refused with one clear error when `show` or `concat_String` is in
// scope at the interpolation (including R6 for local `concat_String`).
func TestNestedChecks_UnreadableHoleUnderLocalShow(t *testing.T) {
	body := "  let r = \"abc\";\n  \"x${show(\"a${concat_String(r, \"\\x7d\")}b\")}y\" == \"xaabc}by\"\n"
	plain := "module m\n\ntest \"t\" {\n" + body + "}\n"
	boundShow := "module m\n\ntest \"t\" {\n  let show = \\x. \"1\";\n" + body + "}\n"
	boundConcat := "module m\n\ntest \"t\" {\n  let concat_String = func(a: string, b: string) -> string { \"X\" };\n" + body + "}\n"
	boundInMatchArm := "module m\n\ntest \"t\" {\n  let r = \"abc\";\n  let res = match Some(\"1\") {\n    Some(show) => \"x${show(\"a${concat_String(r, \"\\x7d\")}b\")}y\",\n    None => \"\"\n  };\n  res == \"xaabc}by\"\n}\n"
	for _, bytecode := range []bool{false, true} {
		if res := runEngine(t, writeEngineSource(t, "m.ail", plain), bytecode, false, 0); res.PassedTests != 1 {
			t.Fatalf("bytecode=%v: an unreadable hole with no local show must run and pass: %s", bytecode, firstFailureError(res))
		}
		for name, tc := range map[string]struct{ src, want string }{
			"local show":          {boundShow, "`show` (bound at"},
			"local concat_String": {boundConcat, "`concat_String` (bound at"},
			"match arm show":      {boundInMatchArm, "`show` (bound at"},
		} {
			res := runEngine(t, writeEngineSource(t, "m.ail", tc.src), bytecode, false, 0)
			errText := firstFailureError(res)
			if res.FailedTests != 1 || !strings.HasPrefix(errText, "the test harness cannot run this body: the interpolation hole") ||
				!strings.Contains(errText, tc.want) {
				t.Fatalf("%s, bytecode=%v: want one clear harness error mentioning %s, got: %s", name, bytecode, tc.want, errText)
			}
		}
	}
}

// TestNestedChecks_UnrelatedShowOrConcatNotRefused: an unrelated binder named
// `show` or `concat_String` that is NOT in scope at an unreadable interpolation
// hole must not cause the test body to be refused (#2562 item 3).
func TestNestedChecks_UnrelatedShowOrConcatNotRefused(t *testing.T) {
	body := "  let r = \"abc\";\n  \"x${show(\"a${concat_String(r, \"\\x7d\")}b\")}y\" == \"xaabc}by\"\n"
	cases := map[string]string{
		"unrelated show lambda":          "module m\n\ntest \"t\" {\n  let g = \\show. 1;\n" + body + "}\n",
		"unrelated concat_String lambda": "module m\n\ntest \"t\" {\n  let g = \\concat_String. 1;\n" + body + "}\n",
		"show bound after interpolation": "module m\n\ntest \"t\" {\n  let r = \"abc\";\n  let ok = \"x${show(\"a${concat_String(r, \"\\x7d\")}b\")}y\" == \"xaabc}by\";\n  let show = \\x. \"1\";\n  ok\n}\n",
		"other match arm binds show":     "module m\n\ntest \"t\" {\n  let r = \"abc\";\n  let _unused = match Some(1) { Some(show) => show, None => 0 };\n  \"x${show(\"a${concat_String(r, \"\\x7d\")}b\")}y\" == \"xaabc}by\"\n}\n",
	}
	for name, src := range cases {
		for _, bytecode := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				res := runEngine(t, writeEngineSource(t, "m.ail", src), bytecode, false, 0)
				if res.PassedTests != 1 || res.FailedTests != 0 {
					t.Fatalf("bytecode=%v: unrelated binder must not refuse unreadable hole: %d passed, %d failed: %s",
						bytecode, res.PassedTests, res.FailedTests, firstFailureError(res))
				}
			})
		}
	}
}

// TestNestedChecks_UserUnreachableIsNotACheck: a user's own unreachable whose
// text merely looks like a lowered check's message is an ordinary runtime
// error, on both engines, never reported as one of the body's checks.
func TestNestedChecks_UserUnreachableIsNotACheck(t *testing.T) {
	fake := "unreachable(\"test check failed: `fake` (at nowhere)\")"
	srcs := map[string]string{
		"no nested checks": "module m\n\ntest \"t\" {\n  if 1 == 1 then " + fake + " else true\n}\n",
		// The body has real nested checks too, so a prefix match would
		// claim the impersonation; only an exact match of one of the body's
		// own messages may.
		"beside real nested checks": "module m\n\ntest \"t\" {\n  if true then { 1 == 1; true } else false;\n  " +
			fake + " == \"x\"\n}\n",
	}
	for name, src := range srcs {
		for _, bytecode := range []bool{false, true} {
			res := runEngine(t, writeEngineSource(t, "m.ail", src), bytecode, false, 0)
			if errText := firstFailureError(res); !strings.HasPrefix(errText, "evaluation error: RT010") {
				t.Fatalf("%s, bytecode=%v: an impersonated check was reported as a lowered one: %s", name, bytecode, errText)
			}
		}
	}
}

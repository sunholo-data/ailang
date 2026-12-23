package eval_harness

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/testutil"
)

// TestGradeInWorkspace guards M-EVAL-RELIABLE-GRADING: the grader must run a harness-owned probe
// against the module the agent implemented (kept via solution_files) in its preserved workspace —
// PASS when the implementation is correct, FAIL when it is wrong. The legacy path discarded the
// implementation entirely, so a correct multi-file solution could not pass.
func TestGradeInWorkspace(t *testing.T) {
	// The grader invokes the bare "ailang" on PATH — require it fresh.
	testutil.RequireAilangOnPath(t)

	// Probe (harness-owned) imports the agent's implementation module and prints its result.
	const probe = "module main\n" +
		"import std/io (println)\n" +
		"import lib/impl (answer)\n" +
		"export func main() -> () ! {IO} { println(answer()) }\n"
	const stub = "module lib/impl\nexport func answer() -> string = \"\"\n"

	spec := &BenchmarkSpec{
		Caps:            []string{"IO"},
		ExpectedOut:     "42",
		GradeEntrypoint: "main.ail",
		SolutionFiles:   []string{"lib/impl.ail"},
		InputFiles: map[string]string{
			"main.ail":     probe,
			"lib/impl.ail": stub,
		},
	}

	cases := []struct {
		name string
		impl string
		want bool
	}{
		{"correct_impl_passes", "module lib/impl\nexport func answer() -> string = \"42\"\n", true},
		{"wrong_impl_fails", "module lib/impl\nexport func answer() -> string = \"oops\"\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			// Simulate the agent having implemented the solution_file in its workspace.
			if err := os.MkdirAll(filepath.Join(ws, "lib"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(ws, "lib", "impl.ail"), []byte(tc.impl), 0644); err != nil {
				t.Fatal(err)
			}
			res := gradeInWorkspace(spec, ws)
			if res.StdoutOk != tc.want {
				t.Errorf("StdoutOk=%v want %v (compileOk=%v runtimeOk=%v stdout=%q stderr=%q)",
					res.StdoutOk, tc.want, res.CompileOk, res.RuntimeOk, res.Stdout, res.Stderr)
			}
		})
	}
}

func TestGradeWithCmd(t *testing.T) {
	spec := &BenchmarkSpec{
		ID:            "ext_gate",
		SolutionFiles: []string{"solution.txt"},
		InputFiles: map[string]string{
			"frozen.txt":   "canonical",
			"solution.txt": "stub",
		},
		GradeCmd: []string{
			"sh", "-c",
			`test "$(cat "$1/frozen.txt")" = "canonical" && test "$(cat "$1/solution.txt")" = "ok:$2"`,
			"_", "${WORKSPACE}", "${LANG}",
		},
	}
	if !spec.RequiresAgentWorkspace() {
		t.Fatal("GradeCmd set: RequiresAgentWorkspace() = false, want true")
	}

	// Pass case: agent tampered with frozen.txt, but gradeWithCmd re-seeds it.
	wsPass := t.TempDir()
	_ = os.WriteFile(filepath.Join(wsPass, "frozen.txt"), []byte("tampered"), 0644)
	_ = os.WriteFile(filepath.Join(wsPass, "solution.txt"), []byte("ok:ailang"), 0644)
	res := gradeWithCmd(spec, wsPass, "ailang")
	if !res.StdoutOk || !res.RuntimeOk {
		t.Fatalf("expected pass, got runtimeOk=%v stdoutOk=%v stderr=%q", res.RuntimeOk, res.StdoutOk, res.Stderr)
	}

	// Fail case: wrong solution content + GRADE_HIDDEN partial telemetry parsing.
	wsFail := t.TempDir()
	_ = os.WriteFile(filepath.Join(wsFail, "solution.txt"), []byte("wrong"), 0644)
	resFail := gradeWithCmd(spec, wsFail, "ailang")
	if resFail.StdoutOk || resFail.RuntimeOk {
		t.Fatalf("expected fail, got runtimeOk=%v stdoutOk=%v", resFail.RuntimeOk, resFail.StdoutOk)
	}

	// Partial score line parsing (GRADE_HIDDEN).
	specPartial := &BenchmarkSpec{
		ID:       "ext_partial",
		GradeCmd: []string{"sh", "-c", "echo 'GRADE_HIDDEN: passed=6 total=8 first_fail=C1'; exit 1"},
	}
	resP := gradeWithCmd(specPartial, t.TempDir(), "ailang")
	if resP.StdoutOk || resP.Hidden.Total == 0 {
		t.Fatalf("expected non-zero Hidden on partial fail, got stdoutOk=%v hidden=%+v", resP.StdoutOk, resP.Hidden)
	}
	if resP.Hidden.Passed != 6 || resP.Hidden.Total != 8 || resP.Hidden.FirstFail != "C1" {
		t.Errorf("Hidden = %+v, want {Passed:6 Total:8 FirstFail:C1}", resP.Hidden)
	}
}

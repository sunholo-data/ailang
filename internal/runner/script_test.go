package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

func TestScriptErrorAsJSON(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("script.ail", []byte("1/0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runWithDefault(t, true, Options{Filename: "script.ail", Entry: "main", Quiet: true, JSONOutput: true})
	if want := `"message": "evaluation error: RT001: integer division by zero at script.ail:1:2"`; r.code != 1 || !strings.Contains(r.out, want) || r.errOut != "" {
		t.Errorf("%+v, want %s", r, want)
	}
}

// A script without a module line runs on both engines, with one result.
func TestScripts(t *testing.T) {
	for name, tc := range map[string]struct{ src, out, errOut string }{
		"number":       {"1 + 41\n", "42\n", ""},
		"nothing":      {"-- only a comment\n", "", ""},
		"unit":         {"()\n", "", ""},
		"list":         {"[\"x\", \"y\"]\n", "[\"x\", \"y\"]\n", ""},
		"record":       {"{a: 1.5, b: (1, true, [])}\n", "{a: 1.5, b: (1, true, [])}\n", ""},
		"constructor":  {"type T = A | B(int)\nB(3)\n", "B(3)\n", ""},
		"derived Eq":   {"type T = A | B(int) deriving (Eq)\nB(3) == B(3)\n", "true\n", ""},
		"function":     {"\\x. x + 1\n", "<function>\n", ""},
		"recursion":    {"letrec f = \\n. if n == 0 then 7 else f(n - 1) in f(2000)\n", "7\n", ""},
		"polymorphism": {"let id = \\x. x in (id(1), id(\"a\"))\n", "(1, \"a\")\n", ""},
		"a value":      {"let x = 3\n", "", ""},

		// Every expression runs, and a let is in scope in the rest of the file.
		"each one":           {"1 + 1\n2 + 2\n", "2\n4\n", ""},
		"each kind":          {"1\n\"a\"\n2.5\n(1, \"b\")\n[]\n\\x. x + 1\ntrue\n", "1\na\n2.5\n(1, \"b\")\n[]\n<function>\ntrue\n", ""},
		"unit among others":  {"1\n()\n2\n", "1\n2\n", ""},
		"let, then a use":    {"let x = 3\nx + 1\nx * 2\n", "4\n6\n", ""},
		"let between":        {"1\nlet x = 3\nx\nlet y = x + 1\ny\n", "1\n3\n4\n", ""},
		"let of a function":  {"let inc = \\x. x + 1\ninc(1)\ninc(2.5)\n", "2\n3.5\n", ""},
		"letrec, then a use": {"letrec f = \\n. if n == 0 then 7 else f(n - 1)\nf(3)\n", "7\n", ""},
		"let again":          {"let x = 1\nlet x = x + 1\nx\n", "2\n", ""},
		"let like a builtin": {"let show = 5\nshow\n", "5\n", ""},
		"let in, twice":      {"let x = 1\nlet x = \"a\" in x\nx + 1\n", "a\n2\n", ""},
		"types among them":   {"1\ntype T = A | B(int)\nB(3)\nmatch B(4) { A => 0, B(n) => n }\n", "1\nB(3)\n4\n", ""},
		"a later error":      {"1\n1/0\n", "", "Error: evaluation error: RT001: integer division by zero at script.ail:2:2\n"},
		"a later let error":  {"1\nlet y = 1/0\n", "", "Error: evaluation error: RT001: integer division by zero at script.ail:2:10\n"},
		"let in stays local": {"let x = 1 in x\nx\n", "", "undefined variable: x"},

		"error":         {"1/0\n", "", "Error: evaluation error: RT001: integer division by zero at script.ail:1:2\n"},
		"error, value":  {"let y = 1/0\n", "", "Error: evaluation error: RT001: integer division by zero at script.ail:1:10\n"},
		"too deep":      {"letrec f = \\n. n + f(n) in f(1)\n", "", "Error: evaluation error: RT_REC_003: max recursion depth 500 exceeded"},
		"no capability": {"_io_println(\"x\")\n", "", "Error: evaluation error: effect 'IO' requires capability, but none provided\nHint: Run with --caps IO\n"},
		"no module":     {"pure func f(x: int) -> int = x\n", "", "MOD014"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("script.ail", []byte(tc.src), 0o600); err != nil {
				t.Fatal(err)
			}
			for engine, opts := range map[string]Options{
				EngineEvaluator: {},
				EngineVM:        {BytecodeMode: true, StrictBytecode: true},
			} {
				report := filepath.Join(t.TempDir(), "engine")
				t.Setenv("AILANG_ENGINE_REPORT", report)
				opts.Filename, opts.Entry, opts.Quiet, opts.MaxRecursionDepth, opts.Caps = "script.ail", "main", true, 500, "IO"
				if name == "recursion" {
					opts.MaxRecursionDepth = 0
				}
				r := runWithDefault(t, false, opts)
				wantCode := 0
				if tc.errOut != "" {
					wantCode = 1
				}
				if r.code != wantCode || r.out != tc.out || !strings.Contains(r.errOut, tc.errOut) || tc.errOut == "" && r.errOut != "" {
					t.Errorf("%s: %+v, want exit %d, %q, %q", engine, r, wantCode, tc.out, tc.errOut)
				}
				if ran, _ := os.ReadFile(report); name != "nothing" && name != "no module" && name != "let in stays local" && string(ran) != engine {
					t.Errorf("reported engine %q, want %q", ran, engine)
				}
			}
			if r := runWithDefault(t, true, Options{Filename: "script.ail", Entry: "main", Quiet: true, NoPrint: true}); r.out != "" {
				t.Errorf("--no-print printed %q", r.out)
			}
		})
	}
}

// The example states the output of each of its expressions.
func TestScriptExample(t *testing.T) {
	file, err := filepath.Abs("../../examples/runnable/patterns.ail")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := ""
	for line := range strings.Lines(string(src)) {
		if out, ok := strings.CutPrefix(line, "-- Output: "); ok {
			want += out
		}
	}
	for engine, opts := range map[string]Options{EngineEvaluator: {}, EngineVM: {BytecodeMode: true, StrictBytecode: true}} {
		opts.Filename, opts.Entry, opts.Quiet = file, "main", true
		if r := runWithDefault(t, false, opts); r.code != 0 || r.out != want || want == "" {
			t.Errorf("%s: %+v, want %q", engine, r, want)
		}
	}
}

func TestScriptTrace(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("script.ail", []byte("letrec f = \\n. if n == 0 then 7 else f(n - 1) in f(2)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for engine, opts := range map[string]Options{EngineEvaluator: {}, EngineVM: {BytecodeMode: true}} {
		opts.Filename, opts.Entry, opts.Quiet, opts.EmitTrace, opts.TraceTier = "script.ail", "main", true, "jsonl", "deep"
		r := runWithDefault(t, false, opts)
		if !strings.Contains(r.out, `"name":"f","args":["2"]`) || !strings.Contains(r.out, `"engine":"`+engine+`"`) || strings.Contains(r.out, pipeline.ScriptEntry) {
			t.Errorf("%s: %+v", engine, r)
		}
	}
}

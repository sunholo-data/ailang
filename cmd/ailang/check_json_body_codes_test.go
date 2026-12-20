package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// #2232 / #2248 / #2297: an ill-typed test body or contract, and an
// effectful contract, each reach `check --json` under its own code, with a
// line, in file mode and in directory mode.
func TestCheckJSON_BodyCheckCodes(t *testing.T) {
	cases := map[string]string{
		elaborate.CodeTestBody: "module m\nexport pure func k(x: int) -> int = x\ntest \"t\" { assert k(\"x\") == 1 }\n",
		pipeline.CodeContract:  "module m\nexport func total(n: int) -> int ! {}\nrequires { forall i: 0..2 => i + \"x\" }\n{ 1 }\n",
		// #2297: a clause that performs IO.
		pipeline.CodeContractEffect: "module m\nimport std/io (println)\nfunc noisy(x: int) -> int ! {IO} { println(\"x\"); x }\nexport pure func f(x: int) -> int\nrequires { noisy(x) > 0 }\n{ x }\n",
		// #616 / M-EFFECT-CALLBACK-TAIL-OWNERSHIP: two distinct explicitly declared
		// callback tails passed in one argument still hit TC_CALLBACK_ROW_001.
		pipeline.CodeCallbackRow: "module m\nfunc applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\nfunc fwdE[e1, e2](f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int ! {e1} = applyBoth((f, g), x)\n",
	}
	for want, src := range cases {
		t.Run(want, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("m.ail", []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: "m.ail"})
			if err == nil {
				t.Fatalf("expected %s", want)
			}
			got := errorToCheckJSONError(err, "m.ail")
			if got.Code != want || got.Line == 0 {
				t.Fatalf("--json = %+v, want code %s with a line (error: %v)", got, want, err)
			}
			if dir := jsonErrorCode(err.Error()); dir != want {
				t.Fatalf("directory --json code = %q, want %q", dir, want)
			}
		})
	}
}

// #2558(b): TC_CALLBACK_ROW_001 inside a contract clause preserves the
// "requires/ensures clause of f at L:C" prefix in --json messages, and inside a
// test block keeps code TC_CALLBACK_ROW_001 instead of masking it as TC_TEST_001.
func TestCheckJSON_CallbackRowContextAndCode(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		wantPrefix string
	}{
		{
			name: "requires_clause",
			src: "module m\n" +
				"func applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
				"export pure func foo(f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int\n" +
				"  requires { applyBoth((f, g), x) > 0 }\n" +
				"{ x }\n",
			wantPrefix: "requires clause of foo at m.ail:4:14: ",
		},
		{
			name: "ensures_clause",
			src: "module m\n" +
				"func applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
				"export pure func foo(f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int\n" +
				"  ensures { applyBoth((f, g), result) > 0 }\n" +
				"{ x }\n",
			wantPrefix: "ensures clause of foo at m.ail:4:13: ",
		},
		{
			name: "test_block",
			src: "module m\n" +
				"func applyBoth(p: ((int) -> int, (int) -> int), x: int) -> int = match p { (f, g) => f(g(x)) }\n" +
				"test \"t\" {\n" +
				"  let h = func(f: (int) -> int ! {e1}, g: (int) -> int ! {e2}, x: int) -> int ! {e1} { applyBoth((f, g), x) };\n" +
				"  assert h(\\x. x, \\x. x, 1) == 1\n" +
				"}\n",
			wantPrefix: "test \"t\" at m.ail:3:1 does not type-check: ",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := os.WriteFile("m.ail", []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: "m.ail"})
			if err == nil {
				t.Fatalf("expected %s", pipeline.CodeCallbackRow)
			}
			got := errorToCheckJSONError(err, "m.ail")
			if got.Code != pipeline.CodeCallbackRow || got.Line == 0 {
				t.Fatalf("--json = %+v, want code %s with a line (error: %v)", got, pipeline.CodeCallbackRow, err)
			}
			if !strings.HasPrefix(got.Message, tc.wantPrefix) {
				t.Fatalf("--json message = %q, want prefix %q", got.Message, tc.wantPrefix)
			}
			if dir := jsonErrorCode(err.Error()); dir != pipeline.CodeCallbackRow {
				t.Fatalf("directory --json code = %q, want %q (err: %v)", dir, pipeline.CodeCallbackRow, err)
			}
		})
	}
}

// The missing-Eq message names the declaration the user must edit (with
// forward slashes on every OS, whether the file is the root or was loaded), through
// the real pipeline: the declaration sites are recorded per loaded module
// (pipeline.recordTypeDeclSites), in this module and in another module of the
// same package. The contract note appears only for a contract clause.
func TestCheckJSON_MissingEqNamesTheDeclaration(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	files := map[string]string{
		"q/types.ail": "module q/types\nexport type Grade = A | B\nexport type Pt = {x: int, y: int}\n",
		"q/main.ail":  "module q/main\nimport q/types (Grade, A, B)\nexport pure func g(n: int) -> Grade\n  ensures { result == A }\n{ A }\n",
		"q/rec.ail":   "module q/rec\nimport q/types (Pt)\nexport pure func same(p: Pt, r: Pt) -> bool = p == r\n",
		"q/local.ail": "module q/local\ntype Color = Red | Green\nexport pure func same(c: Color) -> bool = c == Red\n",
		"q/plain.ail": "module q/plain\nexport pure func f(n: int) -> int\n  requires { n + \"x\" > 0 }\n{ n }\n",
	}
	for rel, src := range files {
		if err := os.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rel, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		file, code string
		want       []string
		avoid      []string
	}{
		{"q/main.ail", pipeline.CodeContract, []string{"Add `deriving (Eq)` to type Grade (declared at q/types.ail:2)", "type Grade = A | B deriving (Eq)", "requires/ensures clause exactly as in a function body"}, nil},
		{"q/rec.ail", "ERROR", []string{"Add `deriving (Eq)` to type Pt (declared at q/types.ail:3)", "type Pt = {x: int, y: int} deriving (Eq)"}, []string{"A | B", "requires/ensures"}},
		{"q/local.ail", "ERROR", []string{"Add `deriving (Eq)` to type Color (declared at q/local.ail:2)"}, []string{"requires/ensures"}},
		{"q/plain.ail", pipeline.CodeContract, []string{"cannot unify"}, []string{"== needs Eq"}},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			_, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true}, pipeline.Source{Filename: c.file})
			if err == nil {
				t.Fatal("want a missing-Eq error")
			}
			got := errorToCheckJSONError(err, c.file)
			if got.Code != c.code {
				t.Errorf("code = %q, want %q", got.Code, c.code)
			}
			for _, w := range c.want {
				if !strings.Contains(got.Message, w) {
					t.Errorf("--json message lacks %q: %s", w, got.Message)
				}
			}
			for _, a := range c.avoid {
				if strings.Contains(got.Message, a) {
					t.Errorf("--json message must not say %q: %s", a, got.Message)
				}
			}
		})
	}
}

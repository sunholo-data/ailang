package main

import (
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestCLIFlagOrder_ParseNormalizedFlags verifies parseNormalizedFlags handles
// flags placed after positional arguments, value flags, --flag=val, unknown
// flags, missing flag values, and the "--" end-of-flags separator (GitHub #534).
func TestCLIFlagOrder_ParseNormalizedFlags(t *testing.T) {
	t.Run("nil flagset", func(t *testing.T) {
		if err := parseNormalizedFlags(nil, []string{"a", "--b"}); err != nil {
			t.Fatalf("parseNormalizedFlags(nil, ...) = %v, want nil", err)
		}
	})

	cases := []struct {
		name        string
		args        []string
		wantBool    bool
		wantStr     string
		wantInt     int
		wantPos     []string
		wantErrPart string
	}{
		{
			name:     "bool flag after positional",
			args:     []string{"path/to/file.ail", "--check"},
			wantBool: true,
			wantPos:  []string{"path/to/file.ail"},
		},
		{
			name:     "bool flag before positional",
			args:     []string{"--check", "path/to/file.ail"},
			wantBool: true,
			wantPos:  []string{"path/to/file.ail"},
		},
		{
			name:    "value flag after positional",
			args:    []string{"./pkg-dir", "--tag", "v1.2.3"},
			wantStr: "v1.2.3",
			wantPos: []string{"./pkg-dir"},
		},
		{
			name:    "equals value flag after positional",
			args:    []string{"module.ail", "--tag=v2.0.0"},
			wantStr: "v2.0.0",
			wantPos: []string{"module.ail"},
		},
		{
			name:     "mixed bool, value, int flags and multiple positionals",
			args:     []string{"a.ail", "--check", "b.ail", "--limit", "25", "--tag", "rc1"},
			wantBool: true,
			wantStr:  "rc1",
			wantInt:  25,
			wantPos:  []string{"a.ail", "b.ail"},
		},
		{
			name:    "dash-leading value for value flag after positional",
			args:    []string{"trace-1", "--tag", "-errors"},
			wantStr: "-errors",
			wantPos: []string{"trace-1"},
		},
		{
			name:     "double-dash separator preserves trailing flag-like positionals",
			args:     []string{"a.ail", "--", "--check", "--tag", "x"},
			wantBool: false,
			wantStr:  "",
			wantPos:  []string{"a.ail", "--check", "--tag", "x"},
		},
		{
			name:     "flags before double-dash still parsed while tokens after stay positional",
			args:     []string{"a.ail", "--check", "--", "--limit", "99"},
			wantBool: true,
			wantInt:  0,
			wantPos:  []string{"a.ail", "--limit", "99"},
		},
		{
			name:        "unknown flag after positional fails loudly",
			args:        []string{"a.ail", "--bogus"},
			wantErrPart: "bogus",
		},
		{
			name:        "unknown equals flag after positional fails loudly",
			args:        []string{"a.ail", "--bogus=1"},
			wantErrPart: "bogus",
		},
		{
			name:        "trailing value flag missing argument fails loudly",
			args:        []string{"a.ail", "--tag"},
			wantErrPart: "tag",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			b := fs.Bool("check", false, "")
			s := fs.String("tag", "", "")
			n := fs.Int("limit", 0, "")

			err := parseNormalizedFlags(fs, tc.args)
			if tc.wantErrPart != "" {
				if err == nil {
					t.Fatalf("parseNormalizedFlags(%q) = nil, want error containing %q", tc.args, tc.wantErrPart)
				}
				if !strings.Contains(err.Error(), tc.wantErrPart) {
					t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErrPart)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseNormalizedFlags(%q) unexpected error: %v", tc.args, err)
			}
			if *b != tc.wantBool {
				t.Errorf("check = %v, want %v", *b, tc.wantBool)
			}
			if *s != tc.wantStr {
				t.Errorf("tag = %q, want %q", *s, tc.wantStr)
			}
			if *n != tc.wantInt {
				t.Errorf("limit = %d, want %d", *n, tc.wantInt)
			}
			if gotPos := fs.Args(); !reflect.DeepEqual(gotPos, tc.wantPos) {
				t.Errorf("positionals = %q, want %q", gotPos, tc.wantPos)
			}
		})
	}
}

// TestCLIFlagOrder_SubcommandFlagSets exercises representative flag shapes from
// fmt, disasm, pkg, chains, and trace when flags follow positional arguments.
func TestCLIFlagOrder_SubcommandFlagSets(t *testing.T) {
	t.Run("fmt", func(t *testing.T) {
		fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		writeFlag := fs.Bool("write", false, "")
		checkFlag := fs.Bool("check", false, "")
		if err := parseNormalizedFlags(fs, []string{"examples/foo.ail", "--check"}); err != nil {
			t.Fatalf("parseNormalizedFlags: %v", err)
		}
		if !*checkFlag || *writeFlag {
			t.Errorf("check=%v write=%v, want check=true write=false", *checkFlag, *writeFlag)
		}
		if got := fs.Args(); !reflect.DeepEqual(got, []string{"examples/foo.ail"}) {
			t.Errorf("args = %q, want [examples/foo.ail]", got)
		}
	})

	t.Run("disasm", func(t *testing.T) {
		fs := flag.NewFlagSet("disasm", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		entry := fs.String("entry", "main", "")
		if err := parseNormalizedFlags(fs, []string{"prog.ail", "--entry=helper"}); err != nil {
			t.Fatalf("parseNormalizedFlags: %v", err)
		}
		if *entry != "helper" {
			t.Errorf("entry = %q, want helper", *entry)
		}
		if got := fs.Args(); !reflect.DeepEqual(got, []string{"prog.ail"}) {
			t.Errorf("args = %q, want [prog.ail]", got)
		}
	})

	t.Run("pkg", func(t *testing.T) {
		fs := flag.NewFlagSet("pkg", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		jsonFlag := fs.Bool("json", false, "")
		dirFlag := fs.String("bin-dir", "", "")
		if err := parseNormalizedFlags(fs, []string{"sunholo/json", "--bin-dir", "/tmp/bin", "--json"}); err != nil {
			t.Fatalf("parseNormalizedFlags: %v", err)
		}
		if !*jsonFlag || *dirFlag != "/tmp/bin" {
			t.Errorf("json=%v bin-dir=%q, want true /tmp/bin", *jsonFlag, *dirFlag)
		}
		if got := fs.Args(); !reflect.DeepEqual(got, []string{"sunholo/json"}) {
			t.Errorf("args = %q, want [sunholo/json]", got)
		}
	})

	t.Run("chains", func(t *testing.T) {
		fs := flag.NewFlagSet("chains view", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		jsonFlag := fs.Bool("json", false, "")
		spansFlag := fs.Bool("spans", false, "")
		if err := parseNormalizedFlags(fs, []string{"chain-abc123", "--spans", "--json"}); err != nil {
			t.Fatalf("parseNormalizedFlags: %v", err)
		}
		if !*jsonFlag || !*spansFlag {
			t.Errorf("json=%v spans=%v, want true true", *jsonFlag, *spansFlag)
		}
		if got := fs.Args(); !reflect.DeepEqual(got, []string{"chain-abc123"}) {
			t.Errorf("args = %q, want [chain-abc123]", got)
		}
	})

	t.Run("trace", func(t *testing.T) {
		fs := flag.NewFlagSet("trace list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		limit := fs.Int("limit", 20, "")
		jsonFlag := fs.Bool("json", false, "")
		if err := parseNormalizedFlags(fs, []string{"my-filter", "--limit", "5", "--json"}); err != nil {
			t.Fatalf("parseNormalizedFlags: %v", err)
		}
		if *limit != 5 || !*jsonFlag {
			t.Errorf("limit=%d json=%v, want 5 true", *limit, *jsonFlag)
		}
		if got := fs.Args(); !reflect.DeepEqual(got, []string{"my-filter"}) {
			t.Errorf("args = %q, want [my-filter]", got)
		}
	})
}

// TestCLIFlagOrder_NoRawFlagSetParse is a systemic AST hygiene check ensuring
// every flag.NewFlagSet subcommand in cmd/ailang uses parseNormalizedFlags
// instead of calling fs.Parse directly (preventing regressions of GitHub #534).
func TestCLIFlagOrder_NoRawFlagSetParse(t *testing.T) {
	// Explicitly allowlisted files where raw FlagSet.Parse is intentional:
	//   - normalize_args.go: parseNormalizedFlags itself calls fs.Parse
	//   - main_run.go: `ailang run` intentionally stops at <file.ail> so
	//     program arguments pass through untouched (see run_flag_order_test.go)
	//   - debug.go: top-level debugCmd.Parse dispatches to `ast` / `cycles`
	//     which each call parseNormalizedFlags (cycles has its own --json flag)
	//   - init_webapp.go: top-level initCommand dispatches to `package` /
	//     `motoko-extension` which each call parseNormalizedFlags
	//   - inspect.go: parseInspectArgs loops over interspersed flags
	//   - test.go: parseTestArgs loops over interspersed flags
	//   - verify_exit.go: parseInterspersed loops over interspersed flags
	allowlist := map[string]bool{
		"normalize_args.go": true,
		"main_run.go":       true,
		"debug.go":          true,
		"init_webapp.go":    true,
		"inspect.go":        true,
		"test.go":           true,
		"verify_exit.go":    true,
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir(.): %v", err)
	}

	fset := token.NewFileSet()
	var violations []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if allowlist[name] {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("ParseFile(%s): %v", name, err)
		}

		// Collect variable names assigned from flag.NewFlagSet in this file.
		flagVars := make(map[string]bool)
		ast.Inspect(file, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, rhs := range assign.Rhs {
				call, ok := rhs.(*ast.CallExpr)
				if !ok {
					continue
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				pkgIdent, ok := sel.X.(*ast.Ident)
				if ok && pkgIdent.Name == "flag" && sel.Sel.Name == "NewFlagSet" && i < len(assign.Lhs) {
					if lhsIdent, ok := assign.Lhs[i].(*ast.Ident); ok {
						flagVars[lhsIdent.Name] = true
					}
				}
			}
			return true
		})

		if len(flagVars) == 0 {
			continue
		}

		// Flag any direct `<flagVar>.Parse(...)` calls in this file.
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Parse" {
				return true
			}
			recv, ok := sel.X.(*ast.Ident)
			if ok && flagVars[recv.Name] {
				pos := fset.Position(call.Pos())
				violations = append(violations, pos.String()+": direct "+recv.Name+".Parse(...) call; use parseNormalizedFlags("+recv.Name+", ...)")
			}
			return true
		})
	}

	if len(violations) > 0 {
		t.Errorf("Found %d raw FlagSet.Parse call(s) that ignore trailing flags (GitHub #534):\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

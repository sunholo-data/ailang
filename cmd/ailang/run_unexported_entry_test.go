package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// #1797: a module whose main is declared but not exported used to exit 0 with
// no output on both engines. It must fail and say to add `export`; a module
// that exports nothing at all runs nothing, so it fails too and points at
// `ailang check`.
func TestRunUnexportedEntryIsAnError(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()
	nomain := filepath.Join(dir, "nomain.ail")
	writeFile(t, nomain, "module nomain\nimport std/io (println)\nfunc main() -> () ! {IO} { println(\"hi\") }\n")
	for _, bytecode := range []bool{false, true} {
		args := []string{"run", "--relax-modules", "--caps", "IO", "--entry", "main"}
		if bytecode {
			args = append(args, "--bytecode")
		} else {
			args = append(args, "--evaluator")
		}
		_, stderr, code := runWithStdin(t, bin, "", append(args, nomain)...)
		if code == 0 || !strings.Contains(stderr, "not exported") {
			t.Errorf("bytecode=%v: exit=%d stderr=%q; want a 'not exported' error", bytecode, code, stderr)
		}
	}

	helpers := filepath.Join(dir, "helpers.ail")
	writeFile(t, helpers, "module helpers\npure func two() -> int = 2\n")
	_, stderr, code := runWithStdin(t, bin, "", "run", "--relax-modules", helpers)
	if code == 0 || !strings.Contains(stderr, "exports no functions") || !strings.Contains(stderr, "ailang check") {
		t.Errorf("export-less module: exit=%d stderr=%q; want exit 1 and an 'exports no functions' error naming 'ailang check'", code, stderr)
	}
}

// #2531: `ailang run` on a module containing a top-level expression (without
// declarations) used to say "module exports no functions". It must explain that
// top-level expressions in a module are not entrypoints and show how to wrap
// them in `export func main() -> ...` (or drop the `module` header). A module
// with an import and a top-level expression already fails with MOD017.
func TestRunTopLevelExprModuleDiagnostic(t *testing.T) {
	bin := buildAilang(t)
	dir := t.TempDir()

	letIn := filepath.Join(dir, "letin.ail")
	writeFile(t, letIn, "module letin\nlet x = 1 in x + 2\n")
	_, stderr, code := runWithStdin(t, bin, "", "run", "--relax-modules", letIn)
	if code == 0 || !strings.Contains(stderr, "top-level expression") || !strings.Contains(stderr, "export func main()") {
		t.Errorf("let..in module: exit=%d stderr=%q; want exit 1 with top-level expression guidance", code, stderr)
	}
	if strings.Contains(stderr, "exports no functions") {
		t.Errorf("let..in module should not claim 'exports no functions': %q", stderr)
	}

	bare := filepath.Join(dir, "bare.ail")
	writeFile(t, bare, "module bare\n42\n")
	_, stderr, code = runWithStdin(t, bin, "", "run", "--relax-modules", bare)
	if code == 0 || !strings.Contains(stderr, "top-level expression") || !strings.Contains(stderr, "export func main()") {
		t.Errorf("bare expr module: exit=%d stderr=%q; want exit 1 with top-level expression guidance", code, stderr)
	}

	withImport := filepath.Join(dir, "withimp.ail")
	writeFile(t, withImport, "module withimp\nimport std/list (length)\nlet x = length([1, 2]) in x\n")
	_, stderr, code = runWithStdin(t, bin, "", "run", "--relax-modules", withImport)
	if code == 0 || !strings.Contains(stderr, "MOD017") {
		t.Errorf("let..in module with import: exit=%d stderr=%q; want exit 1 with MOD017", code, stderr)
	}
}

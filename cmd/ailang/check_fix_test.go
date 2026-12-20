package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

func TestComputeCheckEdits_MechanicalFixes(t *testing.T) {
	t.Run("PAR018_let_rec", func(t *testing.T) {
		src := "module m\nexport pure func f(n: int) -> int {\n  let rec go = \\x. x;\n  go(n)\n}\n"
		edits := computeCheckEdits(checkJSONError{Code: "PAR018", Line: 3, Column: 7}, "m.ail", src)
		if len(edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(edits))
		}
		got, n := applyCheckEdits(src, edits)
		if n != 1 || !strings.Contains(got, "letrec go =") {
			t.Fatalf("applied=%d got:\n%s", n, got)
		}
	})

	t.Run("PAR_HASH_COMMENT", func(t *testing.T) {
		src := "module m\n# Python comment\nexport pure func f() -> int = 1\n"
		edits := computeCheckEdits(checkJSONError{Code: "PAR_HASH_COMMENT", Line: 2, Column: 1}, "m.ail", src)
		if len(edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(edits))
		}
		got, n := applyCheckEdits(src, edits)
		if n != 1 || !strings.Contains(got, "-- Python comment") {
			t.Fatalf("applied=%d got:\n%s", n, got)
		}
	})

	t.Run("IMP010_rename_and_builtin", func(t *testing.T) {
		src := "module m\nimport std/string (nthChar, show)\nexport pure func f(s: string) -> string = s\n"
		e1 := computeCheckEdits(checkJSONError{
			Code:    "IMP010",
			Message: "symbol 'nthChar' not exported by 'std/string' — did you mean 'charAt'? (exported by 'std/string')",
		}, "m.ail", src)
		got1, n1 := applyCheckEdits(src, e1)
		if n1 != 1 || !strings.Contains(got1, "import std/string (charAt, show)") {
			t.Fatalf("rename failed: n=%d got:\n%s", n1, got1)
		}
		e2 := computeCheckEdits(checkJSONError{
			Code:    "IMP010",
			Message: "symbol 'show' not exported by 'std/string' — 'show' is a builtin available in every module; remove it from the import list",
		}, "m.ail", got1)
		got2, n2 := applyCheckEdits(got1, e2)
		if n2 != 1 || !strings.Contains(got2, "import std/string (charAt)") {
			t.Fatalf("builtin removal failed: n=%d got:\n%s", n2, got2)
		}
	})

	t.Run("PAR017_equals_before_brace", func(t *testing.T) {
		src := "module m\nexport pure func f(x: int) -> int = {\n  let y = x + 1;\n  y\n}\n"
		edits := computeCheckEdits(checkJSONError{Code: "PAR017", Line: 3, Column: 16}, "m.ail", src)
		if len(edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(edits))
		}
		got, n := applyCheckEdits(src, edits)
		if n != 1 || !strings.Contains(got, "func f(x: int) -> int {") {
			t.Fatalf("PAR017 fix failed: n=%d got:\n%s", n, got)
		}
	})

	t.Run("missing_import_disambiguated_by_existing_import", func(t *testing.T) {
		src := "module m\nimport std/list (filterMap)\nexport pure func f(xs: [int]) -> [int] = map(\\x. x + 1, xs)\n"
		edits := computeCheckEdits(checkJSONError{
			Code:    "ERROR",
			Message: "undefined variable: map at m.ail:3:42 — `map` is exported by std/list, std/option, std/result",
		}, "m.ail", src)
		if len(edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(edits))
		}
		got, n := applyCheckEdits(src, edits)
		if n != 1 || !strings.Contains(got, "import std/list (filterMap, map)") {
			t.Fatalf("import disambiguation failed: n=%d got:\n%s", n, got)
		}
	})

	t.Run("TC_MATCH_002_missing_arm_stub", func(t *testing.T) {
		src := "module m\ntype Color = Red | Green | Blue\nexport pure func f(c: Color) -> int =\n  match c {\n    Red => 1,\n    Green => 2\n  }\n"
		edits := computeCheckEdits(checkJSONError{
			Code:    "TC_MATCH_002",
			Message: "non-exhaustive match on Color — no arm matches: Blue",
			Line:    4,
			Column:  3,
		}, "m.ail", src)
		if len(edits) != 1 {
			t.Fatalf("got %d edits, want 1", len(edits))
		}
		got, n := applyCheckEdits(src, edits)
		if n != 1 || !strings.Contains(got, "Blue => _?") {
			t.Fatalf("TC_MATCH_002 stub failed: n=%d got:\n%s", n, got)
		}
	})
}

func TestRunCheckFix_EndToEnd(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fixme.ail")
	src := `module fixme
# Python-style comment
import std/string (show)

export pure func sumAll(xs: [int]) -> int =
  foldl(\acc x. acc + x, 0, xs)
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := pipeline.Config{DryLink: true, RelaxModules: true}
	applied, err := runCheckFix(path, cfg)
	if err != nil {
		t.Fatalf("runCheckFix error: %v", err)
	}
	if applied < 2 {
		t.Fatalf("expected at least 2 mechanical fixes applied, got %d", applied)
	}
	fixedBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(cfg, pipeline.Source{Code: string(fixedBytes), Filename: path})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("fixed file still fails check: err=%v res.Errors=%v\nfile:\n%s", err, res.Errors, string(fixedBytes))
	}
}

func TestRunCheckFix_Phase2_EffectsAndStringConcat(t *testing.T) {
	t.Run("pure_missing_effect_and_string_concat", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "greet.ail")
		src := `module greet
import std/io (println)

export pure func greet(name: string) -> () {
  println("Hello, " ++ name ++ "!")
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg := pipeline.Config{DryLink: true, RelaxModules: true}
		applied, err := runCheckFix(path, cfg)
		if err != nil {
			t.Fatalf("runCheckFix error: %v", err)
		}
		if applied < 2 {
			t.Fatalf("expected >=2 mechanical fixes applied, got %d", applied)
		}
		fixedBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixed := string(fixedBytes)
		if !strings.Contains(fixed, "export func greet(name: string) -> () ! {IO}") {
			t.Errorf("expected stamped ! {IO} without pure, got:\n%s", fixed)
		}
		if !strings.Contains(fixed, `println("Hello, ${name}!")`) {
			t.Errorf("expected interpolated string, got:\n%s", fixed)
		}
		res, err := pipeline.Run(cfg, pipeline.Source{Code: fixed, Filename: path})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("fixed file still fails check: err=%v res.Errors=%v\nfile:\n%s", err, res.Errors, fixed)
		}
	})

	t.Run("partial_effect_row_with_limit_and_record_return", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "rec_eff.ail")
		src := `module rec_eff
import std/io (println)
import std/fs (readFile)

export func loadInfo(p: string) -> { path: string, body: string } ! {IO @limit=5} {
  println(p);
  let body = readFile(p);
  { path: p, body: body }
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg := pipeline.Config{DryLink: true, RelaxModules: true}
		applied, err := runCheckFix(path, cfg)
		if err != nil {
			t.Fatalf("runCheckFix error: %v", err)
		}
		if applied != 1 {
			t.Fatalf("expected 1 edit, got %d", applied)
		}
		fixedBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixed := string(fixedBytes)
		if !strings.Contains(fixed, "! {FS, IO @limit=5}") {
			t.Errorf("expected merged ! {FS, IO @limit=5}, got:\n%s", fixed)
		}
		res, err := pipeline.Run(cfg, pipeline.Source{Code: fixed, Filename: path})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("fixed file still fails check: err=%v res.Errors=%v\nfile:\n%s", err, res.Errors, fixed)
		}
	})
}

func TestRunCheckFix_ManyHashComments(t *testing.T) {
	t.Run("twelve_hash_comments_fixed_and_check_clean", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "many_hash.ail")
		var b strings.Builder
		b.WriteString("module many_hash\n")
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(&b, "# Python comment %d\n", i)
		}
		b.WriteString("export pure func answer() -> int = 42\n")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := pipeline.Config{DryLink: true, RelaxModules: true}
		applied, err := runCheckFix(path, cfg)
		if err != nil {
			t.Fatalf("runCheckFix error: %v", err)
		}
		if applied != 12 {
			t.Fatalf("expected 12 fixes applied, got %d", applied)
		}
		fixedBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixed := string(fixedBytes)
		if strings.Contains(fixed, "# Python comment") {
			t.Fatalf("unfixed hash comment remains:\n%s", fixed)
		}
		res, err := pipeline.Run(cfg, pipeline.Source{Code: fixed, Filename: path})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("fixed file still fails check: err=%v res.Errors=%v\nfile:\n%s", err, res.Errors, fixed)
		}
	})

	t.Run("hash_inside_string_literal_untouched", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "hash_str.ail")
		src := `module hash_str
import std/io (println)
# real comment 1
# real comment 2
# real comment 3
# real comment 4
# real comment 5
export func main() -> () ! {IO} {
  println("# not a comment")
}
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := pipeline.Config{DryLink: true, RelaxModules: true}
		applied, err := runCheckFix(path, cfg)
		if err != nil {
			t.Fatalf("runCheckFix error: %v", err)
		}
		if applied != 5 {
			t.Fatalf("expected 5 fixes applied, got %d", applied)
		}
		fixedBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixed := string(fixedBytes)
		if !strings.Contains(fixed, `println("# not a comment")`) {
			t.Fatalf("string literal containing '#' was corrupted:\n%s", fixed)
		}
		res, err := pipeline.Run(cfg, pipeline.Source{Code: fixed, Filename: path})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("fixed file still fails check: err=%v res.Errors=%v\nfile:\n%s", err, res.Errors, fixed)
		}
	})

	t.Run("hash_comments_with_unrelated_type_error_terminate_cleanly", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "hash_and_typeerr.ail")
		src := `module hash_and_typeerr
# comment 1
# comment 2
export pure func bad() -> int = "oops"
`
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := pipeline.Config{DryLink: true, RelaxModules: true}
		applied, err := runCheckFix(path, cfg)
		if err != nil {
			t.Fatalf("runCheckFix error: %v", err)
		}
		if applied != 2 {
			t.Fatalf("expected 2 fixes applied, got %d", applied)
		}
		fixedBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixed := string(fixedBytes)
		if !strings.Contains(fixed, "-- comment 1\n-- comment 2\n") {
			t.Fatalf("expected both comments converted to '--':\n%s", fixed)
		}
		if !strings.Contains(fixed, `export pure func bad() -> int = "oops"`) {
			t.Fatalf("unrelated code was unexpectedly modified:\n%s", fixed)
		}
	})

	t.Run("oscillation_guard_and_pass_cap", func(t *testing.T) {
		dir := t.TempDir()
		oscPath := filepath.Join(dir, "osc.ail")
		if err := os.WriteFile(oscPath, []byte("A"), 0o644); err != nil {
			t.Fatal(err)
		}
		oscCalls := 0
		applied, err := runFixLoop(oscPath, 10, func(src string) ([]checkTextEdit, error) {
			oscCalls++
			next := "B"
			if src == "B" {
				next = "A"
			}
			return []checkTextEdit{{
				File:      oscPath,
				StartLine: 1,
				StartCol:  1,
				EndLine:   1,
				EndCol:    2,
				NewText:   next,
			}}, nil
		})
		if err != nil {
			t.Fatalf("oscillation runFixLoop error: %v", err)
		}
		if oscCalls != 2 || applied != 1 {
			t.Fatalf("expected oscillation guard to stop after 2 calls and 1 write (A->B, reject B->A), got calls=%d applied=%d", oscCalls, applied)
		}
		gotOsc, err := os.ReadFile(oscPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotOsc) != "B" {
			t.Fatalf("expected file left at B (no revert write), got %q", string(gotOsc))
		}

		capPath := filepath.Join(dir, "cap.ail")
		if err := os.WriteFile(capPath, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		capCalls := 0
		applied, err = runFixLoop(capPath, 5, func(src string) ([]checkTextEdit, error) {
			capCalls++
			return []checkTextEdit{{
				File:      capPath,
				StartLine: 1,
				StartCol:  1,
				EndLine:   1,
				EndCol:    1,
				NewText:   "x",
			}}, nil
		})
		if err != nil {
			t.Fatalf("cap runFixLoop error: %v", err)
		}
		if capCalls != 5 || applied != 5 {
			t.Fatalf("expected cap to stop at 5 passes and 5 edits, got calls=%d applied=%d", capCalls, applied)
		}
	})
}

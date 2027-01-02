package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
)

func writeTempAIL(t *testing.T, dir, name, src string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func decodeDiffVerdict(t *testing.T, stdout string) (iface.IfaceDiff, map[string]any) {
	t.Helper()
	if !strings.HasPrefix(stdout, "{") || !strings.HasSuffix(stdout, "}\n") || strings.HasSuffix(stdout, "\n\n") {
		t.Fatalf("stdout must be a single JSON object ending with one newline, got:\n%q", stdout)
	}
	var verdict iface.IfaceDiff
	if err := json.Unmarshal([]byte(stdout), &verdict); err != nil {
		t.Fatalf("stdout is not valid IfaceDiff JSON: %v\nstdout:\n%s", err, stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("stdout is not valid JSON object: %v\nstdout:\n%s", err, stdout)
	}
	return verdict, raw
}

func TestIfaceDiff_GoldenPairs(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	bin := buildAilang(t)
	dir := t.TempDir()

	baseSrc := `module demo/api

export type Color = Red | Green
export type Point = {x: int, y: int}

export pure func add(x: int, y: int) -> int = x + y
export func run() -> () ! {IO} = _io_println("hi")
`
	aFile := writeTempAIL(t, dir, "before.ail", baseSrc)

	t.Run("body_only_edit_is_none", func(t *testing.T) {
		bFile := writeTempAIL(t, dir, "body_only.ail", `module demo/api

export type Color = Red | Green
export type Point = {x: int, y: int}

export pure func add(x: int, y: int) -> int = y + x
export func run() -> () ! {IO} = _io_println("hello")
`)
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", aFile, bFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityNone {
			t.Fatalf("severity = %q, want none\nstdout:\n%s", v.Severity, stdout)
		}
		if v.CompileError {
			t.Fatalf("compile_error = true, want false")
		}
		if v.DigestEqual == nil || !*v.DigestEqual {
			t.Fatalf("digest_equal = %v, want true", v.DigestEqual)
		}
		if v.A != aFile || v.B != bFile {
			t.Fatalf("paths = (%q, %q), want (%q, %q)", v.A, v.B, aFile, bFile)
		}
	})

	t.Run("added_func_and_type_is_additive", func(t *testing.T) {
		bFile := writeTempAIL(t, dir, "additive.ail", baseSrc+`
export type Flag = On | Off
export pure func sub(x: int, y: int) -> int = x - y
`)
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", aFile, bFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityAdditive {
			t.Fatalf("severity = %q, want additive\nstdout:\n%s", v.Severity, stdout)
		}
		if v.DigestEqual == nil || *v.DigestEqual {
			t.Fatalf("digest_equal = %v, want false", v.DigestEqual)
		}
		if !slices.Equal(v.Funcs.Added, []string{"sub"}) {
			t.Fatalf("funcs.added = %v, want [sub]", v.Funcs.Added)
		}
		if !slices.Equal(v.Types.Added, []string{"Flag"}) {
			t.Fatalf("types.added = %v, want [Flag]", v.Types.Added)
		}
	})

	t.Run("effect_row_expansion_is_breaking", func(t *testing.T) {
		bFile := writeTempAIL(t, dir, "effect_change.ail", `module demo/api

export type Color = Red | Green
export type Point = {x: int, y: int}

export pure func add(x: int, y: int) -> int = x + y
export func run() -> () ! {IO, Net} = _io_println("hi")
`)
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", aFile, bFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityBreaking {
			t.Fatalf("severity = %q, want breaking\nstdout:\n%s", v.Severity, stdout)
		}
		if len(v.Funcs.Changed) != 1 || v.Funcs.Changed[0].Name != "run" || !v.Funcs.Changed[0].EffectRowChanged {
			t.Fatalf("expected run with effect_row_changed=true, got %+v", v.Funcs.Changed)
		}
	})

	t.Run("type_signature_change_without_effect_change_is_breaking", func(t *testing.T) {
		bFile := writeTempAIL(t, dir, "sig_change.ail", `module demo/api

export type Color = Red | Green
export type Point = {x: int, y: int}

export pure func add(x: int, y: int) -> string = show(x + y)
export func run() -> () ! {IO} = _io_println("hi")
`)
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", aFile, bFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityBreaking {
			t.Fatalf("severity = %q, want breaking\nstdout:\n%s", v.Severity, stdout)
		}
		if len(v.Funcs.Changed) != 1 || v.Funcs.Changed[0].Name != "add" || v.Funcs.Changed[0].EffectRowChanged {
			t.Fatalf("expected add with effect_row_changed=false, got %+v", v.Funcs.Changed)
		}
	})

	t.Run("removed_export_is_breaking", func(t *testing.T) {
		bFile := writeTempAIL(t, dir, "removed.ail", `module demo/api

export type Color = Red | Green
export type Point = {x: int, y: int}

export pure func add(x: int, y: int) -> int = x + y
`)
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", aFile, bFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityBreaking || !slices.Equal(v.Funcs.Removed, []string{"run"}) {
			t.Fatalf("expected breaking with removed=[run], got %+v", v)
		}
	})

	t.Run("ctor_and_record_alias_change_is_breaking", func(t *testing.T) {
		bFile := writeTempAIL(t, dir, "type_change.ail", `module demo/api

export type Color = Red | Blue
export type Point = {x: int, y: int, z: int}

export pure func add(x: int, y: int) -> int = x + y
export func run() -> () ! {IO} = _io_println("hi")
`)
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", aFile, bFile)
		if code != 0 {
			t.Fatalf("exit %d, want 0\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityBreaking {
			t.Fatalf("severity = %q, want breaking\nstdout:\n%s", v.Severity, stdout)
		}
		if len(v.Types.CtorsChanged) != 2 {
			t.Fatalf("expected 2 type changes (Color, Point), got %+v", v.Types.CtorsChanged)
		}
	})
}

// TestIfaceDiff_UncompilableContract pins the Rev-2 design freeze contract:
// --diff ALWAYS exits 0 and ALWAYS emits one structured JSON verdict on stdout,
// even on parse errors, type errors, broken imports, or missing files.
func TestIfaceDiff_UncompilableContract(t *testing.T) {
	t.Setenv("AILANG_NO_CACHE", "1")
	bin := buildAilang(t)
	dir := t.TempDir()

	validFile := writeTempAIL(t, dir, "valid.ail", "module demo/ok\nexport pure func f(x: int) -> int = x + 1\n")
	syntaxBroken := writeTempAIL(t, dir, "syntax_broken.ail", "module demo/ok\nexport pure func f(x: int) -> = ???\n")
	typeBroken := writeTempAIL(t, dir, "type_broken.ail", "module demo/ok\nexport pure func f(x: int) -> int = \"not an int\"\n")
	importBroken := writeTempAIL(t, dir, "import_broken.ail", "module demo/ok\nimport nonexistent/does/not/exist (foo)\nexport pure func f(x: int) -> int = x\n")
	missingA := filepath.Join(dir, "missing_a.ail")
	missingB := filepath.Join(dir, "missing_b.ail")

	cases := []struct {
		name      string
		aPath     string
		bPath     string
		wantAStat iface.SideStatus
		wantBStat iface.SideStatus
	}{
		{"a_valid_b_syntax_error", validFile, syntaxBroken, iface.StatusAvailable, iface.StatusCompileFailed},
		{"a_type_error_b_valid", typeBroken, validFile, iface.StatusCompileFailed, iface.StatusAvailable},
		{"both_broken", syntaxBroken, typeBroken, iface.StatusCompileFailed, iface.StatusCompileFailed},
		{"broken_import_is_compile_failed", validFile, importBroken, iface.StatusAvailable, iface.StatusCompileFailed},
		{"a_missing_b_valid", missingA, validFile, iface.StatusSnapshotMissing, iface.StatusAvailable},
		{"a_valid_b_missing", validFile, missingB, iface.StatusAvailable, iface.StatusSnapshotMissing},
		{"both_missing", missingA, missingB, iface.StatusSnapshotMissing, iface.StatusSnapshotMissing},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, code := runAilangBin(t, bin, "iface", "--diff", tc.aPath, tc.bPath)
			if code != 0 {
				t.Fatalf("iface --diff MUST exit 0 on unavailable input, got exit %d\nstdout:\n%s", code, stdout)
			}
			v, raw := decodeDiffVerdict(t, stdout)
			if v.Severity != iface.SeverityUnavailable {
				t.Fatalf("severity = %q, want unavailable", v.Severity)
			}
			if !v.CompileError {
				t.Fatalf("compile_error = false, want true")
			}
			if v.AStatus != tc.wantAStat || v.BStatus != tc.wantBStat {
				t.Fatalf("statuses = (%q, %q), want (%q, %q)", v.AStatus, v.BStatus, tc.wantAStat, tc.wantBStat)
			}
			if _, hasDigest := raw["digest_equal"]; hasDigest {
				t.Fatalf("unavailable verdict must omit digest_equal, got:\n%s", stdout)
			}
			if raw["funcs"] != nil || raw["types"] != nil {
				t.Fatalf("unavailable verdict must have funcs=null and types=null, got:\n%s", stdout)
			}
		})
	}
}

func TestIfaceDiff_UsageAndSingleArgRegression(t *testing.T) {
	bin := buildAilang(t)

	// Usage errors fail loudly (non-zero).
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"zero_args", []string{"iface", "--diff"}},
		{"one_arg", []string{"iface", "--diff", "examples/deriving_eq.ail"}},
		{"three_args", []string{"iface", "--diff", "a.ail", "b.ail", "c.ail"}},
		{"diff_with_compact", []string{"iface", "--diff", "--compact", "examples/deriving_eq.ail", "examples/deriving_eq.ail"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, code := runAilangBin(t, bin, tc.args...)
			if code == 0 {
				t.Fatalf("expected non-zero exit for %v, got 0", tc.args)
			}
		})
	}

	// Regression V10: existing one-arg and --compact on examples/deriving_eq.ail unchanged.
	t.Run("one_arg_regression_deriving_eq", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "iface", "examples/deriving_eq.ail")
		if code != 0 {
			t.Fatalf("iface examples/deriving_eq.ail exited %d\nstderr:\n%s", code, stderr)
		}
		var parsed iface.InterfaceJSON
		if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
			t.Fatalf("invalid InterfaceJSON: %v", err)
		}
		if parsed.Module != "examples/deriving_eq" {
			t.Fatalf("module = %q, want examples/deriving_eq", parsed.Module)
		}

		compact, stderr, code := runAilangBin(t, bin, "iface", "--compact", "examples/deriving_eq.ail")
		if code != 0 {
			t.Fatalf("iface --compact examples/deriving_eq.ail exited %d\nstderr:\n%s", code, stderr)
		}
		if !strings.Contains(compact, "module examples/deriving_eq") || !strings.Contains(compact, "main :") {
			t.Fatalf("unexpected compact output:\n%s", compact)
		}
	})

	// Regression V13: one-arg broken file STILL exits non-zero (not affected by --diff's always-0 contract).
	t.Run("one_arg_broken_still_exits_nonzero", func(t *testing.T) {
		broken := writeTempAIL(t, t.TempDir(), "broken.ail", "module broken\nexport func bad( ->\n")
		_, _, code := runAilangBin(t, bin, "iface", broken)
		if code == 0 {
			t.Fatal("expected one-arg `ailang iface` on broken file to exit non-zero")
		}
	})

	// Stdlib module names work with --diff, and a missing stdlib module is snapshot_missing.
	t.Run("stdlib_module_names", func(t *testing.T) {
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", "std/option", "std/option")
		if code != 0 {
			t.Fatalf("iface --diff std/option std/option exited %d\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityNone || v.DigestEqual == nil || !*v.DigestEqual {
			t.Fatalf("expected none/digest_equal=true, got %+v", v)
		}

		stdout, _, code = runAilangBin(t, bin, "iface", "--diff", "std/option", "std/nonexistent_module_xyz")
		if code != 0 {
			t.Fatalf("iface --diff with missing stdlib module exited %d, want 0", code)
		}
		v, _ = decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityUnavailable || v.AStatus != iface.StatusAvailable || v.BStatus != iface.StatusSnapshotMissing {
			t.Fatalf("expected unavailable (available, snapshot_missing), got %+v", v)
		}
	})

	// --relax-modules flag works with --diff on a MOD010-mismatched module outside temp dirs.
	t.Run("relax_modules_with_diff", func(t *testing.T) {
		t.Setenv("AILANG_NO_CACHE", "1")
		t.Setenv("AILANG_RELAX_MODULES", "")
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			t.Skipf("no user cache dir: %v", err)
		}
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			t.Fatal(err)
		}
		workDir, err := os.MkdirTemp(cacheDir, "ailang-iface-diff-mod010-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(workDir) })

		a := writeTempAIL(t, workDir, "a.ail", "module wrong/mod/name\nexport pure func f() -> int = 1\n")
		b := writeTempAIL(t, workDir, "b.ail", "module wrong/mod/name\nexport pure func f() -> int = 2\n")

		// With --relax-modules, both compile cleanly -> severity none (exit 0).
		stdout, stderr, code := runAilangBin(t, bin, "iface", "--diff", "--relax-modules", a, b)
		if code != 0 {
			t.Fatalf("iface --diff --relax-modules exited %d\nstderr:\n%s", code, stderr)
		}
		v, _ := decodeDiffVerdict(t, stdout)
		if v.Severity != iface.SeverityNone || v.DigestEqual == nil || !*v.DigestEqual {
			t.Fatalf("expected none/digest_equal=true with --relax-modules, got %+v", v)
		}

		// Outside temp dirs (where MOD010 does not auto-relax), omitting --relax-modules
		// must fail compilation into a structured unavailable verdict (still exit 0).
		if !loader.IsTempPath(workDir) {
			stdout, _, code = runAilangBin(t, bin, "iface", "--diff", a, b)
			if code != 0 {
				t.Fatalf("iface --diff without --relax-modules exited %d, want 0", code)
			}
			v, _ = decodeDiffVerdict(t, stdout)
			if v.Severity != iface.SeverityUnavailable || v.AStatus != iface.StatusCompileFailed || v.BStatus != iface.StatusCompileFailed {
				t.Fatalf("expected unavailable/compile_failed under strict MOD010, got %+v", v)
			}
		}
	})
}

// Package diag hosts the footgun coverage table (footguns.md) and its CI
// enforcement. Each footgun whose diagnostic is CI-enforced (status: covered or
// shipped-this-sprint in footguns.md) has a row here: an .ail snippet, the
// diagnostic code it must produce, and the fix substring its message/suggestion
// must carry. If a diagnostic silently drifts (loses its code or its fix text),
// this test goes red — turning "fix-carrying diagnostics" into a tested contract
// rather than an aspiration (m-diagnostic-coverage, R1.1).
//
// The test drives the real compile pipeline (ModeCheck) so it exercises exactly
// what an agent's `ailang check` sees. It lives in internal/diag (not
// internal/pipeline) so the coverage table and its enforcement sit together;
// internal/diag has no non-test code, so importing internal/pipeline here
// introduces no production dependency.
package diag

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/stdlibindex"
	"github.com/sunholo-data/ailang/internal/types"
)

// TestMain wires the stdlib import-suggestion path exactly as the CLI does
// (cmd/ailang/diagnostics_wiring.go) so the stdlib_import_hint fixture below
// sees the same fix-carrying diagnostic an agent's `ailang check` sees. Two
// steps are required and BOTH must run before any fixture executes:
//
//  1. AILANG_STDLIB_PATH must point at the on-disk stdlib (../../std relative to
//     this package's CWD) — stdlibindex scans it lazily via sync.Once, so the
//     env var must be set before stdlibindex.Modules is first called.
//  2. types.ImportSuggester must be wired to stdlibindex.Modules — it is nil in
//     pure library code (only the CLI init() sets it), so without this the hint
//     is empty and the fixture is silently red with a bare "undefined variable".
func TestMain(m *testing.M) {
	_ = os.Setenv("AILANG_STDLIB_PATH", "../../std")
	types.ImportSuggester = stdlibindex.Modules
	os.Exit(m.Run())
}

// footgunFixture is one CI-enforced row of footguns.md.
type footgunFixture struct {
	// name is the footguns.md fixture id.
	name string
	// code is the diagnostic code the pipeline MUST emit for this snippet.
	code string
	// fix is a substring that MUST appear in the diagnostic's message or
	// suggestion — the concrete, actionable fix the agent needs. This is the
	// "fix-carrying" contract.
	fix string
	// src is the .ail snippet that triggers the footgun. Inline (per spec:
	// "testdata/ or inline") to keep each contract readable in one place.
	src string
	// status mirrors footguns.md: "covered" (pre-existing gold standard) or
	// "shipped-this-sprint" (added by m-diagnostic-coverage).
	status string
}

// footgunFixtures is the CI-enforced subset of footguns.md. Only covered /
// shipped-this-sprint entries appear here; "inventoried" rows in footguns.md are
// not yet contracts and are intentionally excluded.
var footgunFixtures = []footgunFixture{
	{
		name:   "plusplus_strings",
		code:   "++ operator",
		fix:    "`++` is for lists only",
		status: "covered", // the gold standard
		src: `module benchmark/solution
export func main() -> string { "a" ++ "b" }
`,
	},
	{
		name:   "import_placement",
		code:   "PAR_IMPORT_PLACEMENT",
		fix:    "move this import above the first type/func declaration",
		status: "shipped-this-sprint", // #325
		src: `module benchmark/solution
type Op = Add | Sub
import std/list (map)
export func main() -> int { 1 }
`,
	},
	{
		name:   "import_placement_rule_stated",
		code:   "PAR_IMPORT_PLACEMENT",
		fix:    "imports must appear immediately after the module declaration",
		status: "shipped-this-sprint", // #325 — the rule statement itself
		src: `module benchmark/solution
func helper(x: int) -> int { x }
import std/string (join)
export func main() -> int { 1 }
`,
	},
	{
		name:   "reserved_keyword",
		code:   "PAR_RESERVED_KEYWORD",
		fix:    "'exists' is reserved for existential types",
		status: "covered", // promoted by m-diagnostic-coverage (M-DIAG-FIXTURE-PROMOTION)
		src: `module benchmark/solution
export func main() -> int { let exists = 1 in exists }
`,
	},
	{
		// PAR022: `for`/`while` are identifiers, so `for x in xs {` used to
		// report PAR020 "missing ';'" on `x` plus two PAR_NO_PREFIX_PARSE.
		name:   "for_in_loop",
		code:   "PAR022",
		fix:    "forEachE(",
		status: "shipped-this-sprint",
		src: `module benchmark/solution
export func main() -> () ! {IO} {
  let xs = [1, 2, 3]
  for x in xs {
    println(show(x))
  }
}
`,
	},
	{
		name:   "hyphen_in_module",
		code:   "PAR_HYPHEN_IN_MODULE",
		fix:    "Use underscores instead",
		status: "covered", // promoted by m-diagnostic-coverage (M-DIAG-FIXTURE-PROMOTION)
		src: `module benchmark/my-solution
export func main() -> int { 1 }
`,
	},
	{
		// M-SYNTAX-AI-FORGIVING R1 made a well-formed `;`-sequence in a `=`-body
		// VALID (`= let x = 1; x` now parses). PAR017 now fires only for a genuinely
		// MISPLACED `;` — here a stray double `;` where an expression was expected.
		// The diagnostic (and its "only valid inside" fix text) is preserved for that
		// real error; the previously-rejected valid form is not.
		name:   "misplaced_semicolon_in_expr_func",
		code:   "PAR017",
		fix:    "only valid inside",
		status: "covered", // promoted by m-diagnostic-coverage (M-DIAG-FIXTURE-PROMOTION)
		src: `module benchmark/solution
export func f() -> int = let x = 1;; x
export func main() -> int { f() }
`,
	},
	{
		// TYPE error (not parse) — the fix substring comes from the ImportSuggester
		// hint wired in TestMain above. Assert a STABLE substring ("exported by
		// std/list"), NOT the full "std/list, std/option, std/result" comma list,
		// which shifts as stdlib exports change.
		name:   "stdlib_import_hint",
		code:   "undefined variable: map",
		fix:    "exported by std/list",
		status: "covered", // promoted by m-diagnostic-coverage (M-DIAG-FIXTURE-PROMOTION)
		src: `module benchmark/solution
export func main() -> list[int] { map(\x. x, [1,2,3]) }
`,
	},
	{
		// PARSE error (M-PROMPT-FOOTGUNS) — a second `module` declaration in one
		// file. Used to yield the opaque PAR_NO_PREFIX_PARSE + PAR_UNEXPECTED_TOKEN
		// cascade; now the dormant MOD002 fires, stating the one-module-per-file
		// rule and naming both module paths.
		name:   "duplicate_module",
		code:   "MOD002",
		fix:    "exactly one module declaration per file",
		status: "shipped-this-sprint", // M-PROMPT-FOOTGUNS
		src: `module benchmark/math_utils
export func add(a: int, b: int) -> int { a + b }
module benchmark/string_utils
export func greet(name: string) -> string { name }
`,
	},
	{
		// PARSE error (M-PROMPT-FOOTGUNS) — a module declaration that is not first
		// (module-less file with a late module). Distinct from a duplicate: nothing
		// was duplicated, so PAR_MODULE_PLACEMENT (not MOD002) fires.
		name:   "misplaced_module",
		code:   "PAR_MODULE_PLACEMENT",
		fix:    "must be the first declaration in the file",
		status: "shipped-this-sprint", // M-PROMPT-FOOTGUNS
		src: `import std/list (map)
module test/late
export func main() -> int { 1 }
`,
	},
	{
		// EFFECT error (M-EFFECT-MODE-VALIDATION) — closed mode set. Value
		// outside the schema value set. Assert a STABLE legal-value substring.
		name:   "effect_unknown_mode",
		code:   "EFF_UNKNOWN_MODE",
		fix:    "Allowed values: crypto, os, seeded",
		status: "shipped-this-sprint", // M-EFFECT-MODE-VALIDATION
		src: `module benchmark/solution
export func main() -> int ! {Rand[mode=banana]} { 42 }
`,
	},
	{
		// EFFECT error (M-EFFECT-MODE-VALIDATION) — key outside the schema keys.
		name:   "effect_unknown_param_key",
		code:   "EFF_UNKNOWN_PARAM_KEY",
		fix:    "Allowed keys: mode",
		status: "shipped-this-sprint", // M-EFFECT-MODE-VALIDATION
		src: `module benchmark/solution
export func main() -> int ! {Rand[flavor=hot]} { 42 }
`,
	},
	{
		// EFFECT error (M-EFFECT-MODE-VALIDATION) — param on a schema-less effect.
		// IO has no parameter schema even after Clock/Net/FS modes landed in
		// M-EFFECT-CLOCK-NET-FS-MODES.
		name:   "effect_params_not_supported",
		code:   "EFF_PARAMS_NOT_SUPPORTED",
		fix:    "drop the parameter and use the bare effect 'IO'",
		status: "shipped-this-sprint", // M-EFFECT-MODE-VALIDATION
		src: `module benchmark/solution
export func main() -> int ! {IO[mode=pinned]} { 0 }
`,
	},
}

// TestFootgunFixtures enforces that every covered/shipped footgun still produces
// its documented diagnostic code AND carries its fix substring.
func TestFootgunFixtures(t *testing.T) {
	for _, fx := range footgunFixtures {
		t.Run(fx.name, func(t *testing.T) {
			_, err := pipeline.Run(
				pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true},
				pipeline.Source{Code: fx.src},
			)
			if err == nil {
				t.Fatalf("%s (%s): expected a diagnostic, got nil error", fx.name, fx.status)
			}
			msg := err.Error()
			if !strings.Contains(msg, fx.code) {
				t.Errorf("%s: expected diagnostic code %q in output, got:\n%s", fx.name, fx.code, msg)
			}
			if !strings.Contains(msg, fx.fix) {
				t.Errorf("%s: diagnostic must carry the fix substring %q, got:\n%s", fx.name, fx.fix, msg)
			}
		})
	}
}

// TestTakeAfterFlatMapWarningFixtures exercises the non-blocking
// LIST_TAKE_AFTER_FLATMAP diagnostic through the module pipeline. Unlike the
// fatal-diagnostic table above, these fixtures must compile successfully and
// inspect result.Warnings directly.
func TestTakeAfterFlatMapWarningFixtures(t *testing.T) {
	const warningCode = "LIST_TAKE_AFTER_FLATMAP"
	tests := []struct {
		name     string
		src      string
		wantWarn bool
		// wantHits, when non-zero, pins the exact number of warnings.
		wantHits int
	}{
		{
			name: "direct_trap",
			src: `module fixture/direct_trap
import std/list (take, flatMap)
func expand(x: int) -> [int] { [x, x] }
export func main() -> [int] { take(2, flatMap(expand, [1, 2, 3])) }
`,
			wantWarn: true,
		},
		{
			// #680: a trap nested inside another must fire too, not just
			// the outermost one.
			name: "nested_traps",
			src: `module fixture/nested_traps
import std/list (take, flatMap)
func g(x: int) -> [int] { [x, x] }
func expand(x: int) -> [int] { [x, x, x] }
export func main() -> [int] { take(2, flatMap(expand, take(3, flatMap(g, [1, 2, 3, 4, 5])))) }
`,
			wantWarn: true,
			wantHits: 2,
		},
		{
			name: "fused",
			src: `module fixture/fused
import std/list (takeFlatMap)
func expand(x: int) -> [int] { [x, x] }
export func main() -> [int] { takeFlatMap(2, expand, [1, 2, 3]) }
`,
		},
		{
			name: "take_map",
			src: `module fixture/take_map
import std/list (take, map)
func double(x: int) -> int { x * 2 }
export func main() -> [int] { take(2, map(double, [1, 2, 3])) }
`,
		},
		{
			name: "sort_by",
			src: `module fixture/sort_by
import std/list (sortBy)
func compare(a: int, b: int) -> int { a - b }
export func main() -> [int] { sortBy(compare, [3, 1, 2]) }
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tt.name+".ail")
			if err := os.WriteFile(path, []byte(tt.src), 0o644); err != nil {
				t.Fatal(err)
			}

			result, err := pipeline.Run(
				pipeline.Config{Mode: pipeline.ModeCheck, NoCache: true},
				pipeline.Source{Code: tt.src, Filename: path},
			)
			if err != nil {
				t.Fatalf("warning must be non-blocking, got error: %v", err)
			}
			var matching []string
			for _, warning := range result.Warnings {
				coded, ok := warning.(interface{ Code() string })
				if ok && coded.Code() == warningCode {
					matching = append(matching, warning.String())
				}
			}
			if tt.wantWarn {
				if len(matching) == 0 {
					t.Fatalf("expected %s warning, got warnings: %v", warningCode, result.Warnings)
				}
				if !strings.Contains(matching[0], "takeFlatMap") {
					t.Fatalf("%s warning must carry takeFlatMap fix, got: %s", warningCode, matching[0])
				}
				if tt.wantHits != 0 && len(matching) != tt.wantHits {
					t.Fatalf("expected %d %s warnings, got %d: %v", tt.wantHits, warningCode, len(matching), matching)
				}
			} else if len(matching) != 0 {
				t.Fatalf("expected no %s warning, got: %v", warningCode, matching)
			}
		})
	}
}

// TestFootgunFixture_MOD014_ModuleLess is the MOD014 footgun contract. Unlike
// the inline-Code table above (which routes through the single-file pipeline),
// MOD014 only fires in the MODULE pipeline, which requires a real filename on
// disk. A file with top-level `func` declarations but no `module` header used to
// silently succeed with exit 0 and no output (the entry never ran). It must now
// fail loudly with a fix-carrying diagnostic naming the canonical module path.
func TestFootgunFixture_MOD014_ModuleLess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nomod.ail")
	src := "import std/io (println)\n" +
		"export func main() -> () ! {IO} { println(\"x\") }\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck},
		pipeline.Source{Code: src, Filename: path},
	)
	if err == nil {
		t.Fatal("MOD014: module-less file with top-level funcs must fail loudly, got nil error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "MOD014") {
		t.Errorf("expected MOD014 code in diagnostic, got:\n%s", msg)
	}
	// Fix-carrying contract: the message must tell the agent to add a module line.
	if !strings.Contains(msg, "Fix: add 'module ") {
		t.Errorf("MOD014 diagnostic must carry the 'add module' fix, got:\n%s", msg)
	}
}

// TestFootgunFixture_MOD014_BareExpressionPreserved guards the escape hatch: a
// module-less file that is a lone bare expression (`1 + 1`) must NOT trip MOD014
// — that eval path is intentional. MOD014 gates on top-level Funcs only.
func TestFootgunFixture_MOD014_BareExpressionPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "expr.ail")
	src := "1 + 1\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck},
		pipeline.Source{Code: src, Filename: path},
	)
	if err != nil && strings.Contains(err.Error(), "MOD014") {
		t.Fatalf("bare-expression module-less file must NOT trip MOD014, got:\n%s", err.Error())
	}
}

// TestFootgunFixture_MOD007_DuplicateModuleBinding is the MOD007 footgun contract
// (M-MODULE-LET-FUNC-RESOLUTION, #366). Once module-level lets and funcs share one
// declaration space, a name bound as BOTH a let and a func used to compile silently
// with undefined shadowing semantics — a soundness trap. It must now fail loudly
// with both declaration positions and a rename fix. Like MOD014 this only fires in
// the module pipeline (needs a real filename), so it lives here, not in the inline
// single-file Code table.
func TestFootgunFixture_MOD007_DuplicateModuleBinding(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dup.ail")
	src := "module dup\n" +
		"let helper = 5\n" +
		"export func helper() -> int = 10\n" +
		"export func main() -> int = helper()\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck},
		pipeline.Source{Code: src, Filename: path},
	)
	if err == nil {
		t.Fatal("MOD007: let/func same-name module binding must fail loudly, got nil error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "MOD007") {
		t.Errorf("expected MOD007 code in diagnostic, got:\n%s", msg)
	}
	// Fix-carrying contract: the message must offer a rename.
	if !strings.Contains(msg, "rename") {
		t.Errorf("MOD007 diagnostic must carry a rename fix, got:\n%s", msg)
	}
	// Both positions must be present (the let and the func).
	if !strings.Contains(msg, "let") || !strings.Contains(msg, "func") {
		t.Errorf("MOD007 diagnostic must name both the let and the func, got:\n%s", msg)
	}
}

// TestFootgunConflictSurface is the guard from the m-diagnostic-coverage conflict
// analysis: the import-placement diagnostic must REPLACE the PAR_NO_PREFIX_PARSE
// cascade for a misplaced import, while a genuinely stray token that cannot start
// an expression must STILL produce PAR_NO_PREFIX_PARSE. This proves the new
// diagnostic didn't swallow the general error path.
func TestFootgunConflictSurface(t *testing.T) {
	// Misplaced import: PAR_IMPORT_PLACEMENT, and NO PAR_NO_PREFIX_PARSE.
	misplaced := `module benchmark/solution
type Op = Add
import std/list (map)
export func main() -> int { 1 }
`
	_, err := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true},
		pipeline.Source{Code: misplaced},
	)
	if err == nil {
		t.Fatal("expected an error for misplaced import")
	}
	if !strings.Contains(err.Error(), "PAR_IMPORT_PLACEMENT") {
		t.Errorf("misplaced import should yield PAR_IMPORT_PLACEMENT, got:\n%s", err.Error())
	}
	if strings.Contains(err.Error(), "PAR_NO_PREFIX_PARSE") {
		t.Errorf("misplaced import must NOT cascade PAR_NO_PREFIX_PARSE, got:\n%s", err.Error())
	}

	// Genuinely stray token: still PAR_NO_PREFIX_PARSE (general path intact).
	stray := `module benchmark/solution
type Op = Add

]
`
	_, err2 := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true},
		pipeline.Source{Code: stray},
	)
	if err2 == nil {
		t.Fatal("expected an error for a stray token")
	}
	if !strings.Contains(err2.Error(), "PAR_NO_PREFIX_PARSE") {
		t.Errorf("stray token should still yield PAR_NO_PREFIX_PARSE, got:\n%s", err2.Error())
	}
	if strings.Contains(err2.Error(), "PAR_IMPORT_PLACEMENT") {
		t.Errorf("stray token must NOT trigger PAR_IMPORT_PLACEMENT, got:\n%s", err2.Error())
	}
}

func runModedModuleOnEngine(
	t *testing.T,
	dir, filename, source, engine string,
	caps []string,
	configure func(*effects.EffContext),
) (string, error) {
	t.Helper()
	fullPath := filepath.Join(dir, filename)
	if err := os.WriteFile(fullPath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := pipeline.Run(
		pipeline.Config{Mode: pipeline.ModeCheck, TransientRoot: true},
		pipeline.Source{Filename: fullPath, Code: source},
	)
	if err != nil {
		return "", err
	}
	rt := runtime.NewModuleRuntime(dir)
	if res.DictReg != nil {
		rt.GetEvaluator().SetDictionaryRegistry(res.DictReg)
	}
	ctx := effects.NewEffContext(nil)
	for _, capName := range caps {
		ctx.Grant(effects.Capability{Name: capName})
	}
	var out bytes.Buffer
	ctx.IOWriter = &out
	if configure != nil {
		configure(ctx)
	}
	rt.GetEvaluator().SetEffContext(ctx)
	ctx.FnCaller = rt.GetEvaluator().CallValue
	ctx.FnCallerN = rt.GetEvaluator().CallValueN
	defer func() { _ = ctx.CloseFSRoot() }()

	params := runner.ModuleExecParams{
		Filename:       fullPath,
		Iface:          res.Interface,
		Modules:        res.Modules,
		Entry:          "main",
		ArgsJSON:       "null",
		NoPrint:        true,
		Quiet:          true,
		PipelineResult: &res,
		BytecodeMode:   engine != "eval",
		StrictBytecode: engine == "strict",
	}
	runErr := runner.ExecuteModuleEntrypoint(rt, params)
	return out.String(), runErr
}

// TestClockNetFSModes_EvaluatorAndBytecodeParity verifies M-EFFECT-CLOCK-NET-FS-MODES
// end-to-end across both the tree-walking evaluator and strict bytecode VM:
//   - Clock[mode=pinned] requires an explicit seed (CLOCK_PINNED_NO_SEED without one)
//     and runs deterministic virtual time (now()=0, sleep(250) -> now()=250) with one.
//   - FS[mode=fixture] requires a configured sandbox root (FS_FIXTURE_NO_SANDBOX without
//     one), reads confined fixture files when set, and rejects sandbox escapes loudly.
//   - Net[mode=recorded] type-checks against std/net and refuses live network I/O at
//     runtime with NET_RECORDED_NOT_SUPPORTED (no silent live-network fallback).
//   - Subsumption is one-way: bare Clock/FS/Net callers cannot hide non-default
//     pinned/fixture/recorded callees.
func TestClockNetFSModes_EvaluatorAndBytecodeParity(t *testing.T) {
	const clockPinnedSrc = `module clock_pinned_probe
import std/clock (now, sleep)
import std/io (println)

func pinnedElapsed() -> int ! {Clock[mode=pinned]} {
  let t0 = now();
  let _ = sleep(250);
  let t1 = now();
  t1 - t0
}

export func main() -> () ! {Clock[mode=pinned], IO} {
  println(show(pinnedElapsed()))
}
`
	const fsFixtureSrc = `module fs_fixture_probe
import std/fs (readFile)
import std/io (println)

func loadFixture(p: string) -> string ! {FS[mode=fixture]} = readFile(p)

export func main() -> () ! {FS[mode=fixture], IO} {
  println(loadFixture("greeting.txt"))
}
`
	const fsEscapeSrc = `module fs_escape_probe
import std/fs (readFile)
import std/io (println)

export func main() -> () ! {FS[mode=fixture], IO} {
  println(readFile("../outside.txt"))
}
`
	const netRecordedSrc = `module net_recorded_probe
import std/net (httpGet)
import std/io (println)

func fetchFixture() -> string ! {Net[mode=recorded]} = httpGet("https://example.com/data.json")

export func main() -> () ! {Net[mode=recorded], IO} {
  println(fetchFixture())
}
`

	for _, engine := range []string{"eval", "bytecode"} {
		t.Run(engine+"/clock_pinned_no_seed_fails_loud", func(t *testing.T) {
			dir := t.TempDir()
			_, err := runModedModuleOnEngine(t, dir, "clock_pinned_probe.ail", clockPinnedSrc, engine, []string{"Clock", "IO"}, nil)
			if err == nil || !strings.Contains(err.Error(), "CLOCK_PINNED_NO_SEED") {
				t.Fatalf("%s: expected CLOCK_PINNED_NO_SEED, got: %v", engine, err)
			}
		})

		t.Run(engine+"/clock_pinned_with_seed_uses_virtual_time", func(t *testing.T) {
			dir := t.TempDir()
			out, err := runModedModuleOnEngine(t, dir, "clock_pinned_probe.ail", clockPinnedSrc, engine, []string{"Clock", "IO"}, func(ctx *effects.EffContext) {
				ctx.SetSeededModeSeed(42)
			})
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", engine, err)
			}
			if strings.TrimSpace(out) != "250" {
				t.Fatalf("%s: expected virtual elapsed 250, got %q", engine, out)
			}
		})

		t.Run(engine+"/net_recorded_refuses_live_io_loudly", func(t *testing.T) {
			dir := t.TempDir()
			_, err := runModedModuleOnEngine(t, dir, "net_recorded_probe.ail", netRecordedSrc, engine, []string{"Net", "IO"}, nil)
			if err == nil || !strings.Contains(err.Error(), "NET_RECORDED_NOT_SUPPORTED") {
				t.Fatalf("%s: expected NET_RECORDED_NOT_SUPPORTED, got: %v", engine, err)
			}
		})
	}

	// FS builtins are wired natively on the VM, so FS[mode=fixture] runs on
	// eval, bytecode, AND --strict-bytecode (zero evaluator bridge).
	for _, engine := range []string{"eval", "bytecode", "strict"} {
		t.Run(engine+"/fs_fixture_no_sandbox_fails_loud", func(t *testing.T) {
			dir := t.TempDir()
			_, err := runModedModuleOnEngine(t, dir, "fs_fixture_probe.ail", fsFixtureSrc, engine, []string{"FS", "IO"}, func(ctx *effects.EffContext) {
				ctx.Env.Sandbox = ""
			})
			if err == nil || !strings.Contains(err.Error(), "FS_FIXTURE_NO_SANDBOX") {
				t.Fatalf("%s: expected FS_FIXTURE_NO_SANDBOX, got: %v", engine, err)
			}
		})

		t.Run(engine+"/fs_fixture_with_sandbox_reads_and_blocks_escape", func(t *testing.T) {
			outer := t.TempDir()
			sandbox := filepath.Join(outer, "fixture")
			if err := os.MkdirAll(sandbox, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sandbox, "greeting.txt"), []byte("hello-fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(outer, "outside.txt"), []byte("secret"), 0o600); err != nil {
				t.Fatal(err)
			}

			out, err := runModedModuleOnEngine(t, outer, "fs_fixture_probe.ail", fsFixtureSrc, engine, []string{"FS", "IO"}, func(ctx *effects.EffContext) {
				ctx.Env.Sandbox = sandbox
			})
			if err != nil {
				t.Fatalf("%s: unexpected sandbox read error: %v", engine, err)
			}
			if strings.TrimSpace(out) != "hello-fixture" {
				t.Fatalf("%s: got %q, want %q", engine, out, "hello-fixture")
			}

			_, escErr := runModedModuleOnEngine(t, outer, "fs_escape_probe.ail", fsEscapeSrc, engine, []string{"FS", "IO"}, func(ctx *effects.EffContext) {
				ctx.Env.Sandbox = sandbox
			})
			if escErr == nil {
				t.Fatalf("%s: expected sandbox escape outside fixture dir to fail loudly", engine)
			}
		})
	}

	// Subsumption asymmetry: bare Clock/FS/Net callers must reject pinned/fixture/recorded callees.
	asymmetry := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "bare_clock_cannot_call_pinned",
			src: `module bad_clock
import std/clock (now)
export func p() -> int ! {Clock[mode=pinned]} = now()
export func main() -> int ! {Clock} = p()`,
			want: "Clock requires mode=pinned; declaration provides mode=wall",
		},
		{
			name: "bare_fs_cannot_call_fixture",
			src: `module bad_fs
import std/fs (readFile)
export func f() -> string ! {FS[mode=fixture]} = readFile("a.txt")
export func main() -> string ! {FS} = f()`,
			want: "FS requires mode=fixture; declaration provides mode=real",
		},
		{
			name: "bare_net_cannot_call_recorded",
			src: `module bad_net
import std/net (httpGet)
export func r() -> string ! {Net[mode=recorded]} = httpGet("https://example.com")
export func main() -> string ! {Net} = r()`,
			want: "Net requires mode=recorded; declaration provides mode=live",
		},
	}
	for _, tc := range asymmetry {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), tc.name+".ail")
			if err := os.WriteFile(p, []byte(tc.src), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := pipeline.Run(
				pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true, TransientRoot: true},
				pipeline.Source{Filename: p, Code: tc.src},
			)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s: expected %q, got: %v", tc.name, tc.want, err)
			}
		})
	}
}

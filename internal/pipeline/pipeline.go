// Package pipeline provides a unified compilation pipeline for AILANG
//
// # Architecture
//
// The pipeline is split into several files by responsibility:
//   - pipeline.go: Main types, Config, Result, Run entry point (THIS FILE)
//   - pipeline_single.go: Single-file/REPL pipeline (runSingle)
//   - pipeline_module.go: Multi-module pipeline with dependencies (runModule)
//   - pipeline_telemetry.go: Lowering telemetry reporting
//   - pipeline_helpers.go: Utility functions
//   - pipeline_types.go: CompileUnit and related types
//   - lower.go: Operator lowering pass
//   - specialize.go: Monomorphization pass
//   - validate_coretypeinfo.go: CoreTypeInfo validation
//   - var_resolver.go: Var type resolution
//
// # Usage
//
//	result, err := pipeline.Run(cfg, src)
//
// # See Also
//
//   - internal/ast: Surface AST
//   - internal/core: Core AST (ANF)
//   - internal/types: Type system
//   - internal/elaborate: Surface → Core elaboration
//   - internal/eval: Core evaluator
package pipeline

import (
	"context"
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"github.com/sunholo-data/ailang/internal/types"
)

// compilerTracer is the OpenTelemetry tracer for compiler instrumentation.
// When no TracerProvider is configured, this returns a no-op tracer with ~2ns overhead.
var compilerTracer = telemetry.Tracer("ailang.compiler")

// Mode determines pipeline execution behavior
type Mode int

const (
	ModeCheck Mode = iota // Parse + type + elaborate + build interface (NO evaluation)
	ModeEval              // Include evaluation; for code without a file only
)

// Config contains pipeline configuration options
type Config struct {
	// SkipTestRowValidation is for the test harness, which validates each row
	// before execution so a bad neighbor does not poison a shared compile. It
	// also skips type-checking the root's test-only bodies (#2232), which the
	// harness compiles and reports one by one.
	// Check, ai-check and LSP must leave this false; no CLI flag exposes it.
	SkipTestRowValidation bool

	Mode                    Mode                  // Execution mode (Check or Eval)
	JSON                    bool                  // Output JSON format
	Compact                 bool                  // Use compact JSON
	DumpCore                bool                  // Show Core AST
	DumpCoreLowered         bool                  // Show Core after lowering
	DumpTyped               bool                  // Show Typed AST
	TraceDefaulting         bool                  // Trace type defaulting
	DryLink                 bool                  // Show linking without eval
	RequireLowering         bool                  // Fail if operators not lowered
	ExperimentalBinopShim   bool                  // Feature flag for operator shim
	FailOnShim              bool                  // Fail if shim would be used (CI mode)
	TrackInstantiations     bool                  // Track polymorphic type instantiations
	LedgerHook              func(decision string) // Optional decision hook
	DisableMonomorphization bool                  // Disable monomorphization pass (emergency escape hatch)
	DisableVarResolution    bool                  // Disable Var type resolution (M-DX4 workaround, default enabled)
	DebugCompile            bool                  // Show compilation statistics (specialization counts, etc.)
	StrictSyntaxMode        bool                  // Disable syntactic sugar (require canonical syntax)
	RelaxModules            bool                  // Relax MOD010 validation (allow module path mismatches with warning)
	NoCache                 bool                  // M-PERF6: Disable compilation cache (--no-cache)
	ReleaseMode             bool                  // M-DEBUG-ERASURE: Erase Debug ghost effect (--release)

	// M-DX11: Type debugging
	DebugTypes     bool   // Enable type inference debugging output
	DebugTypesNode uint64 // Filter debug output to specific node (0 = all nodes)

	// Warning tracking (to avoid duplicate warnings)

	// Environment from REPL (optional)
	TypeEnv   *types.TypeEnv
	InstEnv   *types.InstanceEnv
	DictReg   *types.DictionaryRegistry
	Instances map[string]core.DictValue
	EvalEnv   *eval.Environment

	// Global resolver for non-module evaluation (v0.2.0 hotfix)
	GlobalResolver eval.GlobalResolver

	// PackageDir overrides the directory searched for ailang.toml/ailang.lock
	// when setting up the package resolver. Empty string means use "." (CWD).
	// Set this when the source file lives in a package directory other than CWD,
	// e.g. when the test harness compiles a temp copy of a package source file.
	PackageDir string

	// BaseDir is the directory in which imports of local modules are found, for a
	// host whose modules are not under its working directory. Empty means ".".
	BaseDir string

	// TransientRoot marks the root source file as a harness-synthesised copy
	// (the `ailang test` named-test body, written to a private temp dir so an
	// interrupted run can never leave it inside the package — #1502). Its path
	// carries no module identity, so for the ROOT module only: MOD010/MOD014
	// path validation is skipped (it would warn about the ephemeral file name)
	// and the compile cache is bypassed (the path is unique per run, so an entry
	// could never be hit). The other modules are cached as in any run.
	TransientRoot bool

	// pkg is the package this run compiles, set by the module pipeline once
	// ailang.toml is read. Unexported and per run: never set it by hand.
	pkg *packageContext
}

// Source represents input source
type Source struct {
	SourceOverride *loader.SourceOverride // optional scratch file for mutation tests
	Code           string
	Filename       string
	IsREPL         bool
	REPLNum        int // REPL snippet number
}

// Artifacts contains intermediate representations
type Artifacts struct {
	AST    *ast.File
	Core   *core.Program
	CoreTI types.CoreTypeInfo // M-DX23: Type info for Core expressions (for typed codegen)
	Typed  interface{}        // TODO: Add typed AST when available
	Linked interface{}        // TODO: Add linked program when available
	// MatchUniverse is the root module's constructor universe: every visible
	// ADT's complete constructor list, keyed by types.NominalKey (the one the
	// match-exhaustiveness check used). nil when the root module was served
	// from the compile cache, which does not store it; rerun with NoCache to
	// get it (M-EXPLICIT-STATE, read by internal/stateaudit).
	MatchUniverse types.MatchUniverse
}

// Result contains pipeline output
type Result struct {
	PkgAssets map[string]effects.PkgAssetTarget // Immutable locked dependency asset targets.

	Value       eval.Value
	Type        types.Type
	Constraints []types.Constraint
	Errors      []error             // TODO: Use structured errors
	Warnings    []elaborate.Warning // Compile-time warnings (exhaustiveness, split-arg-order, ...)
	Artifacts   Artifacts
	Interface   *iface.Iface                    // Module interface (for modules only)
	Modules     map[string]*loader.LoadedModule // Loaded modules with Core (for module execution)
	// RootModuleKey is the key of the entry module in Modules. It can differ
	// from the entry file's declared module name (e.g. `module main` under
	// RelaxModules), so code that must tell the entry module from its imports
	// compares against this, never against ast.Module.Path.
	RootModuleKey  string
	EnvLockDigest  string
	PhaseTimings   map[string]int64       // milliseconds
	Instantiations map[string]interface{} // Polymorphic instantiation tracking

	// M-DX11: Type debugging
	TypeChecker *types.CoreTypeChecker  // Type checker (for debug output)
	DebugSink   *types.VerboseDebugSink // Debug events (when DebugTypes enabled)

	// M-DX19: Dictionary registry with derived type class instances
	DictReg *types.DictionaryRegistry
}

// Run executes the full compilation pipeline
//
// For simple expressions/REPL, routes to runSingle (pipeline_single.go).
// For files with potential imports, routes to runModule (pipeline_module.go).
//
// Pipeline metrics are collected when AILANG_METRICS=1 is set.
// Use AILANG_METRICS_VERBOSE=1 for detailed timing breakdown to stderr.
// Use AILANG_HUB_URL to send metrics to the collaboration hub.
func Run(cfg Config, src Source) (Result, error) {
	return RunWithContext(context.Background(), cfg, src)
}

// RunWithContext runs the compilation pipeline with an explicit context for tracing.
// Use this when you have a parent span that should be the root of compilation traces.
func RunWithContext(ctx context.Context, cfg Config, src Source) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	// Initialize metrics collector (only active if AILANG_METRICS=1)
	isModule := !(src.IsREPL || src.Filename == "" || src.Filename == "<repl>")
	metrics := NewMetricsCollector(src.Filename, isModule)

	var result Result
	var err error

	// For simple expressions/REPL, use the original single-file pipeline
	if src.IsREPL || src.Filename == "" || src.Filename == "<repl>" {
		result, err = runSingleWithContext(ctx, cfg, src)
	} else if cfg.Mode == ModeEval {
		// Its value would be missing without a word.
		return Result{}, fmt.Errorf("the pipeline does not run files (%s): ModeEval is for code without a file name", src.Filename)
	} else {
		// For files with potential imports, use the module pipeline
		result, err = runModuleWithContext(ctx, cfg, src)
	}

	// Record metrics from result and finalize
	if metrics.IsEnabled() {
		metrics.RecordFromResult(&result)
		metrics.Finalize()
	}

	return result, err
}

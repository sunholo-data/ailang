package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"runtime/debug"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pkg"
	otelplatform "github.com/sunholo-data/ailang/internal/platform/otel"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"github.com/sunholo-data/ailang/pkg/ai"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// runFile is the `ailang run` process wrapper: GC tuning, telemetry init, the
// root span and the task-id hierarchy env, then one runner.Run with the parsed
// flags and an os.Exit on its code. The run pipeline itself lives in
// internal/runner (M-V1-SIMPLIFY-S2 M3).
func runFile(filename string, programArgs []string, trace bool, seed int, virtualTime bool, jsonOutput bool, compact bool, quiet bool, binopShim bool, failOnShim bool, requireLowering bool, trackInstantiations bool, noMono bool, debugCompile bool, strictSyntax bool, entry string, argsJSON string, print bool, noprint bool, batch bool, caps string, maxRecursionDepth int, stdlibPath string, traceLoader bool, strictVersion bool, allowEnv string, allowEnvFile string, env string, envSnapshot string, writeEnvSnapshot string, aiCfg aiSetup, aiRoutingValues routingFlagValues, debugEffect bool, relaxModules bool, debugTypes bool, debugTypesNode uint64, noBudgets bool, budgetReport string, verifyContracts bool, emitTrace string, traceTier string, netAllowHTTP bool, netAllowDomains string, netAllowLocalhost bool, netAllowMetadata bool, netAllowPrivateCIDRs string, netAllowPrivateHosts string, netTimeout string, streamAllowHTTP bool, streamAllowDomains string, streamAllowLocalhost bool, streamMaxMessage string, streamIdleTimeout string, streamMaxDuration string, processTimeout string, processAllowlist string, processMaxOutput int64, release bool, bytecodeMode bool, strictBytecode bool, orReferer string, orTitle string, orCategories string, fsMaxBytes string, packageDir string, netMaxBytes string, semanticOpts runner.Options) {
	// M-PERF-DOCPARSE: Reduce GC pressure for batch/CLI workloads.
	// Default GOGC=100 triggers GC when heap doubles — too aggressive for short-lived CLI runs.
	// GOGC=500 allows heap to grow 6x before GC, trading ~50MB extra memory for 25%+ speedup.
	// Only applies when GOGC is not already set by the user.
	if !config.GOGCSet() {
		debug.SetGCPercent(500)
	}

	// The tier decides whether traces are exported at all, so it comes first.
	config.SetTraceTierFlag(traceTier)

	// Initialize telemetry (traces exported if GOOGLE_CLOUD_PROJECT or OTEL_EXPORTER_OTLP_ENDPOINT set)
	ctx := context.Background()
	shutdownTelemetry, err := otelplatform.Init(ctx, "ailang-run")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: telemetry init failed: %v\n", err)
	} else {
		defer shutdownTelemetry(ctx)
	}

	// Extract parent trace context from environment (if running as subprocess)
	// This enables distributed tracing when ailang is spawned by coordinator/executors
	ctx = telemetry.ExtractTraceContext(ctx)

	// Extract correlation IDs for span attributes (fallback linking)
	corrTaskID, sessionID := telemetry.ExtractCorrelationIDs()

	// Generate task ID for this run command
	runTaskID := fmt.Sprintf("run_%d", time.Now().UnixNano())

	// Inherit parent task from environment if set
	// This enables automatic hierarchy linking when ailang exec spawns ailang run
	parentTaskID := config.ParentTaskID()

	// If no parent task, use generic root marker for analytics
	// This ensures all runs appear in Observatory hierarchy views
	if parentTaskID == "" {
		parentTaskID = "root"
	}

	// Export current task ID so child processes inherit the hierarchy
	os.Setenv("AILANG_PARENT_TASK_ID", runTaskID)

	// Create root span for the entire run command
	// All child spans (compile, execute) will be linked under this
	tracer := otel.Tracer("ailang.cli")
	ctx, rootSpan := tracer.Start(ctx, "ailang run: "+filename,
		oteltrace.WithAttributes(
			attribute.String("file.path", filename),
			attribute.String("entry.function", entry),
			attribute.String("exec.task_id", runTaskID),
			attribute.String("exec.parent_task_id", parentTaskID),
		),
	)
	defer rootSpan.End()

	// Add correlation IDs as span attributes (if present)
	if corrTaskID != "" {
		rootSpan.SetAttributes(attribute.String("ailang.task_id", corrTaskID))
	}
	if sessionID != "" {
		rootSpan.SetAttributes(attribute.String("ailang.session_id", sessionID))
	}

	// Add capabilities to span (if any granted)
	if caps != "" {
		capList := strings.Split(caps, ",")
		rootSpan.SetAttributes(attribute.StringSlice("caps.granted", capList))
	}

	opts := runner.Options{
		SharedMemDB:         semanticOpts.SharedMemDB,
		SharedIndexDB:       semanticOpts.SharedIndexDB,
		Embedder:            semanticOpts.Embedder,
		EmbedProvider:       semanticOpts.EmbedProvider,
		EmbedCacheTTL:       semanticOpts.EmbedCacheTTL,
		TerminalSignalExit:  os.Exit,
		Filename:            filename,
		ProgramArgs:         programArgs,
		Trace:               trace,
		Seed:                seed,
		SeedSet:             semanticOpts.SeedSet,
		VirtualTime:         virtualTime,
		JSONOutput:          jsonOutput,
		Compact:             compact,
		Quiet:               quiet,
		ExplicitQuiet:       runExplicitQuiet,
		BinopShim:           binopShim,
		FailOnShim:          failOnShim,
		RequireLowering:     requireLowering,
		TrackInstantiations: trackInstantiations,
		NoMono:              noMono,
		DebugCompile:        debugCompile,
		StrictSyntax:        strictSyntax,
		RelaxModules:        relaxModules,
		PackageDir:          packageDir,
		DebugTypes:          debugTypes,
		DebugTypesNode:      debugTypesNode,
		Release:             release,
		StdlibPath:          stdlibPath,
		TraceLoader:         traceLoader,
		StrictVersion:       strictVersion,
		Entry:               entry,
		ArgsJSON:            argsJSON,
		Print:               print,
		NoPrint:             noprint,
		Batch:               batch,
		Caps:                caps,
		MaxRecursionDepth:   maxRecursionDepth,
		BytecodeMode:        bytecodeMode || strictBytecode,
		StrictBytecode:      strictBytecode,
		Evaluator:           semanticOpts.Evaluator,
		Env: runner.EnvFlags{
			AllowEnv:         allowEnv,
			AllowEnvFile:     allowEnvFile,
			Env:              env,
			EnvSnapshot:      envSnapshot,
			WriteEnvSnapshot: writeEnvSnapshot,
		},
		Net: runner.NetOptions{
			AllowHTTP:         netAllowHTTP,
			AllowDomains:      netAllowDomains,
			AllowLocalhost:    netAllowLocalhost,
			AllowMetadata:     netAllowMetadata,
			AllowPrivateCIDRs: netAllowPrivateCIDRs,
			AllowPrivateHosts: netAllowPrivateHosts,
			Timeout:           netTimeout,
			MaxBytes:          netMaxBytes,
		},
		Stream: runner.StreamOptions{
			AllowHTTP:      streamAllowHTTP,
			AllowDomains:   streamAllowDomains,
			AllowLocalhost: streamAllowLocalhost,
			MaxMessage:     streamMaxMessage,
			IdleTimeout:    streamIdleTimeout,
			MaxDuration:    streamMaxDuration,
		},
		Process: runner.ProcessOptions{
			Timeout:   processTimeout,
			Allowlist: processAllowlist,
			AllowEnv:  semanticOpts.Process.AllowEnv,
			MaxOutput: processMaxOutput,
		},
		FSMaxBytes:      fsMaxBytes,
		DebugEffect:     debugEffect,
		DebugLogLevel:   debugLogLevel,
		NoBudgets:       noBudgets,
		BudgetReport:    budgetReport,
		VerifyContracts: verifyContracts,
		EmitTrace:       emitTrace,
		TraceTier:       traceTier,
		RoutingPolicy: func(programIface *iface.Iface, entry string) (*ai.AIRoutingPolicy, error) {
			return resolveRoutingPolicy(aiRoutingValues, programIface, entry)
		},
		AIHandler: func(effCtx *effects.EffContext, policy *ai.AIRoutingPolicy, attr *ai.Attribution) error {
			return prepareRunAIHandler(effCtx, aiCfg, policy, attr)
		},
		ORReferer:    orReferer,
		ORTitle:      orTitle,
		ORCategories: orCategories,
		Policy:       activeRunPolicy,
	}

	if floorErr := checkRunFloor(packageDir, filename, Version); floorErr != nil {
		fmt.Fprintln(os.Stderr, floorErr)
		os.Exit(1)
	}

	if code := runner.Run(ctx, opts); code != 0 {
		os.Exit(code)
	}
}

func checkRunFloor(packageDir, filename, binVersion string) error {
	// An explicit package root takes precedence over source ancestry.
	if packageDir == "" {
		packageDir = pkg.FindManifest(filepath.Dir(filename))
		if packageDir == "" {
			return nil
		}
	}
	return checkPackageDirFloor(packageDir, binVersion)
}

// checkPackageDirFloor verifies that binVersion satisfies the [package] ailang
// floor of the manifest in packageDir, returning a structured VER003 error on
// mismatch.
func checkPackageDirFloor(packageDir, binVersion string) error {
	manifest, err := pkg.LoadManifest(packageDir)
	if err != nil || manifest.Package.AILANG == "" {
		return nil
	}
	ok, checkErr := pkg.SatisfiesAILANGVersion(manifest.Package.AILANG, binVersion)
	if checkErr != nil || ok {
		return nil
	}
	return fmt.Errorf(
		"VER003 (package-floor): %s@%s requires AILANG %s (this binary is %s).\n"+
			"  The \"symbol not exported\" failure this run would otherwise hit is a version mismatch, not a stdlib bug.\n"+
			"  Fix: run with a newer ailang, or `ailang install %s@<older>` matching this toolchain.",
		manifest.Package.Name, manifest.Package.Version, manifest.Package.AILANG, binVersion, manifest.Package.Name)
}

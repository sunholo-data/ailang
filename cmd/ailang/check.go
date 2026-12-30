package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
	otelplatform "github.com/sunholo-data/ailang/internal/platform/otel"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// checkTracer is the OpenTelemetry tracer for check command instrumentation.
var checkTracer = otel.Tracer("ailang.check")

// Check JSON/agent output helpers (types checkJSONOutput/checkJSONError, the
// checkAgentFormat flag, and the outputCheckJSON/outputCheckAgent/distillAgentLine/
// errorToCheckJSONError functions) live in check_output.go.

// startCheckSpan initializes telemetry and starts the root span for a check
// invocation (single-target or multi-target). The returned cleanup closes the
// span and flushes telemetry.
func startCheckSpan(targetLabel string, targetCount int, timeout string) (context.Context, trace.Span, func()) {
	ctx := context.Background()
	shutdownTelemetry, err := otelplatform.Init(ctx, "ailang-check")

	// Extract parent trace context from environment (if running as subprocess)
	// This enables distributed tracing when ailang is spawned by coordinator/executors
	ctx = telemetry.ExtractTraceContext(ctx)

	// Extract correlation IDs for span attributes (fallback linking)
	corrTaskID, sessionID := telemetry.ExtractCorrelationIDs()

	// Generate task ID for this check command
	checkTaskID := fmt.Sprintf("check_%d", time.Now().UnixNano())

	// Inherit parent task from environment if set
	// This enables automatic hierarchy linking when ailang exec spawns ailang check
	parentTaskID := config.ParentTaskID()

	// If no parent task, use generic root marker for analytics
	// This ensures all checks appear in Observatory hierarchy views
	if parentTaskID == "" {
		parentTaskID = "root"
	}

	// Export current task ID so child processes inherit the hierarchy
	os.Setenv("AILANG_PARENT_TASK_ID", checkTaskID)

	// Parse timeout for span attribute
	var timeoutMs int64
	if timeout != "" {
		if d, parseErr := time.ParseDuration(timeout); parseErr == nil {
			timeoutMs = d.Milliseconds()
		}
	}

	attrs := []attribute.KeyValue{
		attribute.String("file.path", targetLabel),
		attribute.Int64("timeout_ms", timeoutMs),
		attribute.String("exec.task_id", checkTaskID),
		attribute.String("exec.parent_task_id", parentTaskID),
	}
	if targetCount > 1 {
		attrs = append(attrs, attribute.Int("targets.count", targetCount))
	}

	// Start root span for check operation
	ctx, span := checkTracer.Start(ctx, "ailang.check", trace.WithAttributes(attrs...))

	// Add correlation IDs as span attributes (if present)
	if corrTaskID != "" {
		span.SetAttributes(attribute.String("ailang.task_id", corrTaskID))
	}
	if sessionID != "" {
		span.SetAttributes(attribute.String("ailang.session_id", sessionID))
	}

	cleanup := func() {
		span.End()
		if err == nil {
			shutdownTelemetry(ctx)
		}
	}
	return ctx, span, cleanup
}

func checkFile(filename string, strictSyntax bool, relaxModules bool, timeout string, debugCompile bool, jsonFlag bool, quietFlag bool) {
	ctx, span, cleanup := startCheckSpan(filename, 1, timeout)
	defer cleanup()

	// Check if path is a directory
	info, err := os.Stat(filename)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		fmt.Fprintf(os.Stderr, "%s: cannot access '%s': %v\n", red("Error"), filename, err)
		os.Exit(1)
	}

	if info.IsDir() {
		if checkStrictBytecode {
			fmt.Fprintf(os.Stderr, "%s: --strict-bytecode checks one file at a time; '%s' is a directory\n", red("Error"), filename)
			os.Exit(1)
		}
		span.SetAttributes(attribute.Bool("is_directory", true))
		checkPathsWithContext(ctx, []string{filename}, strictSyntax, relaxModules, timeout, debugCompile, jsonFlag, quietFlag)
		return
	}

	// Read the file
	content, err := os.ReadFile(filename)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		fmt.Fprintf(os.Stderr, "%s: cannot read file '%s': %v\n", red("Error"), filename, err)
		os.Exit(1)
	}

	// Parse timeout if specified
	var timeoutDuration time.Duration
	if timeout != "" {
		var err error
		timeoutDuration, err = time.ParseDuration(timeout)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "invalid timeout")
			fmt.Fprintf(os.Stderr, "%s: invalid timeout duration '%s': %v\n", red("Error"), timeout, err)
			fmt.Println("Examples: 30s, 2m, 1m30s")
			os.Exit(1)
		}
	}

	// Suppress warnings in JSON/quiet mode so they don't pollute output
	if jsonFlag || quietFlag {
		os.Setenv("AILANG_QUIET_WARNINGS", "1")
	}

	// Type check / Effect check progress lines (suppressed in json/quiet mode)
	if !jsonFlag && !quietFlag {
		fmt.Printf("%s Type checking %s...\n", cyan("→"), filename)
		fmt.Printf("%s Effect checking...\n", cyan("→"))
		// Surface toolchain/lockfile skew before the pipeline runs, so a resulting
		// type error (e.g. string vs NetError) sits directly below its likely cause.
		warnToolchainSkew(filename)
		if !checkFixMode {
			warnStdlibFloor(filename)
		}
	}

	// Check AILANG_RELAX_MODULES environment variable
	relaxModulesEffective := relaxModules || config.RelaxModules()

	// Use unified pipeline in dry-run mode (no evaluation)
	cfg := pipeline.Config{
		DryLink:          true, // Don't evaluate, just check
		StrictSyntaxMode: strictSyntax,
		RelaxModules:     relaxModulesEffective,
		DebugCompile:     debugCompile,
	}
	if checkFixMode {
		if applied, fixErr := runCheckFix(filename, cfg); fixErr == nil && applied > 0 {
			if !jsonFlag && !quietFlag {
				fmt.Printf("%s Applied %d mechanical fix(es) to %s\n", green("✓"), applied, filename)
			}
			if refreshed, readErr := os.ReadFile(filename); readErr == nil {
				content = refreshed
			}
		}
		fixStdlibFloors([]string{filename}, !jsonFlag && !quietFlag)
	}
	src := pipeline.Source{
		Code:     string(content),
		Filename: filename,
		IsREPL:   false,
	}

	// Run with timeout if specified
	if timeoutDuration > 0 {
		runCheckWithTimeoutAndContext(ctx, cfg, src, timeoutDuration, filename, jsonFlag, quietFlag)
	} else {
		runCheckWithContext(ctx, cfg, src, filename, jsonFlag, quietFlag)
	}
}

// runCheckWithContext executes the pipeline without timeout, with telemetry context
func runCheckWithContext(ctx context.Context, cfg pipeline.Config, src pipeline.Source, filename string, jsonFlag bool, quietFlag bool) {
	// Start result span
	_, resultSpan := checkTracer.Start(ctx, "check.result")
	defer resultSpan.End()

	result, err := pipeline.Run(cfg, src)
	if err == nil {
		addStrictBytecodeErrors(&result)
	}
	if err != nil {
		resultSpan.SetAttributes(
			attribute.Bool("passed", false),
			attribute.Int("errors.count", 1),
		)
		resultSpan.RecordError(err)
		resultSpan.SetStatus(codes.Error, err.Error())
		if jsonFlag {
			errs := pipelineErrorsToCheckJSON(err, filename)
			outputCheckJSON(checkJSONOutput{
				File:       filename,
				Passed:     false,
				ErrorCount: len(errs),
				Errors:     errs,
			})
		} else {
			fmt.Fprintf(os.Stderr, "%s: %s\n", red("Error"), formatErrorWithSourceExcerpt(err, filename, src.Code))
		}
		os.Exit(1)
	}

	// Check for any errors
	if len(result.Errors) > 0 {
		resultSpan.SetAttributes(
			attribute.Bool("passed", false),
			attribute.Int("errors.count", len(result.Errors)),
		)
		resultSpan.SetStatus(codes.Error, "check failed")
		if jsonFlag {
			jsonErrors := make([]checkJSONError, len(result.Errors))
			for i, e := range result.Errors {
				jsonErrors[i] = errorToCheckJSONError(e, filename)
			}
			outputCheckJSON(checkJSONOutput{
				File:       filename,
				Passed:     false,
				ErrorCount: len(result.Errors),
				Errors:     jsonErrors,
				Warnings:   checkWarningsJSON(result.Warnings, filename),
			})
		} else {
			for _, e := range result.Errors {
				fmt.Fprintf(os.Stderr, "%s: %s\n", red("Error"), formatErrorWithSourceExcerpt(e, filename, src.Code))
			}
		}
		os.Exit(1)
	}

	// Print phase timing breakdown if debug-compile enabled
	if cfg.DebugCompile && len(result.PhaseTimings) > 0 {
		printPhaseTimings(result.PhaseTimings, jsonFlag)
	}

	resultSpan.SetAttributes(
		attribute.Bool("passed", true),
		attribute.Int("errors.count", 0),
	)
	resultSpan.SetStatus(codes.Ok, "check passed")
	if jsonFlag {
		outputCheckJSON(checkJSONOutput{
			File:       filename,
			Passed:     true,
			ErrorCount: 0,
			Errors:     []checkJSONError{},
			Warnings:   checkWarningsJSON(result.Warnings, filename),
		})
	} else if !quietFlag {
		printCheckWarnings(result.Warnings)
		fmt.Printf("\n%s No errors found!\n", green("✓"))
	}
}

// printCheckWarnings renders non-blocking pipeline warnings (exhaustiveness,
// split-arg-order, ...) to stderr. Warnings never fail the check.
func printCheckWarnings(warnings []elaborate.Warning) {
	for _, w := range warnings {
		if w == nil {
			continue
		}
		fmt.Fprintf(os.Stderr, "%s\n", yellow(w.String()))
	}
}

// runCheckWithTimeoutAndContext executes the pipeline with a watchdog timer and telemetry
func runCheckWithTimeoutAndContext(ctx context.Context, cfg pipeline.Config, src pipeline.Source, timeout time.Duration, filename string, jsonFlag bool, quietFlag bool) {
	// Start result span
	_, resultSpan := checkTracer.Start(ctx, "check.result",
		trace.WithAttributes(
			attribute.Int64("timeout_ms", timeout.Milliseconds()),
		),
	)
	defer resultSpan.End()

	type checkResult struct {
		result pipeline.Result
		err    error
	}

	done := make(chan checkResult, 1)

	go func() {
		result, err := pipeline.Run(cfg, src)
		if err == nil {
			addStrictBytecodeErrors(&result)
		}
		done <- checkResult{result, err}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			resultSpan.SetAttributes(
				attribute.Bool("passed", false),
				attribute.Int("errors.count", 1),
			)
			resultSpan.RecordError(r.err)
			resultSpan.SetStatus(codes.Error, r.err.Error())
			if jsonFlag {
				errs := pipelineErrorsToCheckJSON(r.err, filename)
				outputCheckJSON(checkJSONOutput{
					File:       filename,
					Passed:     false,
					ErrorCount: len(errs),
					Errors:     errs,
				})
			} else {
				fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), r.err)
			}
			os.Exit(1)
		}
		if len(r.result.Errors) > 0 {
			resultSpan.SetAttributes(
				attribute.Bool("passed", false),
				attribute.Int("errors.count", len(r.result.Errors)),
			)
			resultSpan.SetStatus(codes.Error, "check failed")
			if jsonFlag {
				jsonErrors := make([]checkJSONError, len(r.result.Errors))
				for i, e := range r.result.Errors {
					jsonErrors[i] = errorToCheckJSONError(e, filename)
				}
				outputCheckJSON(checkJSONOutput{
					File:       filename,
					Passed:     false,
					ErrorCount: len(r.result.Errors),
					Errors:     jsonErrors,
					Warnings:   checkWarningsJSON(r.result.Warnings, filename),
				})
			} else {
				for _, e := range r.result.Errors {
					fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), e)
				}
			}
			os.Exit(1)
		}
		// Print phase timing breakdown if debug-compile enabled
		if cfg.DebugCompile && len(r.result.PhaseTimings) > 0 {
			printPhaseTimings(r.result.PhaseTimings, jsonFlag)
		}
		resultSpan.SetAttributes(
			attribute.Bool("passed", true),
			attribute.Int("errors.count", 0),
		)
		resultSpan.SetStatus(codes.Ok, "check passed")
		if jsonFlag {
			outputCheckJSON(checkJSONOutput{
				File:       filename,
				Passed:     true,
				ErrorCount: 0,
				Errors:     []checkJSONError{},
				Warnings:   checkWarningsJSON(r.result.Warnings, filename),
			})
		} else if !quietFlag {
			printCheckWarnings(r.result.Warnings)
			fmt.Printf("\n%s No errors found!\n", green("✓"))
		}

	case <-time.After(timeout):
		resultSpan.SetAttributes(
			attribute.Bool("passed", false),
			attribute.Bool("timed_out", true),
		)
		resultSpan.SetStatus(codes.Error, "timeout")
		if jsonFlag {
			outputCheckJSON(checkJSONOutput{
				File:       filename,
				Passed:     false,
				ErrorCount: 1,
				Errors: []checkJSONError{{
					Code:    "TIMEOUT",
					Message: fmt.Sprintf("compilation timed out after %s", timeout),
					File:    filename,
				}},
			})
		} else {
			fmt.Fprintf(os.Stderr, "\n%s Compilation timed out after %s\n", red("TIMEOUT"), timeout)
			fmt.Fprintf(os.Stderr, "File: %s\n\n", filename)

			// Dump goroutine stacks for debugging
			buf := make([]byte, 1<<20) // 1MB buffer
			n := runtime.Stack(buf, true)
			fmt.Fprintf(os.Stderr, "Stack dump (all goroutines):\n%s\n", buf[:n])

			fmt.Fprintf(os.Stderr, "\n%s This may indicate cyclic types. Try: ailang debug cycles %s\n",
				yellow("Hint:"), filename)
		}
		os.Exit(124) // Standard timeout exit code
	}
}

// printPhaseTimings / printPhaseTimingsTo live in check_debug_timings.go.

// outputInterfacePackageDir is the packageDir `ailang iface` passes to
// pipeline.BuildCanonicalJSON. It MUST stay empty.
//
// An empty packageDir makes packageSearchDir anchor the ailang.toml/ailang.lock
// search at the ENTRY FILE's directory; a non-empty one wins outright and
// anchors at that value instead. Passing "." therefore re-introduces ailang#671
// ("could not resolve its own package imports ... invoke ailang from inside the
// package") for every `ailang iface` run from outside the package root.
// Pinned by TestOutputInterface_ResolvesIntraPackageImportsFromRepoRoot.
const outputInterfacePackageDir = ""

func outputInterface(modulePath string, compact bool, relaxModules bool) {
	jsonBytes, err := pipeline.BuildCanonicalJSONRelaxed(context.Background(), outputInterfacePackageDir, modulePath, relaxModules)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if compact {
		printCompactInterface(jsonBytes)
		return
	}
	fmt.Println(string(jsonBytes))
}

// printCompactInterface renders a module interface as dense one-line-per-export signatures — the
// AILANG-native typed view for agent context: ~85-90% smaller than the source while carrying the ADT
// constructors plus every function's type AND effect row. Lets an agent learn how to USE a dependency
// without reading its implementation (the docx large-context wall was reading dep bodies for signatures).
func compactInterface(jsonBytes []byte) (string, error) {
	var iface struct {
		Module string `json:"module"`
		Types  []struct {
			Name  string   `json:"name"`
			Ctors []string `json:"ctors"`
			Alias string   `json:"alias"`
		} `json:"types"`
		Funcs []struct {
			Name       string `json:"name"`
			Type       string `json:"type"`
			Tier       string `json:"tier"`
			ReplacedBy string `json:"replaced_by"`
		} `json:"funcs"`
	}
	if err := json.Unmarshal(jsonBytes, &iface); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n", iface.Module)
	for _, t := range iface.Types {
		switch {
		case len(t.Ctors) > 0:
			fmt.Fprintf(&b, "type %s = %s\n", t.Name, strings.Join(t.Ctors, " | "))
		case t.Alias != "": // M-IFACE-RECORD-FIELDS: show record fields, not a bare name
			fmt.Fprintf(&b, "type %s = %s\n", t.Name, t.Alias)
		default:
			fmt.Fprintf(&b, "type %s\n", t.Name)
		}
	}
	// A wholly Experimental module (std/ai, ...) is not marked line by line.
	mixedTiers := false
	for _, f := range iface.Funcs {
		if f.Tier != "experimental" {
			mixedTiers = true
			break
		}
	}
	for _, f := range iface.Funcs {
		// Mark what an agent should not reach for: a deprecated name (with
		// its replacement) and an Experimental function in a module whose
		// other exports are not.
		var marks []string
		if f.ReplacedBy != "" {
			marks = append(marks, "deprecated: use "+f.ReplacedBy)
		}
		if f.Tier == "experimental" && mixedTiers {
			marks = append(marks, "experimental")
		}
		if len(marks) > 0 {
			fmt.Fprintf(&b, "%s : %s  -- %s\n", f.Name, f.Type, strings.Join(marks, "; "))
			continue
		}
		fmt.Fprintf(&b, "%s : %s\n", f.Name, f.Type)
	}
	return b.String(), nil
}

func printCompactInterface(jsonBytes []byte) {
	out, err := compactInterface(jsonBytes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: compact render failed: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Print(out)
}

// exportTraining is defined in export_training.go

// checkPaths checks multiple file or directory roots in one aggregate run.
func checkPaths(roots []string, strictSyntax bool, relaxModules bool, timeout string, debugCompile bool, jsonFlag bool, quietFlag bool) {
	ctx, _, cleanup := startCheckSpan(strings.Join(roots, " "), len(roots), timeout)
	defer cleanup()
	checkPathsWithContext(ctx, roots, strictSyntax, relaxModules, timeout, debugCompile, jsonFlag, quietFlag)
}

// collectCheckFiles expands each root (file or directory) into a deduplicated,
// deterministic list of files to check. Argument order is preserved across
// roots; files within each directory root are sorted lexically. Leftover
// named-test body files (#1502) in directories are skipped and returned in
// debris for warning.
func collectCheckFiles(roots []string) (files []string, debris []string, err error) {
	seen := make(map[string]bool)
	seenDebris := make(map[string]bool)
	for _, root := range roots {
		info, statErr := os.Stat(root)
		if statErr != nil {
			return nil, debris, fmt.Errorf("cannot access '%s': %w", root, statErr)
		}
		if !info.IsDir() {
			key := filepath.Clean(root)
			if !seen[key] {
				seen[key] = true
				files = append(files, root)
			}
			continue
		}
		var dirFiles []string
		walkErr := filepath.Walk(root, pkg.SkipVanished(root, func(path string, fi os.FileInfo, werr error) error {
			if werr != nil {
				return werr
			}
			if !fi.IsDir() && strings.HasSuffix(path, ".ail") {
				// Leftover `ailang test` body copies (#1502) duplicate a test module.
				if pkg.IsNamedTestBodyFile(fi.Name()) {
					dkey := filepath.Clean(path)
					if !seenDebris[dkey] {
						seenDebris[dkey] = true
						debris = append(debris, path)
					}
					return nil
				}
				dirFiles = append(dirFiles, path)
			}
			return nil
		}))
		if walkErr != nil {
			return nil, debris, fmt.Errorf("cannot walk directory '%s': %w", root, walkErr)
		}
		sort.Strings(dirFiles)
		for _, p := range dirFiles {
			key := filepath.Clean(p)
			if !seen[key] {
				seen[key] = true
				files = append(files, p)
			}
		}
	}
	return files, debris, nil
}

// checkPathsWithContext checks all .ail files across one or more file/directory
// roots with telemetry. Single-directory invocations keep their exact v1.0.0
// banner and JSON `file` value.
func checkPathsWithContext(ctx context.Context, roots []string, strictSyntax bool, relaxModules bool, timeout string, debugCompile bool, jsonFlag bool, quietFlag bool) {
	files, debris, collectErr := collectCheckFiles(roots)
	warnNamedTestDebris(debris)
	if collectErr != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), collectErr)
		os.Exit(1)
	}

	// Suppress warnings in JSON/quiet mode so they don't pollute output
	if jsonFlag || quietFlag {
		os.Setenv("AILANG_QUIET_WARNINGS", "1")
	}

	// Handle empty target set
	if len(files) == 0 {
		if !jsonFlag && !quietFlag {
			if len(roots) == 1 {
				fmt.Printf("%s No .ail files found in %s\n", yellow("⚠"), roots[0])
			} else {
				fmt.Printf("%s No .ail files found across %d targets\n", yellow("⚠"), len(roots))
			}
		}
		return
	}

	if !jsonFlag && !quietFlag {
		if len(roots) == 1 {
			fmt.Printf("%s Checking %d .ail files in %s...\n\n", cyan("→"), len(files), roots[0])
		} else {
			fmt.Printf("%s Checking %d .ail files across %d targets...\n\n", cyan("→"), len(files), len(roots))
		}
		// Once per aggregate check: warn if this project's lock was cut by a
		// different ailang release than the running binary (toolchain skew).
		warnToolchainSkew(roots[0])
		if !checkFixMode {
			warnStdlibFloors(roots)
		}
	}

	// Track results
	var passed, failed int
	var errors []string
	// causes[i] is the structured error behind errors[i], when there is one
	// (a parse error keeps its PAR_ code and position for --json).
	causes := map[int]error{}

	// Parse timeout once if specified
	var timeoutDuration time.Duration
	if timeout != "" {
		var err error
		timeoutDuration, err = time.ParseDuration(timeout)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: invalid timeout duration '%s': %v\n", red("Error"), timeout, err)
			fmt.Println("Examples: 30s, 2m, 1m30s")
			os.Exit(1)
		}
	}

	// Check AILANG_RELAX_MODULES environment variable
	relaxModulesEffective := relaxModules || config.RelaxModules()

	// Check each file
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: cannot read: %v", file, err))
			failed++
			continue
		}

		cfg := pipeline.Config{
			DryLink:          true,
			StrictSyntaxMode: strictSyntax,
			RelaxModules:     relaxModulesEffective,
			DebugCompile:     debugCompile,
		}
		if checkFixMode {
			if applied, fixErr := runCheckFix(file, cfg); fixErr == nil && applied > 0 {
				if !jsonFlag && !quietFlag {
					fmt.Printf("  %s Applied %d mechanical fix(es) to %s\n", green("✓"), applied, file)
				}
				if refreshed, readErr := os.ReadFile(file); readErr == nil {
					content = refreshed
				}
			}
		}
		src := pipeline.Source{
			Code:     string(content),
			Filename: file,
			IsREPL:   false,
		}

		// Run check (with or without timeout)
		var result pipeline.Result
		var checkErr error

		if timeoutDuration > 0 {
			done := make(chan struct{})
			go func() {
				result, checkErr = pipeline.Run(cfg, src)
				close(done)
			}()

			select {
			case <-done:
				// Check completed
			case <-time.After(timeoutDuration):
				errors = append(errors, fmt.Sprintf("%s: timed out after %s", file, timeout))
				failed++
				if !jsonFlag && !quietFlag {
					fmt.Printf("  %s %s\n", red("✗"), file)
				}
				continue
			}
		} else {
			result, checkErr = pipeline.Run(cfg, src)
		}

		if checkErr != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", file, checkErr))
			causes[len(errors)-1] = checkErr
			failed++
			if !jsonFlag && !quietFlag {
				fmt.Printf("  %s %s\n", red("✗"), file)
			}
			continue
		}

		if len(result.Errors) > 0 {
			for _, e := range result.Errors {
				errors = append(errors, fmt.Sprintf("%s: %v", file, e))
			}
			failed++
			if !jsonFlag && !quietFlag {
				fmt.Printf("  %s %s\n", red("✗"), file)
			}
		} else {
			passed++
			if !jsonFlag && !quietFlag {
				fmt.Printf("  %s %s\n", green("✓"), file)
			}
		}
	}

	if checkFixMode {
		fixStdlibFloors(roots, !jsonFlag && !quietFlag)
	}

	// Print summary
	if jsonFlag {
		// JSON output for directory / multi-path check
		jsonErrors := make([]checkJSONError, 0, len(errors))
		for i, e := range errors {
			jsonErrors = append(jsonErrors, errorEntryFor(e, causes[i]))
		}
		targetLabel := roots[0]
		if len(roots) > 1 {
			targetLabel = strings.Join(roots, " ")
		}
		outputCheckJSON(checkJSONOutput{
			File:       targetLabel,
			Passed:     failed == 0,
			ErrorCount: len(errors),
			Errors:     jsonErrors,
		})
		if failed > 0 {
			os.Exit(1)
		}
	} else {
		if !quietFlag {
			fmt.Println()
		}
		if failed == 0 {
			if !quietFlag {
				fmt.Printf("%s %d files checked, all passed!\n", green("✓"), passed)
			}
		} else {
			if !quietFlag {
				fmt.Printf("%s %d files checked: %d passed, %d failed\n", red("✗"), passed+failed, passed, failed)
				fmt.Println()
				fmt.Println("Errors:")
				for _, e := range errors {
					fmt.Printf("  • %s\n", e)
				}
			} else {
				// Even in quiet mode, print errors to stderr
				for _, e := range errors {
					fmt.Fprintf(os.Stderr, "%s\n", e)
				}
			}
			os.Exit(1)
		}
	}
}

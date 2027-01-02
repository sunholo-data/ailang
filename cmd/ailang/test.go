package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pkg"
	ailangTesting "github.com/sunholo-data/ailang/internal/testing"
)

// parseTestArgs parses `ailang test` flags wherever they appear and returns
// every positional path, in order. Go's flag package stops at the first
// positional argument, so `ailang test a.ail b.ail --json` used to run only
// a.ail and silently drop both b.ail and --json (stapledons_godot report).
// Arguments after a literal "--" are paths even if they look like flags.
func parseTestArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var paths []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return nil, err
		}
		remaining := fs.Args()
		consumed := len(rest) - len(remaining)
		if consumed > 0 && rest[consumed-1] == "--" {
			return append(paths, remaining...), nil
		}
		if len(remaining) == 0 {
			return paths, nil
		}
		paths = append(paths, remaining[0])
		rest = remaining[1:]
	}
}

// collectTestFiles walks each path and returns every .ail file to test, in
// argument order, each file once. Leftover named-test body copies from an
// older `ailang test` that was interrupted (#1502) are skipped and reported:
// they duplicate a real test module, and re-running one doubled the suite.
func collectTestFiles(paths []string) ([]string, error) {
	var files, debris []string
	seen := make(map[string]bool)
	for _, root := range paths {
		err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(p, ".ail") {
				return nil
			}
			if pkg.IsNamedTestBodyFile(filepath.Base(p)) {
				debris = append(debris, p)
				return nil
			}
			key := filepath.Clean(p)
			if !seen[key] {
				seen[key] = true
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	warnNamedTestDebris(debris)
	return files, nil
}

// warnNamedTestDebris names leftover `_namedtest_body_*.ail` files on stderr.
func warnNamedTestDebris(debris []string) {
	if len(debris) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "%s skipping %d leftover named-test body file(s) from an interrupted older `ailang test` run — delete them, they are not part of the package:\n",
		yellow("⚠"), len(debris))
	for _, d := range debris {
		fmt.Fprintf(os.Stderr, "    %s\n", d)
	}
}

// runTestsV2 executes all tests in the given paths (files or directories)
// and reports one aggregate result; any failing file fails the run.
func runTestsV2(paths []string, formatStr string, colorEnabled bool, allowSkips bool, cfg ailangTesting.TestConfig) {
	preambleWriter := os.Stdout
	if formatStr == "json" {
		preambleWriter = os.Stderr
	}
	label := strings.Join(paths, ", ")
	fmt.Fprintf(preambleWriter, "%s Running tests in %s\n", cyan("→"), label)

	testFiles, err := collectTestFiles(paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if len(testFiles) == 0 {
		fmt.Printf("%s No .ail files found in %s\n", yellow("⚠"), label)
		os.Exit(0)
	}

	// Aggregate results across all files
	aggregateResults := ailangTesting.NewSuiteResult("All Tests")
	aggregateResults.SetSeedMetadata(cfg)

	runTestFiles(aggregateResults, testFiles, cfg)
	reportTestEngine(aggregateResults, cfg)

	// Convert format string to OutputFormat
	var format ailangTesting.OutputFormat
	if formatStr == "json" {
		format = ailangTesting.FormatJSON
	} else {
		format = ailangTesting.FormatHuman
	}

	// Report results
	reporter := ailangTesting.NewReporter(format, os.Stdout, colorEnabled)
	if err := reporter.Report(aggregateResults); err != nil {
		fmt.Fprintf(os.Stderr, "%s: Failed to generate report: %v\n", red("Error"), err)
		os.Exit(1)
	}

	// Exit with appropriate code.
	// --allow-skips: treat an all-skipped suite as success (exit 0).
	// Default: all-skipped exits 1 per M-NAMED-TEST-BLOCKS spec.
	succeeded := aggregateResults.Success() || (allowSkips && aggregateResults.SuccessAllowingSkips())
	if !succeeded {
		os.Exit(1)
	}
}

// runTestFiles runs the tests of each file and adds the results to total. It stops
// at the first file in which a test timed out.
func runTestFiles(total *ailangTesting.SuiteResult, files []string, cfg ailangTesting.TestConfig) {
	for i, file := range files {
		res, err := runTestFile(file, cfg)
		if err != nil {
			// A file whose tests cannot run is a failure. It used to be a line on
			// stderr and an exit code of 0.
			total.AddTestResult(ailangTesting.TestResult{
				Module: testFileModule(cfg, file, nil),
				Name:   "run", Status: ailangTesting.StatusFail, Error: err.Error(), Location: file,
			})
			continue
		}
		if res == nil {
			continue
		}
		total.Tests = append(total.Tests, res.Tests...)
		total.Properties = append(total.Properties, res.Properties...)
		total.TotalTests += res.TotalTests
		total.PassedTests += res.PassedTests
		total.FailedTests += res.FailedTests
		total.SkippedTests += res.SkippedTests
		total.VacuousSkips += res.VacuousSkips
		total.TotalDuration += res.TotalDuration
		total.Engine.Merge(res.Engine)
		total.NamedBatchFailures = append(total.NamedBatchFailures, res.NamedBatchFailures...)
		if res.TimedOut {
			total.TimedOut = true
			if rest := files[i+1:]; len(rest) > 0 {
				fmt.Fprintf(os.Stderr, "%s stopped at the timeout in %s; %d file(s) not run: %s\n",
					yellow("⚠"), file, len(rest), strings.Join(rest, ", "))
			}
			return
		}
	}
}

// runTestFile runs all tests in a single file. The result is nil if the file has
// no tests; the error is set if they could not be run at all.
func runTestFile(filename string, cfg ailangTesting.TestConfig) (*ailangTesting.SuiteResult, error) {
	source, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", filename, err)
	}

	lex := lexer.New(string(source), filename)
	p := parser.New(lex)
	file := p.ParseFile()
	if errs := p.Errors(); len(errs) > 0 {
		result := ailangTesting.NewSuiteResult(filename)
		fail := parseFailure(filename, errs)
		fail.Module = testFileModule(cfg, filename, file)
		result.AddTestResult(fail)
		return result, nil
	}

	// Deprecated names used anywhere in the file, test blocks included.
	printTestDeprecationWarnings(filename)

	result, err := ailangTesting.RunTestsFromFileWithConfig(filename, file, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to run tests in %s: %w", filename, err)
	}

	// Skip files with no tests
	if result.TotalTests == 0 {
		return nil, nil
	}

	return result, nil
}

// testFileModule resolves the canonical module identity for synthetic CLI test
// results (parse or runner setup failures) using the same rules as RunTestsFromFileWithConfig.
func testFileModule(cfg ailangTesting.TestConfig, filename string, file *ast.File) string {
	declared := ""
	if file != nil && file.Module != nil {
		declared = file.Module.Path
	}
	if cfg.WorkspaceRoot != "" {
		if id, err := ailangTesting.ResolveModuleIdentity(cfg.WorkspaceRoot, filename, declared); err == nil {
			return id
		}
	}
	if declared != "" {
		return declared
	}
	return filepath.ToSlash(filepath.Clean(filename))
}

// parseFailure is the failed test that stands for a file that does not parse. Its
// text is what `ailang check` prints for the file.
func parseFailure(filename string, errs []error) ailangTesting.TestResult {
	res := ailangTesting.TestResult{
		Name:     "parse",
		Status:   ailangTesting.StatusFail,
		Error:    (&loader.ParseErrors{Path: filename, Errs: errs}).Error(),
		Location: filename,
	}
	var perr *parser.ParserError
	if errors.As(errs[0], &perr) {
		res.Location = perr.Pos.String()
	}
	return res
}

// fileHasInlineTests reports whether a package source file contains inline
// tests: top-level `test "..." { ... }`, `property "..." { ... }`, or
// function-attached `tests [...]` / `properties [...]` blocks.
// Contract clauses (`requires`/`ensures`) are intentionally excluded here so
// `ailang test --package` does not unexpectedly run property generators on
// contract-only library modules that are verified with `ailang verify`.
func fileHasInlineTests(filename string) bool {
	source, err := os.ReadFile(filename)
	if err != nil {
		return false
	}
	lex := lexer.New(string(source), filename)
	p := parser.New(lex)
	file := p.ParseFile()
	if len(p.Errors()) > 0 || file == nil {
		return false
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.TestDecl, *ast.PropertyDecl:
			return true
		case *ast.FuncDecl:
			if len(d.Tests) > 0 {
				return true
			}
			for _, prop := range d.Properties {
				if prop != nil && prop.Kind == ast.PropertyKind {
					return true
				}
			}
		}
	}
	return false
}

// runPackageTests discovers and runs *_test.ail files and source modules with
// inline tests in a package directory. It reads ailang.toml for package metadata
// and runs discovered tests using the existing test framework.
func runPackageTests(dir string, formatStr string, colorEnabled bool, allowSkips bool, cfg ailangTesting.TestConfig) {
	// Load package manifest
	manifest, err := pkg.LoadManifest(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: Failed to load ailang.toml in %s: %v\n", red("Error"), dir, err)
		fmt.Fprintf(os.Stderr, "Hint: --package-dir requires an ailang.toml in the target directory.\n")
		os.Exit(1)
	}

	// Discover test files (*_test.ail)
	var testFiles []string
	var sourceFiles []string
	var debris []string
	err = filepath.Walk(dir, pkg.SkipVanished(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(p, ".ail") {
			return nil
		}
		if pkg.IsNamedTestBodyFile(filepath.Base(p)) {
			debris = append(debris, p)
			return nil
		}
		if strings.HasSuffix(p, "_test.ail") {
			testFiles = append(testFiles, p)
		} else {
			sourceFiles = append(sourceFiles, p)
		}
		return nil
	}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	warnNamedTestDebris(debris)

	// Also discover non-*_test.ail source modules that contain inline tests
	// (test "...", tests [...], property "...", properties [...]) (#959).
	var inlineTestFiles []string
	for _, sf := range sourceFiles {
		if fileHasInlineTests(sf) {
			inlineTestFiles = append(inlineTestFiles, sf)
		}
	}

	// Combine testFiles and inlineTestFiles without duplicates.
	filesToRun := make([]string, 0, len(testFiles)+len(inlineTestFiles))
	seen := make(map[string]bool, len(testFiles)+len(inlineTestFiles))
	for _, f := range testFiles {
		key := filepath.Clean(f)
		if !seen[key] {
			seen[key] = true
			filesToRun = append(filesToRun, f)
		}
	}
	for _, f := range inlineTestFiles {
		key := filepath.Clean(f)
		if !seen[key] {
			seen[key] = true
			filesToRun = append(filesToRun, f)
		}
	}

	// Print package info
	preambleWriter := os.Stdout
	if formatStr == "json" {
		preambleWriter = os.Stderr
	}
	fmt.Fprintf(preambleWriter, "%s Package %s\n", cyan("→"), bold(manifest.Package.Name))
	if len(inlineTestFiles) > 0 {
		fmt.Fprintf(preambleWriter, "  %s source modules (%s with inline tests), %s test files\n",
			cyan(fmt.Sprintf("%d", len(sourceFiles))),
			cyan(fmt.Sprintf("%d", len(inlineTestFiles))),
			cyan(fmt.Sprintf("%d", len(testFiles))))
	} else {
		fmt.Fprintf(preambleWriter, "  %s source modules, %s test files\n",
			cyan(fmt.Sprintf("%d", len(sourceFiles))),
			cyan(fmt.Sprintf("%d", len(testFiles))))
	}

	if len(filesToRun) == 0 {
		fmt.Printf("%s No *_test.ail files or inline tests found in package %s\n", yellow("⚠"), manifest.Package.Name)
		os.Exit(0)
	}

	fmt.Fprintln(preambleWriter)

	// Aggregate results across all test files
	aggregateResults := ailangTesting.NewSuiteResult(manifest.Package.Name)
	aggregateResults.SetSeedMetadata(cfg)

	runTestFiles(aggregateResults, filesToRun, cfg)
	reportTestEngine(aggregateResults, cfg)

	// Convert format string to OutputFormat
	var format ailangTesting.OutputFormat
	if formatStr == "json" {
		format = ailangTesting.FormatJSON
	} else {
		format = ailangTesting.FormatHuman
	}

	// Report results
	reporter := ailangTesting.NewReporter(format, os.Stdout, colorEnabled)
	if err := reporter.Report(aggregateResults); err != nil {
		fmt.Fprintf(os.Stderr, "%s: Failed to generate report: %v\n", red("Error"), err)
		os.Exit(1)
	}

	// Exit with appropriate code.
	// --allow-skips: treat an all-skipped suite as success (exit 0).
	succeeded := aggregateResults.Success() || (allowSkips && aggregateResults.SuccessAllowingSkips())
	absDir, absErr := filepath.Abs(dir)
	if absErr != nil {
		absDir = dir
	}
	if !checkUntestedSources(absDir, manifest) {
		succeeded = false
	}
	if !succeeded {
		os.Exit(1)
	}
}

// reportTestEngine names, on stderr, the engine that ran the tests: if the run
// asked for one by name, or if the evaluator had to run some of them, so that this
// is never silent. Stdout (including --json) does not depend on the engine.
//
// It also names every file whose tests could not share one compile
// (M-TEST-RUNNER-COMPILE-ONCE D1): those files fall back to one compile per
// test, which is correct but slow, and the slowdown must not be silent.
func reportTestEngine(res *ailangTesting.SuiteResult, cfg ailangTesting.TestConfig) {
	for _, f := range res.NamedBatchFailures {
		fmt.Fprintf(os.Stderr, "%s %s\n", yellow("→"), f.Notice())
	}
	if cfg.ReportEngine || res.Engine.OnEvaluator > 0 {
		fmt.Fprintf(os.Stderr, "%s %s\n", cyan("→"), res.Engine.Summary())
	}
}

// printTestHelp shows help for the test command.
func printTestHelp() {
	fmt.Println("Usage: ailang test [options] [path...]")
	fmt.Println()
	fmt.Println("Run tests in AILANG files.")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  --json             Machine-readable JSON output")
	fmt.Println("  --format <format>  Output format: human (default), json (legacy spelling of --json)")
	fmt.Println("  --no-color         Disable colored output")
	fmt.Println("  --package-dir <dir> Package mode: discover *_test.ail files and inline tests via ailang.toml")
	fmt.Println("  --package [dir]     Alias for --package-dir using optional positional [dir] (default: .)")
	fmt.Println("  --allow-skips      Exit 0 even if all tests were skipped (default: exit 1)")
	fmt.Println("  --seed N           Master seed for property generation (signed int64; replayable)")
	fmt.Println("  --random-seed      Read one master seed from crypto/rand and report it for replay")
	fmt.Println("  --max-recursion-depth N  Recursion limit for tests (default 10000, as ailang run)")
	fmt.Println("  --timeout D        Fail a test or property that runs longer than D (30s, 2m) and stop the run there (default: no limit)")
	fmt.Println("  --bytecode         Name the bytecode VM, the default engine, and report which engine ran the tests")
	fmt.Println("  --strict-bytecode  As --bytecode, but a test that the VM cannot run fails")
	fmt.Println("  --evaluator        Deprecated: run the tests on the evaluator instead. Outcomes and seeds are the same")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ailang test                    # Run all tests in current directory")
	fmt.Println("  ailang test file.ail           # Run tests in specific file")
	fmt.Println("  ailang test a.ail b.ail        # Run tests in several files (one summary)")
	fmt.Println("  ailang test --json .           # JSON output for CI")
	fmt.Println("  ailang test --package-dir .    # Run all *_test.ail and inline tests in package")
	fmt.Println("  ailang test --package-dir ../lib # Run tests in another package")
	fmt.Println("  ailang test --package .        # Accepted alias for --package-dir")
	fmt.Println()
	fmt.Println("Test Syntax:")
	fmt.Println("  test \"name\" { expression }                # Unit test (must evaluate to true)")
	fmt.Println("  property \"name\" { forall(x: int) => expr } # Property test, 100 generated cases")
	fmt.Println("  func f(x: int) -> int tests [(1, 2)] { ... } # Inline (input, expected) table")
}

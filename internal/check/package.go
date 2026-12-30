package check

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// FileStatus classifies the outcome of checking one package source file.
type FileStatus int

const (
	// FilePassed: the file compiled and every analysis was clean.
	FilePassed FileStatus = iota
	// FileReadError: the file could not be read.
	FileReadError
	// FileTimeout: pipeline.Run did not finish within PackageOptions.Timeout.
	FileTimeout
	// FileCompileError: pipeline.Run returned an error or reported errors.
	FileCompileError
	// FileInterrefError: the M-PKG-INTERREF unresolved-reference analysis failed.
	FileInterrefError
	// FileStrictFallback: the STRICT_FALLBACK_001 publish-boundary check failed.
	FileStrictFallback
)

// FileResult is the outcome of checking one source file of a package.
type FileResult struct {
	// Path is the absolute file path; Rel is relative to the package dir
	// (falls back to Path when no relative form exists).
	Path   string
	Rel    string
	Status FileStatus
	// Errors are the messages appended to the package error list for this
	// file, already prefixed with the file (Rel or Path) as the CLI prints them.
	Errors []string
	// Cause is the structured error behind Errors[0] when pipeline.Run
	// failed (a parse error keeps its PAR_ code and position for --json).
	Cause error
}

// PackageOptions configures CheckPackageFiles.
type PackageOptions struct {
	StrictSyntax bool
	DebugCompile bool
	// Timeout bounds each file's pipeline.Run; zero means unbounded.
	Timeout time.Duration
	// TimeoutLabel is the spelling used in the "timed out after %s" message;
	// defaults to Timeout.String().
	TimeoutLabel string
	// OnFile, when set, is called after each file is checked, in sorted
	// path order — the CLI's per-file progress line.
	OnFile func(FileResult)
	// OnInterface lets package checks inspect exports without a second compile.
	OnInterface func(path string, module *iface.Iface)
}

// PackageReport is the outcome of CheckPackageFiles.
type PackageReport struct {
	Passed int
	Failed int
	// Errors lists every failure message in file order.
	Errors []string
	// Warnings lists manifest/export drift: exported modules that did not
	// compile, and compiled modules missing from [exports].modules.
	Warnings []string
	// CompileWarnings are the pipeline's coded, non-blocking warnings
	// (TC_DEPRECATED_001, TC_MATCH_005, ...), once each: every file is
	// compiled separately, so a warning in a module several files import
	// would otherwise repeat. They used to be dropped in package mode, so
	// `check --package` hid every deprecation from a package author.
	CompileWarnings []elaborate.Warning
	Files           []FileResult
	// ErrorCauses maps an index of Errors to the structured error behind it,
	// when there is one (FileResult.Cause).
	ErrorCauses map[int]error
}

// CheckPackageFiles checks every source file of an AILANG package through the
// pipeline (which auto-routes files with imports through module resolution),
// runs the package-boundary analyses on each, and validates the manifest's
// exports against what compiled. sourceFiles are checked in sorted order.
func CheckPackageFiles(absDir string, manifest *pkg.PackageManifest, sourceFiles []string, opts PackageOptions) PackageReport {
	sort.Strings(sourceFiles)

	timeoutLabel := opts.TimeoutLabel
	if timeoutLabel == "" && opts.Timeout > 0 {
		timeoutLabel = opts.Timeout.String()
	}

	var report PackageReport
	compiledModules := make(map[string]bool)
	seenWarning := make(map[string]bool)
	keepWarnings := func(ws []elaborate.Warning) {
		for _, w := range ws {
			if w == nil {
				continue
			}
			key := w.String()
			if seenWarning[key] {
				continue
			}
			seenWarning[key] = true
			report.CompileWarnings = append(report.CompileWarnings, w)
		}
	}

	record := func(fr FileResult) {
		report.Files = append(report.Files, fr)
		if fr.Cause != nil && len(fr.Errors) > 0 {
			if report.ErrorCauses == nil {
				report.ErrorCauses = map[int]error{}
			}
			report.ErrorCauses[len(report.Errors)] = fr.Cause
		}
		report.Errors = append(report.Errors, fr.Errors...)
		if fr.Status == FilePassed {
			report.Passed++
		} else {
			report.Failed++
		}
		if opts.OnFile != nil {
			opts.OnFile(fr)
		}
	}

	for _, file := range sourceFiles {
		rel, _ := filepath.Rel(absDir, file)
		if rel == "" {
			rel = file
		}
		fr := FileResult{Path: file, Rel: rel}

		content, err := os.ReadFile(file)
		if err != nil {
			fr.Status = FileReadError
			fr.Errors = []string{fmt.Sprintf("%s: cannot read: %v", file, err)}
			record(fr)
			continue
		}

		cfg := pipeline.Config{
			DryLink:          true,
			StrictSyntaxMode: opts.StrictSyntax,
			RelaxModules:     true,   // Package mode: MOD010 relaxed (manifest validates module names)
			PackageDir:       absDir, // and the manifest-sanctioned layout is not even a relaxed mismatch
			DebugCompile:     opts.DebugCompile,
		}
		src := pipeline.Source{
			Code:     string(content),
			Filename: file,
			IsREPL:   false,
		}

		var result pipeline.Result
		var checkErr error

		if opts.Timeout > 0 {
			done := make(chan struct{})
			go func() {
				result, checkErr = pipeline.Run(cfg, src)
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(opts.Timeout):
				fr.Status = FileTimeout
				fr.Errors = []string{fmt.Sprintf("%s: timed out after %s", file, timeoutLabel)}
				record(fr)
				continue
			}
		} else {
			result, checkErr = pipeline.Run(cfg, src)
		}

		if checkErr != nil {
			fr.Status = FileCompileError
			fr.Errors = []string{fmt.Sprintf("%s: %v", rel, checkErr)}
			fr.Cause = checkErr
			record(fr)
			continue
		}

		keepWarnings(result.Warnings)

		if len(result.Errors) > 0 {
			fr.Status = FileCompileError
			for _, e := range result.Errors {
				fr.Errors = append(fr.Errors, fmt.Sprintf("%s: %v", rel, e))
			}
			record(fr)
			continue
		}

		// M-PKG-INTERREF: Check that module-level function references resolve.
		// The pipeline type-checks successfully, but the resolver evaluates Let
		// bindings sequentially. If function B references function A via core.Var,
		// A must be defined in an earlier Let/LetRec. Catch violations here so
		// check --package doesn't give false confidence.
		if interrefWarns := InterFunctionRefs(result); len(interrefWarns) > 0 {
			fr.Status = FileInterrefError
			for _, w := range interrefWarns {
				fr.Errors = append(fr.Errors, fmt.Sprintf("%s: %s", rel, w))
			}
			record(fr)
			continue
		}

		// M-CHECK-STRICT-FALLBACKS: at the publish boundary an empty/default
		// `Ok(...)` in a Result-returning function is a HARD ERROR (exit 1) —
		// fail loudly, don't nag. The same finding is a non-blocking warning in
		// plain `ailang check`. Suppress per-function with @allow_empty_ok.
		pkgName := ""
		if manifest != nil {
			pkgName = manifest.Package.Name
		}
		if sfErrs := StrictFallbacksForPackage(result, pkgName); len(sfErrs) > 0 {
			fr.Status = FileStrictFallback
			for _, e := range sfErrs {
				fr.Errors = append(fr.Errors, fmt.Sprintf("%s: %s", rel, e))
			}
			record(fr)
			continue
		}

		fr.Status = FilePassed
		if opts.OnInterface != nil {
			opts.OnInterface(file, result.Interface)
		}
		record(fr)

		// Track compiled module for export validation
		modPath := ModulePathFromFile(file)
		if modPath != "" {
			compiledModules[modPath] = true
		}
	}

	// Validate exports: check that each exported module compiled successfully
	for _, exportedMod := range manifest.Exports.Modules {
		if !compiledModules[exportedMod] {
			report.Warnings = append(report.Warnings, fmt.Sprintf("exported module %q not found or failed to compile", exportedMod))
		}
	}

	// Report warnings for modules compiled but not in exports
	for mod := range compiledModules {
		found := false
		for _, exp := range manifest.Exports.Modules {
			if mod == exp {
				found = true
				break
			}
		}
		if !found {
			report.Warnings = append(report.Warnings, fmt.Sprintf("module %q compiled but not listed in [exports].modules", mod))
		}
	}

	return report
}

// DiscoverPackageSources finds all .ail files in a package directory and
// separates them into source files (with module declarations) and orphan files
// (without module declarations). Returns (sourceFiles, orphanFiles, error).
func DiscoverPackageSources(dir string) ([]string, []string, error) {
	var sourceFiles, orphanFiles []string

	walkErr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		// Skip hidden directories and common non-source dirs — below the
		// package root only. The root is what was asked for: a package that
		// lives in a hidden directory (~/.ailang/cache/…, a checkpoint's
		// .tmp-* staging dir) was otherwise skipped whole and "passed" with
		// nothing checked.
		if info.IsDir() {
			if filepath.Clean(path) == filepath.Clean(dir) {
				return nil
			}
			base := filepath.Base(path)
			if strings.HasPrefix(base, ".") || base == "node_modules" || base == "_vendor" || pkg.IsNestedPackageRoot(path, dir) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".ail") {
			return nil
		}
		// A leftover `ailang test` body copy (#1502) duplicates a test module;
		// it is not package source (pkg quality reports it as PUB024).
		if pkg.IsNamedTestBodyFile(info.Name()) {
			return nil
		}

		// Check if file has a module declaration
		content, err := os.ReadFile(path)
		if err != nil {
			return nil // skip unreadable files
		}

		if HasModuleDeclaration(string(content)) {
			sourceFiles = append(sourceFiles, path)
		} else {
			orphanFiles = append(orphanFiles, path)
		}
		return nil
	})

	return sourceFiles, orphanFiles, walkErr
}

// HasModuleDeclaration checks if AILANG source code contains a module declaration.
func HasModuleDeclaration(code string) bool {
	for _, line := range strings.Split(code, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "module ") {
			return true
		}
	}
	return false
}

// ModulePathFromFile extracts the module path from a source file by reading
// its module declaration. Returns empty string if no module declaration found.
func ModulePathFromFile(file string) string {
	content, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "module ") {
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				return parts[1]
			}
		}
	}
	return ""
}

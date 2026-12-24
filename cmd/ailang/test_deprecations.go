package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/pipeline"
)

// testDeprecationWarnings returns the TC_DEPRECATED_001 warnings of a test
// file, from one check-mode compile of the file as written.
//
// `ailang test` compiles named test bodies through synthesized temp modules,
// so positions from those compiles point into the temp files, and the
// pipeline warnings they produce were never printed. A deprecated name used
// only in a test block (the common case downstream) gave no notice before
// alias removal turned it into IMP010. This compile is served by the compile
// cache on a warm run. A file that does not compile here reports nothing; the
// test run itself reports the error.
func testDeprecationWarnings(filename string) []elaborate.Warning {
	content, err := os.ReadFile(filename)
	if err != nil {
		return nil
	}
	// TransientRoot: no MOD010 note for the root (the test run never printed
	// one, and this compile must add nothing but the deprecations) and no
	// cache entry for it; its imports are still served from the cache.
	res, err := pipeline.Run(pipeline.Config{DryLink: true, RelaxModules: true, TransientRoot: true},
		pipeline.Source{Code: string(content), Filename: filename})
	if err != nil {
		return nil
	}
	var out []elaborate.Warning
	for _, w := range res.Warnings {
		switch w.(type) {
		case *pipeline.DeprecatedUseWarning, *pipeline.StrictFallbackWarning:
			out = append(out, w)
		}
	}
	return out
}

// printedTestDeprecations de-duplicates across one `ailang test` run: a module
// imported by several test files is compiled once per file, and its warnings
// would otherwise print once per importer, under both a relative and an
// absolute spelling of its path.
var printedTestDeprecations = map[string]bool{}

// printTestDeprecationWarnings writes a test file's authoring warnings
// (TC_DEPRECATED_001, STRICT_FALLBACK_001) to stderr, so stdout (human or
// --json results) is unchanged. Each site is printed once per run, with its
// path relative to the working directory when it lies under it.
func printTestDeprecationWarnings(filename string) {
	emitTestCompileWarnings(testDeprecationWarnings(filename))
}

func emitTestCompileWarnings(warnings []elaborate.Warning) {
	cwd, _ := os.Getwd()
	if cwd != "" {
		if c, err := filepath.EvalSymlinks(cwd); err == nil {
			cwd = c
		}
	}
	relOrAbs := func(p string) (abs, display string) {
		abs = p
		if a, err := filepath.Abs(abs); err == nil {
			abs = a
		}
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			abs = r
		}
		display = abs
		if cwd != "" {
			if rel, err := filepath.Rel(cwd, abs); err == nil && !strings.HasPrefix(rel, "..") {
				display = rel
			}
		}
		return abs, display
	}
	for _, w := range warnings {
		switch tw := w.(type) {
		case *pipeline.DeprecatedUseWarning:
			cp := *tw
			abs, display := relOrAbs(cp.Location.File)
			key := fmt.Sprintf("%s|%d|%d|%s|%s.%s|%v", abs, cp.Location.Line, cp.Location.Column, cp.Code(), cp.Module, cp.Name, cp.UnusedImport)
			if printedTestDeprecations[key] {
				continue
			}
			printedTestDeprecations[key] = true
			cp.Location.File = display
			fmt.Fprintf(os.Stderr, "%s\n", yellow(cp.String()))
		case *pipeline.StrictFallbackWarning:
			cp := *tw
			abs, display := relOrAbs(cp.Location.File)
			key := fmt.Sprintf("%s|%d|%d|%s|%s", abs, cp.Location.Line, cp.Location.Column, cp.Code(), cp.Kind)
			if printedTestDeprecations[key] {
				continue
			}
			printedTestDeprecations[key] = true
			cp.Location.File = display
			fmt.Fprintf(os.Stderr, "%s\n", yellow(cp.String()))
		}
	}
}

package testing

import (
	"github.com/sunholo-data/ailang/internal/strutil"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// A module that does not compile cannot run any of its tests: every inline
// row, named test and property compiles the module first. Reporting that as
// one failure per test ("failed to extract function binding: …", six times
// for six tests) buried the one error that mattered, and since #2248 a
// contract type error (TC_CONTRACT_001) is such a module error. So it is
// reported once, as itself, in place of every test: when the shared compile
// (named_batch.go) failed at a position in the module's own source, or in a
// dependency's, and not in a function for a test.
//
// Module-less files are left alone.

// moduleErrorOutsideEntries reports whether a batch compile error points only
// into the stripped module (lines 1..baseLines of the batched source) or into
// a dependency's file, never into an appended test entry: then the module or
// one of its imports, not a test, fails to compile.
func moduleErrorOutsideEntries(msg string, baseLines int) bool {
	matches := batchTempPos.Get().FindAllStringSubmatch(msg, -1)
	for _, m := range matches {
		line, err := strconv.Atoi(m[1])
		if err != nil || line < 1 || line > baseLines {
			return false
		}
	}
	if len(matches) > 0 {
		return true
	}
	// The functions for tests import nothing.
	if strings.Contains(msg, "module loading error: ") {
		return true
	}
	// No position in the batched file: a dependency's error names its own
	// file. An entry's effect error carries no position at all.
	return anySourcePos.Get().MatchString(msg)
}

// anySourcePos matches a "file.ail:line" position anywhere in a message.
var anySourcePos = strutil.NewLazyRegexp(`\.ail:\d+`)

// moduleCompileFailure returns the module's own compile error (positions in
// the user's file), or "" when it compiles or this check does not apply.
func (e *Executor) moduleCompileFailure() string {
	if e.sourceFile == nil || e.sourceFile.Module == nil {
		return ""
	}
	return strings.TrimPrefix(e.batchModuleError, "pipeline error: ")
}

// moduleCompileResult is the single failure that stands for every test of a
// module that does not compile.
func moduleCompileResult(file *ast.File, modulePath, msg string) TestResult {
	return TestResult{
		Name:     "module " + file.Module.Path + " does not compile",
		Status:   StatusFail,
		Error:    "no test ran: " + msg,
		Location: modulePath,
	}
}

package pipeline

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
)

// CodeCallbackRow (TC_CALLBACK_ROW_001): the effect checker cannot determine
// what a callback hand-off costs, so it rejects the program instead of
// guessing (#2324, #2314). Two shapes reach it:
//
//   - a call whose published effect row ends in an effect variable that no
//     parameter or signature of the enclosing function binds — typically a
//     function literal written with an effect variable (`! {e}`) handed to a
//     function that calls it (#2324);
//   - an argument that carries functions in data (a record, list, tuple or
//     option of closures) whose effect rows cannot be combined into one row
//     (#2314).
//
// Both used to surface as "internal invariant" errors. Closing such a row to
// {} was tried (PR #2536) and hid effects in two review rounds: whether the
// row is really unconstrained is not decidable from today's types. These
// programs stay rejected — a false rejection — until arrows carry their
// parameter tails in their latent row, as #2542 did for contract tails. Every fix the
// messages suggest is checked by TestCallbackRowSuggestedFixesCheck.
const CodeCallbackRow = "TC_CALLBACK_ROW_001"

const (
	callRowFix = "give the literal a closed effect row (`! {}`, or the effects it performs such as `! {IO}`), " +
		"or leave its effects unannotated"
	callbackRowFix = "write the effect row on the function types the value holds, for example `[float -> float ! {}]` " +
		"instead of `[float -> float]` in the type declaration, or the effects they perform such as `! {IO}` " +
		"(and declare those effects on the functions that call them)"
)

// undeterminedCallRow is the diagnostic for a call whose effect row ends in an
// effect variable nothing in scope binds.
func undeterminedCallRow(app *core.App) error {
	return callbackRowReport(app, fmt.Sprintf("cannot determine the effects of the call at %s: the called function's "+
		"effect row ends in an effect variable that no parameter or signature here binds, typically a function "+
		"literal written with an effect variable (`func(x: int) -> int ! {e} { ... }`) handed to a function that "+
		"calls it", app.Span()), callRowFix)
}

// undeterminedCallbackRow is the diagnostic for an argument whose nested
// functions' effect rows cannot be combined into one row.
func undeterminedCallbackRow(app *core.App, arg int) error {
	return callbackRowReport(app, fmt.Sprintf("cannot determine the effects of argument %d of the call at %s: it "+
		"carries functions (in a record, list, tuple or option) whose effect rows cannot be combined into one",
		arg+1, app.Span()), callbackRowFix)
}

func callbackRowReport(app *core.App, message, fix string) error {
	pos := app.Span()
	return ailerrors.WrapReport(&ailerrors.Report{
		Schema:  "ailang.error/v1",
		Code:    CodeCallbackRow,
		Phase:   "typecheck",
		Message: message + ". Fix: " + fix,
		Span:    &ast.Span{Start: pos, End: pos},
		Fix:     &ailerrors.Fix{Suggestion: fix},
	})
}

// prefixCallbackRowError preserves a TC_CALLBACK_ROW_001 report's code, span,
// and fix while prepending context (function, contract clause, or test body)
// to its message so text and --json output carry the same attribution.
func prefixCallbackRowError(prefix string, data map[string]any, err error) error {
	if rep, ok := ailerrors.AsReport(err); ok && rep.Code == CodeCallbackRow {
		named := *rep
		named.Message = prefix + rep.Message
		named.Data = data
		return ailerrors.WrapReport(&named)
	}
	return nil
}

// functionError attributes a collector failure to the function being checked.
// A TC_CALLBACK_ROW_001 report keeps its code and span, with the function
// named in its message (`function main: cannot determine …`).
func functionError(name string, err error) error {
	if prefixed := prefixCallbackRowError("function "+name+": ", map[string]any{"function": name}, err); prefixed != nil {
		return prefixed
	}
	return fmt.Errorf("function %s: %w", name, err)
}

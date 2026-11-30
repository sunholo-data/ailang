package testing

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// body_hygiene.go: what the harness must do because it prints a named test
// body back to source and re-parses it (PrintAILANGSource).
//
// Re-parsing drops every ResolveAsBuiltin marker except the ones the parser
// itself sets — the interpolation desugar's show(). So:
//
//   - an interpolation is printed AS an interpolation (printInterpolation),
//     never as `show(x)`, which a local `show` binder would capture;
//   - a nested check's `unreachable` has no such spelling, so a body that
//     binds `unreachable` is refused (reservedBinderError) rather than run
//     with the capture;
//   - a nested check that halts is a test FAILURE on either engine, not a VM
//     fallback (nestedCheckFailure).

// escapeStringContent escapes s for use between the quotes of a string
// literal (or as interpolation text): the inverse of the lexer's escapes.
func escapeStringContent(s string) string {
	var buf strings.Builder
	for _, ch := range s {
		switch ch {
		case '\\':
			buf.WriteString(`\\`)
		case '"':
			buf.WriteString(`\"`)
		case '$':
			// A literal "${" would re-lex as an interpolation; `\$` is the
			// lexer's escape for a plain dollar sign.
			buf.WriteString(`\$`)
		case '\n':
			buf.WriteString(`\n`)
		case '\t':
			buf.WriteString(`\t`)
		case '\r':
			buf.WriteString(`\r`)
		default:
			buf.WriteRune(ch)
		}
	}
	return buf.String()
}

// printInterpolation prints parts (from ast.InterpolationParts) as one "..."
// literal, so the re-parse synthesizes the same marked show() calls. A hole
// the lexer's own hole scanner would not read back (a brace or quote in a
// string two holes deep) is a printer error — a loud parse failure — not a
// fallback to the capturable call form.
func printInterpolation(parts []ast.Expr) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, part := range parts {
		if lit, isLit := part.(*ast.Literal); isLit {
			b.WriteString(escapeStringContent(lit.Value.(string)))
			continue
		}
		hole := PrintAILANGSource(part.(*ast.FuncCall).Args[0])
		if !lexer.InterpolationHoleRoundTrips(hole) {
			return fmt.Sprintf("<printer-error: interpolation hole %q cannot be re-read by the lexer>", hole)
		}
		b.WriteString("${" + hole + "}")
	}
	b.WriteByte('"')
	return b.String()
}

// reservedBinderError refuses a test body whose `unreachable` binder would
// capture a nested check once the body is re-parsed (ast.ReservedBinderInTestBody).
func reservedBinderError(body []ast.Expr) error {
	if pos, bad := ast.ReservedBinderInTestBody(body); bad {
		return errors.New(ast.ReservedBinderMessage(pos))
	}
	return nil
}

// nestedCheckFailure returns the test failure for err when err is a nested
// check halting (#614), and nil for any other error. The check's own message
// already names the condition and its source position, so it is the whole
// report; the RT010 wrapping would only add noise. Both engines produce it,
// so a VM run that halts here RAN on the VM — it is not a fallback.
func nestedCheckFailure(err error) error {
	var u *ailerrors.UnreachableError
	if errors.As(err, &u) && strings.HasPrefix(u.Msg, ast.NestedCheckFailurePrefix) {
		return errors.New(u.Msg)
	}
	return nil
}

package testing

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// body_hygiene.go: what the harness must do because it prints a named test
// body back to source and re-parses it (PrintAILANGSource).
//
// Re-parsing drops every ResolveAsBuiltin marker except the ones the parser
// itself sets — the interpolation desugar's show() and concat_String joins.
// So:
//
//   - an interpolation is printed AS an interpolation (printInterpolation), so
//     a local `show` / `concat_String` binder cannot capture it. The one shape
//     the lexer cannot read back (a brace or quote spelled as an escape two
//     holes deep) is printed in call form, which is safe exactly when the body
//     binds neither name — and refused with one clear error when it does
//     (bodyHygieneError);
//   - a nested check's `unreachable` has no such spelling, so a body with
//     nested checks that binds `unreachable` is refused (bodyHygieneError);
//   - a nested check that halts is a test FAILURE on either engine, not a VM
//     fallback (nestedCheckFailure).

// interpolationBuiltins are the names the interpolation desugar calls.
var interpolationBuiltins = []string{"show", "concat_String"}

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
// literal, so the re-parse synthesizes the same marked calls. When a hole is
// one the lexer's own hole scanner would not read back, it prints the
// desugared call form instead; bodyHygieneError has already refused any body
// in which that form could be captured.
func printInterpolation(parts []ast.Expr) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, part := range parts {
		if lit, isLit := part.(*ast.Literal); isLit {
			b.WriteString(escapeStringContent(lit.Value.(string)))
			continue
		}
		hole, ok := printHole(part)
		if !ok {
			return printInterpolationCalls(parts)
		}
		b.WriteString("${" + hole + "}")
	}
	b.WriteByte('"')
	return b.String()
}

// printHole prints a synthesized show()'s argument as hole text, reporting
// whether the lexer reads that text back as written.
func printHole(part ast.Expr) (string, bool) {
	hole := PrintAILANGSource(part.(*ast.FuncCall).Args[0])
	return hole, lexer.InterpolationHoleRoundTrips(hole)
}

// printInterpolationCalls prints parts in the desugared call form:
// `concat_String(concat_String(a, show(x)), b)`.
func printInterpolationCalls(parts []ast.Expr) string {
	piece := func(p ast.Expr) string {
		if lit, isLit := p.(*ast.Literal); isLit {
			return PrintAILANGSource(lit)
		}
		return "show(" + PrintAILANGSource(p.(*ast.FuncCall).Args[0]) + ")"
	}
	out := piece(parts[0])
	for _, p := range parts[1:] {
		out = "concat_String(" + out + ", " + piece(p) + ")"
	}
	return out
}

// bodyHygieneError refuses a named test body the harness cannot print
// without a capture (see the file comment). folded is the body after
// FoldTestBody, which is what is printed.
func bodyHygieneError(body []ast.Expr, folded ast.Expr) error {
	if pos, bad := ast.ReservedBinderInTestBody(body); bad {
		return errors.New(ast.ReservedBinderMessage(pos))
	}
	bound := ast.TestBodyBinders(body, interpolationBuiltins...)
	if len(bound) == 0 || folded == nil {
		return nil
	}
	var unreadable string
	var at ast.Pos
	ast.TestBodyInspect([]ast.Expr{folded}, func(e ast.Expr) {
		call, isCall := e.(*ast.FuncCall)
		if !isCall || unreadable != "" {
			return
		}
		parts, ok := ast.InterpolationParts(call)
		if !ok {
			return
		}
		for _, p := range parts {
			if _, isLit := p.(*ast.Literal); isLit {
				continue
			}
			if hole, ok := printHole(p); !ok {
				unreadable, at = hole, p.Position()
				return
			}
		}
	})
	if unreadable == "" {
		return nil
	}
	names := make([]string, 0, len(bound))
	for n := range bound {
		names = append(names, fmt.Sprintf("`%s` (bound at %s)", n, bound[n]))
	}
	sort.Strings(names)
	return fmt.Errorf("the test harness cannot run this body: the interpolation hole `%s` (at %s) holds a brace or "+
		"quote spelled as an escape inside a string two holes deep, which can only be re-spelled as a call to the "+
		"builtin `show`/`concat_String`, and this body binds %s, which would capture that call. "+
		"Rename the binding, or bind the inner string with `let`", unreadable, at, strings.Join(names, " and "))
}

// nestedCheckFailure returns the test failure for err when err is the halt of
// one of this body's own nested checks (messages, from
// ast.NestedCheckMessages), and nil for any other error — including a user's
// own `unreachable(...)` whose text merely looks like one. The check's own
// message already names the condition and its source position, so it is the
// whole report; the RT010 wrapping would only add noise. Both engines produce
// it, so a VM run that halts here RAN on the VM — it is not a fallback.
func nestedCheckFailure(err error, messages []string) error {
	var u *ailerrors.UnreachableError
	if !errors.As(err, &u) {
		return nil
	}
	for _, m := range messages {
		if u.Msg == m {
			return errors.New(u.Msg)
		}
	}
	return nil
}

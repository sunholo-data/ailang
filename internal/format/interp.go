package format

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// interp.go reconstructs the string-interpolation spelling of a desugared
// interpolation.
//
// # WHY THIS EXISTS
//
// `"a ${x} b"` is desugared by parseInterpolatedString (parser_literals.go) into
// a left-associative chain of concat_String calls whose holes are wrapped in
// show(). Nothing in the AST records that the source was an interpolation, so
// without re-sugaring the formatter answers a model's
//
//	println("${name} is ${show(age)}")
//
// with
//
//	println(concat_String(concat_String(show(name), " is "), show(show(age))))
//
// `ailang prompt` — the canonical teaching text handed to every eval model —
// uses `"${x}"` in nearly every example and never teaches concat_String chains.
// So fmt was telling models their correct code was non-canonical, on every
// single write. Measured 2026-07-30 on arms differing only by the fmt extension:
// +62% output tokens, median +2,693, 18/23 pairs, Wilcoxon p=0.0112. A model
// wrote, in its own context, "the file type-checks but the formatter wants
// canonical style", switched dialect, and broke working code.
//
// No type-check can catch that: both spellings parse and mean the same thing.
// See TestFmtDoesNotDriftFromTeachingPrompt for the dialect gate.
//
// # WHY RE-SUGARING IS NOT OPTIONAL (#2144)
//
// The show() the desugar wraps around each hole carries ResolveAsBuiltin, and
// `"${...}"` is the ONLY source spelling that produces it: a hand-written
// `show(e)` parses without the marker. So once the AST holds a synthesized show,
// printing it as a call is not a "less canonical but correct" fallback — it is a
// different program, and the round-trip check rejects it ("AST changed").
//
// An earlier version treated re-sugaring as best-effort and fell back to call
// form whenever a hole's text contained a newline (any `match`), `${` (nested
// interpolation) or `--`, or when the interpolation was a lone hole (`"${x}"`
// desugars to a bare show(x) with no concat at all). Every one of those
// fallbacks dropped the marker, so `ailang fmt` refused programs that check and
// run. The rule now is: every synthesized show is printed as an interpolation,
// and a hole whose text the lexer would not read back is a formatter error —
// never a silent respelling.
//
// The structural guards below still decide WHICH concat_String chains are
// interpolations. A chain they reject is printed in call form, and any
// synthesized show inside it is still printed as a (lone-hole) interpolation by
// funcCall, so the marker survives either way.

// isSynthesizedShow reports whether e is a show() wrapper that
// parseInterpolatedString synthesized for a hole — as opposed to a show() the
// user wrote, which must stay a call (see TestHandWrittenShowIsNeverResugared).
func isSynthesizedShow(e ast.Expr) (*ast.FuncCall, bool) {
	call, isCall := e.(*ast.FuncCall)
	if !isCall {
		return nil, false
	}
	id, isID := call.Func.(*ast.Identifier)
	if !isID || id.Name != "show" || len(call.Args) != 1 {
		return nil, false
	}
	// ResolveAsBuiltin is set only by parseInterpolatedString (and by the JSON
	// deriver, which never reaches the formatter), so it answers exactly the
	// question "did this show come from a "${...}" literal?".
	//
	// Without this check, a hand-written `concat_String("a", show(n))` is
	// reprinted as `"a${n}"` — which today means the same thing, but stops
	// meaning the same thing the moment a module-local `show` can win over the
	// builtin: the chain would call the user's function and the interpolation
	// would not. A formatter must never be the thing that changes which function
	// a program calls.
	if !id.ResolveAsBuiltin {
		return nil, false
	}
	return call, true
}

// interpolationParts returns the parts of n in source order — decoded text
// literals and synthesized show() holes — when n is something a "..." literal
// with at least one `${...}` desugars to, and ok=false otherwise.
//
// A lone synthesized show is the degenerate `"${x}"` case: the parser elides
// empty text parts, so a string that is entirely one hole produces show(x) with
// no concat_String around it.
func interpolationParts(n *ast.FuncCall) ([]ast.Expr, bool) {
	if _, ok := isSynthesizedShow(n); ok {
		return []ast.Expr{n}, true
	}
	parts, ok := flattenConcatChain(n)
	if !ok {
		return nil, false
	}

	sawHole := false
	prevWasText := false
	for _, part := range parts {
		if lit, isLit := part.(*ast.Literal); isLit && lit.Kind == ast.StringLit {
			s, isStr := lit.Value.(string)
			if !isStr {
				return nil, false
			}
			// The parser ELIDES empty string parts, so an empty literal here was
			// hand-written; re-emitting it as interpolation text would drop it.
			if s == "" {
				return nil, false
			}
			// Two adjacent literals came from a hand-written
			// concat_String("a", "b"), not from an interpolation. As text they
			// would fuse into a single "ab" part and re-parse to a different tree.
			if prevWasText {
				return nil, false
			}
			prevWasText = true
			continue
		}
		// The only other shape an interpolation produces is a synthesized hole.
		// A bare non-show operand means the chain was hand-written (concat_String
		// takes strings directly, with no show wrapper) and must be left alone.
		if _, isHole := isSynthesizedShow(part); !isHole {
			return nil, false
		}
		sawHole = true
		prevWasText = false
	}

	// A chain of pure literals is a hand-written concat_String, not an
	// interpolation: `concat_String("a", "b")` must not become `"ab"`.
	if !sawHole {
		return nil, false
	}
	return parts, true
}

// flattenConcatChain returns the operands of a concat_String chain in source
// order, reporting ok=false if n is not such a chain.
//
// It descends the LEFT spine only. The parser folds interpolation segments
// left-associatively, so a right-nested `concat_String(a, concat_String(b, c))`
// is necessarily hand-written; flattening it and re-emitting the flat form would
// silently re-associate the tree and break round-trip.
func flattenConcatChain(n *ast.FuncCall) ([]ast.Expr, bool) {
	if !isConcatString(n) {
		return nil, false
	}
	var parts []ast.Expr
	if inner, ok := n.Args[0].(*ast.FuncCall); ok && isConcatString(inner) {
		sub, subOK := flattenConcatChain(inner)
		if !subOK {
			return nil, false
		}
		parts = append(parts, sub...)
	} else {
		parts = append(parts, n.Args[0])
	}
	return append(parts, n.Args[1]), true
}

func isConcatString(n *ast.FuncCall) bool {
	id, ok := n.Func.(*ast.Identifier)
	return ok && id.Name == "concat_String" && len(n.Args) == 2
}

// interpolation prints parts (from interpolationParts) as one "..." literal.
//
// Holes are printed IN PLACE by the ordinary expression printer, so a hole may
// span lines (a `match` always does) and may itself contain string literals and
// nested interpolations: the hole lexer (lexer.readInterpolationExpr) is brace-
// and string-aware and has no restriction on newlines. What it cannot read back
// is decided by the lexer itself — lexer.InterpolationHoleRoundTrips runs the
// very scanner that will re-read the output — so the formatter never guesses at
// the lexer's grammar. The one known unrepresentable shape is a `}` in a string
// literal two holes deep (`"${f("a${g("}")}")}"`): the scanner copies the
// nested string only up to the innermost literal's opening quote, so that `}`
// closes the outer hole. The source can only reach it through an escape
// (`\x7d`), which the printer canonicalizes to a bare `}`; it is refused here
// (TestUnspellableHoleIsAnErrorNotARespelling) rather than mis-printed.
func (p *printer) interpolation(parts []ast.Expr) error {
	p.w.write(`"`)
	for _, part := range parts {
		if lit, isLit := part.(*ast.Literal); isLit {
			// interpolationParts admits only string literals with string values.
			p.w.write(escapeInterpText(lit.Value.(string)))
			continue
		}
		hole := part.(*ast.FuncCall).Args[0]
		p.w.write("${")
		start := p.w.buf.Len()
		if err := p.expr(hole, precLowest); err != nil {
			return err
		}
		if text := p.w.buf.String()[start:]; !lexer.InterpolationHoleRoundTrips(text) {
			return fmt.Errorf("cannot print interpolation hole %q at %s: the lexer would not read it back as written",
				text, hole.Position())
		}
		p.w.write("}")
	}
	p.w.write(`"`)
	return nil
}

// escapeInterpText escapes a decoded string segment for use as interpolation
// text.
//
// It reuses escapeString — the single canonical escaping routine (literal.go) —
// and strips its surrounding quotes, so interpolation text and plain string
// literals can never disagree about how a byte is spelled. That is what makes
// this total: escapeString already emits `\"` for a quote, `\n` for a newline
// and `\${` for a literal interpolation marker, and a bare `{` or `}` in a text
// segment is ordinary text to the lexer.
func escapeInterpText(s string) string {
	esc := escapeString(s)
	// escapeString always brackets its result in ASCII double quotes.
	return esc[1 : len(esc)-1]
}

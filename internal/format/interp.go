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
// The structural decision — WHICH concat_String chains are interpolations, and
// which show() calls the desugar synthesized — is ast.InterpolationParts,
// shared with the test harness's source printer, which needs the same
// spelling for the same reason. A chain it rejects is printed in call form,
// and any synthesized show inside it is still printed as a (lone-hole)
// interpolation by funcCall, so the marker survives either way.

// interpolation prints parts (from ast.InterpolationParts) as one "..." literal.
//
// Holes are printed IN PLACE by the ordinary expression printer, so a hole may
// span lines (a `match` always does) and may itself contain string literals and
// nested interpolations: the hole lexer (lexer.readInterpolationExpr) is brace-
// and string-aware and has no restriction on newlines. What it cannot read back
// is decided by the lexer itself — lexer.InterpolationHoleRoundTrips runs the
// very scanner that will re-read the output — so the formatter never guesses at
// the lexer's grammar. What it cannot read back is a brace or quote inside a
// string literal two holes deep (`"${f("a${g("}")}")}"`): the scanner copies a
// nested string only up to the innermost literal's opening quote, so that
// character is read as code of the OUTER hole. The source can only spell it
// as an escape (`\x7d`, `\x7b`, `\x22`), which the printer canonicalizes to the
// bare character; such a hole is refused here
// (TestUnspellableHoleIsAnErrorNotARespelling) rather than mis-printed.
func (p *printer) interpolation(parts []ast.Expr) error {
	p.w.write(`"`)
	for _, part := range parts {
		if lit, isLit := part.(*ast.Literal); isLit {
			// ast.InterpolationParts admits only string literals with string values.
			s := lit.Value.(string)
			if rawSeg, ok := p.preservedInterpSegment(lit.Pos, s); ok {
				p.w.write(rawSeg)
			} else {
				p.w.write(escapeInterpText(s))
			}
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

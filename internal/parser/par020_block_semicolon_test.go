package parser

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
)

// TestPAR020_MissingBlockSemicolon guards M-AILANG-ERROR-QUALITY: a missing ';'
// between block statements (the mirror of PAR017's "extra ';' in =-body") must
// produce an actionable PAR020 error naming the fix, not a bare
// "expected }, got X". This is the #1 unactionable thrash-causer on small models
// — config_file_parser burned 66 agent turns on a generic "expected }, got if".
//
// M-SYNTAX-AI-FORGIVING R2 narrowed PAR020's scope: a NEWLINE between statements is
// now an accepted soft separator (no error). PAR020 therefore fires only for the
// genuine SAME-LINE, no-`;` case — where the tokens are ambiguous and a `;` really
// is required. The fixtures below use same-line inputs accordingly.
func TestPAR020_MissingBlockSemicolon(t *testing.T) {
	t.Run("same-line missing semicolon before if (the 66-turn pattern)", func(t *testing.T) {
		input := "module t\n" +
			"pure func f(n: int) -> int {\n" +
			"  let x = n if x > 0 then 1 else 0\n" + // <-- same line, missing ';'
			"}\n"
		err := firstParserErrorWithCode(t, input, "PAR020")
		if err == nil {
			t.Fatal("expected PAR020 for a same-line missing ';' between block statements")
		}
		msg := err.Error()
		if !strings.Contains(msg, "missing separator") || !strings.Contains(msg, "a newline, `;` or `}`") {
			t.Errorf("message should name the missing separator and both fixes: %s", msg)
		}
		// The hint leads with the canonical newline form (what `ailang fmt`
		// writes, and what `ailang prompt` teaches); `;` is the one-line form.
		if len(err.Suggestions) < 2 || !strings.Contains(err.Suggestions[0], "on its own line") ||
			!strings.Contains(err.Suggestions[0], "ailang fmt") {
			t.Errorf("first suggestion should lead with newline separation: %q", err.Suggestions)
		}
		joined := strings.Join(err.Suggestions, "\n")
		if !strings.Contains(joined, "separated by `;`") {
			t.Errorf("suggestions should still offer the one-line `;` form: %q", err.Suggestions)
		}
		if len(err.Suggestions) == 0 {
			t.Error("PAR020 should carry concrete fix suggestions")
		}
	})

	t.Run("same-line missing semicolon before another let", func(t *testing.T) {
		input := "module t\n" +
			"pure func f(n: int) -> int {\n" +
			"  let x = n let y = x y\n" + // <-- same line, missing ';'
			"}\n"
		if firstParserErrorWithCode(t, input, "PAR020") == nil {
			t.Error("expected PAR020 when a same-line let-statement is followed by another without ';'")
		}
	})

	t.Run("newline-separated statements do NOT trigger PAR020 (R2)", func(t *testing.T) {
		input := "module t\n" +
			"pure func f(n: int) -> int {\n" +
			"  let x = n\n" + // newline is a soft separator now — no error
			"  let y = x\n" +
			"  y\n" +
			"}\n"
		if err := firstParserErrorWithCode(t, input, "PAR020"); err != nil {
			t.Errorf("newline-separated statements must not trigger PAR020 after R2: %s", err.Error())
		}
	})

	t.Run("valid block does NOT trigger PAR020", func(t *testing.T) {
		input := "module t\n" +
			"pure func f(n: int) -> int { let x = n; let y = x + 1; y }\n"
		if err := firstParserErrorWithCode(t, input, "PAR020"); err != nil {
			t.Errorf("valid semicolon-separated block must not trigger PAR020: %s", err.Error())
		}
	})

	t.Run("single-expression body does NOT trigger PAR020", func(t *testing.T) {
		input := "module t\n" +
			"pure func f(n: int) -> int { n + 1 }\n"
		if err := firstParserErrorWithCode(t, input, "PAR020"); err != nil {
			t.Errorf("single-expression body must not trigger PAR020: %s", err.Error())
		}
	})
}

// firstParserErrorWithCode parses input and returns the first *ParserError whose
// Code matches, or nil if none.
func firstParserErrorWithCode(t *testing.T, input, code string) *ParserError {
	t.Helper()
	l := lexer.New(input, "<test>")
	p := New(l)
	_ = p.Parse()
	for _, e := range p.errors {
		if pe, ok := e.(*ParserError); ok && pe.Code == code {
			return pe
		}
	}
	return nil
}

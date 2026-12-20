package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestFormatErrorWithSourceExcerpt(t *testing.T) {
	src := "module bad2\nfunc add(a: int, b: int) -> int = a + b\nexport func main() -> () ! {IO} {\n  println(show(add(1, \"two\")))\n}\n"
	err := errors.New("type error in bad2 (main): type unification failed at [function application of add at bad2.ail:4:19]: failed to unify parameter 2: cannot unify type constructors: int vs string")

	got := formatErrorWithSourceExcerpt(err, "bad2.ail", src)
	wantLine := "  4 |   println(show(add(1, \"two\")))"
	wantCaret := "    |                   ^"
	if !strings.Contains(got, wantLine) {
		t.Errorf("missing source line %q in:\n%s", wantLine, got)
	}
	if !strings.Contains(got, wantCaret) {
		t.Errorf("missing caret line %q in:\n%s", wantCaret, got)
	}

	// Mismatched file should not attach an unrelated source line.
	other := formatErrorWithSourceExcerpt(err, "other.ail", src)
	if other != err.Error() {
		t.Errorf("expected unchanged message for mismatched file, got:\n%s", other)
	}

	// ParserError already carries its own source window and must stay untouched.
	pe := &parser.ParserError{Code: "PAR_UNEXPECTED_TOKEN", Pos: ast.Pos{File: "bad2.ail", Line: 4, Column: 19}, Message: "boom"}
	pes := &loader.ParseErrors{Path: "bad2.ail", Errs: []error{pe}}
	if gotPE := formatErrorWithSourceExcerpt(pes, "bad2.ail", src); gotPE != pes.Error() {
		t.Errorf("expected ParseErrors unchanged, got:\n%s", gotPE)
	}
}

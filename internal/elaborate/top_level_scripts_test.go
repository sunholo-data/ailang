package elaborate

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestScriptRejectsExtraExpression(t *testing.T) {
	p := parser.New(lexer.New("1 + 1\n2 + 2\n", "script.ail"))
	file := p.ParseFile()
	if len(p.Errors()) > 0 {
		t.Fatal(p.Errors())
	}
	_, err := NewElaborator().ElaborateFile(file)
	if err == nil || !strings.Contains(err.Error(), "MOD022 at script.ail:2:") {
		t.Fatalf("expected error at second expression, got %v", err)
	}

	elaborateCheckFile(t, "let x = 1\n{ x + 1; x + 2 }")
}

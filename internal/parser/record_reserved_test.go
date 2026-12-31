package parser

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
)

func TestReservedRecordValueField(t *testing.T) {
	for _, record := range []string{"{ timeout: n }", "{ select: n }", "{ x: n, send: n }"} {
		for _, body := range []string{record, "{ let r = " + record + "; r.x }"} {
			p := New(lexer.New("module a2\nexport pure func f(n: int) -> int = "+body, "a2.ail"))
			p.ParseFile()
			if len(p.Errors()) == 0 || !strings.Contains(p.Errors()[0].Error(), "reserved keyword") {
				t.Errorf("%s: %v", body, p.Errors())
			}
		}
	}
}

// #3051 also applies after the pipe or a comma in a record update.
func TestReservedRecordUpdateField(t *testing.T) {
	for _, word := range []string{"timeout", "select", "send"} {
		for _, body := range []string{
			"{ r | " + word + ": 2 }",
			"{ r | x: 1, " + word + ": 2 }",
			"{ let s = { r | " + word + ": 2 }; s }",
		} {
			p := New(lexer.New("module a2\npure func f(r: { x: int }) = "+body, "a2.ail"))
			p.ParseFile()
			if len(p.Errors()) == 0 {
				t.Fatalf("%s: expected a reserved keyword error", body)
			}
			e, ok := p.Errors()[0].(*ParserError)
			if !ok || e.Code != "PAR_RESERVED_KEYWORD" || !strings.Contains(e.Message, "'"+word+"'") || len(e.Suggestions) == 0 {
				t.Errorf("%s: %v", body, p.Errors())
			}
		}
	}
}

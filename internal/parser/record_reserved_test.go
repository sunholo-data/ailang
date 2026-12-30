package parser

import (
	"github.com/sunholo-data/ailang/internal/lexer"
	"strings"
	"testing"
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

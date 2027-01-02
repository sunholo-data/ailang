package elaborate

import (
	"fmt"
	"testing"

	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
)

func TestFoldScript(t *testing.T) {
	for _, tc := range []struct {
		src    string
		values int
		want   string // the folded expression, or "" for an unchanged file
	}{
		{"1\n2\n", 2, "(let $value1 = 1 in (let $value2 = 2 in ($value1, $value2)))"},
		{"let x = 3\nx\n", 1, "(let x = 3 in (let $value1 = x in $value1))"},
		{"1\nletrec f = 2\n", 1, "(let $value1 = 1 in (letrec f = 2 in $value1))"},
		{"1\n", 1, ""},
		{"let x = 3\nlet y = 4\n", 0, ""}, // no script: it can be imported
		{"module m\n1\n2\n", 0, ""},
		{"pure func f(x: int) -> int = x\n1\n2\n", 0, ""}, // MOD017
	} {
		p := parser.New(lexer.New(tc.src, "s.ail"))
		file := p.ParseFile()
		if errs := p.Errors(); len(errs) > 0 {
			t.Fatalf("%q: %v", tc.src, errs)
		}
		before := fmt.Sprint(file.Statements)
		if got := ScriptValues(file); got != tc.values {
			t.Errorf("%q: %d values, want %d", tc.src, got, tc.values)
		}
		folded := FoldScript(file)
		if tc.want == "" {
			if folded != file {
				t.Errorf("%q was changed: %v", tc.src, folded.Statements)
			}
			continue
		}
		if len(folded.Statements) != 1 || fmt.Sprint(folded.Statements[0]) != tc.want {
			t.Errorf("%q: %v, want %s", tc.src, folded.Statements, tc.want)
		}
		if after := fmt.Sprint(file.Statements); after != before {
			t.Errorf("%q: the input is now %s", tc.src, after)
		}
	}
}

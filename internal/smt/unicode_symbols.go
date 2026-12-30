package smt

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Quote marked names only at the solver boundary. The checker, unroller and
// witness replay all work with the same unquoted names. Reuse the checker's
// token boundaries so comments and string literals are never rewritten.
type symbolQuoter struct {
	src  string
	out  strings.Builder
	last int
	err  error
}

func (q *symbolQuoter) visit(start int, atom string) {
	if !needsSymbolQuotes(atom) {
		return
	}
	if strings.ContainsAny(atom, `|\`) {
		q.err = fmt.Errorf("the symbol %q cannot be quoted", atom)
		return
	}
	q.out.WriteString(q.src[q.last:start])
	q.out.WriteByte('|')
	q.out.WriteString(atom)
	q.out.WriteByte('|')
	q.last = start + len(atom)
}

func (q *symbolQuoter) script() (string, error) {
	if q.err != nil {
		return "", q.err
	}
	if q.last == 0 {
		return q.src, nil
	}
	q.out.WriteString(q.src[q.last:])
	return q.out.String(), nil
}

func needsSymbolQuotes(atom string) bool {
	if !strings.HasPrefix(atom, "$") {
		return false
	}
	for i := 0; i < len(atom); i++ {
		if atom[i] >= utf8.RuneSelf || !isSMTSimpleSymbolByte(atom[i]) {
			return true
		}
	}
	return false
}

// isSMTSimpleSymbolByte reports whether b is allowed in an unquoted SMT-LIB 2.6
// simple symbol (letters, digits, and ~ ! @ $ % ^ & * _ - + = < > . ? /).
func isSMTSimpleSymbolByte(b byte) bool {
	if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') {
		return true
	}
	switch b {
	case '~', '!', '@', '$', '%', '^', '&', '*', '_', '-', '+', '=', '<', '>', '.', '?', '/':
		return true
	}
	return false
}

// Z3 prints the bars in model definitions. Replay looks up the original name.
func modelSymbol(name string) string {
	if len(name) >= 2 && name[0] == '|' && name[len(name)-1] == '|' {
		if inner := name[1 : len(name)-1]; needsSymbolQuotes(inner) {
			return inner
		}
	}
	return name
}

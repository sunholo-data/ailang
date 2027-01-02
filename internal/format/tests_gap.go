package format

import "github.com/sunholo-data/ailang/internal/ast"

// The first case identifies the gap separately from the function body and
// from comments inside the tests list.
type testsGap struct{ first *ast.TestCase }

// registerTestsGap bounds the gap by the last code byte of the signature
// (including effects and contracts) and the tests keyword. Neither has a
// dedicated AST position. Walk back from the first case's opening paren.
func (a *attacher) registerTestsGap(tests []*ast.TestCase) {
	if len(tests) == 0 {
		return
	}
	first, err := a.env.AnchorOf(tests[0].Pos)
	if err != nil {
		return
	}
	src := a.env.src
	open := a.previousCodeByte(first)
	if open < 0 || src[open] != '[' {
		return
	}
	const keyword = "tests"
	end := a.previousCodeByte(open) + 1
	start := end - len(keyword)
	if start < 0 || src[start:end] != keyword {
		return
	}
	sig := a.previousCodeByte(start)
	if sig < 0 || a.lineOf(sig) == a.lineOf(start) {
		return
	}
	// The keyword is a start anchor only. It must never claim a trailing
	// comment belonging to a test case on that line.
	line := a.lineOf(sig)
	a.lists = append(a.lists, childList{
		owner: testsGap{tests[0]}, openByte: sig,
		children: []childSpan{
			{minByte: sig, endByte: sig, startLine: line, endLine: line},
			{minByte: start, endByte: start, startLine: a.lineOf(start)},
		},
	})
}

func (a *attacher) previousCodeByte(before int) int {
	for i := before - 1; i >= 0; i-- {
		if span := a.env.nonCodeSpanContaining(i); span != nil {
			i = span.start
			continue
		}
		switch a.env.src[i] {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			return i
		}
	}
	return -1
}

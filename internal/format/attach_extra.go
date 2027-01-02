package format

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
)

// walkTypeDef registers constructor and record-field child lists for a top-level
// type declaration so comments inside multi-line ADTs and record types attach
// cleanly instead of failing closed as unattached interior comments.
func (a *attacher) walkTypeDef(def ast.TypeDef) {
	switch t := def.(type) {
	case *ast.AlgebraicType:
		if len(t.Constructors) == 0 {
			return
		}
		items := make([]any, 0, len(t.Constructors))
		for _, c := range t.Constructors {
			items = append(items, c)
		}
		open := -1
		if min, _, ok := a.anyAnchors(items[0]); ok {
			for j := min - 1; j >= 0; j-- {
				if sp := a.env.nonCodeSpanContaining(j); sp != nil {
					j = sp.start // loop j-- advances to sp.start - 1
					continue
				}
				if a.env.src[j] == '=' {
					open = j
					break
				}
			}
		}
		a.addAnyList(t, items, open)
	case *ast.RecordType:
		if len(t.Fields) == 0 {
			return
		}
		items := make([]any, 0, len(t.Fields))
		for _, f := range t.Fields {
			items = append(items, f)
		}
		open := a.openBraceBeforeAny(items[0])
		if open >= 0 && a.env.src[open] == '{' {
			a.addAnyList(t, items, open)
		}
	}
}

func (a *attacher) anyAnchors(n any) (int, int, bool) {
	min, max := -1, -1
	visitAnchors(n, func(p ast.Pos) {
		if p.Line == 0 {
			return
		}
		off, err := a.env.AnchorOf(p)
		if err != nil {
			return
		}
		if min == -1 || off < min {
			min = off
		}
		if off > max {
			max = off
		}
	})
	return min, max, min != -1
}

func (a *attacher) openBraceBeforeAny(first any) int {
	min, _, ok := a.anyAnchors(first)
	if !ok {
		return -1
	}
	for j := min - 1; j >= 0; j-- {
		if sp := a.env.nonCodeSpanContaining(j); sp != nil {
			j = sp.start
			continue
		}
		c := a.env.src[j]
		if c == '{' || c == '[' {
			return j
		}
	}
	return -1
}

func (a *attacher) addAnyList(owner any, items []any, openByte int) {
	if len(items) == 0 {
		return
	}
	cl := childList{owner: owner, openByte: openByte, children: make([]childSpan, 0, len(items))}
	for _, item := range items {
		min, end, ok := a.anyAnchors(item)
		if !ok {
			return
		}
		min = a.env.WidenLeft(min, openByte)
		cl.children = append(cl.children, childSpan{
			minByte:   min,
			endByte:   end,
			startLine: a.lineOf(min),
			endLine:   a.lineOf(end),
		})
	}
	a.lists = append(a.lists, cl)
}

// A tests slice has no AST node of its own. Its first case identifies the
// block independently of the function's body attachments.
type testsOwner struct{ first *ast.TestCase }

func (a *attacher) registerTests(tests []*ast.TestCase) {
	if len(tests) == 0 {
		return
	}
	open := a.openBraceBeforeAny(tests[0])
	if open < 0 || a.env.src[open] != '[' {
		return
	}
	closeByte := a.env.matchBracket(open)
	cl := childList{owner: testsOwner{tests[0]}, openByte: open}
	comments := a.env.Comments()
	for _, tc := range tests {
		// The expected expression's last anchor can precede the closing
		// parenthesis by several lines. Use the actual pair for trailing comments.
		start, err := a.env.AnchorOf(tc.Pos)
		if err != nil || start <= open || start >= closeByte || a.env.src[start] != '(' {
			return
		}
		end := a.env.matchBracket(start)
		if end < 0 || end >= closeByte {
			return
		}
		// The printer has no emission point within a case. Leave such
		// comments to the enclosing declaration's interior refusal.
		i := sort.Search(len(comments), func(i int) bool { return comments[i].Start > start })
		if i < len(comments) && comments[i].Start < end {
			return
		}
		cl.children = append(cl.children, childSpan{
			minByte: start, endByte: end, startLine: a.lineOf(start), endLine: a.lineOf(end),
		})
	}
	a.lists = append(a.lists, cl)
}

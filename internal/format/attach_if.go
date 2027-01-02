package format

import (
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// registerArmComments recognizes only the gap between a branch keyword
// and its expression. Registering the whole arm as a child list would also
// capture trailing comments that belong to an enclosing block or match.
func (a *attacher) registerArmComments(n *ast.If, arm ast.Expr, keyword string, index int) {
	if arm == nil {
		return
	}
	var start int
	if nested, ok := arm.(*ast.If); ok {
		// The if token starts the expression. Avoid walking the remaining
		// subtree at every step of a long else-if chain.
		off, err := a.env.AnchorOf(nested.Pos)
		if err != nil {
			return
		}
		start = off
	} else {
		min, _, ok := a.nodeAnchors(arm)
		if !ok {
			return
		}
		start = min
	}
	start = a.env.WidenLeft(start, -1)
	comments := a.env.Comments()
	end := sort.Search(len(comments), func(i int) bool { return comments[i].Start >= start })
	first := end
	for first > 0 {
		c := comments[first-1]
		if c.End > start || strings.TrimSpace(a.env.src[c.End:start]) != "" {
			break
		}
		first--
		start = c.Start
	}
	if first == end {
		return
	}
	before := strings.TrimRight(a.env.src[:start], " \t\r\n")
	if word, _ := a.env.wordEndingAt(len(before)); word != keyword {
		return
	}
	if a.armComments == nil {
		a.armComments = make(map[int]Attachment)
	}
	for _, c := range comments[first:end] {
		a.armComments[c.Start] = Attachment{Comment: c, Owner: n, Index: index, Place: PlaceLeading}
	}
}

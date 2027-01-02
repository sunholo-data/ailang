package format

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/lexer"
)

// attach.go implements deterministic comment attachment (design rules 1–5) over
// the token-anchored envelope. Every scanned comment is attached to exactly one
// boundary of exactly one owner ordered child-list, or the file fails closed
// (totality). Attachment is a pure function of comment byte spans + line numbers
// and the child-list anchors the envelope resolves — no source-position guessing.
//
// The attachment is expressed against the MULTI-LINE ordered child lists the
// printer emits (design M0 inventory: file top-level, value-position block, match
// cases, tests/properties blocks, typeclass methods, test/property decl bodies,
// func-lit-body wrap). A comment appearing at a single-line / string-built child
// list boundary is an INTERIOR comment; the resolution floats it to the nearest
// enclosing multi-line list boundary (rule 3), so those sites need no separate
// owner — the hard-left-wall keeps a first-child comment on the parent's
// boundary 0 rather than trapping it in the first child.

// Place is where a comment sits relative to its owner boundary.
type Place int

const (
	// PlaceLeading: a comment immediately above a child (rule 2), emitted before it.
	PlaceLeading Place = iota
	// PlaceTrailing: a comment on the same source line as a child (rule 1),
	// emitted after that child on the same output line.
	PlaceTrailing
	// PlaceFloating: a comment on its own line at a list boundary (rules 3, 4),
	// emitted on its own line at that boundary.
	PlaceFloating
)

// Attachment binds one comment to a boundary within an owner's ordered child
// list. Owner is the *ast list node; Index is the boundary (0..len(children)):
// boundary k means "before child k"; boundary len(children) means "after the
// last child, before the close". For PlaceTrailing, Index is the child the
// comment trails.
type Attachment struct {
	Comment lexer.Comment
	Owner   any // the list-owning node (*ast.File, *ast.Block, *ast.Match, ...)
	Place   Place
	Index   int
}

// childList is one MULTI-LINE ordered child list discovered in the AST: its owner
// node, its children (in source order), and each child's byte anchor range
// (min-anchor .. end-of-subtree) plus line span. openByte is the parent's own
// opening delimiter (the hard left wall), or -1 at the file level.
type childList struct {
	owner             any
	children          []childSpan
	openByte          int
	endByte           int
	sortedByStartLine bool
}

type childSpan struct {
	node             ast.Node
	minByte          int // leftmost subtree anchor (post widening)
	endByte          int // rightmost subtree anchor
	startLine        int // 1-based line of minByte
	endLine          int // 1-based line of the child's last content
	prefixMaxEndLine int // max(children[0..k].endLine) for O(log K) interior check
}

type anchorSpan struct {
	min, max int
	ok       bool
}

type childRef struct {
	listIdx  int
	childIdx int
	minByte  int
}

// attacher resolves comments to attachments over an envelope + AST.
type attacher struct {
	armComments map[int]Attachment // keyed by comment start byte
	env         *Envelope
	lists       []childList // all multi-line lists, in discovery order
	// chainConsumed marks *ast.Let nodes that are the Body link of an ENCLOSING
	// let-chain root, so they are not re-registered as their own (overlapping suffix)
	// chain. Only maximal chains are registered (design Let-Chain Discovery).
	chainConsumed map[*ast.Let]bool
	// anchorCache memoizes (min, max) byte anchors per AST node so each subtree
	// is walked at most once across addList, openBraceBefore, enclosingBodyWall,
	// and listEnd.
	anchorCache map[ast.Node]anchorSpan
	// commentLines maps 1-based line numbers occupied by at least one comment.
	commentLines map[int]bool
	// byEndLine indexes children by their 1-based endLine for O(1) Rule-1 trailing lookups.
	byEndLine map[int][]childRef
	// prepared is true once per-list metadata (endByte, sortedByStartLine,
	// prefixMaxEndLine, byEndLine, commentLines) has been computed.
	prepared bool
}

// AttachComments computes the total attachment set for a program. It returns an
// error (fail-closed) if any comment cannot be attached to exactly one boundary.
func AttachComments(env *Envelope, f *ast.File) ([]Attachment, error) {
	if len(env.Comments()) == 0 {
		return nil, nil
	}
	a := &attacher{
		env:           env,
		chainConsumed: map[*ast.Let]bool{},
		anchorCache:   map[ast.Node]anchorSpan{},
	}
	a.collectLists(f)
	return a.resolve()
}

// lineOf returns the 1-based line for a byte offset using the envelope table.
func (a *attacher) lineOf(off int) int {
	ls := a.env.lineStart
	// binary search: largest line whose start <= off
	lo, hi := 1, len(ls)-1
	line := 1
	for lo <= hi {
		mid := (lo + hi) / 2
		if ls[mid] <= off {
			line = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return line
}

// collectLists walks the AST and records every MULTI-LINE ordered child list
// with per-child anchors. The set mirrors the M0 inventory's 9 multi-line sites.
func (a *attacher) collectLists(f *ast.File) {
	// File top-level: module, imports, decls in source order (boundary 0 = before
	// module). The file has no owning open delimiter → hard wall -1.
	var top []ast.Node
	if f.Module != nil {
		top = append(top, f.Module)
	}
	for _, imp := range f.Imports {
		top = append(top, imp)
	}
	top = append(top, f.Decls...)
	a.addList(f, top, -1)

	for _, d := range f.Decls {
		a.walkNode(d)
	}
}

// addList records a multi-line child list from a slice of AST nodes.
func (a *attacher) addList(owner any, nodes []ast.Node, openByte int) {
	if len(nodes) == 0 {
		return
	}
	cl := childList{owner: owner, openByte: openByte, children: make([]childSpan, 0, len(nodes))}
	for _, n := range nodes {
		min, end, ok := a.nodeAnchors(n)
		if !ok {
			// A child with no convertible anchor cannot bound a boundary; skip the
			// whole list defensively (its comments float to an enclosing list).
			return
		}
		min = a.env.WidenLeft(min, openByte)
		cl.children = append(cl.children, childSpan{
			node:      n,
			minByte:   min,
			endByte:   end,
			startLine: a.lineOf(min),
			endLine:   a.lineOf(end),
		})
	}
	a.lists = append(a.lists, cl)
}

// nodeAnchors returns the (min, max) byte offsets of convertible anchors in n's
// subtree in a single walk, memoized per node.
func (a *attacher) nodeAnchors(n ast.Node) (int, int, bool) {
	if a.anchorCache != nil {
		if sp, ok := a.anchorCache[n]; ok {
			return sp.min, sp.max, sp.ok
		}
	}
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
	sp := anchorSpan{min: min, max: max, ok: min != -1}
	if a.anchorCache != nil {
		a.anchorCache[n] = sp
	}
	return sp.min, sp.max, sp.ok
}

// subtreeEnd returns the byte offset of the last content of a node's subtree
// (the max anchor; a lower bound on the true end, sufficient for line-based
// same-line trailing classification since the last token's line is its line).
func (a *attacher) subtreeEnd(n ast.Node) int {
	_, max, ok := a.nodeAnchors(n)
	if !ok {
		return 0
	}
	return max
}

// walkNode recurses into a node looking for nested multi-line child lists
// (blocks, match cases). It uses the exhaustive expr shapes the printer emits
// multi-line.
func (a *attacher) walkNode(n ast.Node) {
	switch v := n.(type) {
	case *ast.FuncDecl:
		a.registerTestsGap(v.Tests)
		if v.Body != nil {
			if blk, isBlock := v.Body.(*ast.Block); isBlock && len(blk.Exprs) == 1 {
				// Equation bodies have a synthetic Block. Let chains already
				// own their boundaries, including comments after the '='.
				expr := blk.Exprs[0]
				if !isSingleLetChainBlock(blk) {
					a.registerEquationBody(blk, expr)
				}
				a.walkExpr(expr)
				return
			} else if !isBlock {
				a.registerSingleExprBody(v, v.Body)
			}
			a.walkExpr(v.Body)
		}
	case *ast.Let:
		// Top-level `let … in` value/body chain (design: top-level let rooted at another
		// let). Register it as a chain owner, using the decl's own left wall (-1: the
		// file/top-level has no brace).
		a.registerLetChainAndRecurse(v, -1)
	case *ast.TypeDecl:
		if v.Definition != nil {
			a.walkTypeDef(v.Definition)
		}
	case ast.Expr:
		a.walkExpr(v)
	}
}

// walkExpr recurses into an expression, recording block and match child lists.
func (a *attacher) walkExpr(e ast.Expr) {
	switch v := e.(type) {
	case *ast.Block:
		nodes := make([]ast.Node, 0, len(v.Exprs))
		for _, ex := range v.Exprs {
			nodes = append(nodes, ex)
		}
		// A single-expression Block coming from equation form (`func f() = expr`)
		// prints as `= expr`, NOT a braced multi-line block (funcBody), so it is not
		// a multi-line child list. Only register a Block as a list when a real
		// enclosing `{` is found (openBraceBefore >= 0 AND it is a `{`, not a `[`).
		//
		// EXCEPTION (M-AILANG-FMT-INLINE-INTERIOR): a braced block whose SOLE expression
		// is a let-chain root (a leading-`in` continuation chain, e.g. sharedmem_cache's
		// `{ let _ = … in let _ = … }`) must NOT register the block as a one-child list.
		// That block list's single child spans the whole chain and would tie the chain
		// list on width (same `{` wall, same `}` end), losing the tie-break and trapping
		// a between-binding comment in the strict-interior guard. Skipping it lets the
		// chain list (registered when we recurse into the sole expr) own the boundaries.
		if len(v.Exprs) >= 1 && !isSingleLetChainBlock(v) {
			if blockStart, err := a.env.AnchorOf(v.Pos); err == nil && a.env.src[blockStart] != '{' {
				// Unbraced multi-statement block (e.g. `pat => let x = ...; ...`,
				// `if c then let x = ...; ... else ...`, or `func f() = e1; e2`):
				// anchor its left wall at the first expression rather than scanning
				// left into an enclosing `match {` or `func {` brace, so comments
				// before the arm/branch stay with the outer list while comments
				// between statements attach to this block.
				if len(v.Exprs) >= 2 {
					if min, _, ok := a.nodeAnchors(nodes[0]); ok {
						a.addList(v, nodes, min-1)
					}
				}
			} else if open := a.openBraceBefore(nodes); open >= 0 && a.env.src[open] == '{' {
				a.addList(v, nodes, open)
			}
		}
		for _, ex := range v.Exprs {
			a.walkExpr(ex)
		}
	case *ast.Match:
		nodes := make([]ast.Node, 0, len(v.Cases))
		for _, c := range v.Cases {
			if c.Body != nil {
				nodes = append(nodes, c.Body)
			}
		}
		// Match arms open at the `{` after the scrutinee; keep the hard wall at it.
		open := a.openBraceBefore(nodes)
		a.addList(v, nodes, open)
		a.walkExpr(v.Expr)
		for _, c := range v.Cases {
			if c.Guard != nil {
				a.walkExpr(c.Guard)
			}
			if c.Body != nil {
				a.walkExpr(c.Body)
			}
		}
	case *ast.If:
		a.registerArmComments(v, v.Then, "then", 0)
		a.registerArmComments(v, v.Else, "else", 1)
		a.walkExpr(v.Condition)
		a.walkExpr(v.Then)
		if v.Else != nil {
			a.walkExpr(v.Else)
		}
	case *ast.Let:
		a.registerLetChainAndRecurse(v, -1)
	case *ast.LetPattern:
		if v.Value != nil {
			a.walkExpr(v.Value)
		}
		if v.Body != nil {
			a.walkExpr(v.Body)
		}
	case *ast.LetRec:
		if v.Value != nil {
			a.walkExpr(v.Value)
		}
		if v.Body != nil {
			a.walkExpr(v.Body)
		}
	case *ast.FuncCall:
		a.walkExpr(v.Func)
		for _, arg := range v.Args {
			a.walkExpr(arg)
		}
	case *ast.Lambda:
		if v.Body != nil {
			a.walkExpr(v.Body)
		}
	case *ast.FuncLit:
		if v.Body != nil {
			if _, isBlock := v.Body.(*ast.Block); !isBlock {
				a.registerSingleExprBody(v, v.Body)
			}
			a.walkExpr(v.Body)
		}
	case *ast.BinaryOp:
		a.walkExpr(v.Left)
		a.walkExpr(v.Right)
	}
}

// Only introduce a continuation boundary when a comment precedes the
// expression. A trailing comment alone still belongs to the declaration.
func (a *attacher) registerEquationBody(blk *ast.Block, expr ast.Expr) {
	open := a.enclosingBodyWall(expr)
	if open < 0 || a.env.src[open] != '=' {
		return
	}
	min, _, ok := a.nodeAnchors(expr)
	comments := a.env.Comments()
	i := sort.Search(len(comments), func(i int) bool { return comments[i].Start > open })
	if ok && i < len(comments) && comments[i].Start < min {
		a.addList(blk, []ast.Node{expr}, open)
	}
}

// registerSingleExprBody records a 1-child list for a block-form single-expression
// FuncDecl or FuncLit body (`func f() { expr }`), which the parser unwraps from
// *ast.Block to the bare expression. Skipping let-chains preserves their own chain
// boundaries (mirroring isSingleLetChainBlock for *ast.Block).
func (a *attacher) registerSingleExprBody(owner any, body ast.Expr) {
	if let, ok := body.(*ast.Let); ok && let.Body != nil {
		return
	}
	nodes := []ast.Node{body}
	open := a.openBraceBefore(nodes)
	if open >= 0 && a.env.src[open] == '{' {
		a.addList(owner, nodes, open)
	}
}

// registerLetChainAndRecurse registers the maximal `let … in` chain rooted at root
// (unless root is already consumed as an enclosing chain's Body link) as one
// non-overlapping ordered child list owned by root, then recurses into each binding
// value and the tail to discover nested lists (blocks, matches, independent chains).
//
// wall is the enclosing body's opening delimiter byte (`=` or `{`); pass -1 to have
// the chain scan left for its own enclosing opener. The list open boundary is that
// wall so a boundary-0 comment sitting above the first binding (directly after `=`/
// `{`) is claimed by the chain rather than orphaned.
func (a *attacher) registerLetChainAndRecurse(root *ast.Let, wall int) {
	if root == nil {
		return
	}
	// Skip a Let that a parent chain already consumed (no overlapping suffix lists).
	if a.chainConsumed[root] {
		if root.Value != nil {
			a.walkExpr(root.Value)
		}
		if root.Body != nil {
			a.walkExpr(root.Body)
		}
		return
	}
	// A bare statement-let (Body == nil) is not a chain; recurse normally.
	if root.Body == nil {
		if root.Value != nil {
			a.walkExpr(root.Value)
		}
		return
	}

	lc := flattenLetChain(root)
	// Mark every binding after the root as consumed so it is not re-registered.
	for _, b := range lc.Bindings {
		if b != root {
			a.chainConsumed[b] = true
		}
	}

	// Left wall: the enclosing body opener if given, else scan left for `=`/`{`.
	openByte := wall
	if openByte < 0 {
		openByte = a.enclosingBodyWall(root)
	}

	a.addLetChainList(lc, openByte)

	// Recurse into binding VALUES and the tail (not the binding lets themselves — they
	// are the chain's own children). A nested independent chain in a value registers
	// its own maximal list.
	for _, b := range lc.Bindings {
		if b.Value != nil {
			a.walkExpr(b.Value)
		}
	}
	if lc.Tail != nil {
		a.walkExpr(lc.Tail)
	}
}

// enclosingBodyWall scans left from the expression's min anchor for the nearest `=` or
// `{` at code level (the enclosing equation/brace body opener). Returns that byte, or
// MinAnchor(root)-1 if none is found (the design's fallback: never claim comments
// before the expression).
func (a *attacher) enclosingBodyWall(root ast.Expr) int {
	min, _, ok := a.nodeAnchors(root)
	if !ok {
		return -1
	}
	for j := min - 1; j >= 0; j-- {
		if sp := a.env.nonCodeSpanContaining(j); sp != nil {
			j = sp.start // loop j-- advances to sp.start - 1
			continue
		}
		c := a.env.src[j]
		if c == '=' || c == '{' {
			return j
		}
	}
	return min - 1
}

// addLetChainList records the flattened chain as one childList with EXPLICIT
// non-overlapping child spans. Unlike the generic addList, a binding child's byte end
// is subtreeEnd(binding.Value) (NOT subtreeEnd(binding), which would swallow the whole
// nested body); the tail child spans its own subtree. This creates a stable boundary
// before each subsequent binding and before the tail.
func (a *attacher) addLetChainList(lc letChain, openByte int) {
	cl := childList{owner: lc.Root, openByte: openByte}
	for _, b := range lc.Bindings {
		min, _, ok := a.nodeAnchors(b)
		if !ok {
			return // no anchor → cannot bound a boundary; skip (comments float outward)
		}
		min = a.env.WidenLeft(min, openByte)
		// Binding child end = end of its VALUE subtree; `in` has no AST position (V13).
		end := min
		if b.Value != nil {
			if e := a.subtreeEnd(b.Value); e > end {
				end = e
			}
		}
		cl.children = append(cl.children, childSpan{
			node:      b,
			minByte:   min,
			endByte:   end,
			startLine: a.lineOf(min),
			endLine:   a.lineOf(end),
		})
	}
	if lc.Tail != nil {
		min, end, ok := a.nodeAnchors(lc.Tail)
		if !ok {
			return
		}
		min = a.env.WidenLeft(min, openByte)
		cl.children = append(cl.children, childSpan{
			node:      lc.Tail,
			minByte:   min,
			endByte:   end,
			startLine: a.lineOf(min),
			endLine:   a.lineOf(end),
		})
	}
	if len(cl.children) == 0 {
		return
	}
	a.lists = append(a.lists, cl)
}

// openBraceBefore returns the byte offset of the `{`/`[` that opens the list
// whose first child starts at children[0], searching left from the first child's
// min-anchor for the nearest opening delimiter. It is the hard left wall.
func (a *attacher) openBraceBefore(nodes []ast.Node) int {
	if len(nodes) == 0 {
		return -1
	}
	min, _, ok := a.nodeAnchors(nodes[0])
	if !ok {
		return -1
	}
	// Search left for the nearest '{' or '[' at code level (skipping strings and comments).
	for j := min - 1; j >= 0; j-- {
		if sp := a.env.nonCodeSpanContaining(j); sp != nil {
			j = sp.start // loop j-- advances to sp.start - 1
			continue
		}
		c := a.env.src[j]
		if c == '{' || c == '[' {
			return j
		}
	}
	return -1
}

// prepareIndex precomputes commentLines, per-list endByte, startLine ordering,
// prefixMaxEndLine, and the endLine index once before attachment queries.
func (a *attacher) prepareIndex() {
	if a.prepared {
		return
	}
	a.prepared = true
	comments := a.env.Comments()
	a.commentLines = make(map[int]bool, len(comments))
	for _, cc := range comments {
		a.commentLines[a.lineOf(cc.Start)] = true
	}
	a.byEndLine = make(map[int][]childRef)
	for i := range a.lists {
		cl := &a.lists[i]
		cl.endByte = a.listEnd(cl)
		sorted := true
		maxEnd := 0
		for k := range cl.children {
			ch := &cl.children[k]
			if k > 0 && ch.startLine < cl.children[k-1].startLine {
				sorted = false
			}
			if ch.endLine > maxEnd {
				maxEnd = ch.endLine
			}
			ch.prefixMaxEndLine = maxEnd
			a.byEndLine[ch.endLine] = append(a.byEndLine[ch.endLine], childRef{
				listIdx:  i,
				childIdx: k,
				minByte:  ch.minByte,
			})
		}
		cl.sortedByStartLine = sorted
	}
}

// resolve applies rules 1–5 to every comment, producing a total attachment set
// or a fail-closed error.
func (a *attacher) resolve() ([]Attachment, error) {
	comments := a.env.Comments()
	if len(comments) == 0 {
		return nil, nil
	}

	a.prepareIndex()

	// Sort list indices by (lo, originalIdx) for a single sweep-line pass over
	// comments (which are already sorted ascending by c.Start).
	order := make([]int, len(a.lists))
	for i := range a.lists {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		li, lj := order[i], order[j]
		loi, loj := a.lists[li].openByte+1, a.lists[lj].openByte+1
		if loi != loj {
			return loi < loj
		}
		return li < lj
	})

	out := make([]Attachment, 0, len(comments))
	var active []int
	orderIdx := 0

	for _, c := range comments {
		// Advance sweep-line: activate all lists whose lo <= c.Start.
		for orderIdx < len(order) {
			idx := order[orderIdx]
			if a.lists[idx].openByte+1 > c.Start {
				break
			}
			if a.lists[idx].endByte >= c.Start {
				active = append(active, idx)
			}
			orderIdx++
		}
		// Evict expired lists whose endByte < c.Start.
		nActive := 0
		for _, idx := range active {
			if a.lists[idx].endByte >= c.Start {
				active[nActive] = idx
				nActive++
			}
		}
		active = active[:nActive]

		at, ok := a.attachOneWithActive(c, active)
		if !ok {
			return nil, envErr("comment-unattached",
				"comment at byte %d (%q) could not be attached to any boundary", c.Start, c.Text)
		}
		out = append(out, at)
	}
	// Group-stable: sort by comment start so consecutive comments keep source order.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Comment.Start < out[j].Comment.Start })
	return out, nil
}

// attachOne classifies a single comment per rules 1–5. Standalone callers (such
// as corpus refusal classification) may invoke it directly without resolve().
func (a *attacher) attachOne(c lexer.Comment) (Attachment, bool) {
	a.prepareIndex()
	var active []int
	for i := range a.lists {
		cl := &a.lists[i]
		lo := cl.openByte + 1
		if c.Start >= lo && c.Start <= cl.endByte {
			active = append(active, i)
		}
	}
	return a.attachOneWithActive(c, active)
}

// attachOneWithActive classifies a single comment per rules 1–5. It picks the
// SMALLEST enclosing multi-line list from active (the lists whose [lo, hi]
// brackets c.Start) and resolves the boundary within it.
func (a *attacher) attachOneWithActive(c lexer.Comment, active []int) (Attachment, bool) {
	// An explicit arm keyword separates even a same-line comment from
	// the preceding expression, taking precedence over trailing attachment.
	if at, ok := a.armComments[c.Start]; ok {
		return at, true
	}
	cLine := a.lineOf(c.Start)

	// Rule 1 FIRST (across all lists): a same-line trailing comment attaches to the
	// child whose LAST content shares the comment's source line and lies to its
	// left. Checked before the enclosing-list range filter because a trailing
	// comment sits just past its child's subtree-end anchor (outside the child's
	// interval but on its line). Prefer the innermost (rightmost min-anchor) owner.
	if refs := a.byEndLine[cLine]; len(refs) > 0 {
		bestK, bestList, bestMin := -1, -1, -1
		for _, r := range refs {
			if r.minByte < c.Start && r.minByte > bestMin {
				bestMin, bestK, bestList = r.minByte, r.childIdx, r.listIdx
			}
		}
		if bestList >= 0 {
			cl := &a.lists[bestList]
			return Attachment{Comment: c, Owner: cl.owner, Place: PlaceTrailing, Index: bestK}, true
		}
	}

	best := -1
	bestWidth := 1 << 62
	for _, idx := range active {
		cl := &a.lists[idx]
		lo := cl.openByte + 1 // openByte -1 at file level → lo 0
		hi := cl.endByte
		w := hi - lo
		if w < bestWidth || (w == bestWidth && idx < best) {
			bestWidth = w
			best = idx
		}
	}
	if best == -1 {
		return Attachment{}, false
	}
	cl := &a.lists[best]

	// Fail-closed guard: if the comment's LINE falls strictly WITHIN a child's
	// rendered line span (after its first line, before its last), the comment is
	// interior to a MULTI-LINE child that the chosen list does not decompose into a
	// tighter sublist (e.g. a top-level `let ... in` chain that the printer
	// collapses onto fewer lines, or a multi-line expression with no recognized
	// child list). Attaching it to a list boundary would relocate it
	// non-idempotently, so we refuse (fail-closed). A tighter enclosing list, when
	// one exists, is chosen as `best` first, so reaching here means none does.
	// (Rule 1 trailing is already resolved above; this only affects floating/leading.)
	if cl.sortedByStartLine {
		strictBefore := sort.Search(len(cl.children), func(k int) bool {
			return cl.children[k].startLine >= cLine
		})
		if strictBefore > 0 && cl.children[strictBefore-1].prefixMaxEndLine > cLine {
			return Attachment{}, false
		}
	} else {
		for _, ch := range cl.children {
			if ch.startLine < cLine && cLine < ch.endLine {
				return Attachment{}, false
			}
		}
	}

	// Find the boundary index: the first child whose min-anchor is on a line at or
	// after the comment's line. Comments before the first child → boundary 0
	// (rule 4 / hard left wall). After the last child → boundary len (rule 4 tail).
	var boundary int
	if cl.sortedByStartLine {
		boundary = sort.Search(len(cl.children), func(k int) bool {
			return cl.children[k].startLine > cLine
		})
	} else {
		boundary = len(cl.children)
		for k, ch := range cl.children {
			if ch.startLine > cLine {
				boundary = k
				break
			}
		}
	}

	// Rule 2 vs 3 (with rule 5 grouping): a comment is LEADING iff there is no
	// blank line between it and the next child, treating intervening consecutive
	// comments as non-blank (a contiguous comment run immediately above a child is
	// all leading). Otherwise it is FLOATING (a blank line separates it from the
	// next child, it sits between siblings, or it precedes a close).
	if boundary < len(cl.children) {
		next := cl.children[boundary]
		if a.contiguousToChild(c, cLine, next.startLine) {
			return Attachment{Comment: c, Owner: cl.owner, Place: PlaceLeading, Index: boundary}, true
		}
	}
	return Attachment{Comment: c, Owner: cl.owner, Place: PlaceFloating, Index: boundary}, true
}

// contiguousToChild reports whether the comment ending on cLine reaches the child
// at childLine with NO blank line in between — where intervening lines that are
// themselves comments count as non-blank (rule 5 grouping). A blank line anywhere
// in the gap makes the comment floating.
func (a *attacher) contiguousToChild(c lexer.Comment, cLine, childLine int) bool {
	if childLine <= cLine {
		return false
	}
	// Every line strictly between cLine and childLine must be occupied by a comment
	// (no blank line). cLine itself holds this comment.
	for ln := cLine + 1; ln < childLine; ln++ {
		if !a.commentLines[ln] {
			return false // a blank (or non-comment) line breaks contiguity
		}
	}
	return true
}

// listEnd returns the byte offset just past the last child of a list (its
// enclosing close, approximated by the last child's subtree end or the matching
// close of openByte).
func (a *attacher) listEnd(cl *childList) int {
	if cl.openByte >= 0 {
		if close := a.env.matchBracket(cl.openByte); close >= 0 {
			return close
		}
	}
	if _, isFile := cl.owner.(*ast.File); isFile {
		return len(a.env.src)
	}
	// Unmatched non-file list: end at the last child's subtree end.
	last := cl.children[len(cl.children)-1]
	if last.node == nil {
		return last.endByte
	}
	return a.subtreeEnd(last.node)
}

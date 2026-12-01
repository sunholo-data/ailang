package ast

// interpolation.go recognises what a "..." literal with `${...}` holes
// desugars to (parser_literals.go:parseInterpolatedString): a left-associative
// chain of concat_String joins whose holes are wrapped in show(), every one of
// those identifiers marked ResolveAsBuiltin, or a bare marked show() when the
// string is one hole.
//
// Every printer that turns an AST back into source needs this, because the
// marker has no source spelling except the interpolation itself: a printer
// that emits the call form `show(x)` or `concat_String(a, b)` re-parses to a
// call a local binder can capture. The formatter (internal/format/interp.go) and the test harness's
// source printer (internal/testing, PrintAILANGSource) both print these nodes
// as interpolations, from this one definition (#2144).

// IsSynthesizedShow reports whether e is a show() wrapper the interpolation
// desugar synthesized for a hole, as opposed to a show() the user wrote, and
// returns the call.
func IsSynthesizedShow(e Expr) (*FuncCall, bool) {
	call, isCall := e.(*FuncCall)
	if !isCall {
		return nil, false
	}
	id, isID := call.Func.(*Identifier)
	if !isID || id.Name != "show" || len(call.Args) != 1 || !id.ResolveAsBuiltin {
		return nil, false
	}
	return call, true
}

// InterpolationParts returns the parts of n in source order — decoded text
// literals (*Literal, StringLit, non-empty) and synthesized show() holes — when
// n is what a "..." literal with at least one hole desugars to, and ok=false
// otherwise.
//
// A lone synthesized show is the degenerate `"${x}"` case: the parser elides
// empty text parts, so a string that is entirely one hole produces show(x)
// with no concat_String around it.
//
// The structural guards reject concat_String chains the user wrote by hand:
// re-spelling one as an interpolation would change what the source re-parses
// to (two adjacent literals would fuse, an empty literal would vanish, a bare
// operand would gain a show()).
func InterpolationParts(n *FuncCall) ([]Expr, bool) {
	if _, ok := IsSynthesizedShow(n); ok {
		return []Expr{n}, true
	}
	parts, ok := flattenConcatChain(n)
	if !ok {
		return nil, false
	}

	sawHole := false
	prevWasText := false
	for _, part := range parts {
		if lit, isLit := part.(*Literal); isLit && lit.Kind == StringLit {
			s, isStr := lit.Value.(string)
			// The parser ELIDES empty parts, and never emits two text parts in
			// a row: either shape was hand-written.
			if !isStr || s == "" || prevWasText {
				return nil, false
			}
			prevWasText = true
			continue
		}
		if _, isHole := IsSynthesizedShow(part); !isHole {
			return nil, false
		}
		sawHole = true
		prevWasText = false
	}
	// A chain of pure literals is a hand-written concat_String.
	if !sawHole {
		return nil, false
	}
	return parts, true
}

// flattenConcatChain returns the operands of a concat_String chain in source
// order, reporting ok=false if n is not such a chain.
//
// It descends the LEFT spine only. The parser folds interpolation segments
// left-associatively, so a right-nested `concat_String(a, concat_String(b, c))`
// is necessarily hand-written; flattening it would silently re-associate the
// tree.
func flattenConcatChain(n *FuncCall) ([]Expr, bool) {
	if !isConcatString(n) {
		return nil, false
	}
	var parts []Expr
	if inner, ok := n.Args[0].(*FuncCall); ok && isConcatString(inner) {
		sub, subOK := flattenConcatChain(inner)
		if !subOK {
			return nil, false
		}
		parts = append(parts, sub...)
	} else {
		parts = append(parts, n.Args[0])
	}
	return append(parts, n.Args[1]), true
}

// isConcatString reports whether n is a join the interpolation desugar
// synthesized. A hand-written concat_String call is not one: it resolves like
// any name (a local binding can capture it), so reprinting it as "${...}"
// text would change which function the program calls (#2533).
func isConcatString(n *FuncCall) bool {
	id, ok := n.Func.(*Identifier)
	return ok && id.Name == "concat_String" && id.ResolveAsBuiltin && len(n.Args) == 2
}

package ast

import (
	"fmt"
	"sort"
	"strings"
)

// InterpolationBuiltins are the builtin names that a desugared string
// interpolation calls (`show` and `concat_String`).
var InterpolationBuiltins = []string{"show", "concat_String"}

func isInterpolationBuiltin(name string) bool {
	return name == "show" || name == "concat_String"
}

// InterpolationHygieneError refuses a named test body when a local binder for
// `show` or `concat_String` is actually in scope at an interpolation whose hole
// cannot be re-spelled as an interpolation (checkHole returns ok=false).
//
// Unlike TestBodyBinders, this check is lexically scoped: an unrelated binding
// such as `\show. 1` or a binding introduced after the interpolation does not
// shadow the fallback call form and is allowed.
//
// Both `ailang check` (internal/elaborate) and `ailang test` (internal/testing)
// call this so they agree on which bodies are refused.
func InterpolationHygieneError(body []Expr, checkHole func(Expr) (string, bool)) error {
	w := &interpHygieneWalker{
		checkHole: checkHole,
		inScope:   map[string]Pos{},
	}
	w.seq(body)
	return w.err
}

// UnreadableInterpolationHole checks whether a synthesized show() hole's AST
// contains a construct the lexer's readInterpolationExpr cannot read back once
// printed as an interpolation:
//   - a string literal inside a nested interpolation (two or more holes deep)
//     holding '{', '}', or '"', because the outer scanner terminates its string
//     at the nested literal's quote and scans those characters as outer code;
//   - when normMismatch is non-nil, any string literal whose value normMismatch
//     reports would be rewritten by lexer input normalization (e.g. NFC).
//
// It returns (holeText, ok) matching the test harness's printHole convention:
// ok == false means the hole cannot round-trip.
func UnreadableInterpolationHole(part Expr, normMismatch func(string) bool) (string, bool) {
	call, ok := part.(*FuncCall)
	if !ok || len(call.Args) != 1 {
		return "", true
	}
	hole := call.Args[0]
	if findUnreadableInHole(hole, 0, normMismatch) {
		return hole.String(), false
	}
	return "", true
}

func findUnreadableInHole(e Expr, interpDepth int, normMismatch func(string) bool) bool {
	if e == nil {
		return false
	}
	switch n := e.(type) {
	case *Literal:
		if n.Kind == StringLit {
			s, ok := n.Value.(string)
			if !ok {
				return false
			}
			if interpDepth >= 1 && strings.ContainsAny(s, "{}\"") {
				return true
			}
			if normMismatch != nil && normMismatch(s) {
				return true
			}
		}
		return false
	case *Identifier, *Hole, *Error:
		return false
	case *FuncCall:
		if parts, ok := InterpolationParts(n); ok {
			for _, p := range parts {
				if lit, isLit := p.(*Literal); isLit {
					if normMismatch != nil {
						if s, ok := lit.Value.(string); ok && normMismatch(s) {
							return true
						}
					}
					continue
				}
				if inner, isCall := p.(*FuncCall); isCall && len(inner.Args) == 1 {
					if findUnreadableInHole(inner.Args[0], interpDepth+1, normMismatch) {
						return true
					}
				}
			}
			return false
		}
		if findUnreadableInHole(n.Func, interpDepth, normMismatch) {
			return true
		}
		for _, a := range n.Args {
			if findUnreadableInHole(a, interpDepth, normMismatch) {
				return true
			}
		}
		return false
	case *Block:
		return anyUnreadable(n.Exprs, interpDepth, normMismatch)
	case *BinaryOp:
		return findUnreadableInHole(n.Left, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Right, interpDepth, normMismatch)
	case *UnaryOp:
		return findUnreadableInHole(n.Expr, interpDepth, normMismatch)
	case *Lambda:
		return findUnreadableInHole(n.Body, interpDepth, normMismatch)
	case *FuncLit:
		return findUnreadableInHole(n.Body, interpDepth, normMismatch)
	case *Let:
		return findUnreadableInHole(n.Value, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Body, interpDepth, normMismatch)
	case *LetPattern:
		return findUnreadableInHole(n.Value, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Body, interpDepth, normMismatch)
	case *LetRec:
		return findUnreadableInHole(n.Value, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Body, interpDepth, normMismatch)
	case *If:
		return findUnreadableInHole(n.Condition, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Then, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Else, interpDepth, normMismatch)
	case *Match:
		if findUnreadableInHole(n.Expr, interpDepth, normMismatch) {
			return true
		}
		for _, c := range n.Cases {
			if findUnreadableInHole(c.Guard, interpDepth, normMismatch) ||
				findUnreadableInHole(c.Body, interpDepth, normMismatch) {
				return true
			}
		}
		return false
	case *List:
		return anyUnreadable(n.Elements, interpDepth, normMismatch)
	case *Array:
		return anyUnreadable(n.Elements, interpDepth, normMismatch)
	case *Tuple:
		return anyUnreadable(n.Elements, interpDepth, normMismatch)
	case *Record:
		for _, f := range n.Fields {
			if findUnreadableInHole(f.Value, interpDepth, normMismatch) {
				return true
			}
		}
		return false
	case *RecordAccess:
		return findUnreadableInHole(n.Record, interpDepth, normMismatch)
	case *RecordUpdate:
		if findUnreadableInHole(n.Base, interpDepth, normMismatch) {
			return true
		}
		for _, f := range n.Fields {
			if findUnreadableInHole(f.Value, interpDepth, normMismatch) {
				return true
			}
		}
		return false
	case *QuasiQuote:
		for _, in := range n.Interpolations {
			if findUnreadableInHole(in.Expr, interpDepth, normMismatch) {
				return true
			}
		}
		return false
	case *Send:
		return findUnreadableInHole(n.Channel, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Value, interpDepth, normMismatch)
	case *Recv:
		return findUnreadableInHole(n.Channel, interpDepth, normMismatch)
	case *ForallExpr:
		return findUnreadableInHole(n.Lo, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Hi, interpDepth, normMismatch) ||
			findUnreadableInHole(n.Body, interpDepth, normMismatch)
	case *AssertStmt:
		return findUnreadableInHole(n.Condition, interpDepth, normMismatch)
	default:
		panic(fmt.Sprintf("findUnreadableInHole: unhandled expression node %T", e))
	}
}

func anyUnreadable(xs []Expr, interpDepth int, normMismatch func(string) bool) bool {
	for _, x := range xs {
		if findUnreadableInHole(x, interpDepth, normMismatch) {
			return true
		}
	}
	return false
}

type interpScopeUndo struct {
	name    string
	prev    Pos
	existed bool
}

type interpHygieneWalker struct {
	checkHole func(Expr) (string, bool)
	inScope   map[string]Pos
	undo      []interpScopeUndo
	err       error
}

func (w *interpHygieneWalker) bind(name string, pos Pos) {
	if !isInterpolationBuiltin(name) {
		return
	}
	prev, existed := w.inScope[name]
	w.undo = append(w.undo, interpScopeUndo{name: name, prev: prev, existed: existed})
	w.inScope[name] = pos
}

func (w *interpHygieneWalker) popTo(mark int) {
	for len(w.undo) > mark {
		top := w.undo[len(w.undo)-1]
		w.undo = w.undo[:len(w.undo)-1]
		if top.existed {
			w.inScope[top.name] = top.prev
		} else {
			delete(w.inScope, top.name)
		}
	}
}

func (w *interpHygieneWalker) params(ps []*Param) {
	for _, p := range ps {
		if p == nil {
			continue
		}
		w.bind(p.Name, p.Pos)
		walkPatternBinders(p.Pattern, w.bind)
	}
}

func (w *interpHygieneWalker) seq(exprs []Expr) {
	mark := len(w.undo)
	defer w.popTo(mark)
	for _, e := range exprs {
		if w.err != nil {
			return
		}
		switch n := e.(type) {
		case *Let:
			if n.Body == nil {
				w.expr(n.Value)
				w.bind(n.Name, n.Pos)
				continue
			}
		case *LetPattern:
			if n.Body == nil {
				w.expr(n.Value)
				walkPatternBinders(n.Pattern, w.bind)
				continue
			}
		case *LetRec:
			if n.Body == nil {
				w.bind(n.Name, n.Pos)
				w.expr(n.Value)
				continue
			}
		}
		w.expr(e)
	}
}

func (w *interpHygieneWalker) expr(e Expr) {
	if e == nil || w.err != nil {
		return
	}
	switch n := e.(type) {
	case *Identifier, *Hole, *Literal, *Error:
	case *Block:
		w.seq(n.Exprs)
	case *BinaryOp:
		w.expr(n.Left)
		w.expr(n.Right)
	case *UnaryOp:
		w.expr(n.Expr)
	case *Lambda:
		mark := len(w.undo)
		w.params(n.Params)
		w.expr(n.Body)
		w.popTo(mark)
	case *FuncLit:
		mark := len(w.undo)
		w.params(n.Params)
		w.expr(n.Body)
		w.popTo(mark)
	case *FuncCall:
		if parts, ok := InterpolationParts(n); ok {
			if len(w.inScope) > 0 {
				for _, p := range parts {
					if _, isLit := p.(*Literal); isLit {
						continue
					}
					if hole, ok := w.checkHole(p); !ok {
						w.err = formatInterpHygieneError(hole, p.Position(), w.inScope)
						return
					}
				}
			}
			for _, p := range parts {
				if call, isCall := p.(*FuncCall); isCall && len(call.Args) == 1 {
					w.expr(call.Args[0])
				}
			}
			return
		}
		w.expr(n.Func)
		for _, a := range n.Args {
			w.expr(a)
		}
	case *Let:
		w.expr(n.Value)
		mark := len(w.undo)
		w.bind(n.Name, n.Pos)
		w.expr(n.Body)
		w.popTo(mark)
	case *LetPattern:
		w.expr(n.Value)
		mark := len(w.undo)
		walkPatternBinders(n.Pattern, w.bind)
		w.expr(n.Body)
		w.popTo(mark)
	case *LetRec:
		mark := len(w.undo)
		w.bind(n.Name, n.Pos)
		w.expr(n.Value)
		w.expr(n.Body)
		w.popTo(mark)
	case *If:
		w.expr(n.Condition)
		w.expr(n.Then)
		w.expr(n.Else)
	case *Match:
		w.expr(n.Expr)
		for _, c := range n.Cases {
			mark := len(w.undo)
			walkPatternBinders(c.Pattern, w.bind)
			w.expr(c.Guard)
			w.expr(c.Body)
			w.popTo(mark)
		}
	case *List:
		for _, el := range n.Elements {
			w.expr(el)
		}
	case *Array:
		for _, el := range n.Elements {
			w.expr(el)
		}
	case *Tuple:
		for _, el := range n.Elements {
			w.expr(el)
		}
	case *Record:
		for _, f := range n.Fields {
			w.expr(f.Value)
		}
	case *RecordAccess:
		w.expr(n.Record)
	case *RecordUpdate:
		w.expr(n.Base)
		for _, f := range n.Fields {
			w.expr(f.Value)
		}
	case *QuasiQuote:
		for _, in := range n.Interpolations {
			w.expr(in.Expr)
		}
	case *Send:
		w.expr(n.Channel)
		w.expr(n.Value)
	case *Recv:
		w.expr(n.Channel)
	case *ForallExpr:
		w.expr(n.Lo)
		w.expr(n.Hi)
		mark := len(w.undo)
		w.bind(n.Var, n.Pos)
		w.expr(n.Body)
		w.popTo(mark)
	case *AssertStmt:
		w.expr(n.Condition)
	default:
		panic(fmt.Sprintf("interpHygieneWalker.expr: unhandled expression node %T", e))
	}
}

func formatInterpHygieneError(hole string, at Pos, bound map[string]Pos) error {
	names := make([]string, 0, len(bound))
	for n, pos := range bound {
		names = append(names, fmt.Sprintf("`%s` (bound at %s)", n, pos))
	}
	sort.Strings(names)
	return fmt.Errorf("the test harness cannot run this body: the interpolation hole `%s` (at %s) holds a brace or "+
		"quote spelled as an escape inside a string two holes deep, which can only be re-spelled as a call to the "+
		"builtin `show`/`concat_String`, and this body binds %s, which would capture that call. "+
		"Rename the binding, or bind the inner string with `let`", hole, at, strings.Join(names, " and "))
}

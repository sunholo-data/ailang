package pipeline

// #2297: a contract clause may not call, or hand on to a callback position,
// a parameter whose declared type WRITES a callback effect row — `! {IO}` or
// an effect variable `! {e}` — in any form: directly, through a `let` or a
// match binding of it, or inside a lambda. An unannotated callback
// (`(int) -> int`) is charged to the caller at the hand-off, as in a body, and
// `! {}` is pure.
//
// The row is read from the declaration as written, not from the clause's
// inferred types: inference may close an `{e}` it can no longer see (a `let`
// alias is generalised, and its instance's row is then a return-only row
// defaulted to empty), and a clause has to be rejected whatever inference
// made of it.

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// explicitParamRows maps each parameter of the surface function funcName
// whose declared type writes a callback effect row to the union of those
// rows (nil when it has none).
func explicitParamRows(surface *ast.File, funcName string) (map[string]*types.Row, error) {
	if surface == nil {
		return nil, nil
	}
	var out map[string]*types.Row
	for _, fn := range surface.Funcs {
		if fn == nil || fn.Name != funcName {
			continue
		}
		for _, p := range fn.Params {
			if p == nil || p.Pattern != nil || p.Type == nil {
				continue
			}
			row, err := writtenCallbackRow(p.Type)
			if err != nil {
				return nil, fmt.Errorf("parameter %s of %s: %w", p.Name, funcName, err)
			}
			if row != nil {
				if out == nil {
					out = make(map[string]*types.Row)
				}
				out[p.Name] = row
			}
		}
	}
	return out, nil
}

// writtenCallbackRow is the union of the effect rows written on the arrows of
// t that a value of type t can call or hand on: t itself, and arrows in its
// data positions (list, array, tuple, record, type arguments, a labelled
// base). It does not descend into an arrow's parameters or return. An
// unannotated arrow and `! {}` write nothing. Two different row variables
// keep the first: the clause is rejected either way.
// Cycle-safety: ast.Type is a finite syntax tree (no sharing, no cycles).
func writtenCallbackRow(t ast.Type) (*types.Row, error) {
	var out *types.Row
	var walk func(ast.Type) error
	walk = func(t ast.Type) error {
		switch x := t.(type) {
		case nil:
			return nil
		case *ast.SimpleType, *ast.TypeVar:
			return nil
		case *ast.FuncType:
			row, err := types.ElaborateEffectRowWithBudgets(x.Effects)
			if err != nil {
				return err
			}
			out = unionWritten(out, row)
			return nil
		case *ast.ListType:
			return walk(x.Element)
		case *ast.ArrayType:
			return walk(x.Element)
		case *ast.TupleType:
			for _, el := range x.Elements {
				if err := walk(el); err != nil {
					return err
				}
			}
			return nil
		case *ast.TypeApp:
			for _, a := range x.Args {
				if err := walk(a); err != nil {
					return err
				}
			}
			return nil
		case *ast.RecordType:
			for _, f := range x.Fields {
				if f != nil {
					if err := walk(f.Type); err != nil {
						return err
					}
				}
			}
			return nil
		case *ast.LabelledType:
			return walk(x.Base)
		default:
			panic(fmt.Sprintf("writtenCallbackRow: unhandled ast.Type %T", t))
		}
	}
	if err := walk(t); err != nil {
		return nil, err
	}
	return out, nil
}

// unionWritten is a ∪ b for rows that only need to say whether, and which,
// effects are required: on two different row variables it keeps a's.
func unionWritten(a, b *types.Row) *types.Row {
	if b == nil || len(b.Labels) == 0 && b.Tail == nil {
		return a
	}
	if a != nil && a.Tail != nil && b.Tail != nil && !a.Tail.Equals(b.Tail) {
		b = cloneEffectRow(b)
		b.Tail = nil
	}
	return unionRequiredEffectRows(a, b)
}

// withoutNames is explicit without names (they are rebound); nil stays nil.
func withoutNames(explicit map[string]*types.Row, names []string) map[string]*types.Row {
	if len(explicit) == 0 {
		return explicit
	}
	var out map[string]*types.Row
	for _, n := range names {
		if _, ok := explicit[n]; ok {
			if out == nil {
				out = make(map[string]*types.Row, len(explicit))
				for k, v := range explicit {
					out[k] = v
				}
			}
			delete(out, n)
		}
	}
	if out == nil {
		return explicit
	}
	return out
}

// explicitRowOf is the written row of the parameter (or alias of one) expr
// names in this scope; nil when it is not one.
func (c *effectCollector) explicitRowOf(expr core.CoreExpr) *types.Row {
	if v, ok := expr.(*core.Var); ok {
		return c.explicit[v.Name]
	}
	return nil
}

// rowsReadBy is the union of the written rows of the parameters and aliases
// expr reads, in a deterministic order; nil when it reads none.
func (c *effectCollector) rowsReadBy(expr core.CoreExpr) *types.Row {
	if len(c.explicit) == 0 || expr == nil {
		return nil
	}
	if v, ok := expr.(*core.Var); ok {
		return c.explicit[v.Name]
	}
	var names []string
	for n := range core.FreeVars(expr) {
		if c.explicit[n] != nil {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var row *types.Row
	for _, n := range names {
		row = unionWritten(row, c.explicit[n])
	}
	return row
}

// aliasOf is c with names bound to the written rows value reads in outer, the
// scope value is evaluated in. Binders that can carry a parameter away from
// its row: a let (and a letrec) generalises a bare variable — `let h = g` —
// so each instance's row is fresh and inference closes it; anything built
// from such an alias (`let t = (h, 1)`) and a match on it inherit the fresh
// row. So a let, a letrec binding and a match's pattern variables are aliased
// to every parameter or alias their value reads. Over-approximating marks
// only names that are then charged when CALLED or handed to a callback
// position, which a non-function never is (`let n = g(x)` is charged at the
// call). Lambda parameters, `forall`'s int variable and dictionary
// parameters are the other binders: a lambda applied to g (`(\h. h(x))(g)`)
// keeps g's row through unification, and `forall` binds an int (tested in
// clause_explicit_rows_test.go).
func (c *effectCollector) aliasOf(outer *effectCollector, value core.CoreExpr, names ...string) *effectCollector {
	row := outer.rowsReadBy(value)
	if row == nil || len(names) == 0 {
		return c
	}
	child := *c
	child.explicit = make(map[string]*types.Row, len(c.explicit)+len(names))
	for k, v := range c.explicit {
		child.explicit[k] = v
	}
	for _, n := range names {
		child.explicit[n] = unionWritten(child.explicit[n], row)
	}
	return &child
}

// aliasRec is the scope of a letrec's bindings (c, already shadowing their
// names) with each binding aliased to what its value reads in outer. A
// surface `letrec` binds one name (elaborate builds one RecBinding), so no
// binding of the group can alias another.
func (c *effectCollector) aliasRec(outer *effectCollector, bindings []core.RecBinding) *effectCollector {
	for _, b := range bindings {
		c = c.aliasOf(outer, b.Value, b.Name)
	}
	return c
}

// chargeExplicit adds to result the written row of a parameter app calls, or
// hands to a callback position (mask) of its callee.
func (c *effectCollector) chargeExplicit(result *types.Row, app *core.App, mask []bool) *types.Row {
	if len(c.explicit) == 0 {
		return result
	}
	result = unionWritten(result, c.explicitRowOf(app.Func))
	for i, arg := range app.Args {
		if i < len(mask) && mask[i] {
			result = unionWritten(result, c.explicitRowOf(arg))
		}
	}
	return result
}

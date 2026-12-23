package pipeline

import (
	"fmt"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

type effectValueLookup func(uint64) (types.Type, bool)

type latentMaskLookup func(uint64) (types.ApplicationEffects, bool)

type contractExtrasLookup func(uint64) (*types.Row, error)

type effectCollector struct {
	typeInfo     types.CoreTypeInfo
	declared     map[string]*types.Row
	shadowed     map[string]int // ref-counted local shadows of declared names (#2903)
	maskLookup   latentMaskLookup
	valueLookup  effectValueLookup
	lambdaLookup declaredLambdaLookup // source-declared lambda rows (#2238)
	// contractExtras charges a reference to a function value with what its
	// parameters' concrete contracts were instantiated with beyond the written
	// labels (types.ContractExtras, #2525). nil: none.
	contractExtras contractExtrasLookup
	capturedExtras **types.Row // if non-nil, extras() also accumulates here across Lambda boundaries
	invariant      *error
}

func (c *effectCollector) extras(expr core.CoreExpr) *types.Row {
	if c.contractExtras == nil || expr == nil {
		return nil
	}
	extras, err := c.contractExtras(expr.ID())
	if err != nil && *c.invariant == nil {
		*c.invariant = err
	}
	if extras != nil && c.capturedExtras != nil {
		*c.capturedExtras = c.union(*c.capturedExtras, extras)
	}
	return extras
}

// collectDeclared is collect for a top-level binding's value. For a `func`
// declaration (isFunc: it has a source signature) whose value is its lambda,
// the body's effects — row variables included — are what the declaration is
// checked against, so the own-tail rule below (which is about charging an
// ENCLOSING function) must not apply to it. A module-level `let` of a function
// literal has no signature: the literal's own annotation is checked by
// validateLambdaAnnotations, and the let is charged as an enclosing scope.
func (c *effectCollector) collectDeclared(value core.CoreExpr, isFunc bool) *types.Row {
	if lam, ok := value.(*core.Lambda); ok && isFunc {
		restore := c.shadow(lam.Params...)
		row := c.collect(lam.Body)
		restore()
		return row
	}
	return c.collect(value)
}

func collectRequiredEffects(expr core.CoreExpr, typeInfo types.CoreTypeInfo, declared map[string]*types.Row) *types.Row {
	return (&effectCollector{typeInfo: typeInfo, declared: declared, shadowed: make(map[string]int), invariant: new(error)}).collect(expr)
}

func noopRestore() {}

// Shadow declarations only inside the lexical scope of a binder. Top-level
// references keep their source rows, avoiding recursive inference contamination.
// Uses a shared ref-counted shadow set so shadowing is O(len(names)) instead of
// copying the entire declared map at every binder (#2903).
func (c *effectCollector) shadow(names ...string) func() {
	var added []string
	for _, name := range names {
		if _, ok := c.declared[name]; ok {
			if c.shadowed == nil {
				c.shadowed = make(map[string]int)
			}
			c.shadowed[name]++
			added = append(added, name)
		}
	}
	if len(added) == 0 {
		return noopRestore
	}
	return func() {
		for _, name := range added {
			if c.shadowed[name] <= 1 {
				delete(c.shadowed, name)
			} else {
				c.shadowed[name]--
			}
		}
	}
}

func (c *effectCollector) lookupDeclared(name string) (*types.Row, bool) {
	if c.shadowed[name] > 0 {
		return nil, false
	}
	row, found := c.declared[name]
	return row, found
}

func (c *effectCollector) latentEffects(expr core.CoreExpr) *types.Row {
	if v, ok := expr.(*core.Var); ok {
		if row, found := c.lookupDeclared(v.Name); found {
			return cloneEffectRow(row)
		}
	}
	if t, ok := c.effectType(expr); ok {
		return extractEffectFromType(t)
	}
	return nil
}

func (c *effectCollector) applicationEffects(app *core.App) types.ApplicationEffects {
	if c.maskLookup == nil {
		return types.ApplicationEffects{}
	}
	record, ok := c.maskLookup(app.ID())
	if !c.typeInfo.Has(app.ID()) || *c.invariant != nil {
		return record
	}
	// Every typed App publishes a record with an effect-row call row
	// (publishApplicationWithCallee): its absence is a compiler bug.
	if !ok || record.CallRow == nil || record.CallRow.Kind == nil || !record.CallRow.Kind.Equals(types.EffectRow) {
		*c.invariant = fmt.Errorf("internal invariant: missing or malformed ApplicationEffects (LatentParamMask) for typed application %d at %s", app.ID(), app.Span())
	} else if record.CallRow.Tail != nil && !record.CallTailOwned {
		*c.invariant = undeterminedCallRow(app) // #2324: reachable from source; fail closed
	}
	return record
}

func recBindingNames(bindings []core.RecBinding) []string {
	names := make([]string, len(bindings))
	for i, b := range bindings {
		names[i] = b.Name
	}
	return names
}

func patternBindingNames(pattern core.CorePattern) []string {
	var names []string
	var walk func(core.CorePattern)
	walk = func(p core.CorePattern) {
		switch p := p.(type) {
		case *core.VarPattern:
			names = append(names, p.Name)
		case *core.ConstructorPattern:
			for _, a := range p.Args {
				walk(a)
			}
		case *core.TuplePattern:
			for _, a := range p.Elements {
				walk(a)
			}
		case *core.ListPattern:
			for _, a := range p.Elements {
				walk(a)
			}
			if p.Tail != nil {
				walk(*p.Tail)
			}
		case *core.RecordPattern:
			for _, a := range p.Fields {
				walk(a)
			}
		}
	}
	walk(pattern)
	return names
}

func (c *effectCollector) effectType(expr core.CoreExpr) (types.Type, bool) {
	if c.valueLookup != nil {
		return c.valueLookup(expr.ID())
	}
	return c.typeInfo.Get(expr.ID())
}

func (c *effectCollector) union(a, b *types.Row) *types.Row {
	if _, err := types.CheckedUnionEffectRows(a, b); err != nil {
		if *c.invariant == nil {
			*c.invariant = err
		}
		return nil
	}
	return unionRequiredEffectRows(a, b)
}

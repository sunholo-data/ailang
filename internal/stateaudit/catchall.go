package stateaudit

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/types/exhaust"
)

// Transition coverage (design Component 4, D4). In a function (S, E) -> S
// (or -> Result[S, _] / Option[S]) over sum types, a match on the state, the
// event or the pair that ends in an unguarded catch-all arm is re-checked
// without that arm by exhaust.Check — the engine behind TC_MATCH_002. There
// is no second coverage algorithm.
//
// exhaust.Check's Missing is a set of witnesses, not an enumeration: for
// arms (Idle, Start), (Running, Stop) over a 3x3 space it returns only
// (Done, _), because Done is a missing head (Maranget §3.1). Every witness
// matches only uncovered values, so the audit adds each round's witnesses as
// arms and checks again until the match is exhaustive: the union is exactly
// what the catch-all covers — the same list TC_MATCH_002 would print one
// round at a time as arms are added. Without a universe, or when the engine
// cannot decide, coverage is "unknown", never "all explicit".

// maxHidden caps the hidden patterns reported for one match.
const maxHidden = 64

// transitionTypes returns, for a top-level function shaped (…, S, …, E, …)
// -> S over sum types, the nominal keys of its sum-type parameters; nil
// otherwise. A sum type is one the universe lists; without a universe, one
// that is not a record the module uses.
func (w *walker) transitionTypes(name string) map[string]bool {
	f := w.fnType(name)
	if f == nil {
		return nil
	}
	state := w.nominalType(resultState(f.Return))
	if state == "" || !w.isSum(state) {
		return nil
	}
	sums := map[string]bool{}
	for _, p := range f.Params {
		if k := w.nominalType(p); k != "" && w.isSum(k) {
			sums[k] = true
		}
	}
	if !sums[state] || len(sums) < 2 {
		return nil
	}
	return sums
}

// resultState unwraps Result[S, _] and Option[S] to S.
func resultState(t types.Type) types.Type {
	if app, ok := t.(*types.TApp); ok && len(app.Args) > 0 {
		if c, ok := app.Constructor.(*types.TCon); ok && (c.Name == "Result" || c.Name == "Option") {
			return app.Args[0]
		}
	}
	return t
}

func (w *walker) isSum(key string) bool {
	if w.in.Universe != nil {
		_, ok := w.in.Universe[key]
		return ok
	}
	return !w.recordKeys[key]
}

// coverageFindings reports, per catch-all match in a transition function,
// what the catch-all hides.
func (w *walker) coverageFindings() []Finding {
	var out []Finding
	trans := map[string]map[string]bool{}
	for _, ms := range w.matches {
		if ms.fn == "" {
			continue
		}
		sums, seen := trans[ms.fn]
		if !seen {
			sums = w.transitionTypes(ms.fn)
			trans[ms.fn] = sums
		}
		if sums == nil || !endsInCatchAll(ms.m) || !w.overState(ms.m, sums) {
			continue
		}
		out = append(out, w.hiddenPairs(ms))
	}
	return out
}

// overState reports whether a match's scrutinee is one of the sum-type
// parameters' types, or a tuple of them.
func (w *walker) overState(m *core.Match, sums map[string]bool) bool {
	t, ok := w.in.CoreTI.Get(m.Scrutinee.ID())
	if !ok {
		return false
	}
	if tup, ok := t.(*types.TTuple); ok {
		for _, e := range tup.Elements {
			if !sums[w.nominalType(e)] {
				return false
			}
		}
		return len(tup.Elements) > 0
	}
	return sums[w.nominalType(t)]
}

// endsInCatchAll: the last arm is unguarded and matches every value.
func endsInCatchAll(m *core.Match) bool {
	if len(m.Arms) < 2 {
		return false
	}
	last := m.Arms[len(m.Arms)-1]
	return last.Guard == nil && catchAll(last.Pattern)
}

func catchAll(p core.CorePattern) bool {
	switch p := p.(type) {
	case *core.WildcardPattern, *core.VarPattern:
		return true
	case *core.TuplePattern:
		for _, e := range p.Elements {
			if !catchAll(e) {
				return false
			}
		}
		return true
	}
	return false
}

// hiddenPairs runs exhaust.Check on the arms before the catch-all.
func (w *walker) hiddenPairs(ms *matchSite) Finding {
	fd := Finding{Kind: KindHiddenPairs, Function: ms.fn, Context: ms.arms, Lines: sortedLines([]int{line(ms.m)})}
	if w.in.Universe == nil {
		fd.Coverage = CoverageUnknown
		return fd
	}
	arms := make([]exhaust.Arm, 0, len(ms.m.Arms)-1)
	for _, a := range ms.m.Arms[:len(ms.m.Arms)-1] {
		p, err := patternOf(a.Pattern)
		if err != nil {
			fd.Coverage = CoverageUnknown
			return fd
		}
		arms = append(arms, exhaust.Arm{Pattern: p, Guarded: a.Guard != nil})
	}
	hidden, truncated, err := HiddenPatterns(arms, exhaust.StaticUniverse(w.in.Universe), maxHidden)
	if err != nil {
		fd.Coverage = CoverageUnknown
		return fd
	}
	for _, p := range hidden {
		fd.Hidden = append(fd.Hidden, exhaust.Render(p))
	}
	fd.Truncated = truncated
	return fd
}

// HiddenPatterns returns the values no arm covers, as patterns, by calling
// exhaust.Check repeatedly with each round's Missing witnesses added as
// arms, until the match is exhaustive or limit patterns are found
// (truncated). An error from the engine means unknown.
func HiddenPatterns(arms []exhaust.Arm, u exhaust.Universe, limit int) ([]exhaust.Pattern, bool, error) {
	var hidden []exhaust.Pattern
	cur := append([]exhaust.Arm(nil), arms...)
	for {
		res, err := exhaust.Check(cur, u, exhaust.Options{MaxWitnesses: limit})
		if err != nil {
			return nil, false, err
		}
		if res.Exhaustive || len(res.Missing) == 0 {
			return hidden, false, nil
		}
		for _, p := range res.Missing {
			if len(hidden) >= limit {
				return hidden, true, nil
			}
			hidden = append(hidden, p)
			cur = append(cur, exhaust.Arm{Pattern: p})
		}
	}
}

// renderArm renders an enclosing arm's pattern for a finding's context.
func renderArm(p core.CorePattern) string {
	if q, err := patternOf(p); err == nil {
		return exhaust.Render(q)
	}
	return p.String()
}

// patternOf converts a type-checked Core pattern to exhaust's form, naming
// each constructor's ADT by the NominalKey the checker stamped on it — the
// universe's key, as the checker's own conversion does.
func patternOf(p core.CorePattern) (exhaust.Pattern, error) {
	switch p := p.(type) {
	case *core.ConstructorPattern:
		if p.TypeName == "" {
			return nil, fmt.Errorf("stateaudit: unstamped constructor pattern %s", p.Name)
		}
		args, err := patternsOf(p.Args)
		if err != nil {
			return nil, err
		}
		return exhaust.Ctor{TypeName: types.NominalKey(p.TypeModule, p.TypeName), Name: p.Name, Args: args}, nil
	case *core.TuplePattern:
		elems, err := patternsOf(p.Elements)
		if err != nil {
			return nil, err
		}
		return exhaust.Tuple{Elems: elems}, nil
	case *core.ListPattern:
		elems, err := patternsOf(p.Elements)
		if err != nil {
			return nil, err
		}
		l := exhaust.List{Elems: elems}
		if p.Tail != nil {
			if l.Rest, err = patternOf(*p.Tail); err != nil {
				return nil, err
			}
		}
		return l, nil
	case *core.RecordPattern:
		fields := make(map[string]exhaust.Pattern, len(p.Fields))
		for f, fp := range p.Fields {
			q, err := patternOf(fp)
			if err != nil {
				return nil, err
			}
			fields[f] = q
		}
		return exhaust.Record{Fields: fields}, nil
	}
	return exhaust.FromCore(p)
}

func patternsOf(ps []core.CorePattern) ([]exhaust.Pattern, error) {
	out := make([]exhaust.Pattern, len(ps))
	for i, p := range ps {
		q, err := patternOf(p)
		if err != nil {
			return nil, err
		}
		out[i] = q
	}
	return out, nil
}

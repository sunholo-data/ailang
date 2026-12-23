package types

import (
	"maps"
	"slices"
)

// One definition of "the variables that occur in a type".
//
// Hindley-Milner generalisation asks two questions of the same type forms:
// which variables occur in the type being generalised, and which of them the
// environment owns. The rule is sound only if both answers come from the same
// definition of "occur". They used to come from separate switch statements that
// drifted apart. The environment walk had no case for records (closed or open),
// record rows or type applications, so a variable owned by an enclosing
// parameter of type `{name: a}`, `{name: a, ...}` or `Option[a]` was invisible
// to it. `let q = p` then generalised `a`, and `q.name + 1` type-checked
// against a string field (PR #2209 review; the closed-record and Option forms
// predate that PR).
//
// varWalker (walkType) is now the only traversal. Every collector of free
// variables is a filter over it: the generalisation side (generalizableVars,
// freeEffectRowVarsInType), the environment side (collectFreeTypeVars and the
// row walks behind TypeEnv's memoised sets), instantiation's kind lookup
// (recordRowNames) and the module-boundary canonicaliser (CanonicalizeScheme).
// TestFreeVars_EveryTypeConstructorIsWalked fails when a Type implementation
// is added without a case here.

// varSort classifies a variable occurrence.
type varSort int

const (
	sortType varSort = iota
	sortRecordRow
	sortEffectRow
)

func sortOfKind(k Kind) varSort {
	switch {
	case k == nil:
		return sortType
	case k.Equals(RecordRow):
		return sortRecordRow
	case k.Equals(EffectRow):
		return sortEffectRow
	default:
		return sortType
	}
}

type varOccurrence struct {
	name string
	sort varSort
	row  bool // occurs as a row variable (RowVar or a row tail), not a TVar/TVar2
}

// varWalker is the one traversal. walkType visits every variable occurrence
// in a type (a name can be visited more than once). With ordered set, record
// fields and row labels are visited in sorted label order, which canonical
// naming needs; the collectors that only build sets skip the sort, because
// they run on every binding of every environment frame.
//
// Cycle-safe: visited (pointer identity) stops at any node already walked.
type varWalker struct {
	ordered bool
	visited nodeSet
	visit   func(name string, s varSort, row bool)
}

// nodeSet is a set of type nodes by pointer identity. Most types have a
// handful of nodes, so the first ones live in an inline array and a map is
// only allocated for large types; this walk runs on every binding of every
// environment frame.
type nodeSet struct {
	small [16]Type
	n     int
	big   map[Type]bool
}

// add records t and reports whether it was already present.
func (s *nodeSet) add(t Type) bool {
	if s.big != nil {
		if s.big[t] {
			return true
		}
		s.big[t] = true
		return false
	}
	for i := 0; i < s.n; i++ {
		if s.small[i] == t {
			return true
		}
	}
	if s.n < len(s.small) {
		s.small[s.n] = t
		s.n++
		return false
	}
	s.big = make(map[Type]bool, 2*len(s.small))
	for _, x := range s.small {
		s.big[x] = true
	}
	s.big[t] = true
	return false
}

func (w *varWalker) walkFields(fields map[string]Type) {
	if !w.ordered {
		for _, ft := range fields {
			w.walkType(ft)
		}
		return
	}
	for _, f := range slices.Sorted(maps.Keys(fields)) {
		w.walkType(fields[f])
	}
}

func (w *varWalker) walkRow(r *Row) {
	if r == nil || w.visited.add(r) {
		return
	}
	w.walkFields(r.Labels)
	if r.Tail != nil {
		w.visit(r.Tail.Name, sortOfKind(r.Tail.Kind), true)
	}
}

func (w *varWalker) walkType(t Type) {
	if t == nil {
		return
	}
	if row, ok := t.(*Row); ok {
		w.walkRow(row)
		return
	}
	if w.visited.add(t) {
		return
	}
	switch typ := t.(type) {
	case *TVar:
		w.visit(typ.Name, sortType, false)
	case *TVar2:
		w.visit(typ.Name, sortOfKind(typ.Kind), false)
	case *RowVar:
		w.visit(typ.Name, sortOfKind(typ.Kind), true)
	case *TCon:
		// no variables
	case *TFunc2:
		for _, p := range typ.Params {
			w.walkType(p)
		}
		w.walkType(typ.Return)
		w.walkRow(typ.EffectRow)
	case *TList:
		w.walkType(typ.Element)
	case *TArray:
		w.walkType(typ.Element)
	case *TMap:
		w.walkType(typ.Key)
		w.walkType(typ.Value)
	case *TTuple:
		for _, e := range typ.Elements {
			w.walkType(e)
		}
	case *TApp:
		w.walkType(typ.Constructor)
		for _, a := range typ.Args {
			w.walkType(a)
		}
	case *TRecord:
		w.walkFields(typ.Fields)
		w.walkType(typ.Row)
	case *TRecord2:
		w.walkRow(typ.Row)
	case *TRecordOpen:
		w.walkFields(typ.Fields)
		w.walkType(typ.Row)
	case *TLabelled:
		w.walkType(typ.Inner)
	}
}

// forEachVar runs the traversal over t, calling visit for each occurrence.
func forEachVar(t Type, ordered bool, visit func(name string, s varSort, row bool)) {
	switch typ := t.(type) {
	case nil, *TCon:
		return
	case *TVar:
		visit(typ.Name, sortType, false)
		return
	case *TVar2:
		visit(typ.Name, sortOfKind(typ.Kind), false)
		return
	case *RowVar:
		visit(typ.Name, sortOfKind(typ.Kind), true)
		return
	}
	w := varWalker{ordered: ordered, visit: visit}
	w.walkType(t)
}

// hasFreeTypeVar reports whether t contains any non-row type variable without
// allocating a map (#2903).
func hasFreeTypeVar(t Type) bool {
	switch typ := t.(type) {
	case nil, *TCon, *RowVar:
		return false
	case *TVar:
		return typ.Name != ""
	case *TVar2:
		return typ.Name != ""
	}
	found := false
	forEachVar(t, false, func(name string, _ varSort, row bool) {
		if !row && name != "" {
			found = true
		}
	})
	return found
}

// typeVarOccurrences lists every variable occurring in t, once each, in a
// fixed order: function params left to right, then the return, then the effect
// row; record fields, row labels and effect labels in sorted label order, each
// row's tail after its labels.
func typeVarOccurrences(t Type) []varOccurrence {
	var out []varOccurrence
	seen := map[string]bool{}
	forEachVar(t, true, func(name string, s varSort, row bool) {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, varOccurrence{name, s, row})
		}
	})
	return out
}

// The is*Occ predicates are the filters the collectors below apply to the
// traversal.
func isTypeVarOcc(o varOccurrence) bool   { return !o.row }
func isRowOcc(o varOccurrence) bool       { return o.row }
func isEffectRowOcc(o varOccurrence) bool { return o.row && o.sort == sortEffectRow }
func isRecordRowOcc(o varOccurrence) bool { return o.row && o.sort == sortRecordRow }

// collectVars adds to free every variable of t that keep accepts, except the
// names in bound (a scheme's quantifiers).
func collectVars(t Type, free map[string]bool, keep func(varOccurrence) bool, bound []string) {
	forEachVar(t, false, func(name string, s varSort, row bool) {
		if name != "" && keep(varOccurrence{name, s, row}) && !slices.Contains(bound, name) {
			free[name] = true
		}
	})
}

// collectFreeTypeVars adds the type variables of t to free.
func collectFreeTypeVars(t Type, free map[string]bool) {
	collectVars(t, free, isTypeVarOcc, nil)
}

// freeTypeVars returns the type variables of t.
func freeTypeVars(t Type) map[string]bool {
	free := make(map[string]bool)
	collectFreeTypeVars(t, free)
	return free
}

// freeRowVars returns the row variables of every kind occurring in r.
func freeRowVars(r *Row) map[string]bool {
	free := make(map[string]bool)
	if r != nil {
		collectVars(r, free, isRowOcc, nil)
	}
	return free
}

// freeEffectRowVarsInType returns the EffectRow-kinded row variables of a
// complete type: outer and nested callback effect rows, and rows nested in
// collections, tuples, records (closed and open), labels and type applications.
// M-EFFECT-ROW-SHOW-INTERP (#386) Section B quantifies these so each use of a
// row-polymorphic combinator gets fresh rows.
func freeEffectRowVarsInType(t Type) map[string]bool {
	free := make(map[string]bool)
	collectVars(t, free, isEffectRowOcc, nil)
	return free
}

// recordRowNames adds to out the record-kinded row variables of t.
// Instantiation uses it to freshen each quantified row with its own kind.
func recordRowNames(t Type, out map[string]bool) {
	collectVars(t, out, isRecordRowOcc, nil)
}

// generalizableVars returns, in first-appearance order, the type variables and
// the record-row variables occurring anywhere in t. Effect rows are generalised
// separately (freeEffectRowVarsInType). The environment side of the same
// question is TypeEnv.ownedVars, built from the same traversal.
func generalizableVars(t Type) (typeVars, recordRows []string) {
	for _, o := range typeVarOccurrences(t) {
		switch {
		case isTypeVarOcc(o):
			typeVars = append(typeVars, o.name)
		case isRecordRowOcc(o):
			recordRows = append(recordRows, o.name)
		}
	}
	return typeVars, recordRows
}

// varsUnderSubstitution returns the variables an environment owns once sub is
// applied to it: each variable of the given owned sets, plus every variable of
// what sub maps it to. Generalisation withholds these. Nil sets are skipped.
//
// Walks sub bindings directly with shared visited/visiting sets instead of
// allocating substituted types and occurrence slices per variable (#2361).
// The returned map may alias a single non-empty owned set when sub introduces
// no additional variables; callers must treat it as read-only.
func varsUnderSubstitution(sub Substitution, owned ...map[string]bool) map[string]bool {
	// Identify if there is a single non-empty input set (the common case).
	var single map[string]bool
	nonEmpty := 0
	for _, set := range owned {
		if len(set) > 0 {
			single = set
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		return nil
	}
	if len(sub) == 0 && nonEmpty == 1 {
		return single
	}
	// Fast path for a single owned set: check whether sub introduces any new
	// variable beyond single before allocating out/visited/active (#2361).
	if nonEmpty == 1 && !subAddsVarOutside(sub, single) {
		return single
	}
	out := make(map[string]bool, len(single))
	var visited, active map[Type]bool
	for _, set := range owned {
		for v := range set {
			out[v] = true
			if t, ok := sub[v]; ok {
				if isLeafOrNil(t) {
					if x := followVarChain(t, sub); x != nil {
						if name := freeLeafVarName(x); name != "" {
							out[name] = true
							continue
						}
						if _, isCon := x.(*TCon); isCon {
							continue
						}
						t = x
					} else {
						continue
					}
				}
				if visited == nil {
					visited = make(map[Type]bool)
					active = make(map[Type]bool)
				}
				collectVarsUnderSub(t, sub, out, visited, active)
			}
		}
	}
	return out
}

func isLeafOrNil(t Type) bool {
	switch t.(type) {
	case nil, *TCon, *TVar, *TVar2:
		return true
	}
	return false
}

func freeLeafVarName(t Type) string {
	switch v := t.(type) {
	case *TVar:
		return v.Name
	case *TVar2:
		return v.Name
	}
	return ""
}

// subAddsVarOutside reports whether following sub on any variable in base
// could introduce a variable not already present in base (conservatively
// returns true for complex compound types or cycles).
func subAddsVarOutside(sub Substitution, base map[string]bool) bool {
	for v := range base {
		t, ok := sub[v]
		if !ok {
			continue
		}
		if typeAddsVarOutside(t, sub, base, 0) {
			return true
		}
	}
	return false
}

func typeAddsVarOutside(t Type, sub Substitution, base map[string]bool, depth int) bool {
	if depth > 16 {
		return true
	}
	switch x := t.(type) {
	case nil, *TCon:
		return false
	case *TList:
		return typeAddsVarOutside(x.Element, sub, base, depth+1)
	case *TArray:
		return typeAddsVarOutside(x.Element, sub, base, depth+1)
	case *TVar, *TVar2:
		cur := t
		steps := 0
		for {
			name := freeLeafVarName(cur)
			if name == "" {
				return typeAddsVarOutside(cur, sub, base, depth+1)
			}
			next, has := sub[name]
			if !has {
				return !base[name]
			}
			steps++
			if steps > len(sub) {
				return true
			}
			cur = next
		}
	default:
		return true
	}
}

// collectVarsUnderSub records into out every variable name that remains free in
// safeSubstitute(t, sub), without allocating intermediate substituted types.
func collectVarsUnderSub(t Type, sub Substitution, out map[string]bool, visited, active map[Type]bool) {
	if t == nil || visited[t] {
		return
	}
	if active[t] {
		// Cycle break matches safeSubstitute returning t unchanged.
		switch v := t.(type) {
		case *TVar:
			if v.Name != "" {
				out[v.Name] = true
			}
		case *TVar2:
			if v.Name != "" {
				out[v.Name] = true
			}
		case *RowVar:
			if v.Name != "" {
				out[v.Name] = true
			}
		}
		return
	}
	switch x := t.(type) {
	case *TCon:
		return
	case *TVar:
		if next, ok := sub[x.Name]; ok {
			active[t] = true
			collectVarsUnderSub(next, sub, out, visited, active)
			delete(active, t)
			return
		}
		if x.Name != "" {
			out[x.Name] = true
		}
		return
	case *TVar2:
		if next, ok := sub[x.Name]; ok {
			active[t] = true
			collectVarsUnderSub(next, sub, out, visited, active)
			delete(active, t)
			return
		}
		if x.Name != "" {
			out[x.Name] = true
		}
		return
	case *RowVar:
		if next, ok := sub[x.Name]; ok {
			active[t] = true
			collectVarsUnderSub(next, sub, out, visited, active)
			delete(active, t)
			return
		}
		if x.Name != "" {
			out[x.Name] = true
		}
		return
	}
	active[t] = true
	switch x := t.(type) {
	case *TList:
		collectVarsUnderSub(x.Element, sub, out, visited, active)
	case *TArray:
		collectVarsUnderSub(x.Element, sub, out, visited, active)
	case *TMap:
		collectVarsUnderSub(x.Key, sub, out, visited, active)
		collectVarsUnderSub(x.Value, sub, out, visited, active)
	case *TTuple:
		for _, e := range x.Elements {
			collectVarsUnderSub(e, sub, out, visited, active)
		}
	case *TFunc2:
		for _, p := range x.Params {
			collectVarsUnderSub(p, sub, out, visited, active)
		}
		collectVarsUnderSub(x.Return, sub, out, visited, active)
		if x.EffectRow != nil {
			collectVarsUnderSub(x.EffectRow, sub, out, visited, active)
		}
	case *TRecord:
		for _, ft := range x.Fields {
			collectVarsUnderSub(ft, sub, out, visited, active)
		}
		if x.Row != nil {
			collectVarsUnderSub(x.Row, sub, out, visited, active)
		}
	case *TRecordOpen:
		for _, ft := range x.Fields {
			collectVarsUnderSub(ft, sub, out, visited, active)
		}
		if x.Row != nil {
			collectVarsUnderSub(x.Row, sub, out, visited, active)
		}
	case *TRecord2:
		if x.Row != nil {
			collectVarsUnderSub(x.Row, sub, out, visited, active)
		}
	case *Row:
		for _, ft := range x.Labels {
			collectVarsUnderSub(ft, sub, out, visited, active)
		}
		if x.Tail != nil {
			if x.Kind.Equals(RecordRow) {
				seen := map[string]bool{}
				tail := x.Tail
				for tail != nil && !seen[tail.Name] {
					seen[tail.Name] = true
					next, ok := sub[tail.Name]
					if !ok {
						if tail.Name != "" {
							out[tail.Name] = true
						}
						break
					}
					switch n := next.(type) {
					case *Row:
						for k, v := range n.Labels {
							if _, has := x.Labels[k]; !has {
								collectVarsUnderSub(v, sub, out, visited, active)
							}
						}
						tail = n.Tail
					case *RowVar:
						tail = n
					case *TVar2:
						tail = &RowVar{Name: n.Name, Kind: RecordRow}
					default:
						if tail.Name != "" {
							out[tail.Name] = true
						}
						tail = nil
					}
				}
			} else if tailSub, ok := sub[x.Tail.Name]; ok {
				// Effect rows keep one-hop resolution (matching safeSubstitute).
				switch sr := tailSub.(type) {
				case *Row:
					for _, v := range sr.Labels {
						collectVarsUnderSub(v, sub, out, visited, active)
					}
					if sr.Tail != nil && sr.Tail.Name != "" {
						out[sr.Tail.Name] = true
					}
				case *RowVar:
					if sr.Name != "" {
						out[sr.Name] = true
					}
				}
			} else if x.Tail.Name != "" {
				out[x.Tail.Name] = true
			}
		}
	case *TApp:
		collectVarsUnderSub(x.Constructor, sub, out, visited, active)
		for _, a := range x.Args {
			collectVarsUnderSub(a, sub, out, visited, active)
		}
	default:
		for _, o := range typeVarOccurrences(ApplySubstitution(sub, t)) {
			out[o.name] = true
		}
	}
	delete(active, t)
	if len(active) == 0 {
		visited[t] = true
	}
}

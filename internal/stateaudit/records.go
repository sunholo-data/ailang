package stateaudit

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/types"
)

// stateRecord is a record type S declared in the module that at least one
// top-level function takes as a parameter and returns (design Component 1).
// Imported records are out of scope.
type stateRecord struct {
	key      string // NominalKey
	name     string
	through  []string // the functions (…, S, …) -> S, sorted
	exported bool
}

// fnType is the function type CoreTI gives a top-level declaration.
func (w *walker) fnType(name string) *types.TFunc2 {
	v := w.fnValue[name]
	lam := topLambda(v)
	if lam == nil {
		return nil
	}
	t, ok := w.in.CoreTI.Get(lam.ID())
	if !ok {
		return nil
	}
	f, _ := t.(*types.TFunc2)
	return f
}

// stateRecords returns the module's state records, sorted by name.
func (w *walker) stateRecords() []*stateRecord {
	byKey := map[string]*stateRecord{}
	for _, name := range w.topFns {
		f := w.fnType(name)
		if f == nil {
			continue
		}
		ret := w.nominalType(f.Return)
		if ret == "" || !w.recordKeys[ret] {
			continue
		}
		mod, recName := types.SplitNominalKey(ret)
		if mod != w.in.Module {
			continue
		}
		takes := false
		for _, p := range f.Params {
			if w.nominalType(p) == ret {
				takes = true
			}
		}
		if !takes {
			continue
		}
		s := byKey[ret]
		if s == nil {
			s = &stateRecord{key: ret, name: recName, exported: w.in.ExportedTypes[recName]}
			byKey[ret] = s
		}
		s.through = append(s.through, name)
	}
	out := make([]*stateRecord, 0, len(byKey))
	for _, s := range byKey {
		sort.Strings(s.through)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// fieldsOfKind lists a record's fields of one kind ("string", "bool"), sorted.
func (w *walker) fieldsOfKind(rec, kind string) []string {
	var out []string
	for f, k := range w.fieldTypes[rec] {
		if k == kind {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// sortedLines returns the distinct positive lines, sorted.
func sortedLines(ls []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, l := range ls {
		if l > 0 && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	sort.Ints(out)
	return out
}

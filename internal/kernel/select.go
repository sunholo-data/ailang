package kernel

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// EligibilityReport summarizes static WASM numeric kernel eligibility for a
// lowered program without emitting or loading WebAssembly machine code.
type EligibilityReport struct {
	Eligible []string          // sorted canonical function names eligible for compilation
	Refused  map[string]string // canonical function name -> refusal reason
}

// InspectEligibility statically checks which functions in p qualify for WASM
// numeric kernel compilation and records per-function refusal reasons.
//
// When o.Keep is set, all non-intrinsic functions remain visible as callees so
// cross-module calls are classified accurately, while only functions accepted
// by o.Keep are reported in Eligible and Refused.
func InspectEligibility(p *stmt.Program, o Options) EligibilityReport {
	keep := o.Keep
	scanOpts := o
	scanOpts.Keep = nil
	a := analyse(p, scanOpts)

	targets := make([]string, 0, len(a.decls))
	for _, name := range sortedKeys(a.decls) {
		if keep == nil || keep(name) {
			targets = append(targets, name)
		}
	}
	chosen := a.choose(targets)
	eligibleSet := make(map[string]bool, len(chosen))
	for _, f := range chosen {
		eligibleSet[f.name] = true
	}

	var eligible []string
	refused := make(map[string]string)
	for _, name := range targets {
		if eligibleSet[name] {
			eligible = append(eligible, name)
		} else if reason := a.why[name]; reason != "" {
			refused[name] = reason
		}
	}
	return EligibilityReport{Eligible: eligible, Refused: refused}
}

// analysis finds out which functions of a program can be compiled. It looks at a
// function when somebody asks for it, or for one that calls it, and only once.
type analysis struct {
	ts    *typeSet
	hs    *helpers // of code that is thrown away
	decls map[string]*stmt.FuncDecl
	all   map[string]*fn    // those looked at, or called by them, and not refused
	seen  map[string]bool   // those looked at
	fresh map[string]*fn    // of all, those that settle has not looked at
	why   map[string]string // why the others are refused
}

func analyse(p *stmt.Program, o Options) *analysis {
	a := &analysis{
		hs: newHelpers(0, o.Stress), decls: make(map[string]*stmt.FuncDecl, len(p.FuncDecls)),
		all: map[string]*fn{}, seen: map[string]bool{}, fresh: map[string]*fn{}, why: map[string]string{},
	}
	adts := ownTypes(p)
	if o.Types != nil {
		adts = func(module, name string) *bytecode.ADTType {
			i := slices.IndexFunc(o.Types, func(t *bytecode.ADTType) bool { return t.Module == module && t.Name == name })
			if i < 0 {
				return nil
			}
			return o.Types[i]
		}
	}
	a.ts = newTypeSet(p, adts)
	for i := range p.FuncDecls {
		fd := &p.FuncDecls[i]
		name := canon(fd.Module, fd.Name)
		if o.Keep != nil && !o.Keep(name) || intrinsic[name] || isMaths(name) {
			continue
		}
		a.decls[name] = fd
	}
	return a
}

// find returns the function, or nil if it is refused or there is none.
func (a *analysis) find(name string) *fn {
	if f := a.all[name]; f != nil || a.why[name] != "" {
		return f
	}
	fd := a.decls[name]
	if fd == nil {
		return nil
	}
	f := &fn{name: name, fd: fd, moved: map[int]bool{}}
	if err := f.signature(a.ts); err != nil {
		a.drop(f, err)
		return nil
	}
	a.all[name] = f
	return f
}

func (a *analysis) drop(f *fn, err error) {
	a.why[f.name] = err.Error()
	delete(a.all, f.name)
	delete(a.fresh, f.name)
}

// visit looks at a function and what it calls. It stops at the first refusal,
// because what calls a refused function is refused.
func (a *analysis) visit(name string) {
	f := a.find(name)
	if f == nil || a.seen[name] {
		return
	}
	a.seen[name], a.fresh[name] = true, f
	if err := compileFunc(a.ts, a.hs, a.find, f); err != nil {
		a.drop(f, err)
		return
	}
	for _, callee := range sortedKeys(f.calls) {
		if a.visit(callee); a.all[callee] == nil {
			a.drop(f, fmt.Errorf("line %d: calls %s", f.fd.Line, callee))
			return
		}
	}
}

// choose returns those of names that can be compiled and all they call, sorted
// by name. They are copies, because a Module keeps them and write changes them.
func (a *analysis) choose(names []string) []*fn {
	for _, name := range names {
		a.visit(name)
	}
	a.settle()
	chosen := map[string]*fn{}
	var add func(name string)
	add = func(name string) {
		if f := a.all[name]; f != nil && chosen[name] == nil {
			g := *f
			chosen[name] = &g
			for callee := range f.calls {
				add(callee)
			}
		}
	}
	for _, name := range names {
		add(name)
	}
	fs := sorted(chosen)
	for i, f := range fs {
		f.idx, f.heavy = i, f.loops
		f.plain = !f.grows && f.res.seqs == 0
	}
	for changed := true; changed; {
		changed = false
		for _, f := range fs {
			for callee := range f.calls {
				if chosen[callee].heavy && !f.heavy {
					f.heavy, changed = true, true
				}
			}
		}
	}
	return fs
}

// settle refuses what visit could not know yet: a function in a cycle of calls
// with a refused one, and a tail call that can come back. The VM replaces the
// frame for that, and a WebAssembly call would add one.
func (a *analysis) settle() {
	for changed := true; changed; {
		changed = false
		for _, f := range sorted(a.fresh) {
			for _, callee := range sortedKeys(f.calls) {
				if a.all[callee] == nil {
					a.drop(f, fmt.Errorf("line %d: calls %s", f.fd.Line, callee))
				} else if f.tails[callee] && reaches(a.all, callee, f.name, map[string]bool{}) {
					a.drop(f, fmt.Errorf("line %d: %s and %s call each other in tail position", f.fd.Line, f.name, callee))
				} else {
					continue
				}
				changed = true
				break
			}
		}
	}
	clear(a.fresh)
}

// write writes the code of fs, which choose returned, and of their helpers.
func (a *analysis) write(fs []*fn, stress bool) *helpers {
	all := make(map[string]*fn, len(fs))
	for _, f := range fs {
		all[f.name] = f
	}
	thinOut(all)
	hs := newHelpers(len(hostFuncs)+len(fs), stress)
	hs.pins = a.hs.pins
	find := func(name string) *fn { return all[name] }
	for _, f := range fs {
		if err := compileFunc(a.ts, hs, find, f); err != nil {
			panic(fmt.Sprintf("kernel: %s compiled once and then not: %v", f.name, err))
		}
	}
	return hs
}

func sorted(all map[string]*fn) []*fn {
	fs := make([]*fn, 0, len(all))
	for _, name := range sortedKeys(all) {
		fs = append(fs, all[name])
	}
	return fs
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func reaches(all map[string]*fn, from, to string, seen map[string]bool) bool {
	f := all[from]
	if from == to || f == nil || seen[from] {
		return from == to
	}
	seen[from] = true
	for callee := range f.calls {
		if reaches(all, callee, to, seen) {
			return true
		}
	}
	return false
}

package compiler

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Session is what has been compiled so far of a program that comes in parts, one
// module after another (bytecode.BytecodeImage.Grown). It never changes: to add a
// part gives a new Session. That must not happen on two goroutines at once.
type Session struct {
	Image *bytecode.BytecodeImage
	known *tables
	units []*Unit // the modules, in the order they were first added
}

// NewSession returns a session without modules.
func NewSession() *Session {
	return &Session{Image: bytecode.NewImage(), known: newTables()}
}

// Unit is a module as it was compiled once.
type Unit struct {
	Module string
	// Bindings are the names of its top-level bindings, and First the prototype
	// of the first of them. The others follow it, and then what they contain.
	Bindings []string
	First    int
	End      int // the prototype after the last one

	types []stmt.TypeDecl
}

// Binding returns the prototype of a top-level binding, or -1.
func (u *Unit) Binding(name string) int {
	// The last one: a module may bind a name twice.
	for i := len(u.Bindings) - 1; i >= 0; i-- {
		if u.Bindings[i] == name {
			return u.First + i
		}
	}
	return -1
}

// Add compiles a part of the program that no other part can refer to by name.
// scope gives it more names than those of the modules.
//
// A function that does not compile is no error until something calls it.
func (s *Session) Add(prog *stmt.Program, module string, scope map[string]int) (*Session, *Unit, error) {
	return s.add(s.known.copied(), prog, module, scope)
}

// AddModule compiles a module, which later parts can refer to. If the session has
// it already, what was compiled against it keeps the form it had.
func (s *Session) AddModule(prog *stmt.Program, module string) (*Session, *Unit, error) {
	known, at := s.known.copied(), len(s.units)
	for i, u := range s.units {
		if u.Module == module {
			at = i
			for _, name := range u.Bindings {
				delete(known.funcIdx, canonicalFuncName(module, name))
			}
		}
	}
	replaced := at < len(s.units)
	if replaced && (len(s.units[at].types) > 0 || len(prog.TypeDecls) > 0) {
		// The types of all modules again, but for those that go.
		funcs := known.funcIdx
		known = newTables()
		known.funcIdx = funcs
		img := s.Image.Grown() // it has them, so nothing is added
		for i, u := range s.units {
			if i != at {
				known.addTypes(img, u.types)
			}
		}
	}
	next, unit, err := s.add(known, prog, module, nil)
	if err != nil {
		return nil, nil, err
	}
	next.units = slices.Clone(s.units)
	if replaced {
		next.units[at] = unit
	} else {
		next.units = append(next.units, unit)
	}
	next.known = known
	return next, unit, nil
}

func (s *Session) add(known *tables, prog *stmt.Program, module string, scope map[string]int) (*Session, *Unit, error) {
	img, inScope := s.Image.Grown(), known
	if len(scope) > 0 {
		inScope = known.copied()
		for _, name := range slices.Sorted(maps.Keys(scope)) {
			inScope.funcIdx[canonicalFuncName(module, name)] = scope[name]
		}
	}
	for i := range prog.TypeDecls {
		prog.TypeDecls[i].Module = module
	}
	if len(prog.TypeDecls) > 0 {
		inScope.recordTypes, inScope.adtTypes = maps.Clone(known.recordTypes), maps.Clone(known.adtTypes)
		inScope.adtBare, inScope.adtHasQualified = maps.Clone(known.adtBare), maps.Clone(known.adtHasQualified)
		inScope.addTypes(img, prog.TypeDecls)
	}
	unit := &Unit{Module: module, First: len(img.Prototypes), types: prog.TypeDecls, Bindings: make([]string, len(prog.FuncDecls))}
	for i := range prog.FuncDecls {
		prog.FuncDecls[i].Module = module
		unit.Bindings[i] = prog.FuncDecls[i].Name
	}
	if _, err := inScope.compile(img, prog, nil); err != nil {
		return nil, nil, err
	}
	unit.End = len(img.Prototypes)
	for i := unit.First; i < unit.End; i++ {
		if err := img.ValidatePrototype(i); err != nil {
			return nil, nil, fmt.Errorf("compiler produced an invalid function: %w", err)
		}
	}
	return &Session{Image: img, known: s.known, units: s.units}, unit, nil
}

// copied returns a copy of in to add functions to. It shares the types.
func (in *tables) copied() *tables {
	out := *in
	out.funcIdx = maps.Clone(in.funcIdx)
	return &out
}

// Reaches reports whether the code of prototype i leads to that of one of units.
func (s *Session) Reaches(i int, units []*Unit) bool {
	for j, reached := range s.reach([]int{i}) {
		if reached && slices.ContainsFunc(units, func(u *Unit) bool { return u.First <= j && j < u.End }) {
			return true
		}
	}
	return false
}

// reach marks the prototypes that the code of next leads to, and next itself.
func (s *Session) reach(next []int) []bool {
	reached := make([]bool, len(s.Image.Prototypes))
	for len(next) > 0 {
		i := next[len(next)-1]
		next = next[:len(next)-1]
		if !reached[i] {
			reached[i] = true
			next = append(next, s.Image.Prototypes[i].NestedProtos...)
		}
	}
	return reached
}

// Compact returns the session without the code that neither a module nor any of the
// prototypes in keep leads to: modules that were replaced, for the most part.
func (s *Session) Compact(keep []int) *Session {
	next := slices.Clone(keep)
	for _, u := range s.units {
		for i := range u.Bindings {
			next = append(next, u.First+i)
		}
	}
	live := s.reach(next)
	out := *s
	out.Image = s.Image.Without(func(i int) bool { return live[i] })
	out.known = s.known.copied()
	maps.DeleteFunc(out.known.funcIdx, func(_ string, i int) bool { return !live[i] })
	return &out
}

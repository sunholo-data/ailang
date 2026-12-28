package runtime

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/lower"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/vm"
)

// Session is a program that comes in parts, for the prompt and the browser
// (M-VM-SINGLE-ENGINE, phase 5b): modules, which may be loaded again, and inputs of
// the prompt, whose names last.
//
// All of it is one program, which grows. A name is bound to what it was when it was
// defined: after `let k = 10`, `let f = \x. k`, `let k = 99`, f gives 10. No step
// changes a program that may be running. It makes a new one, and that is the
// session from then on.
type Session struct {
	// Effects returns the effect context, which all runs share.
	Effects func() *effects.EffContext

	hosted    sync.Map   // the effects of HostEffect
	compiling sync.Mutex // compiler.Session wants one at a time
	now       atomic.Pointer[sessionProgram]
}

// sessionProgram is the program of a session at one time. It never changes.
type sessionProgram struct {
	session    *Session
	code       *compiler.Session
	program    *vm.Program
	units      map[string]*compiler.Unit // the modules
	interfaces map[string]*iface.Iface
	names      map[string]int // what the prompt has bound, by prototype
	lost       map[string]bool
	replaced   []*compiler.Unit // modules that were loaded again, until Settle
}

// NewSession returns a session without modules or names.
func NewSession(effCtx func() *effects.EffContext) *Session {
	s := &Session{Effects: effCtx}
	s.now.Store(&sessionProgram{session: s, code: compiler.NewSession(), program: vm.NewSession()})
	return s
}

// SessionModule is a module for a session, after the type checker and OpLowerer.
type SessionModule struct {
	Core  *core.Program
	Types types.CoreTypeInfo
	File  *ast.File
	// Interface describes the types it declares, for the values that Go code passes.
	Interface *iface.Iface
}

// Load adds a module and computes its top-level values. If the session has it
// already, the new one takes its place. Whatever was compiled against the old one
// keeps using that, so the caller loads those modules again and calls Settle.
//
// If it fails, the session is as before.
func (s *Session) Load(name string, m SessionModule) error {
	prog, err := lower.LowerProgram(m.Core, m.Types, m.File, name)
	if err != nil {
		return err
	}
	declared := map[string]bool{}
	prog.TypeDecls = slices.DeleteFunc(prog.TypeDecls, func(td stmt.TypeDecl) bool {
		again := declared[td.Name]
		declared[td.Name] = true
		return again
	})
	for {
		was := s.now.Load()
		next, unit, err := was.add(func() (*compiler.Session, *compiler.Unit, error) { return was.code.AddModule(prog, name) }, m.Core.Decls)
		if err != nil {
			return err
		}
		next.units, next.interfaces = maps.Clone(was.units), maps.Clone(was.interfaces)
		if old := was.units[name]; old != nil {
			next.replaced = append(slices.Clip(was.replaced), old)
		}
		if next.units == nil {
			next.units, next.interfaces = map[string]*compiler.Unit{}, map[string]*iface.Iface{}
		}
		next.units[name], next.interfaces[name] = unit, m.Interface
		if s.now.CompareAndSwap(was, next) {
			return nil
		} // else something else was loaded meanwhile. A top-level value has no effects.
	}
}

// add compiles a part of the program with compile and computes its values. decls
// are its declarations, in order.
func (p *sessionProgram) add(compile func() (*compiler.Session, *compiler.Unit, error), decls []core.CoreExpr) (*sessionProgram, *compiler.Unit, error) {
	p.session.compiling.Lock()
	code, unit, err := compile()
	p.session.compiling.Unlock()
	if err != nil {
		return nil, nil, err
	}
	next := *p
	next.code = code
	machine, loader := p.program.Extend(code.Image)
	next.attach(machine)
	at := unit.First
	for _, decl := range decls {
		n := 0
		switch d := decl.(type) {
		case *core.Let:
			n = 1
		case *core.LetRec:
			n = len(d.Bindings)
		}
		group := make([]vm.Binding, n)
		for i := range group {
			group[i] = vm.Binding{Proto: at + i, Value: code.Image.Prototypes[at+i].Value}
		}
		at += n
		if err := loader.Define(group...); err != nil {
			return nil, nil, loadError{err}
		}
	}
	next.program = loader.Program()
	return &next, unit, nil
}

// attach makes m ready for a run of p.
func (p *sessionProgram) attach(m *vm.VM) {
	if ctx := p.session.Effects(); ctx != nil && ctx.FnCaller != nil {
		m.Effects = ctx // done before, and a call may be using it
	} else {
		attach(m, ctx, 0)
	}
	m.CheckArg = p.types("", true).value
	m.HostResult = p.hostResult
	m.Later = func(run func(*vm.VM) (eval.Value, error)) (eval.Value, error) {
		again := p.program.NewVM()
		p.attach(again)
		return run(again)
	}
}

// HostEffect says that the operations of an effect are not ours but the host's, such
// as JavaScript functions. Their results are checked like the arguments of a call.
func (s *Session) HostEffect(name string) { s.hosted.Store(name, true) }

func (p *sessionProgram) hostResult(spec *builtins.BuiltinSpec, v eval.Value) (eval.Value, error) {
	if _, ok := p.session.hosted.Load(spec.Effect); !ok {
		return v, nil
	}
	if _, nothing := v.(*eval.UnitValue); nothing {
		return v, nil // a function without a result, which the program may ignore
	}
	fn, ok := spec.Type().(*types.TFunc2)
	if !ok {
		return v, nil
	}
	return p.types(spec.Module, false).value(v, fn.Return, "result")
}

func (p *sessionProgram) types(module string, inferred bool) hostTypes {
	return hostTypes{interfaces: p.interfaces, entry: module, image: p.code.Image, inferred: inferred}
}

// binding returns the value of the top-level binding at prototype i, for Go code.
func (p *sessionProgram) binding(i int) (eval.Value, error) {
	m := p.program.NewVM()
	p.attach(m)
	v, ok := m.Value(i)
	if !ok {
		v = bytecode.NewClosure(p.code.Image.Prototypes[i], nil)
	}
	return m.Export(v)
}

// Binding returns the value of a top-level binding of a module. A function in it
// can be called at any time, and is always the one it is now.
func (s *Session) Binding(module, name string) (eval.Value, error) {
	p := s.now.Load()
	if u := p.units[module]; u != nil {
		if i := u.Binding(name); i >= 0 {
			return p.binding(i)
		}
	}
	return nil, fmt.Errorf("internal error: %s has no binding %s", module, name)
}

// CheckArgs checks the arguments of a call of a function of module against its
// declared type, and returns them as that has them.
func (s *Session) CheckArgs(module string, t types.Type, args []eval.Value) ([]eval.Value, error) {
	fn, ok := t.(*types.TFunc2)
	if !ok {
		return args, nil
	}
	h := s.now.Load().types(module, false)
	out := slices.Clone(args)
	for i := range min(len(args), len(fn.Params)) {
		var err error
		if out[i], err = h.value(args[i], fn.Params[i], fmt.Sprintf("argument %d", i+1)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Import binds a name of the prompt to a binding of a module.
func (s *Session) Import(name, module, binding string) error {
	return s.change(func(next *sessionProgram) error {
		u := next.units[module]
		if u == nil || u.Binding(binding) < 0 {
			return fmt.Errorf("internal error: %s has no binding %s", module, binding)
		}
		next.bind(name, u.Binding(binding))
		return nil
	})
}

// Reset forgets the names of the prompt. The modules stay.
func (s *Session) Reset() {
	_ = s.change(func(next *sessionProgram) error {
		next.names, next.lost = nil, nil
		next.compact()
		return nil
	})
}

func (s *Session) change(f func(next *sessionProgram) error) error {
	for {
		was := s.now.Load()
		next := *was
		if err := f(&next); err != nil {
			return err
		}
		if s.now.CompareAndSwap(was, &next) {
			return nil
		}
	}
}

func (p *sessionProgram) bind(name string, i int) {
	p.names = maps.Clone(p.names)
	if p.names == nil {
		p.names = map[string]int{}
	}
	p.names[name] = i
	if p.lost[name] {
		p.lost = maps.Clone(p.lost)
		delete(p.lost, name)
	}
}

// Settle ends a reload: all modules that import one that was loaded again have been
// loaded again too. Names of the prompt keep the old code, unless otherTypes says
// that a type has changed. The old code finds a record's fields where they were, so
// it cannot go together with the new. These names are lost then.
func (s *Session) Settle(otherTypes bool) {
	_ = s.change(func(next *sessionProgram) error {
		if otherTypes {
			names, lost := map[string]int{}, maps.Clone(next.lost)
			if lost == nil {
				lost = map[string]bool{}
			}
			for name, i := range next.names {
				if next.code.Reaches(i, next.replaced) {
					lost[name] = true
				} else {
					names[name] = i
				}
			}
			next.names, next.lost = names, lost
		}
		next.replaced = nil
		next.compact()
		return nil
	})
}

func (p *sessionProgram) compact() {
	p.code = p.code.Compact(slices.Collect(maps.Values(p.names)))
	p.program = p.program.Compact(p.code.Image)
}

// Enter runs one input of the prompt and returns its result. If it is a `let`, the
// name keeps its value for later inputs. e went through the type checker and
// OpLowerer.
func (s *Session) Enter(e core.CoreExpr, info types.CoreTypeInfo) (eval.Value, error) {
	was := s.now.Load()
	for _, name := range slices.Sorted(maps.Keys(core.FreeVars(e))) {
		if was.lost[name] {
			return nil, fmt.Errorf("%s is not available any more: a module that it uses was loaded again with other types. Define or import it again", name)
		}
	}
	p, isLet := was, false
	let, ok := e.(*core.Let)
	if ok && !strings.HasPrefix(let.Name, "$") {
		next, i, err := was.enter(let.Name, let.Value, info)
		if err != nil {
			return nil, err
		}
		next.bind(let.Name, i)
		p, isLet, e = next, true, let.Body
	}
	// The input is not part of the session: nothing refers to it later, but for a
	// function in the result, which has its own program.
	run, i, err := p.enter("it", e, info)
	if err != nil {
		return nil, err
	}
	if isLet && !s.now.CompareAndSwap(was, p) {
		return nil, fmt.Errorf("%s was not defined, because a module was loaded at the same time. Enter it again", let.Name)
	}
	return run.binding(i)
}

// enter adds the binding of name to e, and returns its prototype.
func (p *sessionProgram) enter(name string, e core.CoreExpr, info types.CoreTypeInfo) (*sessionProgram, int, error) {
	// The binding is not in scope of e, where name is an earlier one if anything.
	const module, binding = "$repl", "$input"
	decl := &core.Let{Name: binding, Value: e, Body: &core.Lit{Kind: core.UnitLit}}
	prog, err := lower.LowerProgram(&core.Program{Decls: []core.CoreExpr{decl}}, info, nil, module)
	if err != nil {
		return nil, 0, err
	}
	next, unit, err := p.add(func() (*compiler.Session, *compiler.Unit, error) {
		code, unit, err := p.code.Add(prog, module, p.names)
		if err == nil {
			code.Image.Prototypes[unit.First].Name = name
		}
		return code, unit, err
	}, []core.CoreExpr{decl})
	if err != nil {
		return nil, 0, err
	}
	return next, unit.First, nil
}

// LiveFunctions counts the compiled functions that the session still has.
func (s *Session) LiveFunctions() int {
	n := 0
	for _, p := range s.now.Load().code.Image.Prototypes {
		if !p.EvalOnly {
			n++
		}
	}
	return n
}

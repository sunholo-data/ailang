package vm

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Loading a program on the VM (M-VM-SINGLE-ENGINE Phase 2).
//
// A Loader computes the top-level values of an image, once and in the order the
// caller gives them. The result is a Program, which any number of VMs may run.
// A VM made with NewVM has no loader: it computes a value when it is first read,
// and keeps it for itself (loadNested).

// Program is an image with the values of its top-level bindings. Nothing writes
// to a Program, and a VM value never changes for its readers, so VMs on
// different goroutines may run the same one at the same time.
type Program struct {
	image  *bytecode.BytecodeImage
	values []topValue // by image prototype
	level  traceLevel // of the code in values
	// session is set if the program grows (Extend).
	session *sessionCode
}

// NewSession returns a program without code, to be extended.
func NewSession() *Program {
	return (&Loader{vm: &VM{Image: bytecode.NewImage()}}).extended()
}

// Extend returns a VM and a Loader for image, which has the prototypes of p and
// more: the Loader computes the values among those. p stays as it is.
func (p *Program) Extend(image *bytecode.BytecodeImage) (*VM, *Loader) {
	m := NewVM(image)
	l := &Loader{vm: m, current: -1}
	m.topValues, m.load = make([]topValue, len(image.Prototypes)), l
	copy(m.topValues, p.values)
	m.trace.session = &sessionCode{source: image}
	return m, l
}

func (l *Loader) extended() *Program {
	return &Program{image: l.vm.Image, values: l.vm.topValues, session: &sessionCode{source: l.vm.Image}}
}

// Compact returns the session p for image, which has the same prototypes but for
// some that nothing uses any more. Their values go too.
func (p *Program) Compact(image *bytecode.BytecodeImage) *Program {
	values := make([]topValue, len(p.values))
	for i, v := range p.values {
		if image.Prototypes[i] == p.image.Prototypes[i] {
			values[i] = v
		}
	}
	return &Program{image: image, values: values, session: &sessionCode{source: image}}
}

// Value returns the value of the top-level binding at prototype i, if it has one.
func (m *VM) Value(i int) (bytecode.Value, bool) { return m.topValues[i].value, m.topValues[i].ready }

// NewVM returns a VM that runs p with the values it was loaded with.
func (p *Program) NewVM() *VM {
	m := NewVM(p.image)
	m.topValues, m.load, m.trace.valuesLevel, m.trace.session = p.values, &loaded, p.level, p.session
	return m
}

// loaded is the Loader of every VM that runs a Program: it computes nothing.
var loaded Loader

// Loader computes the top-level values of one image on one VM.
type Loader struct {
	vm *VM
	// current is the prototype whose value is being computed.
	current int
	// waiting holds the functions that are not defined yet: they come later in
	// the recursive group than the value being computed. nil for most groups.
	waiting map[int]bool
}

// NewLoader makes machine, which has not run yet, load its image.
func NewLoader(machine *VM) *Loader {
	l := &Loader{vm: machine, current: -1}
	machine.topValues, machine.load = make([]topValue, len(machine.Image.Prototypes)), l
	return l
}

// Binding is a top-level binding, by its image prototype.
type Binding struct {
	Proto int
	Value bool // not a function: its prototype computes it
}

// Define computes the values in a declaration, which has more than one binding
// if they refer to each other. The bindings come into being one by one, as on
// the evaluator, so to use one before its turn is an error.
func (l *Loader) Define(group ...Binding) error {
	vm := l.vm
	if n := functionsAfterAValue(group); n > 0 {
		// Bytecode calls a function without asking whether it is defined yet. So
		// the calls find a stub instead, on a copy of the image. Machine code has
		// no part in it: it cannot read a top-level value, and every function here
		// needs one.
		image, interop := vm.Image, vm.Interop
		stubs := *image
		stubs.Prototypes = slices.Clone(image.Prototypes)
		l.waiting = make(map[int]bool, n)
		for _, b := range group {
			if !b.Value {
				p := image.Prototypes[b.Proto]
				l.waiting[b.Proto] = true
				stubs.Prototypes[b.Proto] = &bytecode.FuncPrototype{Name: p.Name, NumParams: p.NumParams, WideParams: p.WideParams, EvalOnly: true}
			}
		}
		vm.Image, vm.Interop = &stubs, undefined{}
		defer func() { vm.Image, vm.Interop, l.waiting = image, interop, nil }()
		defined := func(b Binding) {
			delete(l.waiting, b.Proto)
			stubs.Prototypes[b.Proto] = image.Prototypes[b.Proto]
		}
		return l.define(group, defined)
	}
	return l.define(group, func(Binding) {})
}

func (l *Loader) define(group []Binding, defined func(Binding)) error {
	for _, b := range group {
		if !b.Value {
			defined(b)
			continue
		}
		l.current = b.Proto
		v, err := l.vm.Run(l.vm.Image.Prototypes[b.Proto], nil)
		l.current = -1
		if err != nil {
			return err
		}
		l.vm.topValues[b.Proto] = topValue{v, true}
	}
	return nil
}

// functionsAfterAValue counts the functions that come after a value.
func functionsAfterAValue(group []Binding) int {
	n, value := 0, false
	for _, b := range group {
		value = value || b.Value
		if value && !b.Value {
			n++
		}
	}
	return n
}

// Program returns the loaded program. The Loader and its VM are not to be used
// after it.
func (l *Loader) Program() *Program {
	if l.vm.trace.session != nil {
		return l.extended()
	}
	return &Program{image: l.vm.Image, values: l.vm.topValues, level: l.vm.trace.valuesLevel}
}

// Has reports whether the value of prototype i has been computed.
func (l *Loader) Has(i int) bool { return l.vm.topValues[i].ready }

// notReady is the error for reading the value of prototype i before it exists.
func (l *Loader) notReady(i int) error {
	if l == &loaded {
		return errors.New("internal error: a top-level value was not computed when the program was loaded")
	}
	return errUndefined(i == l.current)
}

// waits reports whether prototype i is a function that is not defined yet.
func (l *Loader) waits(i int) bool { return l != nil && l.waiting != nil && l.waiting[i] }

// isWaiting reports whether some functions are not defined yet.
func (l *Loader) isWaiting() bool { return l != nil && l.waiting != nil }

// undefined answers for the stubs of functions that are not defined yet.
type undefined struct{}

func (undefined) CallEvalFunc(string, []bytecode.Value) (bytecode.Value, error) {
	return bytecode.Value{}, errUndefined(false)
}

// errUndefined is the evaluator's error for a recursive binding that is read too
// early: while it is computed, or before that.
func errUndefined(computing bool) error {
	_, err := (&eval.IndirectValue{Cell: &eval.RefCell{Visiting: computing}}).Force()
	return err
}

// CallHostValue calls a function that Go code holds, for EffContext.FnCaller and
// FnCallerN of a run without an evaluator. The function brings its VM along
// (hostCallable).
func CallHostValue(fn eval.Value, args []eval.Value) (eval.Value, error) {
	if b, ok := fn.(*eval.BuiltinFunction); ok {
		return b.Fn(args)
	}
	return nil, fmt.Errorf("cannot call non-function value: %T", fn)
}

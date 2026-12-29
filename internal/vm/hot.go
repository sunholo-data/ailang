package vm

import (
	"math"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Which functions are compiled to machine code, and when.
//
// The VM counts calls, which it does anyway. After sampleFrom calls it looks at
// its stack once in every sampleEvery calls, and notes the functions that are
// running: most work in AILANG is calls, so this finds the functions in which
// the time goes, also those that are called once and loop, or only call others.
// One that has been seen often enough is due. It is compiled when it is called
// again, together with the others that are due then: a function that runs long
// but is never called again would gain nothing.

// never is a number of calls that no run reaches.
const never = math.MaxInt

// Heat says when a function has run enough to be compiled.
type Heat struct {
	From   int // calls before the first sample
	Every  int // calls from one sample to the next
	Due    int // samples with a function after which it is due
	Price  int // samples there must have been for each function that is compiled
	Budget int // functions to compile, and moduleSize for each time: this bounds the memory that modules hold
}

// UsualHeat is what programs get. They gain the same with Due from 20 to 160.
// From is about a millisecond. Every is a prime, so that a loop of a few calls is
// not always seen at the same place. Due stands for as much work as compiling a
// few functions, and Price for a bit more than one: a program that would compile
// many must run longer first, and spends a bounded part of its time on compiling.
var UsualHeat = Heat{From: 10_000, Every: 251, Due: 80, Price: 16, Budget: 512}

// moduleSize is what a module costs besides its functions, in functions.
const moduleSize = 3

// sampleDepth is how much of the stack a sample looks at.
const sampleDepth = 64

// Compiler makes machine code of functions, which it knows by their index in
// Image.Prototypes.
type Compiler interface {
	// Worth reports whether Compile could make a function faster. It is asked
	// once about a function, and must be cheap.
	Worth(proto int) bool
	// Size is how many functions Compile would compile, those they call included.
	Size(protos []int) int
	// Compile returns the compiled functions. It may return others that these
	// call, and leave out what it cannot compile. With nil it compiles all.
	Compile(protos []int) (map[int]CompiledFunc, error)
}

// Limited is what a Compiler may implement to hear that the VM will not call
// Compile again, because that would take it past the budget.
type Limited interface {
	Limited(modules, spent, budget int)
}

// compiledState is what a VM needs to move over to compiled code.
type compiledState struct {
	// calls counts direct calls and callbacks. Past compileAt direct calls go
	// to callElsewhere, and past sampleAt the stack is sampled. Without a
	// compiler both are out of reach.
	calls, compileAt, sampleAt int

	heat     Heat
	compiler Compiler
	compiled []CompiledFunc // by prototype index; or nil, a due, or left
	due      []int
	live     int // functions in compiled that are not a due
	compiles int
	samples  int
	spent    int    // functions compiled so far, and moduleSize for each time
	payable  [2]int // samples before which vm.due is too dear, without and with guesses: the price never falls
	seen     map[*bytecode.FuncPrototype]*sightings
}

type sightings struct {
	n, last int // samples it was in, and the last of them
	judged  bool
}

// due stands for a function that is compiled when it is called. A guess is one
// that has not been seen running, see wantCallees.
type due struct {
	CompiledFunc
	guess bool
}

// left stands for a function that the VM went back to running itself.
type left struct{ CompiledFunc }

// CompileHot makes the VM use c for the functions in which it spends its time.
func (vm *VM) CompileHot(c Compiler, h Heat) {
	vm.compiler, vm.heat, vm.seen = c, h, map[*bytecode.FuncPrototype]*sightings{}
	vm.sampleAt = vm.calls + h.From
	vm.divert()
}

// CompileAll makes the VM compile everything at the first call.
func (vm *VM) CompileAll(c Compiler) {
	vm.compiler, vm.compileAt = c, vm.calls-1
}

// compileNothing keeps the VM from starting to use compiled code.
func (vm *VM) compileNothing() { vm.compileAt, vm.sampleAt = never, never }

// divert sends direct calls to callElsewhere if one of them may be for compiled
// code, and else not before the next sample.
func (vm *VM) divert() {
	vm.compileAt = vm.sampleAt
	if vm.live+len(vm.due) > 0 {
		vm.compileAt = -1
	}
}

// elsewhere reports whether a direct call of proto, past compileAt, is for
// callElsewhere. The dispatch loop asks it because most calls are not.
func (vm *VM) elsewhere(proto int) bool {
	return vm.compiled == nil || vm.compiled[proto] != nil || vm.calls > vm.sampleAt
}

// sample notes the functions that are running, and callee, which is about to.
func (vm *VM) sample(callee *bytecode.FuncPrototype) {
	vm.samples++
	vm.sampleAt = vm.calls + vm.heat.Every
	if callee != nil {
		vm.see(callee)
	}
	for _, f := range vm.Stack[max(0, len(vm.Stack)-sampleDepth):] {
		vm.see(f.Proto)
	}
	vm.divert()
}

func (vm *VM) see(p *bytecode.FuncPrototype) {
	s := vm.seen[p]
	if s == nil {
		s = &sightings{}
		vm.seen[p] = s
	}
	if s.last == vm.samples {
		return // recursion
	}
	s.last = vm.samples
	if s.n++; s.judged || s.n < vm.heat.Due {
		return
	}
	s.judged = true
	if i := vm.Image.ProtoIndex(p); i >= 0 && !vm.want(i, false) {
		vm.wantCallees(p, map[*bytecode.FuncPrototype]bool{})
	}
}

// want makes function i due if it is worth compiling.
func (vm *VM) want(i int, guess bool) bool {
	if vm.compiled != nil && vm.compiled[i] != nil {
		if d, ok := vm.compiled[i].(due); ok && d.guess && !guess {
			vm.compiled[i] = due{}
		}
		return true
	}
	if !vm.compiler.Worth(i) {
		return false
	}
	if vm.compiled == nil {
		vm.compiled = make([]CompiledFunc, len(vm.Image.Prototypes))
	}
	vm.compiled[i] = due{guess: guess}
	vm.due = append(vm.due, i)
	return true
}

// wantCallees makes the functions due that p calls. p does much, but cannot be
// compiled, as main and lambdas cannot. What it calls next may be called only
// once, or not be seen: a function that ends in map(\x. ..., xs) has no frame while
// that runs, only the lambda has.
func (vm *VM) wantCallees(p *bytecode.FuncPrototype, done map[*bytecode.FuncPrototype]bool) {
	if done[p] {
		return // a local function that calls itself
	}
	done[p] = true
	for _, i := range p.NestedProtos {
		if q := vm.Image.Prototypes[i]; strings.Contains(q.Name, "$") {
			vm.wantCallees(q, done)
		} else {
			vm.want(i, true)
		}
	}
}

// compiledFor returns the machine code of a function that is called now, if any.
func (vm *VM) compiledFor(proto int) (CompiledFunc, error) {
	if vm.compiled == nil {
		if vm.seen != nil {
			return nil, nil
		}
		return vm.compileNow(proto, due{}) // everything
	}
	switch f := vm.compiled[proto].(type) {
	case due:
		return vm.compileNow(proto, f)
	case left:
		return nil, nil
	default:
		return f, nil
	}
}

func (vm *VM) compileNow(proto int, called due) (CompiledFunc, error) {
	payable := &vm.payable[0]
	if called.guess {
		payable = &vm.payable[1]
	}
	if vm.samples < *payable {
		return nil, nil
	}
	// A guess that comes true speaks for the other guesses too.
	var now, later []int
	for _, i := range vm.due {
		if vm.compiled[i].(due).guess && !called.guess {
			later = append(later, i)
			continue
		}
		now = append(now, i)
	}
	if vm.seen != nil {
		size := vm.compiler.Size(now) + moduleSize
		if *payable = vm.heat.Price * (vm.spent + size); vm.samples < *payable {
			return nil, nil
		}
		// The first time is free: a program with one large busy part gains too.
		if vm.spent > 0 && vm.spent+size > vm.heat.Budget {
			vm.compileNoMore()
			return nil, nil
		}
		vm.spent += size
	}
	vm.due = later
	fs, err := vm.compiler.Compile(now)
	if err != nil {
		return nil, err
	}
	if vm.compiled == nil && len(fs) > 0 {
		vm.compiled = make([]CompiledFunc, len(vm.Image.Prototypes))
	}
	for _, i := range now {
		vm.compiled[i] = nil
	}
	for i, f := range fs {
		switch vm.compiled[i].(type) {
		case nil, due:
			vm.compiled[i] = f
			vm.live++
		}
	}
	vm.due = slices.DeleteFunc(vm.due, func(i int) bool { _, still := vm.compiled[i].(due); return !still })
	vm.compiles++
	if vm.divert(); vm.compiled == nil {
		return nil, nil
	}
	return vm.compiled[proto], nil
}

// compileNoMore ends the search for busy functions. What is compiled stays in use.
func (vm *VM) compileNoMore() {
	vm.sampleAt = never
	for _, i := range vm.due {
		vm.compiled[i] = nil
	}
	vm.due = nil
	vm.divert()
	if l, ok := vm.compiler.(Limited); ok {
		l.Limited(vm.compiles, vm.spent, vm.heat.Budget)
	}
}

// leaveCompiled makes the VM run a function itself from now on.
func (vm *VM) leaveCompiled(proto int) {
	vm.compiled[proto] = left{}
	vm.live--
	vm.divert()
}

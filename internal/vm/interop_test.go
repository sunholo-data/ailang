package vm

import (
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

var (
	shapeA = bytecode.NewADTType("a", "Shape", "Circle", "Square", "Empty")
	shapeB = bytecode.NewADTType("b", "Shape", "Empty", "Circle", "Square")
)

func shapesVM() *VM {
	img := bytecode.NewImage()
	for _, t := range []*bytecode.ADTType{shapeA, shapeB, bytecode.OptionType} {
		img.AddADTType(t)
	}
	return NewVM(img)
}

// randomValue builds a value of every kind, nested up to depth levels.
func randomValue(r *rand.Rand, depth int) bytecode.Value {
	kinds := 13
	if depth == 0 {
		kinds = 6
	}
	some := func() []bytecode.Value {
		out := make([]bytecode.Value, r.IntN(4))
		for i := range out {
			out[i] = randomValue(r, depth-1)
		}
		return out
	}
	switch r.IntN(kinds) {
	case 0:
		return bytecode.NewInt(r.Int64() - r.Int64())
	case 1:
		return bytecode.NewFloat(r.NormFloat64())
	case 2:
		return bytecode.NewBool(r.IntN(2) == 0)
	case 3:
		return bytecode.NewString(strings.Repeat("ü", r.IntN(3)))
	case 4:
		return bytecode.Unit()
	case 5:
		return bytecode.NewBytes(&bytecode.BytesObj{B: []byte{byte(r.IntN(256))}, Filename: "f"})
	case 6:
		return bytecode.NewList(some())
	case 7:
		return bytecode.NewTuple(append(some(), bytecode.NewInt(1), bytecode.Unit()))
	case 8:
		return bytecode.NewRecord([]bytecode.RecordField{{Name: "x", Value: randomValue(r, depth-1)}, {Name: "a", Value: randomValue(r, depth-1)}})
	case 9:
		return packedOrBoxed(some())
	case 10:
		typ := []*bytecode.ADTType{shapeA, shapeB, bytecode.JSONType}[r.IntN(3)]
		return bytecode.NewADT(typ, r.IntN(len(typ.Ctors)), some()...)
	case 11:
		return bytecode.NewADT(bytecode.OptionType, 0, randomValue(r, depth-1))
	default:
		m := bytecode.NewMap(nil)
		for i := range r.IntN(4) {
			m, _ = m.AsMap().Insert(bytecode.NewInt(int64(i)), randomValue(r, depth-1))
		}
		return m
	}
}

// TST-VMCOV-03: every value keeps its content, its text and the identity of
// its types on the way to the evaluator and back.
func TestValuesSurviveTheRoundTrip(t *testing.T) {
	vm := shapesVM()
	r := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		v := randomValue(r, 4)
		ev, err := vm.ToEval(v)
		if err != nil {
			t.Fatalf("%s: %v", Show(v), err)
		}
		if a, b := Show(v), eval.Show(ev); a != b {
			t.Fatalf("shown as %s and %s", a, b)
		}
		back, err := vm.FromEval(ev)
		if err != nil {
			t.Fatalf("%s: %v", Show(v), err)
		}
		if !back.Equal(v) || !sameTypes(v, back) {
			t.Fatalf("%s came back as %s", Show(v), Show(back))
		}
	}
}

func sameTypes(a, b bytecode.Value) bool {
	switch a.Tag {
	case bytecode.TagList:
		for i, x := range a.AsList() {
			if !sameTypes(x, b.AsList()[i]) {
				return false
			}
		}
	case bytecode.TagADT:
		if a.AsADT().Type != b.AsADT().Type {
			return false
		}
		for i, x := range a.AsADT().Fields {
			if !sameTypes(x, b.AsADT().Fields[i]) {
				return false
			}
		}
	}
	return true
}

// Two modules may declare types of one name whose constructors have different
// positions.
func TestSameNamedTypesStayApart(t *testing.T) {
	vm := shapesVM()
	for _, typ := range []*bytecode.ADTType{shapeA, shapeB} {
		for tag, ctor := range typ.Ctors {
			ev, err := vm.ToEval(bytecode.NewADT(typ, tag))
			if tv, ok := ev.(*eval.TaggedValue); err != nil || !ok || tv.ModulePath != typ.Module || tv.TypeName != "Shape" || tv.CtorName != ctor {
				t.Errorf("%s.%s became %+v (%v)", typ.Module, ctor, ev, err)
			}
			back, err := vm.FromEval(ev)
			if err != nil || back.AsADT().Tag != tag || back.AsADT().Type != typ {
				t.Errorf("%s.%s came back as %v (%v)", typ.Module, ctor, back, err)
			}
		}
	}
	for _, bad := range []*eval.TaggedValue{
		{ModulePath: "c", TypeName: "Shape", CtorName: "Circle"},
		{ModulePath: "a", TypeName: "Shape", CtorName: "Triangle"},
		{TypeName: "Shape", CtorName: "Circle"},
	} {
		if v, err := vm.FromEval(bad); err == nil {
			t.Errorf("%+v was guessed to be %v", bad, v)
		}
	}
}

func square() bytecode.Value {
	return bytecode.NewClosure(&bytecode.FuncPrototype{Name: "square", NumParams: 1, NumRegs: 2, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpMul, 1, 0, 0), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0)}}, nil)
}

// A function that crosses and comes home is itself again, not a wrapper around
// a wrapper; one of another VM is not mistaken for it.
func TestFunctionsAreUnwrappedAtHome(t *testing.T) {
	vm := shapesVM()
	vm.Evaluator = eval.NewCoreEvaluator()
	f := square()
	ev, err := vm.ToEval(f)
	if err != nil {
		t.Fatal(err)
	}
	if ev.String() != "<function>" || ev.Type() != "function" {
		t.Errorf("the evaluator sees a %s, %s", ev.Type(), ev)
	}
	if home, err := vm.FromEval(ev); err != nil || home.Obj != f.Obj {
		t.Errorf("came home as %v (%v)", home, err)
	}
	other := shapesVM()
	other.Evaluator = vm.Evaluator
	foreign, err := other.FromEval(ev)
	if err != nil || foreign.Obj == f.Obj {
		t.Fatalf("another VM took it as its own (%v)", err)
	}
	if got, err := other.CallClosure(foreign, []bytecode.Value{i64(5)}); err != nil || got != i64(25) {
		t.Errorf("called from another VM: %v (%v)", got, err)
	}

	add := &eval.BuiltinFunction{Name: "add", Fn: func(a []eval.Value) (eval.Value, error) {
		return &eval.IntValue{Value: a[0].(*eval.IntValue).Value + a[1].(*eval.IntValue).Value}, nil
	}}
	c, err := vm.FromEval(add)
	if err != nil {
		t.Fatal(err)
	}
	if Show(c) != "<function>" {
		t.Errorf("shown as %s", Show(c))
	}
	if back, err := vm.ToEval(c); err != nil || back != eval.Value(add) {
		t.Errorf("came home as %v (%v)", back, err)
	}
	if got, err := vm.CallClosure(c, []bytecode.Value{i64(5), i64(6)}); err != nil || got != i64(11) {
		t.Errorf("add(5, 6) = %v (%v)", got, err)
	}
}

// While a built-in runs, it may call a VM function from any goroutine, one call
// at a time. Every other call must fail instead of corrupting the VM's stack.
func TestCallsFromGoroutines(t *testing.T) {
	vm := shapesVM()
	fn, err := vm.ToEval(square())
	if err != nil {
		t.Fatal(err)
	}
	call := func(n int) (eval.Value, error) {
		return fn.(*eval.BuiltinFunction).Fn([]eval.Value{&eval.IntValue{Value: n}})
	}

	vm.running.Store(true) // the VM is in its dispatch loop
	if _, err := call(3); err == nil || !strings.Contains(err.Error(), "one goroutine at a time") {
		t.Errorf("a call into a running VM: %v", err)
	}
	back := vm.awaitHost()
	var wg sync.WaitGroup
	var lock sync.Mutex
	for i := range 8 { // a built-in that takes turns
		wg.Go(func() {
			for n := range 100 {
				lock.Lock()
				v, err := call(n + i)
				lock.Unlock()
				if err != nil || v.(*eval.IntValue).Value != (n+i)*(n+i) {
					t.Errorf("square(%d) = %v (%v)", n+i, v, err)
				}
			}
		})
	}
	wg.Wait()
	for i := range 8 { // and one that does not: right or refused, never wrong
		wg.Go(func() {
			for n := range 200 {
				if v, err := call(n + i); err == nil && v.(*eval.IntValue).Value != (n+i)*(n+i) {
					t.Errorf("square(%d) = %v", n+i, v)
				}
			}
		})
	}
	wg.Wait()
	back()
	if !vm.running.Load() || len(vm.Stack) != 0 || vm.callbacks != 0 {
		t.Errorf("the VM is left with running=%v, %d frames, %d callbacks", vm.running.Load(), len(vm.Stack), vm.callbacks)
	}
}

// A callback that fails or panics (exit() is a panic) leaves the VM as it was.
func TestAbandonedCallbackRestoresTheVM(t *testing.T) {
	vm := shapesVM()
	vm.Evaluator = eval.NewCoreEvaluator()
	fail := true
	host, err := vm.FromEval(&eval.BuiltinFunction{Name: "host", Fn: func([]eval.Value) (eval.Value, error) {
		if fail {
			return nil, errors.New("refused")
		}
		panic(eval.EvalExitCode{Code: 3})
	}})
	if err != nil {
		t.Fatal(err)
	}
	outer := bytecode.NewClosure(&bytecode.FuncPrototype{Name: "outer", NumParams: 1, NumCaptures: 1, NumRegs: 4, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpMove, 2, 1, 0), bytecode.EncodeABC(bytecode.OpMove, 3, 0, 0),
		bytecode.EncodeABC(bytecode.OpCall, 2, 1, 0), bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0)}}, []bytecode.Value{host})
	fn, err := vm.ToEval(outer)
	if err != nil {
		t.Fatal(err)
	}
	run := func() (err error, code any) { //nolint:staticcheck // the panic value belongs last
		defer func() { code = recover() }()
		_, err = fn.(*eval.BuiltinFunction).Fn([]eval.Value{&eval.UnitValue{}})
		return err, nil
	}
	if err, code := run(); err == nil || !strings.Contains(err.Error(), "refused") || code != nil {
		t.Errorf("a failing callback gave %v and panicked with %v", err, code)
	}
	fail = false
	if _, code := run(); code != any(eval.EvalExitCode{Code: 3}) {
		t.Errorf("exit(3) unwound as %v", code)
	}
	if vm.running.Load() || len(vm.Stack) != 0 || vm.callbacks != 0 || vm.Evaluator.RecursionDepth() != 0 {
		t.Errorf("left with running=%v, %d frames, %d callbacks, depth %d", vm.running.Load(), len(vm.Stack), vm.callbacks, vm.Evaluator.RecursionDepth())
	}
}

// The state of a fold passes through a built-in unconverted; what the built-in
// reads itself is converted.
func TestCallbackStateIsOpaqueToTheHost(t *testing.T) {
	s, frame := &types.TVar2{Name: "s"}, &types.TCon{Name: "string"}
	step := &types.TFunc2{Params: []types.Type{s, frame}, Return: &types.TTuple{Elements: []types.Type{s, &types.TCon{Name: "Shape"}}}}
	shape := shapeOf(&types.TFunc2{Params: []types.Type{s, step, &types.TVar2{Name: "other"}, frame}, Return: s})
	vm := shapesVM()
	state := bytecode.NewList([]bytecode.Value{i64(1)})
	if v, err := shape.argument(vm, 0, state); err != nil || v.(*opaqueValue).value.Obj != state.Obj {
		t.Errorf("the state became %v (%v)", v, err)
	}
	if v, err := shape.argument(vm, 2, state); err != nil || eval.Show(v) != "[1]" {
		t.Errorf("a value no callback uses became %v (%v)", v, err)
	}
	if _, err := shape.argument(vm, 1, i64(1)); err == nil {
		t.Error("an int was accepted as a function")
	}
	pair := bytecode.NewClosure(&bytecode.FuncPrototype{Name: "step", NumParams: 2, NumRegs: 5, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpMakeTuple, 2, 0, 2), bytecode.EncodeABC(bytecode.OpReturn, 2, 0, 0)}}, nil)
	fn, err := shape.argument(vm, 1, pair)
	if err != nil {
		t.Fatal(err)
	}
	out, err := fn.(*eval.BuiltinFunction).Fn([]eval.Value{&opaqueValue{state}, &eval.StringValue{Value: "frame"}})
	if err != nil {
		t.Fatal(err)
	}
	got := out.(*eval.TupleValue).Elements
	if o, ok := got[0].(*opaqueValue); !ok || o.value.Obj != state.Obj || eval.Show(got[1]) != "frame" {
		t.Errorf("step returned %v", got)
	}
	pure := shapeOf(&types.TFunc2{Params: []types.Type{frame}, Return: frame})
	if _, err := pure.argument(vm, 0, pair); err == nil {
		t.Error("a built-in without callbacks got a function")
	}
}

// A host may keep a function, as onEvent does with a stream's handler. A later
// built-in may call it, but nothing may when the program has ended.
func TestAKeptFunctionEndsWithTheProgram(t *testing.T) {
	vm := shapesVM()
	fn, err := effectShape{callbacks: true}.toHost(vm, &types.TCon{Name: "Handler"}, square())
	if err != nil {
		t.Fatal(err)
	}
	call := func() (eval.Value, error) {
		defer vm.routeCallbacks()()
		return vm.Effects.FnCaller(fn, &eval.IntValue{Value: 3})
	}
	vm.Effects = effects.NewEffContext(nil)
	vm.running.Store(true)
	done := vm.awaitHost() // the built-in that calls it, not the one that got it
	if v, err := call(); err != nil || eval.Show(v) != "9" {
		t.Errorf("a later built-in got %v (%v)", v, err)
	}
	done()
	if _, err := vm.Run(square().AsClosure().Proto.(*bytecode.FuncPrototype), []bytecode.Value{i64(2)}); err != nil {
		t.Fatal(err)
	}
	if v, err := call(); err == nil || !strings.Contains(err.Error(), "after its program ended") {
		t.Errorf("a call after the program ended gave %v (%v)", v, err)
	}
}

// A trace shows the state of a fold as the evaluator's does, credentials withheld.
func TestOpaqueValuesInTraces(t *testing.T) {
	field := func(name string, v bytecode.Value) bytecode.RecordField {
		return bytecode.RecordField{Name: name, Value: v}
	}
	state := bytecode.NewRecord([]bytecode.RecordField{
		field("authorization", bytecode.NewString("hunter2")), field("f", square()),
		field("shape", bytecode.NewADT(shapeA, 0, i64(1))), field("text", bytecode.NewString("x"))})
	pair := &eval.TupleValue{Elements: []eval.Value{&opaqueValue{state}, &eval.IntValue{Value: 1}}}
	if got, want := eval.ShowTraceBounded(pair, 0), `({authorization: [REDACTED], f: <function>, shape: Circle(1), text: "x"}, 1)`; got != want {
		t.Errorf("the trace shows %s, want %s", got, want)
	}
}

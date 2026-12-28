package vm

import (
	"fmt"
	"strings"
	"sync"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// callEffectBuiltin runs an effect built-in's registered Go implementation: the
// arguments are converted to evaluator values and the result back.
//
// A function argument becomes a function the implementation calls through
// ctx.FnCaller or ctx.FnCallerN, as it does with the evaluator's. The rules for
// goroutines are in interop.go.
func (vm *VM) callEffectBuiltin(index int, args []bytecode.Value) (bytecode.Value, error) {
	if index < 0 || index >= len(bytecode.EffectBuiltinNames) {
		return bytecode.Value{}, fmt.Errorf("unknown effect builtin index %d", index)
	}
	if vm.Effects == nil {
		return bytecode.Value{}, fmt.Errorf("effect context is not configured")
	}
	name := strings.TrimPrefix(bytecode.EffectBuiltinNames[index], "_")
	spec, ok := builtins.GetSpec(name)
	if !ok {
		return bytecode.Value{}, fmt.Errorf("missing registered effect builtin %s", name)
	}
	if len(args) != spec.NumArgs {
		return bytecode.Value{}, fmt.Errorf("%s: expected %d args, got %d", name, spec.NumArgs, len(args))
	}
	shape := effectShapes()[index]
	converted := make([]eval.Value, len(args))
	for i, a := range args {
		var err error
		if converted[i], err = shape.argument(vm, i, a); err != nil {
			return bytecode.Value{}, fmt.Errorf("%s argument %d: %w", name, i, err)
		}
	}
	if shape.callbacks {
		defer vm.routeCallbacks()()
	}
	if ev := vm.Evaluator; ev != nil {
		// A callback counts its calls from where the program is now.
		defer ev.SetRecursionDepth(ev.SetRecursionDepth(vm.depth()))
	}
	defer vm.awaitHost()()
	vm.EffectCalls++
	result, err := builtins.InvokeEffect(vm.Effects, spec, converted)
	if err != nil {
		return bytecode.Value{}, err
	}
	if vm.HostResult != nil {
		if result, err = vm.HostResult(spec, result); err != nil {
			return bytecode.Value{}, fmt.Errorf("%s: %w", name, err)
		}
	}
	return vm.FromEval(result)
}

// routeCallbacks makes ctx.FnCaller and ctx.FnCallerN accept this VM's
// functions, whoever configured them. It returns the function that undoes it.
func (vm *VM) routeCallbacks() func() {
	ctx := vm.Effects
	one, many := ctx.FnCaller, ctx.FnCallerN
	ctx.FnCaller = func(fn, arg eval.Value) (eval.Value, error) {
		if b := vm.ownFunction(fn); b != nil {
			return b.Fn([]eval.Value{arg})
		}
		if one == nil {
			return nil, fmt.Errorf("unconfigured callback")
		}
		return one(fn, arg)
	}
	ctx.FnCallerN = func(fn eval.Value, args []eval.Value) (eval.Value, error) {
		if b := vm.ownFunction(fn); b != nil {
			return b.Fn(args)
		}
		if many == nil {
			return nil, fmt.Errorf("unconfigured callback")
		}
		return many(fn, args)
	}
	return func() { ctx.FnCaller, ctx.FnCallerN = one, many }
}

func (vm *VM) ownFunction(fn eval.Value) *eval.BuiltinFunction {
	if b, ok := fn.(*eval.BuiltinFunction); ok {
		if home, ok := b.Foreign.(*vmFunc); ok && home.vm == vm {
			return b
		}
	}
	return nil
}

// opaqueValue is a VM value in a place where the built-in's type has a type
// variable that its callback uses too, such as the state of a fold. The host
// can only hand such a value on, so it is not converted: a fold would otherwise
// convert its whole state twice for every step.
type opaqueValue struct{ value bytecode.Value }

func (v *opaqueValue) Type() string { return "vm_value" }

// EvalValue implements eval.Handle: a trace shows the value itself, as the
// evaluator's does. Only a trace converts it.
func (v *opaqueValue) EvalValue() eval.Value {
	out, err := converter{display: true, anyFunc: true}.toEval(v.value)
	if err != nil {
		return &eval.StringValue{Value: v.String()}
	}
	return out
}

// String is for diagnostics. Keep it bounded even when the value is a large model.
func (v *opaqueValue) String() string {
	return fmt.Sprintf("<VM value: %s>", v.value.Tag)
}

// effectShape is what a built-in's type says about converting its values.
type effectShape struct {
	params    []types.Type
	opaque    map[string]bool // type variables in the type of a callback
	callbacks bool            // some argument may hold a function
}

// effectShapes has the shape of every effect built-in, by index.
var effectShapes = sync.OnceValue(func() []effectShape {
	out := make([]effectShape, len(bytecode.EffectBuiltinNames))
	for i, ir := range bytecode.EffectBuiltinNames {
		if spec, ok := builtins.GetSpec(strings.TrimPrefix(ir, "_")); ok {
			out[i] = shapeOf(spec.Type())
		}
	}
	return out
})

func shapeOf(t types.Type) effectShape {
	fn, ok := t.(*types.TFunc2)
	if !ok {
		return effectShape{}
	}
	s := effectShape{params: fn.Params, opaque: map[string]bool{}}
	for _, p := range fn.Params {
		s.callbacks = s.callbacks || mayHoldFunction(p)
		if cb, ok := p.(*types.TFunc2); ok {
			for _, part := range append([]types.Type{cb.Return}, cb.Params...) {
				bytecode.EachType(part, func(t types.Type) {
					if name := typeVar(t); name != "" {
						s.opaque[name] = true
					}
				})
			}
		}
	}
	return s
}

// mayHoldFunction reports whether a value of type t can be or contain a
// function. A named type can: its declaration is not at hand, and a handle may
// stand for one the host keeps, as a StreamConn does for its handler.
func mayHoldFunction(t types.Type) bool {
	found := false
	bytecode.EachType(t, func(t types.Type) {
		switch t := t.(type) {
		case *types.TFunc2:
			found = true
		case *types.TCon:
			found = found || !bytecode.IsScalarType(t.Name)
		default:
			found = found || typeVar(t) != ""
		}
	})
	return found
}

func typeVar(t types.Type) string {
	switch t := t.(type) {
	case *types.TVar:
		return t.Name
	case *types.TVar2:
		return t.Name
	}
	return ""
}

// argument converts argument i for the built-in.
func (s effectShape) argument(vm *VM, i int, v bytecode.Value) (eval.Value, error) {
	if i >= len(s.params) {
		return converter{vm: vm, host: true, noFuncs: true}.toEval(v)
	}
	if cb, ok := s.params[i].(*types.TFunc2); ok {
		if v.Tag != bytecode.TagClosure {
			return nil, fmt.Errorf("expected a function, got %s", v.Tag)
		}
		return vm.hostCallable(v, func(r bytecode.Value) (eval.Value, error) { return s.toHost(vm, cb.Return, r) }), nil
	}
	return s.toHost(vm, s.params[i], v)
}

// toHost converts v, of type t, for the built-in, leaving opaque what it can
// only hand on.
func (s effectShape) toHost(vm *VM, t types.Type, v bytecode.Value) (eval.Value, error) {
	if s.opaque[typeVar(t)] {
		return &opaqueValue{value: v}, nil
	}
	if app, ok := t.(*types.TApp); ok && v.Tag == bytecode.TagADT {
		con, ok := app.Constructor.(*types.TCon)
		a := v.AsADT()
		if ok && a != nil && a.Type != nil {
			if len(app.Args) == 1 && s.opaque[typeVar(app.Args[0])] && con.Name == "FoldStep" && len(a.Fields) == 1 {
				// Continue(state) or Stop(state). The host reads only which of the two.
				state := &opaqueValue{value: a.Fields[0]}
				return &eval.TaggedValue{ModulePath: a.Type.Module, TypeName: a.Type.Name, CtorName: a.Ctor(), Fields: []eval.Value{state}}, nil
			}
			if len(app.Args) == 2 && con.Name == "Result" && len(a.Fields) == 1 {
				// Result[FoldStep[s], AIError]: preserve opaque state inside Ok(Continue|Stop).
				var fieldType types.Type
				switch a.Ctor() {
				case "Ok":
					fieldType = app.Args[0]
				case "Err":
					fieldType = app.Args[1]
				}
				if fieldType != nil {
					inner, err := s.toHost(vm, fieldType, a.Fields[0])
					if err != nil {
						return nil, err
					}
					return &eval.TaggedValue{ModulePath: a.Type.Module, TypeName: a.Type.Name, CtorName: a.Ctor(), Fields: []eval.Value{inner}}, nil
				}
			}
		}
	}
	if tup, ok := t.(*types.TTuple); ok && v.Tag == bytecode.TagTuple && len(tup.Elements) == len(v.AsTuple()) {
		elems := make([]eval.Value, len(tup.Elements))
		for i, e := range v.AsTuple() {
			var err error
			if elems[i], err = s.toHost(vm, tup.Elements[i], e); err != nil {
				return nil, err
			}
		}
		return &eval.TupleValue{Elements: elems}, nil
	}
	return converter{vm: vm, host: true, noFuncs: !s.callbacks}.toEval(v)
}

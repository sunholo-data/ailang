package vm

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// Value conversion between the VM and the evaluator: for calls between the two
// engines (interop.go), for effect built-ins (effects.go) and for adapted pure
// built-ins (builtins_adapted.go, #1447).
//
// Every value of either engine has a counterpart on the other. What does not
// convert is an error, never a guess:
//   - an ADT whose type the program does not declare: the VM needs the
//     constructor's position, and only the declaration gives it;
//   - a function, without a VM to run it on (the package-level functions).

// converter converts values for one VM, or for none.
type converter struct {
	vm *VM // nil: std ADTs only, no functions

	display bool // name an ADT of unknown type by its constructor
	noFuncs bool // refuse functions: the receiver has no way to call one
	anyFunc bool // convert a function to one that only shows as a function
	// host marks values for a Go built-in instead of the evaluator. A function
	// is then always wrapped, even one that came from the evaluator, because
	// the built-in may call it with opaque values (effects.go).
	host bool
}

// BytecodeToEval converts a VM value to an evaluator value. A function is
// refused: it needs the VM it belongs to (VM.ToEval).
func BytecodeToEval(v bytecode.Value) (eval.Value, error) {
	return converter{}.toEval(v)
}

// BytecodeToEvalForDisplay is BytecodeToEval for printing a result: an ADT of
// unknown type becomes a TaggedValue that carries only its constructor name.
// Never hand the result to the evaluator. The runner no longer prints through
// it (it uses vm.Show directly); the parity tests use it to compare a VM result
// with the evaluator's.
func BytecodeToEvalForDisplay(v bytecode.Value) (eval.Value, error) {
	return converter{display: true}.toEval(v)
}

// EvalToBytecode converts an evaluator value to a VM value. It knows the ADTs
// of the standard library; VM.FromEval also knows the program's.
func EvalToBytecode(v eval.Value) (bytecode.Value, error) {
	return converter{}.fromEval(v)
}

// ToEval converts a VM value to an evaluator value. A closure becomes a
// function that calls back into this VM (interop.go).
func (vm *VM) ToEval(v bytecode.Value) (eval.Value, error) { return converter{vm: vm}.toEval(v) }

// FromEval converts an evaluator value to a value of this VM.
func (vm *VM) FromEval(v eval.Value) (bytecode.Value, error) { return converter{vm: vm}.fromEval(v) }

func (c converter) toEval(v bytecode.Value) (eval.Value, error) {
	switch v.Tag {
	case bytecode.TagInt:
		return &eval.IntValue{Value: int(v.Int)}, nil
	case bytecode.TagFloat:
		return &eval.FloatValue{Value: v.Float()}, nil
	case bytecode.TagBool:
		return &eval.BoolValue{Value: v.Bool}, nil
	case bytecode.TagUnit:
		return &eval.UnitValue{}, nil
	case bytecode.TagString:
		return &eval.StringValue{Value: v.AsString()}, nil
	case bytecode.TagList:
		src := v.AsList()
		dst := make([]eval.Value, len(src))
		for i, e := range src {
			ev, err := c.toEval(e)
			if err != nil {
				return nil, fmt.Errorf("list[%d]: %w", i, err)
			}
			dst[i] = ev
		}
		return &eval.ListValue{Elements: dst}, nil
	case bytecode.TagTuple:
		src := v.AsTuple()
		dst := make([]eval.Value, len(src))
		for i, e := range src {
			ev, err := c.toEval(e)
			if err != nil {
				return nil, fmt.Errorf("tuple[%d]: %w", i, err)
			}
			dst[i] = ev
		}
		return &eval.TupleValue{Elements: dst}, nil
	case bytecode.TagRecord:
		src := v.AsRecord()
		dst := make(map[string]eval.Value, len(src))
		for _, f := range src {
			ev, err := c.toEval(f.Value)
			if err != nil {
				return nil, fmt.Errorf("record field %q: %w", f.Name, err)
			}
			dst[f.Name] = ev
		}
		return &eval.RecordValue{Fields: dst}, nil
	case bytecode.TagArray:
		a := v.AsArray()
		if a.Floats != nil {
			// Shared, not copied: both sides treat the slice as immutable.
			return eval.NewFloatArray(a.Floats), nil
		}
		dst := make([]eval.Value, a.Len())
		for i := range dst {
			ev, err := c.toEval(a.At(i))
			if err != nil {
				return nil, fmt.Errorf("array[%d]: %w", i, err)
			}
			dst[i] = ev
		}
		return eval.NewArray(dst), nil
	case bytecode.TagMap:
		return c.mapToEval(v.AsMap())
	case bytecode.TagBytes:
		b := v.AsBytes()
		return &eval.BytesValue{Value: b.B, Filename: b.Filename, MimeType: b.MimeType}, nil
	case bytecode.TagADT:
		return c.adtToEval(v.AsADT())
	case bytecode.TagClosure:
		return c.closureToEval(v)
	}
	return nil, fmt.Errorf("bridge: unknown bytecode tag %d", v.Tag)
}

func (c converter) fromEval(v eval.Value) (bytecode.Value, error) {
	if v == nil {
		return bytecode.Unit(), nil
	}
	switch ev := v.(type) {
	case *opaqueValue:
		return ev.value, nil
	case *eval.IntValue:
		return bytecode.NewInt(int64(ev.Value)), nil
	case *eval.FloatValue:
		return bytecode.NewFloat(ev.Value), nil
	case *eval.BoolValue:
		return bytecode.NewBool(ev.Value), nil
	case *eval.UnitValue:
		return bytecode.Unit(), nil
	case *eval.StringValue:
		return bytecode.NewString(ev.Value), nil
	case *eval.ListValue:
		dst := make([]bytecode.Value, len(ev.Elements))
		for i, e := range ev.Elements {
			bv, err := c.fromEval(e)
			if err != nil {
				return bytecode.Value{}, fmt.Errorf("list[%d]: %w", i, err)
			}
			dst[i] = bv
		}
		return bytecode.NewList(dst), nil
	case *eval.TupleValue:
		dst := make([]bytecode.Value, len(ev.Elements))
		for i, e := range ev.Elements {
			bv, err := c.fromEval(e)
			if err != nil {
				return bytecode.Value{}, fmt.Errorf("tuple[%d]: %w", i, err)
			}
			dst[i] = bv
		}
		return bytecode.NewTuple(dst), nil
	case *eval.ArrayValue:
		if xs, packed := ev.Floats(); packed {
			// O(1): the packed store crosses the bridge without a copy.
			return bytecode.NewFloatArray(xs), nil
		}
		src := ev.Elements()
		dst := make([]bytecode.Value, len(src))
		for i, e := range src {
			bv, err := c.fromEval(e)
			if err != nil {
				return bytecode.Value{}, fmt.Errorf("array[%d]: %w", i, err)
			}
			dst[i] = bv
		}
		return packedOrBoxed(dst), nil
	case *eval.RecordValue:
		fields := make([]bytecode.RecordField, 0, len(ev.Fields))
		for name, val := range ev.Fields {
			bv, err := c.fromEval(val)
			if err != nil {
				return bytecode.Value{}, fmt.Errorf("record field %q: %w", name, err)
			}
			fields = append(fields, bytecode.RecordField{Name: name, Value: bv})
		}
		// NewRecord sorts alphabetically — record-iteration order from
		// map[string]Value is non-deterministic, but the constructor handles it.
		return bytecode.NewRecord(fields), nil
	case *eval.MapValue:
		return c.mapFromEval(ev)
	case *eval.BytesValue:
		return bytecode.NewBytes(&bytecode.BytesObj{B: ev.Value, Filename: ev.Filename, MimeType: ev.MimeType}), nil
	case *eval.TaggedValue:
		return c.adtFromEval(ev)
	case *eval.IndirectValue:
		forced, err := ev.Force()
		if err != nil {
			return bytecode.Value{}, err
		}
		return c.fromEval(forced)
	case *eval.FunctionValue, *eval.BuiltinFunction:
		return c.functionFromEval(ev)
	}
	return bytecode.Value{}, fmt.Errorf("bridge: unsupported eval value type %T", v)
}

// adtToEval names an ADT by its type's description.
func (c converter) adtToEval(a *bytecode.ADTObj) (eval.Value, error) {
	typ, ctor := a.Type, a.Ctor()
	if typ == nil || typ.Name == "" {
		if !c.display || ctor == "" {
			return nil, fmt.Errorf("bridge: ADT value %q has no type", ctor)
		}
	}
	if typ.Handle {
		if err := checkHandle(a); err != nil {
			return nil, err
		}
	}
	if ctor == "" {
		return nil, fmt.Errorf("bridge: %s.%s has no constructor %d", typ.Module, typ.Name, a.Tag)
	}
	fields := make([]eval.Value, len(a.Fields))
	for i, f := range a.Fields {
		ev, err := c.toEval(f)
		if err != nil {
			return nil, fmt.Errorf("%s field %d: %w", ctor, i, err)
		}
		fields[i] = ev
	}
	return &eval.TaggedValue{ModulePath: typ.Module, TypeName: typ.Name, CtorName: ctor, Fields: fields}, nil
}

// checkHandle validates the shape of a host handle: one constructor holding an
// integer the host can represent. The host separately enforces capabilities,
// execution-local registries and terminal leases.
func checkHandle(a *bytecode.ADTObj) error {
	if a.Tag != 0 || len(a.Fields) != 1 || a.Fields[0].Tag != bytecode.TagInt {
		return fmt.Errorf("invalid %s handle representation", a.Type.Name)
	}
	if id := a.Fields[0].Int; int64(int(id)) != id {
		return fmt.Errorf("invalid %s handle representation: integer overflow", a.Type.Name)
	}
	return nil
}

// adtFromEval finds the constructor's position in the type's declaration, the
// one the compiler numbered it by.
func (c converter) adtFromEval(ev *eval.TaggedValue) (bytecode.Value, error) {
	typ := c.adtType(ev.ModulePath, ev.TypeName)
	if typ == nil {
		return bytecode.Value{}, fmt.Errorf("bridge: TaggedValue %s: the program declares no type %s.%s", ev.CtorName, ev.ModulePath, ev.TypeName)
	}
	tag, ok := typ.Ordinal(ev.CtorName)
	if !ok {
		return bytecode.Value{}, fmt.Errorf("bridge: TaggedValue %s: %s.%s has no such constructor", ev.CtorName, ev.ModulePath, ev.TypeName)
	}
	fields := make([]bytecode.Value, len(ev.Fields))
	for i, f := range ev.Fields {
		bv, err := c.fromEval(f)
		if err != nil {
			return bytecode.Value{}, fmt.Errorf("%s field %d: %w", ev.CtorName, i, err)
		}
		fields[i] = bv
	}
	return bytecode.NewADT(typ, tag, fields...), nil
}

// adtType finds a type's description: the program's own, or the standard
// library's for a value a Go built-in made of a type no module imports.
func (c converter) adtType(module, name string) *bytecode.ADTType {
	if c.vm != nil {
		if t := c.vm.Image.LookupADTType(module, name); t != nil {
			return t
		}
	}
	return stdADTType(module, name)
}

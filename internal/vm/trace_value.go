package vm

import (
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pcoll"
)

// tracedPart is a VM value that a trace may render. Only the renderer converts it,
// one level at a time: inside a label scope that is never, and a value that is
// longer than the trace's limit is not built twice.
type tracedPart struct{ value bytecode.Value }

func (p *tracedPart) Type() string   { return "vm_value" }
func (p *tracedPart) String() string { return eval.Show(p) }

// tracedValue is v for the trace renderer.
func tracedValue(v bytecode.Value) eval.Value {
	switch v.Tag {
	case bytecode.TagList, bytecode.TagTuple, bytecode.TagRecord, bytecode.TagArray, bytecode.TagMap, bytecode.TagADT:
		return &tracedPart{v}
	}
	return tracedLeaf(v)
}

// tracedLeaf converts a value that holds no others.
func tracedLeaf(v bytecode.Value) eval.Value {
	out, err := converter{display: true, anyFunc: true}.toEval(v)
	if err != nil {
		return &eval.StringValue{Value: "<" + v.Tag.String() + ">"}
	}
	return out
}

func tracedParts(n int, at func(int) bytecode.Value) []eval.Value {
	out := make([]eval.Value, n)
	for i := range out {
		out[i] = tracedValue(at(i))
	}
	return out
}

// EvalValue implements eval.Handle: the value as the evaluator has it, with its
// parts still to be converted.
func (p *tracedPart) EvalValue() eval.Value {
	switch v := p.value; v.Tag {
	case bytecode.TagList:
		list := v.View()
		return &eval.ListValue{Elements: tracedParts(v.ListLen(), list.At)}
	case bytecode.TagTuple:
		elems := v.AsTuple()
		return &eval.TupleValue{Elements: tracedParts(len(elems), func(i int) bytecode.Value { return elems[i] })}
	case bytecode.TagRecord:
		fields := make(map[string]eval.Value, len(v.AsRecord()))
		for _, f := range v.AsRecord() {
			fields[f.Name] = tracedValue(f.Value)
		}
		return &eval.RecordValue{Fields: fields}
	case bytecode.TagArray:
		a := v.AsArray()
		if a.Floats != nil {
			return eval.NewFloatArray(a.Floats)
		}
		return eval.NewArray(tracedParts(a.Len(), a.At))
	case bytecode.TagMap:
		entries := make([]pcoll.Entry[*eval.MapEntry], 0, v.AsMap().Len())
		v.AsMap().ForEach(func(k string, e *bytecode.MapEntry) bool {
			entries = append(entries, pcoll.Entry[*eval.MapEntry]{Key: k, Val: &eval.MapEntry{Key: tracedValue(e.Key), Value: tracedValue(e.Value)}})
			return true
		})
		return eval.NewMapFromEntries(entries)
	case bytecode.TagADT:
		a := v.AsADT()
		return &eval.TaggedValue{CtorName: a.Ctor(), Fields: tracedParts(len(a.Fields), func(i int) bytecode.Value { return a.Fields[i] })}
	}
	return tracedLeaf(p.value)
}

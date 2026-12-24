package vm

import (
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
)

// std/xml built-ins that take a function, and getAttrMap (M-VM-FULL-COVERAGE C).
// They mirror internal/builtins/xml_query.go and xml_fold.go;
// xml_walk_parity_test.go holds the two engines together.

// vmXmlElementField returns field i of an Element as a list. ok is false for
// any other value.
func vmXmlElementField(v bytecode.Value, i int) (list bytecode.Value, ok bool) {
	if v.Tag != bytecode.TagADT {
		return bytecode.Value{}, false
	}
	adt := v.AsADT()
	if adt.Tag != xmlNodeTagElement || len(adt.Fields) < 3 || adt.Fields[i].Tag != bytecode.TagList {
		return bytecode.Value{}, false
	}
	return adt.Fields[i], true
}

// vmXmlChildren views an Element's children; any other value has none.
func vmXmlChildren(v bytecode.Value) bytecode.ListView {
	list, ok := vmXmlElementField(v, 2)
	if !ok {
		return bytecode.ListView{}
	}
	return list.View()
}

// builtinXmlGetAttrMap implements __xml_getAttrMap: XmlNode -> Map[string, string].
// The last of two attributes with one name wins.
func builtinXmlGetAttrMap(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("_xml_getAttrMap", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	list, ok := vmXmlElementField(args[0], 1)
	if !ok {
		return bytecode.NewMap(nil), nil
	}
	attrs := list.AsList()
	entries := make(map[string]*bytecode.MapEntry, len(attrs))
	for _, attr := range attrs {
		name, value, ok := vmXmlAttrNameValue(attr)
		if !ok {
			continue
		}
		key := bytecode.NewString(name)
		canon, err := bytecode.MapKey(key)
		if err != nil {
			continue
		}
		entries[canon] = &bytecode.MapEntry{Key: key, Value: bytecode.NewString(value)}
	}
	return bytecode.NewMap(entries), nil
}

// hofBuiltinXmlMapChildren implements __xml_mapChildren: (XmlNode, XmlNode -> a) -> [a].
func hofBuiltinXmlMapChildren(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("_xml_mapChildren", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	children := vmXmlChildren(args[0])
	out := make([]bytecode.Value, children.Len())
	for i := range out {
		v, err := caller.CallClosure(args[1], argv.of1(children.At(i)))
		if err != nil {
			return bytecode.Value{}, err
		}
		out[i] = v
	}
	return bytecode.NewWholeList(out), nil
}

// hofBuiltinXmlFlatMapChildren implements __xml_flatMapChildren:
// (XmlNode, XmlNode -> [a]) -> [a].
func hofBuiltinXmlFlatMapChildren(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("_xml_flatMapChildren", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	children := vmXmlChildren(args[0])
	out := make([]bytecode.Value, 0, children.Len())
	for i := range children.Len() {
		v, err := caller.CallClosure(args[1], argv.of1(children.At(i)))
		if err != nil {
			return bytecode.Value{}, err
		}
		if v.Tag != bytecode.TagList {
			return bytecode.Value{}, fmt.Errorf("_xml_flatMapChildren: callback must return a List, got %s", v.Tag)
		}
		out = appendUpTo(out, v, math.MaxInt)
	}
	return bytecode.NewList(out), nil
}

// hofBuiltinXmlFoldChildren implements __xml_foldChildren:
// (XmlNode, a, (a, XmlNode) -> a) -> a.
func hofBuiltinXmlFoldChildren(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("_xml_foldChildren", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	acc := args[1]
	children := vmXmlChildren(args[0])
	for i := range children.Len() {
		var err error
		if acc, err = caller.CallClosure(args[2], argv.of2(acc, children.At(i))); err != nil {
			return bytecode.Value{}, err
		}
	}
	return acc, nil
}

// hofBuiltinXmlFoldChildrenStep implements __xml_foldChildrenStep:
// (XmlNode, a, (a, XmlNode) -> FoldStep[a]) -> a.
func hofBuiltinXmlFoldChildrenStep(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity("_xml_foldChildrenStep", args, 3); err != nil {
		return bytecode.Value{}, err
	}
	acc := args[1]
	children := vmXmlChildren(args[0])
	for i := range children.Len() {
		step, err := caller.CallClosure(args[2], argv.of2(acc, children.At(i)))
		if err != nil {
			return bytecode.Value{}, err
		}
		next, stop, err := vmFoldStep(step)
		if err != nil {
			return bytecode.Value{}, fmt.Errorf("_xml_foldChildrenStep: %w", err)
		}
		acc = next
		if stop {
			break
		}
	}
	return acc, nil
}

// vmFoldStep takes a handler's FoldStep apart: the next accumulator and whether
// to stop. The VM twin of foldStepResult in internal/builtins/xml_fold.go.
func vmFoldStep(step bytecode.Value) (acc bytecode.Value, stop bool, err error) {
	if step.Tag != bytecode.TagADT || len(step.AsADT().Fields) != 1 {
		return bytecode.Value{}, false, fmt.Errorf("handler must return FoldStep[a] (Continue(acc)|Stop(acc)), got %s", step.Tag)
	}
	adt := step.AsADT()
	switch ctor := adt.Ctor(); ctor {
	case "Stop":
		return adt.Fields[0], true, nil
	case "Continue":
		return adt.Fields[0], false, nil
	default:
		return bytecode.Value{}, false, builtins.UnknownFoldStepErr(ctor)
	}
}

// hofBuiltinXmlParseFold implements __xml_parseFold:
// (string, string, a, (a, XmlNode) -> a) -> Result[a, string].
func hofBuiltinXmlParseFold(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	return vmXmlScan("_xml_parseFold", caller, args, func(v bytecode.Value) (bytecode.Value, bool, error) {
		return v, false, nil
	})
}

// hofBuiltinXmlParseFoldStep implements __xml_parseFoldStep:
// (string, string, a, (a, XmlNode) -> FoldStep[a]) -> Result[a, string].
func hofBuiltinXmlParseFoldStep(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	return vmXmlScan("_xml_parseFoldStep", caller, args, vmFoldStep)
}

// vmXmlScan folds the handler over the matching elements of an XML string,
// holding one element at a time. next reads the handler's result. As on the
// evaluator, a failing handler and malformed XML both give Err.
func vmXmlScan(name string, caller ClosureCaller, args []bytecode.Value, next func(bytecode.Value) (bytecode.Value, bool, error)) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity(name, args, 4); err != nil {
		return bytecode.Value{}, err
	}
	for i := range 2 {
		if args[i].Tag != bytecode.TagString {
			return bytecode.Value{}, fmt.Errorf("%s: arg %d must be string, got %s", name, i, args[i].Tag)
		}
	}
	acc := args[2]
	errMsg := builtins.ScanXMLElements(args[0].AsString(), args[1].AsString(), func(node eval.Value) (bool, error) {
		bc, err := xmlNodeToBytecode(node)
		if err != nil {
			return false, err
		}
		v, err := caller.CallClosure(args[3], argv.of2(acc, bc))
		if err != nil {
			return false, err
		}
		v, stop, err := next(v)
		if err != nil {
			return false, err
		}
		acc = v
		return stop, nil
	})
	if errMsg != "" {
		return vmResultErr(errMsg), nil
	}
	return vmResultOk(acc), nil
}

// hofBuiltinZipXmlScanFoldFrom implements __zip_xml_scanFoldFrom:
// (string, string, string, a, (a, XmlNode) -> a) -> Result[a, string].
func hofBuiltinZipXmlScanFoldFrom(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	return vmZipXmlScan("_zip_xml_scanFoldFrom", caller, args, func(v bytecode.Value) (bytecode.Value, bool, error) {
		return v, false, nil
	})
}

// hofBuiltinZipXmlScanFoldStepFrom implements __zip_xml_scanFoldStepFrom:
// (string, string, string, a, (a, XmlNode) -> FoldStep[a]) -> Result[a, string].
func hofBuiltinZipXmlScanFoldStepFrom(caller ClosureCaller, args []bytecode.Value) (bytecode.Value, error) {
	return vmZipXmlScan("_zip_xml_scanFoldStepFrom", caller, args, vmFoldStep)
}

func vmZipXmlScan(name string, caller ClosureCaller, args []bytecode.Value, next func(bytecode.Value) (bytecode.Value, bool, error)) (bytecode.Value, error) {
	var argv callArgs // one buffer for every callback (#1501)
	if err := arity(name, args, 5); err != nil {
		return bytecode.Value{}, err
	}
	for i := range 3 {
		if args[i].Tag != bytecode.TagString {
			return bytecode.Value{}, fmt.Errorf("%s: arg %d must be string, got %s", name, i, args[i].Tag)
		}
	}
	acc := args[3]
	errMsg := builtins.ScanZipBytesXMLElements(args[0].AsString(), args[1].AsString(), args[2].AsString(), func(node eval.Value) (bool, error) {
		bc, err := xmlNodeToBytecode(node)
		if err != nil {
			return false, err
		}
		v, err := caller.CallClosure(args[4], argv.of2(acc, bc))
		if err != nil {
			return false, err
		}
		v, stop, err := next(v)
		if err != nil {
			return false, err
		}
		acc = v
		return stop, nil
	})
	if errMsg != "" {
		return vmResultErr(errMsg), nil
	}
	return vmResultOk(acc), nil
}

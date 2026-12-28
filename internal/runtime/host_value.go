package runtime

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/iface"
	"github.com/sunholo-data/ailang/internal/types"
)

// hostTypes checks the arguments of a call from Go against the declared types.
// Compiled code relies on them: it finds a record field by its position and a
// constructor by its number, so with a value of another type it would compute
// something wrong, and not fail as the evaluator does.
type hostTypes struct {
	interfaces map[string]*iface.Iface // of all modules, by path
	entry      string                  // the module that a type without one is of
	image      *bytecode.BytecodeImage
	// inferred says that the types are those the compiler inferred, not declared
	// ones. It takes int for a number that may be of either type, and compiled code
	// asks the number itself, so a float will do for int.
	inferred bool
}

func (p *Program) types(inferred bool) hostTypes {
	return hostTypes{interfaces: p.Interfaces, entry: p.entry, image: p.Image, inferred: inferred}
}

// value returns v as a value of type t. A whole number is a float where t is
// one, because JSON does not tell them apart, and a record loses the fields that
// a closed type does not have. where names the value in an error.
func (h hostTypes) value(v eval.Value, t types.Type, where string) (eval.Value, error) {
	if v == nil {
		v = &eval.UnitValue{}
	}
	if _, ok := v.(eval.Handle); ok {
		return v, nil // a value of the program itself, which Go code only hands on
	}
	if later, ok := v.(*eval.IndirectValue); ok {
		now, err := later.Force()
		if err != nil {
			return nil, err
		}
		v = now
	}
	t = h.expand(t)
	if tagged, ok := v.(*eval.TaggedValue); ok {
		v = h.known(tagged)
	}
	as := func(ok bool) (eval.Value, error) {
		if !ok {
			return nil, fmt.Errorf("%s: expected %s, got %s", where, t, hostTypeName(v))
		}
		return v, nil
	}
	if elem, ok := types.AsList(t); ok {
		list, ok := v.(*eval.ListValue)
		if !ok {
			return as(false)
		}
		elems, changed, err := h.all(list.Elements, func(int) types.Type { return elem }, where)
		if err != nil || !changed {
			return v, err
		}
		return &eval.ListValue{Elements: elems}, nil
	}
	switch t := t.(type) {
	case *types.TLabelled:
		return h.value(v, t.Inner, where)
	case *types.TList:
		return h.value(v, &types.TApp{Constructor: &types.TCon{Name: "list"}, Args: []types.Type{t.Element}}, where)
	case *types.TArray:
		return h.array(v, t.Element, where, as)
	case *types.TTuple:
		tuple, ok := v.(*eval.TupleValue)
		if !ok || len(tuple.Elements) != len(t.Elements) {
			return as(false)
		}
		elems, changed, err := h.all(tuple.Elements, func(i int) types.Type { return t.Elements[i] }, where)
		if err != nil || !changed {
			return v, err
		}
		return &eval.TupleValue{Elements: elems}, nil
	case *types.TRecord, *types.TRecord2, *types.TRecordOpen:
		record, ok := v.(*eval.RecordValue)
		if !ok {
			return as(false)
		}
		return h.record(record, t, where)
	case *types.TFunc2:
		if fn, ok := v.(*eval.BuiltinFunction); ok {
			return h.function(fn, t, where), nil
		}
		_, ok := v.(*eval.FunctionValue)
		return as(ok)
	case *types.TApp:
		if con, ok := t.Constructor.(*types.TCon); ok {
			if len(t.Args) == 1 && (con.Name == "Array" || con.Name == "array") {
				return h.array(v, t.Args[0], where, as)
			}
			v = h.typed(v, con)
			if !h.named(v, con) {
				return as(false)
			}
			return h.fields(v, con, t.Args, where)
		}
	case *types.TCon:
		if isUnit(t) {
			return &eval.UnitValue{}, nil // it has one value, whatever the host sent
		}
		if n, isInt := v.(*eval.IntValue); isInt && (t.Name == "float" || t.Name == "Float") {
			return &eval.FloatValue{Value: float64(n.Value)}, nil
		}
		if _, isFloat := v.(*eval.FloatValue); isFloat && h.inferred && (t.Name == "int" || t.Name == "Int") {
			return v, nil
		}
		v = h.typed(v, t)
		if !h.named(v, t) {
			return as(false)
		}
		return h.fields(v, t, nil, where)
	}
	return v, nil // a type variable: any value will do
}

// fields checks what the constructor of an ADT value holds. args are the
// arguments of the type con.
func (h hostTypes) fields(v eval.Value, con *types.TCon, args []types.Type, where string) (eval.Value, error) {
	tagged, ok := v.(*eval.TaggedValue)
	if !ok {
		return v, nil
	}
	declares := h.interfaces[con.Module]
	if con.Module == "" {
		declares = h.interfaces[h.entry]
		if typ := h.image.LookupADTType(h.entry, con.Name); typ == nil {
			if typ = h.image.LookupADTType("", con.Name); typ != nil {
				declares = h.interfaces[typ.Module]
			}
		}
	}
	if declares == nil {
		return v, nil
	}
	ctor := declares.Constructors[tagged.CtorName]
	if ctor == nil || ctor.TypeName != con.Name {
		return v, nil
	}
	if len(tagged.Fields) != len(ctor.FieldTypes) {
		return nil, fmt.Errorf("%s: %s has %d fields, got %d", where, ctor.CtorName, len(ctor.FieldTypes), len(tagged.Fields))
	}
	subs := map[string]types.Type{}
	for i, name := range ctor.TypeParams() {
		if i < len(args) {
			subs[name] = args[i]
		}
	}
	of := func(i int) types.Type { return ctor.FieldTypes[i].Substitute(subs) }
	fields, changed, err := h.all(tagged.Fields, of, where+"."+ctor.CtorName)
	if err != nil || !changed {
		return v, err
	}
	return &eval.TaggedValue{ModulePath: tagged.ModulePath, TypeName: tagged.TypeName, CtorName: tagged.CtorName, Fields: fields}, nil
}

// function returns a Go function whose results are checked as arguments are.
func (h hostTypes) function(fn *eval.BuiltinFunction, t *types.TFunc2, where string) eval.Value {
	checked := *fn
	checked.Fn = func(args []eval.Value) (eval.Value, error) {
		v, err := fn.Fn(args)
		if err != nil {
			return nil, err
		}
		return h.value(v, t.Return, where+": result of "+fn.Name)
	}
	return &checked
}

// known returns v with a type that the program knows. A value from another
// program may have the type's module by another path; then its name must do.
func (h hostTypes) known(v *eval.TaggedValue) *eval.TaggedValue {
	if v.ModulePath == "" || h.image.LookupADTType(v.ModulePath, v.TypeName) != nil {
		return v
	}
	fields := make([]eval.Value, len(v.Fields))
	for i, f := range v.Fields {
		if tagged, ok := f.(*eval.TaggedValue); ok {
			f = h.known(tagged)
		}
		fields[i] = f
	}
	return &eval.TaggedValue{TypeName: v.TypeName, CtorName: v.CtorName, Fields: fields}
}

// typed returns v with the type con, if v names only a constructor of it. A value
// from JavaScript is like that.
func (h hostTypes) typed(v eval.Value, con *types.TCon) eval.Value {
	tagged, ok := v.(*eval.TaggedValue)
	if !ok || tagged.TypeName != "" {
		return v
	}
	module := con.Module
	if module == "" && h.image.LookupADTType(h.entry, con.Name) != nil {
		module = h.entry
	}
	typ := h.image.LookupADTType(module, con.Name)
	if typ == nil {
		return v
	}
	if _, ok := typ.Ordinal(tagged.CtorName); !ok {
		return v
	}
	return &eval.TaggedValue{ModulePath: typ.Module, TypeName: typ.Name, CtorName: tagged.CtorName, Fields: tagged.Fields}
}

// named reports whether v can be a value of the type constructor con.
func (h hostTypes) named(v eval.Value, con *types.TCon) bool {
	ok := false
	switch con.Name {
	case "int", "Int":
		_, ok = v.(*eval.IntValue)
	case "float", "Float":
		_, ok = v.(*eval.FloatValue)
	case "string", "String":
		_, ok = v.(*eval.StringValue)
	case "bool", "Bool":
		_, ok = v.(*eval.BoolValue)
	case "bytes", "Bytes":
		_, ok = v.(*eval.BytesValue)
	default:
		if tagged, isADT := v.(*eval.TaggedValue); isADT {
			return tagged.TypeName == con.Name
		}
		// Not an ADT of the program: a type of the host, such as a map.
		ok = h.image.LookupADTType(con.Module, con.Name) == nil
	}
	return ok
}

func (h hostTypes) array(v eval.Value, elem types.Type, where string, as func(bool) (eval.Value, error)) (eval.Value, error) {
	array, ok := v.(*eval.ArrayValue)
	if !ok {
		return as(false)
	}
	if con, isCon := h.expand(elem).(*types.TCon); isCon && con.Name == "float" {
		if _, packed := array.Floats(); packed {
			return v, nil
		}
	}
	elems, changed, err := h.all(array.Elements(), func(int) types.Type { return elem }, where)
	if err != nil || !changed {
		return v, err
	}
	return eval.NewArray(elems), nil
}

// all is value for a sequence. It copies the sequence only if a value changed.
func (h hostTypes) all(vs []eval.Value, t func(int) types.Type, where string) (out []eval.Value, changed bool, err error) {
	out = vs
	for i, v := range vs {
		w, err := h.value(v, t(i), fmt.Sprintf("%s[%d]", where, i))
		if err != nil {
			return nil, false, err
		}
		if w == v {
			continue
		}
		if !changed {
			out, changed = append([]eval.Value(nil), vs...), true
		}
		out[i] = w
	}
	return out, changed, nil
}

func (h hostTypes) record(v *eval.RecordValue, t types.Type, where string) (eval.Value, error) {
	declared, open := recordFields(t)
	fields := make(map[string]eval.Value, len(v.Fields))
	if open {
		for name, f := range v.Fields {
			fields[name] = f
		}
	}
	for name, ft := range declared {
		f, ok := v.Fields[name]
		if !ok {
			return nil, fmt.Errorf("%s: record has no field: %s", where, name)
		}
		var err error
		if fields[name], err = h.value(f, ft, where+"."+name); err != nil {
			return nil, err
		}
	}
	return &eval.RecordValue{Fields: fields}, nil
}

// recordFields returns the fields that a record type names, and whether a value
// may have others.
func recordFields(t types.Type) (fields map[string]types.Type, open bool) {
	fields = map[string]types.Type{}
	add := func(more map[string]types.Type, row types.Type) {
		for name, ft := range more {
			fields[name] = ft
		}
		switch row := row.(type) {
		case nil:
		case *types.Row:
			if row == nil {
				return
			}
			for name, ft := range row.Labels {
				if fields[name] == nil {
					fields[name] = ft
				}
			}
			open = row.Tail != nil
		default:
			open = true
		}
	}
	switch t := t.(type) {
	case *types.TRecord:
		add(t.Fields, t.Row)
	case *types.TRecordOpen:
		add(t.Fields, t.Row)
		open = true
	case *types.TRecord2:
		if t.Row != nil {
			add(nil, t.Row)
		}
	}
	return fields, open
}

// expand follows type aliases, also those with parameters.
func (h hostTypes) expand(t types.Type) types.Type {
	for hops := 0; hops < 32; hops++ { // `type A = B` may be cyclic
		con, args := t, []types.Type(nil)
		if app, ok := t.(*types.TApp); ok {
			con, args = app.Constructor, app.Args
		}
		name, ok := con.(*types.TCon)
		if !ok {
			return t
		}
		target, params, ok := h.alias(name)
		if !ok || len(params) != len(args) {
			return t
		}
		if len(params) > 0 {
			subs := make(map[string]types.Type, len(params))
			for i, p := range params {
				subs[p] = args[i]
			}
			target = target.Substitute(subs)
		}
		t = target
	}
	return t
}

func (h hostTypes) alias(con *types.TCon) (target types.Type, params []string, ok bool) {
	entry := h.interfaces[h.entry]
	if entry == nil {
		entry = &iface.Iface{} // an input of a session's prompt
	}
	if target, ok = entry.TypeAliasFor(con); ok {
		if con.Module == "" || con.Module == entry.Module {
			return target, entry.AliasParams[con.Name], true
		}
		return target, entry.AliasParams[con.KeyOf()], true
	}
	// An alias of a module that the entry module does not import itself.
	if m := h.interfaces[con.Module]; m != nil {
		target, ok = m.TypeAliases[con.Name]
		return target, m.AliasParams[con.Name], ok
	}
	return nil, nil, false
}

func hostTypeName(v eval.Value) string {
	if tagged, ok := v.(*eval.TaggedValue); ok {
		if tagged.TypeName == "" {
			return tagged.CtorName
		}
		return tagged.TypeName
	}
	return v.Type()
}

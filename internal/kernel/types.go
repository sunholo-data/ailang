package kernel

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

type kind byte

const (
	kInt kind = iota + 1
	kFloat
	kBool
	kRec // a record or a tuple, held as its fields one after the other
	kList
	kArray
	kADT     // a constructor's position, then the fields of all constructors
	kString  // its place in Module.strs: compiled code hands strings on and does not look inside
	kUnit    // (), which takes no place; only as an argument, not inside another type
	kUnknown // the elements of a [], or a type argument, that is not known; there never is a value
)

// maxWidth bounds the numbers in one value, and so the locals a value needs.
const maxWidth = 64

// typ is a type of values that compiled code can hold. Build one only through
// a typeSet, which makes equal types the same pointer.
type typ struct {
	k     kind
	names []string // of a record's fields, sorted; "_0", "_1" of a tuple
	elems []*typ   // of a record's or constructors' fields; the element of a list or array
	slots []byte   // the WebAssembly types that hold one value
	seqs  int      // lists and arrays inside one value
	adt   *adt     // of a kADT
	open  *open    // of a type argument that is not known yet
}

// adt is a type with constructors. A value has room for the fields of all of
// them. Those that the value's own constructor lacks are zero, which for a list
// is []. Constructors share a place for fields of the same type, but not for one
// that holds lists: [] may have an element type or not yet, and where the fields
// lie must not depend on that, see join.
type adt struct {
	value *bytecode.ADTType
	arity []int   // by constructor
	place [][]int // by constructor and field: which of typ.elems it is
	args  []*typ  // the type arguments: int of an Option[int]
}

// fieldAt is the field of constructor tag that lies at place, or -1.
func (a *adt) fieldAt(tag, place int) int { return slices.Index(a.place[tag], place) }

func (a *adt) is(module, name string) bool { return a.value.Module == module && a.value.Name == name }

// open says which type argument is not known: argument param of what the
// constructor at site makes, as None does not say what it is an Option of.
type open struct{ site, param int }

// learned is what an open argument turns out to be. join throws it, and
// compileFunc writes the function again.
type learned struct {
	open
	t *typ
}

func openArg(site, param int) *typ {
	return &typ{k: kUnknown, slots: []byte{i64}, open: &open{site, param}}
}

func (t *typ) ctor(tag string) (int, bool) {
	if t.k != kADT {
		return 0, false
	}
	return t.adt.value.Ordinal(tag)
}

var (
	tInt     = &typ{k: kInt, slots: []byte{i64}}
	tFloat   = &typ{k: kFloat, slots: []byte{f64}}
	tBool    = &typ{k: kBool, slots: []byte{i32}}
	tString  = &typ{k: kString, slots: []byte{i64}}
	tUnit    = &typ{k: kUnit}
	tUnknown = &typ{k: kUnknown, slots: []byte{i64}}
)

func (t *typ) elem() *typ    { return t.elems[0] }
func (t *typ) isSeq() bool   { return t.k == kList || t.k == kArray }
func (t *typ) isTuple() bool { return t.k == kRec && t.names[0] == "_0" }

// stride is the bytes one element of this type takes in memory.
func (t *typ) stride() int { return 8 * len(t.slots) }

func (t *typ) String() string {
	switch t.k {
	case kInt:
		return "int"
	case kFloat:
		return "float"
	case kBool:
		return "bool"
	case kString:
		return "string"
	case kUnit:
		return "()"
	case kUnknown:
		return "?"
	case kList:
		return "[" + t.elem().String() + "]"
	case kArray:
		return "Array[" + t.elem().String() + "]"
	case kADT:
		if len(t.adt.args) == 0 {
			return t.adt.value.Name
		}
		var as []string
		for _, a := range t.adt.args {
			as = append(as, a.String())
		}
		return t.adt.value.Name + "[" + strings.Join(as, ", ") + "]"
	}
	var fs []string
	for i, e := range t.elems {
		fs = append(fs, t.names[i]+": "+e.String())
	}
	return "{" + strings.Join(fs, ", ") + "}"
}

// typeSet makes types and resolves the names of records and aliases.
type typeSet struct {
	made  map[string]*typ
	decls map[string]stmt.TypeDeclKind
	homes map[string][]string // the modules that declare a type of this name
	adts  func(module, name string) *bytecode.ADTType
	texts []string // the string literals; the first is "", which unused places hold
}

// text is the place of a string literal.
func (ts *typeSet) text(s string) int {
	i := slices.Index(ts.texts, s)
	if i < 0 {
		i = len(ts.texts)
		ts.texts = append(ts.texts, s)
	}
	return i
}

func newTypeSet(p *stmt.Program, adts func(module, name string) *bytecode.ADTType) *typeSet {
	ts := &typeSet{map[string]*typ{}, map[string]stmt.TypeDeclKind{}, map[string][]string{}, adts, []string{""}}
	for _, d := range p.TypeDecls {
		ts.decls[canon(d.Module, d.Name)] = d.Kind
		ts.homes[d.Name] = append(ts.homes[d.Name], d.Module)
	}
	return ts
}

func canon(module, name string) string { return module + "." + name }

func (ts *typeSet) make(k kind, names []string, elems []*typ) (*typ, error) {
	if slices.Contains(elems, tUnit) {
		return nil, fmt.Errorf("a list or record of ()")
	}
	key := fmt.Sprintf("%d %q", k, names)
	for _, e := range elems {
		key += fmt.Sprintf(" %p", e)
	}
	if t := ts.made[key]; t != nil {
		return t, nil
	}
	t := &typ{k: k, names: names, elems: elems, seqs: 1, slots: []byte{i32, i32, i32}} // address, length and block
	if k == kRec {
		t.seqs, t.slots = 0, nil
		for _, e := range elems {
			t.seqs += e.seqs
			t.slots = append(t.slots, e.slots...)
		}
	}
	switch {
	case k == kRec && len(elems) == 0:
		return nil, fmt.Errorf("an empty record")
	case len(t.slots) > maxWidth:
		return nil, fmt.Errorf("a record of %d numbers (at most %d)", len(t.slots), maxWidth)
	}
	ts.made[key] = t
	return t, nil
}

func (ts *typeSet) seq(k kind, elem *typ) (*typ, error) { return ts.make(k, nil, []*typ{elem}) }

// join is the type of what may be an a or a b: they differ at most where one is
// an empty list of unknown type. Such values look the same under either type.
// Those of an open type argument do not, so join does not return if it is known now.
func (ts *typeSet) join(a, b *typ) *typ {
	switch {
	case a == b || b == tUnknown || a.open != nil && b.open != nil:
		return a
	case a.open != nil:
		panic(learned{*a.open, b})
	case b.open != nil:
		panic(learned{*b.open, a})
	case a.k == kADT && b.k == kADT && a.adt.is(b.adt.value.Module, b.adt.value.Name):
		var args []*typ
		for i, x := range a.adt.args {
			args = append(args, ts.join(x, b.adt.args[i]))
		}
		if slices.Equal(args, a.adt.args) {
			return a
		}
		m, n := a.adt.value.Module, a.adt.value.Name
		return must(ts.adt(m, n, ts.decls[canon(m, n)].(stmt.ADTDecl), args, 0))
	case a == tUnknown:
		return b
	case a.k != b.k || a.k == kADT || len(a.elems) != len(b.elems) || len(a.elems) == 0 || !slices.Equal(a.names, b.names):
		refuse("expected %s, got %s", a, b)
	}
	var elems []*typ
	for i := range a.elems {
		elems = append(elems, ts.join(a.elems[i], b.elems[i]))
	}
	return must(ts.make(a.k, a.names, elems))
}

func (ts *typeSet) tuple(elems []*typ) (*typ, error) {
	var names []string
	for i := range elems {
		names = append(names, fmt.Sprint("_", i))
	}
	return ts.make(kRec, names, elems)
}

func (ts *typeSet) record(fields map[string]*typ) (*typ, error) {
	var names []string
	for n := range fields {
		names = append(names, n)
	}
	sort.Strings(names)
	var elems []*typ
	for _, n := range names {
		elems = append(elems, fields[n])
	}
	return ts.make(kRec, names, elems)
}

// resolve gives the type for a declared one, as seen from module.
func (ts *typeSet) resolve(module string, t stmt.ResolvedType, depth int) (*typ, error) {
	if depth > 16 {
		return nil, fmt.Errorf("a recursive type")
	}
	switch t := t.(type) {
	case stmt.PrimitiveType:
		switch t.Kind {
		case stmt.PrimInt:
			return tInt, nil
		case stmt.PrimFloat:
			return tFloat, nil
		case stmt.PrimBool:
			return tBool, nil
		case stmt.PrimString:
			return tString, nil
		}
	case stmt.SliceType:
		k, ok := map[stmt.SliceKind]kind{stmt.SliceList: kList, stmt.SliceArray: kArray}[t.Of]
		if !ok {
			return nil, fmt.Errorf("%s", t.GoString())
		}
		e, err := ts.resolve(module, t.Elem, depth+1)
		if err != nil {
			return nil, err
		}
		return ts.seq(k, e)
	case stmt.TupleType:
		var elems []*typ
		for _, e := range t.Elems {
			x, err := ts.resolve(module, e, depth+1)
			if err != nil {
				return nil, err
			}
			elems = append(elems, x)
		}
		return ts.tuple(elems)
	case stmt.NamedType:
		// A type that module does not declare is imported. If the only one of that
		// name is not the one meant, its values do not fit, and the VM keeps the call.
		from := module
		if homes := ts.homes[t.Name]; ts.decls[canon(module, t.Name)] == nil && len(homes) == 1 {
			module = homes[0]
		}
		if d, ok := ts.decls[canon(module, t.Name)].(stmt.ADTDecl); ok {
			var args []*typ
			for _, a := range t.Args {
				x, err := ts.resolve(from, a, depth+1)
				if err != nil {
					return nil, fmt.Errorf("%s with %w", t.Name, err)
				}
				args = append(args, x)
			}
			return ts.adt(module, t.Name, d, args, depth)
		}
		if len(t.Args) > 0 {
			break
		}
		if a, ok := ts.decls[canon(module, t.Name)].(stmt.TypeAliasDecl); ok {
			return ts.resolve(module, a.Target, depth+1)
		}
		if r, ok := ts.decls[canon(module, t.Name)].(stmt.RecordDecl); ok {
			fields := map[string]*typ{}
			for _, f := range r.Fields {
				x, err := ts.resolve(module, f.Type, depth+1)
				if err != nil {
					return nil, err
				}
				fields[f.Name] = x
			}
			return ts.record(fields)
		}
	}
	if t == nil {
		return nil, fmt.Errorf("an unknown type")
	}
	return nil, fmt.Errorf("%s", t.GoString())
}

// adt gives the type that d declares, for these type arguments.
func (ts *typeSet) adt(module, name string, d stmt.ADTDecl, args []*typ, depth int) (*typ, error) {
	if len(args) != d.Params {
		return nil, fmt.Errorf("%s of an unknown type", name)
	}
	if slices.Contains(args, tUnit) {
		return nil, fmt.Errorf("%s of ()", name)
	}
	key := "adt " + canon(module, name)
	for _, a := range args {
		key += fmt.Sprintf(" %p", a)
	}
	if t := ts.made[key]; t != nil {
		return t, nil
	}
	t := &typ{k: kADT, slots: []byte{i32}, adt: &adt{value: ts.adts(module, name), args: args}}
	if t.adt.value == nil || t.adt.value.Handle || len(t.adt.value.Ctors) != len(d.Variants) {
		return nil, fmt.Errorf("the type %s", name)
	}
	for i, v := range d.Variants {
		if t.adt.value.Ctors[i] != v.Tag {
			return nil, fmt.Errorf("the type %s", name)
		}
		t.adt.arity = append(t.adt.arity, len(v.Fields))
		var places []int
		for j, f := range v.Fields {
			var x *typ
			var err error
			if p := v.Param(j); p >= 0 {
				x = args[p]
			} else {
				x, err = ts.resolve(module, f, depth+1)
			}
			if err != nil {
				return nil, fmt.Errorf("%s with %w", name, err)
			}
			at := -1
			for k, e := range t.elems {
				if e == x && x.seqs == 0 && !slices.Contains(places, k) {
					at = k
					break
				}
			}
			if at < 0 {
				at = len(t.elems)
				t.elems, t.slots, t.seqs = append(t.elems, x), append(t.slots, x.slots...), t.seqs+x.seqs
			}
			places = append(places, at)
		}
		t.adt.place = append(t.adt.place, places)
	}
	if len(t.slots) > maxWidth {
		return nil, fmt.Errorf("%s, which holds %d numbers (at most %d)", name, len(t.slots), maxWidth)
	}
	ts.made[key] = t
	return t, nil
}

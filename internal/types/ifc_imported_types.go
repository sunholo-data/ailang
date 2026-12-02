package types

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// ifc_imported_types.go — the declarations of IMPORTED types, for the IFC pass.
//
// A label written on a field of a declared type (`{body: string<pii>}`), an
// alias body or an ADT constructor field is a source label for every value of
// that type (M-IFC-DECLARED-RECORD-LABELS, #1523). The IFC pass reads those
// labels off the surface declaration, so a type declared in another module had
// no declaration there: its labels were ⊥, and a labelled field of an imported
// record reached a {not ℓ} sink that the same-module program is refused at.
//
// IFCTypeEnv rebuilds imported declarations as ast.TypeDecl, keyed by nominal
// identity (NominalKey), from what the defining modules' interfaces carry: the
// labelled declarations a module publishes for this pass (iface IFCTypes), and
// otherwise its alias bodies and constructor field types. ifcTypes resolves an
// imported name through exactly the code that resolves a local one — one
// reader of declared labels, not two. Which declaration a bare name denotes is
// the module's TypeScope's answer, the resolver the elaborator used.

// IFCTypeEnv holds the imported type declarations one module's IFC pass may
// read, and how the module names them.
type IFCTypeEnv struct {
	scope *TypeScope
	raw   map[string]*ifcRawDecl   // NominalKey -> declaration as an interface carries it
	decls map[string]*ast.TypeDecl // NominalKey -> rebuilt declaration (lazily, from raw)
	ctors map[string]string        // constructor name bound in this module -> NominalKey of its ADT
}

// ifcRawDecl is a declaration in interface types: an alias/record body, or
// the constructors of an ADT.
type ifcRawDecl struct {
	params []string
	body   Type
	ctors  []ifcRawCtor
	adt    bool
}

type ifcRawCtor struct {
	name   string
	fields []Type
}

// NewIFCTypeEnv returns an empty environment resolving bare names with scope.
func NewIFCTypeEnv(scope *TypeScope) *IFCTypeEnv {
	return &IFCTypeEnv{
		scope: scope,
		raw:   make(map[string]*ifcRawDecl),
		decls: make(map[string]*ast.TypeDecl),
		ctors: make(map[string]string),
	}
}

// AddAlias records `type name[params] = body` declared by module (a record or
// an alias). The first declaration recorded for a key wins, so record the
// labelled declarations a module publishes for this pass before its alias
// bodies (which type checking reads, and which carry no labels).
func (e *IFCTypeEnv) AddAlias(module, name string, params []string, body Type) {
	key := NominalKey(module, name)
	if e == nil || body == nil || e.raw[key] != nil {
		return
	}
	e.raw[key] = &ifcRawDecl{params: append([]string(nil), params...), body: body}
}

// AddConstructor records constructor ctor of ADT typeName declared by module,
// with its field types. Constructors of one ADT accumulate into one
// declaration; params name its type parameters. A key first recorded as an
// alias stays one (record constructors first: a single-constructor ADT
// wrapping a record also has a field-access alias, and it is still an ADT).
func (e *IFCTypeEnv) AddConstructor(module, typeName string, params []string, ctor string, fields []Type) {
	if e == nil {
		return
	}
	key := NominalKey(module, typeName)
	d := e.raw[key]
	if d == nil {
		d = &ifcRawDecl{params: append([]string(nil), params...), adt: true}
		e.raw[key] = d
	}
	if !d.adt {
		return
	}
	for _, c := range d.ctors {
		if c.name == ctor {
			return
		}
	}
	d.ctors = append(d.ctors, ifcRawCtor{name: ctor, fields: fields})
	sort.Slice(d.ctors, func(i, j int) bool { return d.ctors[i].name < d.ctors[j].name })
}

// BindConstructor records that this module calls the constructor of module's
// ADT typeName by the name local (`import M (Some as S)` binds S).
func (e *IFCTypeEnv) BindConstructor(local, module, typeName string) {
	if e != nil {
		e.ctors[local] = NominalKey(module, typeName)
	}
}

// decl resolves a type name as the importing module writes it — a bare or
// renamed name (through the module's TypeScope), an `Alias.T` (bound by the
// scope's explicit step) — or as a rebuilt declaration refers to another
// (its NominalKey).
func (e *IFCTypeEnv) decl(name string) (*ast.TypeDecl, bool) {
	if e == nil {
		return nil, false
	}
	key := name
	if _, ok := e.raw[key]; !ok {
		if strings.Contains(name, "::") {
			return nil, false
		}
		ref, ok := e.scope.Peek(name)
		if !ok || ref.Module == "" {
			return nil, false
		}
		key = NominalKey(ref.Module, ref.Name)
	}
	return e.build(key)
}

// ctor resolves a constructor name bound in this module to its ADT.
func (e *IFCTypeEnv) ctor(name string) (*ast.TypeDecl, bool) {
	if e == nil {
		return nil, false
	}
	key, ok := e.ctors[name]
	if !ok {
		return nil, false
	}
	return e.build(key)
}

// build rebuilds (once) the declaration recorded under key.
func (e *IFCTypeEnv) build(key string) (*ast.TypeDecl, bool) {
	if td, ok := e.decls[key]; ok {
		return td, true
	}
	d, ok := e.raw[key]
	if !ok {
		return nil, false
	}
	td := &ast.TypeDecl{Name: key, TypeParams: d.params}
	if d.adt {
		alg := &ast.AlgebraicType{}
		for _, c := range d.ctors {
			ctor := &ast.Constructor{Name: c.name}
			for _, f := range c.fields {
				ctor.Fields = append(ctor.Fields, &ast.ConstructorField{Type: e.astType(f)})
			}
			alg.Constructors = append(alg.Constructors, ctor)
		}
		td.Definition = alg
	} else if r, ok := d.body.(*TRecord); ok {
		// The root record is this declaration's own body, whatever name the
		// closed interface stamped on it.
		td.Definition = e.astRecord(r.Fields)
	} else {
		td.Definition = &ast.TypeAlias{Target: e.astType(d.body)}
	}
	e.decls[key] = td
	return td, true
}

// writtenSize is the written size of every imported declaration (boundWork).
func (e *IFCTypeEnv) writtenSize() int {
	if e == nil {
		return 0
	}
	keys := make([]string, 0, len(e.raw))
	for k := range e.raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	n := 0
	for _, k := range keys {
		td, _ := e.build(k)
		for _, body := range declBodyTypes(td) {
			n += astTypeSize(body)
		}
	}
	return n
}

// astType renders an interface type as the surface type the IFC pass reads.
// A named type becomes its NominalKey, so a rebuilt declaration's references
// resolve to the declarations of their own defining modules, never to a name
// the importing module happens to bind. (A closed, label-free body is read
// only for a module none of whose types reaches a label: one that does
// publishes its unexpanded declarations, which are recorded first.)
// Labels become LabelledType wrappers (one per constant of a join); a label
// variable carries no constant, and the surface pass has none.
func (e *IFCTypeEnv) astType(t Type) ast.Type {
	switch tt := t.(type) {
	case nil:
		return nil
	case *TLabelled:
		out := e.astType(tt.Inner)
		for _, part := range normalisedParts(tt.L) {
			if c, ok := part.(labelConst); ok {
				out = &ast.LabelledType{Base: out, Label: &ast.LabelExpr{Name: c.name}}
			}
		}
		return out
	case *TCon:
		return &ast.SimpleType{Name: tt.KeyOf()}
	case *TVar:
		return &ast.TypeVar{Name: tt.Name}
	case *TVar2:
		return &ast.TypeVar{Name: tt.Name}
	case *TList:
		return &ast.ListType{Element: e.astType(tt.Element)}
	case *TArray:
		return &ast.ArrayType{Element: e.astType(tt.Element)}
	case *TMap:
		return &ast.TypeApp{Constructor: "Map", Args: []ast.Type{e.astType(tt.Key), e.astType(tt.Value)}}
	case *TTuple:
		out := &ast.TupleType{}
		for _, el := range tt.Elements {
			out.Elements = append(out.Elements, e.astType(el))
		}
		return out
	case *TRecord:
		return e.astRecord(tt.Fields)
	case *TRecordOpen:
		return e.astRecord(tt.Fields)
	case *TRecord2:
		if tt.Row == nil {
			return &ast.RecordType{}
		}
		return e.astRecord(tt.Row.Labels)
	case *TApp:
		out := &ast.TypeApp{}
		switch con := tt.Constructor.(type) {
		case *TCon:
			out.Constructor = con.KeyOf()
		default:
			// A higher-kinded head names no declaration; the arguments are
			// still covariant data positions.
			out.Constructor = fmt.Sprint(con)
		}
		for _, a := range tt.Args {
			out.Args = append(out.Args, e.astType(a))
		}
		return out
	case *TFunc2:
		out := &ast.FuncType{Return: e.astType(tt.Return)}
		for _, p := range tt.Params {
			out.Params = append(out.Params, e.astType(p))
		}
		return out
	default:
		// No silent fallback: a type this pass cannot read would drop the
		// labels inside it (CLAUDE.md §2).
		panic(fmt.Sprintf("IFCTypeEnv.astType: unhandled types.Type %T", t))
	}
}

// astRecord renders record fields in name order (deterministic).
func (e *IFCTypeEnv) astRecord(fields map[string]Type) *ast.RecordType {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	out := &ast.RecordType{}
	for _, name := range names {
		out.Fields = append(out.Fields, &ast.RecordField{Name: name, Type: e.astType(fields[name])})
	}
	return out
}

// IFCTypesCarryLabels reports whether any type file declares carries an IFC
// label ANYWHERE — a field, an alias body, a constructor field, and a
// function type's parameters as well as its return (a parameter label is a
// demand on the argument, ifc_param_bound.go) — written in it or in a type it
// names (imported ones read through imported). Such a module publishes its
// labelled declarations for importers' IFC pass; one whose types carry none
// publishes nothing, so its interface is unchanged. (deepLabel is the wrong
// question here: it is the label a VALUE of the type carries, which excludes
// function parameters.)
func IFCTypesCarryLabels(file *ast.File, imported *IFCTypeEnv) bool {
	if file == nil {
		return false
	}
	ts := newIFCTypes(file, imported)
	stack := make([]*ast.TypeDecl, 0, len(ts.decls))
	for _, td := range ts.decls {
		stack = append(stack, td)
	}
	seen := map[*ast.TypeDecl]bool{}
	for len(stack) > 0 {
		td := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[td] {
			continue
		}
		seen[td] = true
		for _, body := range declBodyTypes(td) {
			if writesLabel(body, func(name string) {
				if d, ok := ts.decl(name); ok {
					stack = append(stack, d)
				}
			}) {
				return true
			}
		}
	}
	return false
}

// writesLabel reports whether a <label> is written anywhere in t, reporting
// every type name t refers to through onName.
func writesLabel(t ast.Type, onName func(string)) bool {
	switch tt := t.(type) {
	case nil:
		return false
	case *ast.LabelledType:
		return tt.Label != nil || writesLabel(tt.Base, onName)
	case *ast.SimpleType:
		onName(tt.Name)
		return false
	case *ast.TypeVar:
		return false
	case *ast.ListType:
		return writesLabel(tt.Element, onName)
	case *ast.ArrayType:
		return writesLabel(tt.Element, onName)
	case *ast.TupleType:
		return anyWritesLabel(tt.Elements, onName)
	case *ast.RecordType:
		for _, f := range tt.Fields {
			if f != nil && writesLabel(f.Type, onName) {
				return true
			}
		}
		return false
	case *ast.TypeApp:
		onName(tt.Constructor)
		return anyWritesLabel(tt.Args, onName)
	case *ast.FuncType:
		return anyWritesLabel(tt.Params, onName) || writesLabel(tt.Return, onName)
	default:
		panic(fmt.Sprintf("ifc writesLabel: unhandled ast.Type %T", t))
	}
}

func anyWritesLabel(ts []ast.Type, onName func(string)) bool {
	for _, t := range ts {
		if writesLabel(t, onName) {
			return true
		}
	}
	return false
}

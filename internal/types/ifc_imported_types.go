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
// the constructors of an ADT, together with any {not ℓ} refinements carried
// alongside the label-aware types.
type ifcRawDecl struct {
	params []string
	body   Type
	refs   map[string][]string // path -> sorted forbidden labels ({not ℓ}) in body
	ctors  []ifcRawCtor
	adt    bool
}

type ifcRawCtor struct {
	name   string
	fields []Type
	refs   map[string][]string // path -> sorted forbidden labels ({not ℓ}) in fields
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
	e.AddAliasWithRefinements(module, name, params, body, nil)
}

// AddAliasWithRefinements is AddAlias together with path-keyed {not ℓ}
// refinements written inside body.
func (e *IFCTypeEnv) AddAliasWithRefinements(module, name string, params []string, body Type, refs map[string][]string) {
	key := NominalKey(module, name)
	if e == nil || body == nil || e.raw[key] != nil {
		return
	}
	e.raw[key] = &ifcRawDecl{
		params: append([]string(nil), params...),
		body:   body,
		refs:   cloneIFCRefinements(refs),
	}
}

// AddConstructor records constructor ctor of ADT typeName declared by module,
// with its field types. Constructors of one ADT accumulate into one
// declaration; params name its type parameters. A key first recorded as an
// alias stays one (record constructors first: a single-constructor ADT
// wrapping a record also has a field-access alias, and it is still an ADT).
func (e *IFCTypeEnv) AddConstructor(module, typeName string, params []string, ctor string, fields []Type) {
	e.AddConstructorWithRefinements(module, typeName, params, ctor, fields, nil)
}

// AddConstructorWithRefinements is AddConstructor together with path-keyed
// {not ℓ} refinements written inside fields (rooted at "i:<fieldIndex>").
func (e *IFCTypeEnv) AddConstructorWithRefinements(module, typeName string, params []string, ctor string, fields []Type, refs map[string][]string) {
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
	d.ctors = append(d.ctors, ifcRawCtor{name: ctor, fields: fields, refs: cloneIFCRefinements(refs)})
	sort.Slice(d.ctors, func(i, j int) bool { return d.ctors[i].name < d.ctors[j].name })
}

func cloneIFCRefinements(in map[string][]string) map[string][]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, vs := range in {
		if len(vs) == 0 {
			continue
		}
		cp := append([]string(nil), vs...)
		sort.Strings(cp)
		out[k] = cp
	}
	if len(out) == 0 {
		return nil
	}
	return out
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
			for i, f := range c.fields {
				ctor.Fields = append(ctor.Fields, &ast.ConstructorField{Type: e.astTypeAt(f, fmt.Sprintf("i:%d", i), c.refs)})
			}
			alg.Constructors = append(alg.Constructors, ctor)
		}
		td.Definition = alg
	} else if r, ok := d.body.(*TRecord); ok && len(d.refs[""]) == 0 {
		// The root record is this declaration's own body, whatever name the
		// closed interface stamped on it.
		td.Definition = e.astRecordAt(r.Fields, "", d.refs)
	} else {
		td.Definition = &ast.TypeAlias{Target: e.astTypeAt(d.body, "", d.refs)}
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

// astTypeAt renders an interface type as the surface type the IFC pass reads,
// restoring any {not ℓ} refinements recorded at path or beneath it.
// A named type becomes its NominalKey, so a rebuilt declaration's references
// resolve to the declarations of their own defining modules, never to a name
// the importing module happens to bind. (A closed, label-free body is read
// only for a module none of whose types reaches a label or refinement: one that
// does publishes its unexpanded declarations, which are recorded first.)
// Labels become LabelledType wrappers (one per constant of a join); a label
// variable carries no constant, and the surface pass has none.
func (e *IFCTypeEnv) astTypeAt(t Type, path string, refs map[string][]string) ast.Type {
	var out ast.Type
	if _, isLabelled := t.(*TLabelled); isLabelled {
		// TLabelled is transparent to the refinement path: unwrap first,
		// attach positive labels, then attach refinements once at this path.
		var labels []string
		cur := t
		for {
			lt, ok := cur.(*TLabelled)
			if !ok {
				break
			}
			parts := normalisedParts(lt.L)
			for i := len(parts) - 1; i >= 0; i-- {
				if c, ok := parts[i].(labelConst); ok {
					labels = append(labels, c.name)
				}
			}
			cur = lt.Inner
		}
		out = e.astTypeBaseAt(cur, path, refs)
		for i := len(labels) - 1; i >= 0; i-- {
			out = &ast.LabelledType{Base: out, Label: &ast.LabelExpr{Name: labels[i]}}
		}
	} else {
		out = e.astTypeBaseAt(t, path, refs)
	}
	for _, notLabel := range refs[path] {
		out = &ast.LabelledType{Base: out, Refinement: &ast.RefinementExpr{NotLabel: notLabel}}
	}
	return out
}

func (e *IFCTypeEnv) astTypeBaseAt(t Type, path string, refs map[string][]string) ast.Type {
	switch tt := t.(type) {
	case nil:
		return nil
	case *TCon:
		return &ast.SimpleType{Name: tt.KeyOf()}
	case *TVar:
		return &ast.TypeVar{Name: tt.Name}
	case *TVar2:
		return &ast.TypeVar{Name: tt.Name}
	case *TList:
		return &ast.ListType{Element: e.astTypeAt(tt.Element, path+"/[]", refs)}
	case *TArray:
		return &ast.ArrayType{Element: e.astTypeAt(tt.Element, path+"/A[]", refs)}
	case *TMap:
		return &ast.TypeApp{Constructor: "Map", Args: []ast.Type{
			e.astTypeAt(tt.Key, path+"/a:0", refs),
			e.astTypeAt(tt.Value, path+"/a:1", refs),
		}}
	case *TTuple:
		out := &ast.TupleType{}
		for i, el := range tt.Elements {
			out.Elements = append(out.Elements, e.astTypeAt(el, fmt.Sprintf("%s/t:%d", path, i), refs))
		}
		return out
	case *TRecord:
		return e.astRecordAt(tt.Fields, path, refs)
	case *TRecordOpen:
		return e.astRecordAt(tt.Fields, path, refs)
	case *TRecord2:
		if tt.Row == nil {
			return &ast.RecordType{}
		}
		return e.astRecordAt(tt.Row.Labels, path, refs)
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
		for i, a := range tt.Args {
			out.Args = append(out.Args, e.astTypeAt(a, fmt.Sprintf("%s/a:%d", path, i), refs))
		}
		return out
	case *TFunc2:
		out := &ast.FuncType{Return: e.astTypeAt(tt.Return, path+"/r", refs)}
		for i, p := range tt.Params {
			out.Params = append(out.Params, e.astTypeAt(p, fmt.Sprintf("%s/p:%d", path, i), refs))
		}
		return out
	default:
		// No silent fallback: a type this pass cannot read would drop the
		// labels inside it (CLAUDE.md §2).
		panic(fmt.Sprintf("IFCTypeEnv.astType: unhandled types.Type %T", t))
	}
}

// astRecordAt renders record fields in name order (deterministic).
func (e *IFCTypeEnv) astRecordAt(fields map[string]Type, path string, refs map[string][]string) *ast.RecordType {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	out := &ast.RecordType{}
	for _, name := range names {
		out.Fields = append(out.Fields, &ast.RecordField{
			Name: name,
			Type: e.astTypeAt(fields[name], path+"/f:"+name, refs),
		})
	}
	return out
}

// IFCTypesCarryLabels reports whether any type file declares carries an IFC
// label or {not ℓ} refinement ANYWHERE — a field, an alias body, a constructor
// field, and a function type's parameters as well as its return (a parameter
// label or refinement is a demand on the argument, ifc_param_bound.go) —
// written in it or in a type it names (imported ones read through imported).
// Such a module publishes its labelled declarations for importers' IFC pass;
// one whose types carry none publishes nothing, so its interface is unchanged.
// (deepLabel is the wrong question here: it is the label a VALUE of the type
// carries, which excludes refinements and function parameters.)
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

// writesLabel reports whether a <label> or {not ℓ} refinement is written
// anywhere in t, reporting every type name t refers to through onName.
func writesLabel(t ast.Type, onName func(string)) bool {
	switch tt := t.(type) {
	case nil:
		return false
	case *ast.LabelledType:
		return tt.Label != nil || tt.Refinement != nil || writesLabel(tt.Base, onName)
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

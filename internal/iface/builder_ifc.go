package iface

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/types"
)

// WithIFCImports supplies summaries keyed by resolved surface names, and the
// imported type declarations (IFCImports.Types). The caller owns import
// identity resolution; the builder only analyzes bodies.
func (b *Builder) WithIFCImports(imports types.IFCImports) *Builder {
	b.imports = imports
	return b
}

// IFCTypeDecl is one of a module's own type declarations as importers' IFC
// pass reads it: labels and {not ℓ} refinements kept, names by defining module,
// nothing expanded.
type IFCTypeDecl struct {
	Params      []string
	Body        types.Type          // record or alias body; nil for an ADT
	Refinements map[string][]string // path -> sorted forbidden labels ({not ℓ}) in Body
	Ctors       []IFCTypeCtor       // ADT constructors, sorted by name
}

// IFCTypeCtor is one ADT constructor and its field types.
type IFCTypeCtor struct {
	Name        string
	Fields      []types.Type
	Refinements map[string][]string // path -> sorted forbidden labels ({not ℓ}) in Fields (rooted at "i:<idx>")
}

// PublishedIFCTypes is THE decision of what a module publishes for its
// importers' IFC pass, used by the interface builder (CLI) and the REPL/WASM
// loader alike so the two cannot drift: nil unless one of the module's types
// carries a label anywhere (types.IFCTypesCarryLabels, imported ones read
// through imported); otherwise every type the module declares (exported or
// not: an exported type may name a private one), with scope — the module's
// type resolver — naming what each refers to.
func PublishedIFCTypes(scope *types.TypeScope, file *ast.File, imported *types.IFCTypeEnv) map[string]*IFCTypeDecl {
	if !types.IFCTypesCarryLabels(file, imported) {
		return nil
	}
	return ownIFCTypes(scope, file)
}

// ownIFCTypes reads every type file declares as IFCTypeDecls.
func ownIFCTypes(scope *types.TypeScope, file *ast.File) map[string]*IFCTypeDecl {
	out := map[string]*IFCTypeDecl{}
	if file == nil {
		return out
	}
	for _, d := range append(append([]ast.Node{}, file.Decls...), file.Statements...) {
		td, ok := d.(*ast.TypeDecl)
		if !ok || td == nil {
			continue
		}
		decl := &IFCTypeDecl{Params: append([]string(nil), td.TypeParams...)}
		switch def := td.Definition.(type) {
		case *ast.RecordType:
			decl.Body = astTypeToInternalType(scope, def)
			decl.Refinements = collectIFCRefinements(def)
		case *ast.TypeAlias:
			if def.Target == nil {
				continue
			}
			decl.Body = astTypeToInternalType(scope, def.Target)
			decl.Refinements = collectIFCRefinements(def.Target)
		case *ast.AlgebraicType:
			for _, c := range def.Constructors {
				if c == nil {
					continue
				}
				ctor := IFCTypeCtor{Name: c.Name}
				var ctorRefs map[string][]string
				fieldIdx := 0
				for _, f := range c.Fields {
					if f != nil {
						ctor.Fields = append(ctor.Fields, astTypeToInternalType(scope, f.Type))
						collectIFCRefinementsAt(f.Type, fmt.Sprintf("i:%d", fieldIdx), &ctorRefs)
						fieldIdx++
					}
				}
				ctor.Refinements = normalizeIFCRefinements(ctorRefs)
				decl.Ctors = append(decl.Ctors, ctor)
			}
			sort.Slice(decl.Ctors, func(i, j int) bool { return decl.Ctors[i].Name < decl.Ctors[j].Name })
		default:
			continue
		}
		out[td.Name] = decl
	}
	return out
}

// addIFCTypes publishes the module's labelled type declarations
// (PublishedIFCTypes).
func (b *Builder) addIFCTypes(ifc *Iface, file *ast.File) {
	ifc.IFCTypes = PublishedIFCTypes(b.scope, file, b.imports.Types)
}

// AddIFCTypes records the type declarations ifc carries in env, keyed by
// defining module. With embedded false it records the module's own: first the
// labelled declarations it publishes for the IFC pass (IFCTypes), then — for
// any type those do not cover — its constructors (before its aliases: a
// single-constructor ADT wrapping a record also has a field-access alias, and
// it is still an ADT) and alias bodies. With embedded true it records the
// aliases of OTHER modules its signatures embedded ("module::name" keys).
// Record every loaded module's own declarations before any embedded copy, so
// a defining module's interface is the one read whenever it is loaded.
func AddIFCTypes(env *types.IFCTypeEnv, ifc *Iface, embedded bool) {
	if env == nil || ifc == nil {
		return
	}
	if embedded {
		for _, name := range sortedKeys(ifc.TypeAliases) {
			if module, bare := types.SplitNominalKey(name); module != "" {
				params, _ := ifc.GetTypeAliasParams(name)
				env.AddAlias(module, bare, params, ifc.TypeAliases[name])
			}
		}
		return
	}
	for _, name := range sortedKeys(ifc.IFCTypes) {
		d := ifc.IFCTypes[name]
		if d == nil {
			continue
		}
		if d.Body != nil {
			env.AddAliasWithRefinements(ifc.Module, name, d.Params, d.Body, d.Refinements)
			continue
		}
		for _, c := range d.Ctors {
			env.AddConstructorWithRefinements(ifc.Module, name, d.Params, c.Name, c.Fields, c.Refinements)
		}
	}
	for _, name := range sortedKeys(ifc.Constructors) {
		cs := ifc.Constructors[name]
		if cs == nil {
			continue
		}
		ctor := cs.CtorName
		if ctor == "" {
			ctor = name
		}
		if _, published := ifc.IFCTypes[cs.TypeName]; published {
			continue
		}
		env.AddConstructor(ifc.Module, cs.TypeName, ctorTypeParams(cs.ResultType), ctor, cs.FieldTypes)
	}
	for _, name := range sortedKeys(ifc.TypeAliases) {
		if module, _ := types.SplitNominalKey(name); module == "" {
			params, _ := ifc.GetTypeAliasParams(name)
			env.AddAlias(ifc.Module, name, params, ifc.TypeAliases[name])
		}
	}
}

// TypeParams names the type parameters of the constructor's ADT, in the order
// that the type declares them.
func (c *ConstructorScheme) TypeParams() []string { return ctorTypeParams(c.ResultType) }

// ctorTypeParams names an ADT's type parameters from a constructor's result
// type (`Box[a]` -> [a]); none for a nullary type constructor, or when an
// argument is not a variable (its positions could not be bound by name, so
// the field variables stay unbound leaves).
func ctorTypeParams(result types.Type) []string {
	app, ok := result.(*types.TApp)
	if !ok {
		return nil
	}
	params := make([]string, 0, len(app.Args))
	for _, a := range app.Args {
		v, ok := a.(*types.TVar2)
		if !ok {
			return nil
		}
		params = append(params, v.Name)
	}
	return params
}

func collectIFCRefinements(t ast.Type) map[string][]string {
	var refs map[string][]string
	collectIFCRefinementsAt(t, "", &refs)
	return normalizeIFCRefinements(refs)
}

func collectIFCRefinementsAt(t ast.Type, path string, refs *map[string][]string) {
	switch tt := t.(type) {
	case nil, *ast.SimpleType, *ast.TypeVar:
	case *ast.LabelledType:
		if tt.Refinement != nil && tt.Refinement.NotLabel != "" {
			if *refs == nil {
				*refs = map[string][]string{}
			}
			(*refs)[path] = append((*refs)[path], tt.Refinement.NotLabel)
		}
		collectIFCRefinementsAt(tt.Base, path, refs)
	case *ast.RecordType:
		for _, f := range tt.Fields {
			if f != nil {
				collectIFCRefinementsAt(f.Type, path+"/f:"+f.Name, refs)
			}
		}
	case *ast.ListType:
		collectIFCRefinementsAt(tt.Element, path+"/[]", refs)
	case *ast.ArrayType:
		collectIFCRefinementsAt(tt.Element, path+"/A[]", refs)
	case *ast.TupleType:
		for i, el := range tt.Elements {
			collectIFCRefinementsAt(el, fmt.Sprintf("%s/t:%d", path, i), refs)
		}
	case *ast.TypeApp:
		for i, arg := range tt.Args {
			collectIFCRefinementsAt(arg, fmt.Sprintf("%s/a:%d", path, i), refs)
		}
	case *ast.FuncType:
		for i, p := range tt.Params {
			collectIFCRefinementsAt(p, fmt.Sprintf("%s/p:%d", path, i), refs)
		}
		collectIFCRefinementsAt(tt.Return, path+"/r", refs)
	default:
		panic(fmt.Sprintf("collectIFCRefinementsAt: unhandled ast.Type %T", t))
	}
}

func normalizeIFCRefinements(in map[string][]string) map[string][]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, vs := range in {
		if len(vs) == 0 {
			continue
		}
		seen := make(map[string]bool, len(vs))
		var uniq []string
		for _, v := range vs {
			if v != "" && !seen[v] {
				seen[v] = true
				uniq = append(uniq, v)
			}
		}
		if len(uniq) == 0 {
			continue
		}
		sort.Strings(uniq)
		out[k] = uniq
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

package iface

import (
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
// pass reads it: labels kept, names by defining module, nothing expanded.
type IFCTypeDecl struct {
	Params []string
	Body   types.Type    // record or alias body; nil for an ADT
	Ctors  []IFCTypeCtor // ADT constructors, sorted by name
}

// IFCTypeCtor is one ADT constructor and its field types.
type IFCTypeCtor struct {
	Name   string
	Fields []types.Type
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
		case *ast.TypeAlias:
			if def.Target == nil {
				continue
			}
			decl.Body = astTypeToInternalType(scope, def.Target)
		case *ast.AlgebraicType:
			for _, c := range def.Constructors {
				if c == nil {
					continue
				}
				ctor := IFCTypeCtor{Name: c.Name}
				for _, f := range c.Fields {
					if f != nil {
						ctor.Fields = append(ctor.Fields, astTypeToInternalType(scope, f.Type))
					}
				}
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
			env.AddAlias(ifc.Module, name, d.Params, d.Body)
			continue
		}
		for _, c := range d.Ctors {
			env.AddConstructor(ifc.Module, name, d.Params, c.Name, c.Fields)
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

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

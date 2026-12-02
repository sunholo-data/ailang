package types

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
)

// ifc_static_type.go — the TYPE half of the IFC label of an expression.
//
// M-IFC-DECLARED-RECORD-LABELS (#1523): a label written inside a type
// annotation — a declared record's field, an alias, an ADT constructor field, a
// list or tuple element, a let or lambda annotation — is a source label for
// every value of that type. The IFC pass (ifc_check.go) is a surface-AST
// analysis that never sees HM types, so this file names the static type of an
// expression where the surface AST alone determines it, and computes the
// labels that type declares:
//
//	labelOf(e) = flowVal(e).label ⊔ deepLabel(staticType(e))
//
// Module-local declarations are read from the file; an imported type's
// declaration is rebuilt from its defining module's interface
// (ifc_imported_types.go). Both are found through decl/ctor, so a label on a
// field of an imported type is read by the same code as a local one.

// ifcTypes indexes the type declarations the IFC pass can resolve.
type ifcTypes struct {
	decls    map[string]*ast.TypeDecl // module-local type name -> declaration
	ctors    map[string]*ast.TypeDecl // module-local ADT constructor name -> owning declaration
	imported *IFCTypeEnv              // imported declarations (nil: none in scope)
	deep     map[string]Label         // memoised deepLabel of a declared type name
	// written is the written size of the declarations (boundWork), 0 = unset.
	written int
}

// decl is the declaration a type name denotes: the module's own first (it
// shadows an import, as in the type scope), then an imported one.
func (ts *ifcTypes) decl(name string) (*ast.TypeDecl, bool) {
	if td, ok := ts.decls[name]; ok {
		return td, true
	}
	return ts.imported.decl(name)
}

// ctor is the ADT declaration a constructor name denotes.
func (ts *ifcTypes) ctor(name string) (*ast.TypeDecl, bool) {
	if td, ok := ts.ctors[name]; ok {
		return td, true
	}
	return ts.imported.ctor(name)
}

func newIFCTypes(file *ast.File, imported *IFCTypeEnv) *ifcTypes {
	ts := &ifcTypes{
		decls:    make(map[string]*ast.TypeDecl),
		ctors:    make(map[string]*ast.TypeDecl),
		imported: imported,
		deep:     make(map[string]Label),
	}
	for _, d := range file.Decls {
		td, ok := d.(*ast.TypeDecl)
		if !ok || td == nil {
			continue
		}
		ts.decls[td.Name] = td
		if alg, ok := td.Definition.(*ast.AlgebraicType); ok {
			for _, ctor := range alg.Constructors {
				if ctor != nil {
					ts.ctors[ctor.Name] = td
				}
			}
		}
	}
	return ts
}

// deepLabel is the join of every <label> appearing anywhere in t, resolving
// declared type names (local or imported) transitively. A function type contributes
// only its return type: a function value carries what it returns (the same rule
// the Lambda case of the flow walk applies).
func (ts *ifcTypes) deepLabel(t ast.Type) Label {
	result := LabelBottom()
	ts.walkType(t, func(l Label) { result = LabelJoin(result, l) }, func(name string) {
		result = LabelJoin(result, ts.deepDecl(name))
	})
	return result
}

// deepDecl is the deep label of a declared type name: the join of the labels
// written directly in every declaration reachable from it. Computing the
// reachable set first (instead of recursing through deepLabel) keeps mutually
// recursive declarations exact and makes the memo safe.
func (ts *ifcTypes) deepDecl(name string) Label {
	if l, ok := ts.deep[name]; ok {
		return l
	}
	if _, ok := ts.decl(name); !ok {
		return LabelBottom() // builtin or unresolved: no labels visible here
	}
	seen := map[string]bool{}
	stack := []string{name}
	result := LabelBottom()
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		td, ok := ts.decl(n)
		if !ok || seen[n] {
			continue
		}
		seen[n] = true
		for _, t := range declBodyTypes(td) {
			ts.walkType(t, func(l Label) { result = LabelJoin(result, l) }, func(ref string) {
				stack = append(stack, ref)
			})
		}
	}
	ts.deep[name] = result
	return result
}

// walkType reports every label written in t and every type name t references.
func (ts *ifcTypes) walkType(t ast.Type, onLabel func(Label), onName func(string)) {
	switch tt := t.(type) {
	case nil:
	case *ast.LabelledType:
		if tt.Label != nil {
			onLabel(LabelConst(tt.Label.Name))
		}
		ts.walkType(tt.Base, onLabel, onName)
	case *ast.SimpleType:
		onName(tt.Name)
	case *ast.RecordType:
		for _, f := range tt.Fields {
			if f != nil {
				ts.walkType(f.Type, onLabel, onName)
			}
		}
	case *ast.ListType:
		ts.walkType(tt.Element, onLabel, onName)
	case *ast.ArrayType:
		ts.walkType(tt.Element, onLabel, onName)
	case *ast.TupleType:
		for _, el := range tt.Elements {
			ts.walkType(el, onLabel, onName)
		}
	case *ast.TypeApp:
		onName(tt.Constructor)
		for _, arg := range tt.Args {
			ts.walkType(arg, onLabel, onName)
		}
	case *ast.FuncType:
		ts.walkType(tt.Return, onLabel, onName)
	case *ast.TypeVar:
		// A type parameter carries no label of its own.
	default:
		panic(fmt.Sprintf("ifc walkType: unhandled ast.Type %T", t))
	}
}

// declBodyTypes lists the type expressions a declaration's body is made of.
func declBodyTypes(td *ast.TypeDecl) []ast.Type {
	switch def := td.Definition.(type) {
	case *ast.RecordType:
		return []ast.Type{def}
	case *ast.TypeAlias:
		return []ast.Type{def.Target}
	case *ast.AlgebraicType:
		var out []ast.Type
		for _, ctor := range def.Constructors {
			if ctor == nil {
				continue
			}
			for _, f := range ctor.Fields {
				if f != nil {
					out = append(out, f.Type)
				}
			}
		}
		return out
	}
	return nil
}

// recordTypeOf resolves t to a record type through LabelledType wrappers and
// non-generic declarations/aliases (local or imported), or returns nil. A generic
// declaration is not resolved: its field types may mention type parameters
// whose instantiation the surface AST does not carry, so callers fall back to
// the whole value's label (sound, imprecise).
func (ts *ifcTypes) recordTypeOf(t ast.Type) *ast.RecordType {
	for depth := 0; depth < 16 && t != nil; depth++ {
		switch tt := t.(type) {
		case *ast.LabelledType:
			t = tt.Base
		case *ast.RecordType:
			return tt
		case *ast.SimpleType:
			td, ok := ts.decl(tt.Name)
			if !ok || len(td.TypeParams) > 0 {
				return nil
			}
			switch def := td.Definition.(type) {
			case *ast.RecordType:
				return def
			case *ast.TypeAlias:
				t = def.Target
			default:
				return nil
			}
		case *ast.TypeVar, *ast.FuncType, *ast.ListType, *ast.ArrayType, *ast.TupleType, *ast.TypeApp:
			return nil // not a record
		default:
			panic(fmt.Sprintf("ifc recordTypeOf: unhandled ast.Type %T", t))
		}
	}
	return nil
}

// fieldType is the declared type of field `name` in record type t, or nil.
func (ts *ifcTypes) fieldType(t ast.Type, name string) ast.Type {
	rt := ts.recordTypeOf(t)
	if rt == nil {
		return nil
	}
	for _, f := range rt.Fields {
		if f != nil && f.Name == name {
			return f.Type
		}
	}
	return nil
}

// staticType names the type of expr where the surface AST alone determines it,
// or returns nil. It never walks sub-expressions for labels, so it has no
// diagnostic side effects and may be called freely.
func (c *ifcChecker) staticType(expr ast.Expr, env ifcEnv) ast.Type {
	switch e := expr.(type) {
	case *ast.Identifier:
		if v, ok := env[e.Name]; ok {
			return v.typ
		}
	case *ast.FuncCall:
		name := calleeName(e.Func)
		if _, shadowed := env[name]; shadowed {
			return nil
		}
		if sig, ok := c.sigs[name]; ok {
			return sig.decl.ReturnType
		}
		if td, ok := c.types.ctor(name); ok {
			return &ast.SimpleType{Name: td.Name, Pos: e.Pos}
		}
	case *ast.RecordAccess:
		return c.types.fieldType(c.staticType(e.Record, env), e.Field)
	}
	return nil
}

// sameType reports whether two annotations are written identically. String()
// renders labels in place (`string<authcode>`, field by field), so two types
// that differ only in where a label sits are NOT the same; a declared name is
// not the same as its expansion (the conservative direction).
func sameType(a, b ast.Type) bool {
	return a != nil && b != nil && a.String() == b.String()
}

// ifcPrimitive names the builtin types that hold no function value.
var ifcPrimitive = map[string]bool{
	"string": true, "int": true, "float": true, "bool": true, "unit": true,
	"char": true, "bytes": true, "byte": true,
}

// dataOnly reports whether every value of t is known to contain no function
// (M-IFC-DATA-CALLABLE-PRUNE). Such a value can never be applied, so it carries
// no callable. Unknown means false: nil, an unbound type variable, a function
// type, and a type name with no declaration in scope (a builtin generic such as
// Map is unknown here).
func (ts *ifcTypes) dataOnly(t ast.Type) bool {
	return ts.dataOnlyIn(t, nil, map[string]bool{})
}

// dataOnlyIn decides t with params binding a generic declaration's parameter
// names to whether their arguments are data-only.
func (ts *ifcTypes) dataOnlyIn(t ast.Type, params map[string]bool, visiting map[string]bool) bool {
	switch tt := t.(type) {
	case nil, *ast.FuncType:
		return false
	case *ast.TypeVar:
		return params[tt.Name]
	case *ast.LabelledType:
		return ts.dataOnlyIn(tt.Base, params, visiting)
	case *ast.ListType:
		return ts.dataOnlyIn(tt.Element, params, visiting)
	case *ast.ArrayType:
		return ts.dataOnlyIn(tt.Element, params, visiting)
	case *ast.TupleType:
		return ts.allDataOnly(tt.Elements, params, visiting)
	case *ast.RecordType:
		for _, f := range tt.Fields {
			if f == nil || !ts.dataOnlyIn(f.Type, params, visiting) {
				return false
			}
		}
		return true
	case *ast.SimpleType:
		if bound, ok := params[tt.Name]; ok {
			return bound
		}
		return ts.declDataOnly(tt.Name, nil, visiting)
	case *ast.TypeApp:
		if _, declared := ts.decl(tt.Constructor); !declared && tt.Constructor == "list" {
			return ts.allDataOnly(tt.Args, params, visiting)
		}
		args := make([]bool, len(tt.Args))
		for i, a := range tt.Args {
			args[i] = ts.dataOnlyIn(a, params, visiting)
		}
		return ts.declDataOnly(tt.Constructor, args, visiting)
	default:
		panic(fmt.Sprintf("ifc dataOnly: unhandled ast.Type %T", t))
	}
}

func (ts *ifcTypes) allDataOnly(types []ast.Type, params map[string]bool, visiting map[string]bool) bool {
	for _, el := range types {
		if !ts.dataOnlyIn(el, params, visiting) {
			return false
		}
	}
	return true
}

// declDataOnly decides a named type applied to arguments whose data-only-ness
// is args. Builtin primitives are data; other undeclared names are unknown.
func (ts *ifcTypes) declDataOnly(name string, args []bool, visiting map[string]bool) bool {
	td, declared := ts.decl(name)
	if !declared {
		return len(args) == 0 && ifcPrimitive[name]
	}
	if len(td.TypeParams) != len(args) {
		return false
	}
	key := fmt.Sprint(name, args)
	if visiting[key] {
		return true // a recursive occurrence is decided by the other fields
	}
	visiting[key] = true
	defer delete(visiting, key)
	params := make(map[string]bool, len(args))
	for i, p := range td.TypeParams {
		params[p] = args[i]
	}
	bodies := declBodyTypes(td)
	for _, body := range bodies {
		if !ts.dataOnlyIn(body, params, visiting) {
			return false
		}
	}
	_, isADT := td.Definition.(*ast.AlgebraicType)
	return bodies != nil || isADT // an enum has no fields at all
}

package smt

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// Z3 has one table of type names, and the verifier keys its own by the bare name.
// Until types carry their module (M-VERIFY-SYMBOL-IDENTITY, Stage 2) a function
// that needs one of the types below is skipped with the reason.

// z3Sorts are the Z3 types the encoder writes.
var z3Sorts = []string{"Int", "Real", "Bool", "String", "Seq", "Array", "BitVec"}

// refusedTypes maps each type name with no single meaning in a script to the reason.
func refusedTypes(files []*ast.File) map[string]string {
	refused := map[string]string{}
	seen := map[string]string{}
	for _, file := range files {
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			td, ok := decl.(*ast.TypeDecl)
			if !ok {
				continue
			}
			text := typeDefinitionText(td)
			if other, ok := seen[td.Name]; ok && other != text {
				refused[td.Name] = fmt.Sprintf("the type name %s has two different definitions among the loaded modules, and the verifier knows types by bare name", td.Name)
			}
			seen[td.Name] = text
			if slices.Contains(z3Sorts, td.Name) {
				refused[td.Name] = fmt.Sprintf("the type %s has the name of one of the solver's own types", td.Name)
			}
			if _, record := td.Definition.(*ast.RecordType); record && (tupleArity(td.Name) > 0 || td.Name == unitSortName) {
				refused[td.Name] = fmt.Sprintf("the record type %s has the name of the verifier's own type for tuples", td.Name)
			}
			if name := lowerCaseConstructor(td); name != "" {
				refused[td.Name] = fmt.Sprintf("the constructor %s of type %s starts with a lower-case letter and could be taken for a solver operator", name, td.Name)
			}
		}
	}
	return refused
}

// typeDefinitionText is a declaration's definition. Two equal texts can still
// differ through a type they mention; that type is then refused itself.
func typeDefinitionText(td *ast.TypeDecl) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] ", strings.Join(td.TypeParams, ", "))
	switch def := td.Definition.(type) {
	case *ast.AlgebraicType:
		for _, c := range def.Constructors {
			fmt.Fprintf(&b, "| %s(", c.Name)
			for _, f := range c.Fields {
				fmt.Fprintf(&b, "%s: %s, ", f.Name, f.Type)
			}
			b.WriteString(") ")
		}
	case *ast.TypeAlias:
		fmt.Fprintf(&b, "= %s", def.Target)
	case *ast.RecordType:
		b.WriteString(def.String())
	}
	return b.String()
}

func lowerCaseConstructor(td *ast.TypeDecl) string {
	if def, ok := td.Definition.(*ast.AlgebraicType); ok {
		for _, c := range def.Constructors {
			if c.Name != "" && (c.Name[0] < 'A' || c.Name[0] > 'Z') {
				return c.Name
			}
		}
	}
	return ""
}

// refusedNeededType is why the types a function needs cannot share a script, or "".
func refusedNeededType(needed map[string]bool, refused map[string]string, adts map[string][]ADTVariant) string {
	for _, name := range z3Sorts { // read as the solver's own type, so never in needed
		if reason := refused[name]; reason != "" {
			return reason
		}
	}
	owner := map[string]string{}
	for _, name := range sortedKeys(needed) {
		if reason := refused[name]; reason != "" {
			return reason
		}
		for _, v := range adts[name] {
			if other, ok := owner[v.Name]; ok && other != name {
				return fmt.Sprintf("the types %s and %s both have a constructor %s", other, name, v.Name)
			}
			owner[v.Name] = name
		}
	}
	return ""
}

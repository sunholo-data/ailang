package compiler

import (
	"sort"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// tables holds what the compiler knows about the names of a program, or of a
// session so far (session.go).
type tables struct {
	recordTypes     map[string]recordTypeInfo
	adtTypes        map[string]adtTypeInfo
	adtBare         map[string]adtTypeInfo
	adtHasQualified map[string]bool
	funcIdx         map[string]int // canonical function name → image prototype index
}

func newTables() *tables {
	return &tables{
		recordTypes:     map[string]recordTypeInfo{},
		adtTypes:        map[string]adtTypeInfo{},
		adtBare:         map[string]adtTypeInfo{},
		adtHasQualified: map[string]bool{},
		funcIdx:         map[string]int{},
	}
}

// addTypes registers type declarations. ADT tags get source-order ordinals keyed
// by (module, name) so two modules declaring same-named ADTs never overwrite each
// other (#2260). Record types record their alphabetically-sorted field list.
func (in *tables) addTypes(img *bytecode.BytecodeImage, decls []stmt.TypeDecl) {
	aliases := map[string]string{} // alias name → named target type
	for _, td := range decls {
		switch k := td.Kind.(type) {
		case stmt.ADTDecl:
			key := adtKey(td.Module, td.Name)
			info := adtTypeInfo{
				tagOrdinal: make(map[string]int, len(k.Variants)),
				tagFields:  make(map[string]int, len(k.Variants)),
			}
			ctors := make([]string, len(k.Variants))
			for i, v := range k.Variants {
				info.tagOrdinal[v.Tag], info.tagFields[v.Tag], ctors[i] = i, len(v.Fields), v.Tag
			}
			info.typ = bytecode.NewADTType(td.Module, td.Name, ctors...)
			img.Redeclare(info.typ)
			in.adtTypes[key] = info
			if td.Module != "" {
				in.adtHasQualified[td.Name] = true
			}
			if _, exists := in.adtBare[td.Name]; exists {
				in.adtBare[td.Name] = adtTypeInfo{ambiguous: true}
			} else {
				in.adtBare[td.Name] = info
			}
		case stmt.RecordDecl:
			names := make([]string, len(k.Fields))
			for i, f := range k.Fields {
				names[i] = f.Name
			}
			sort.Strings(names)
			registerRecordType(in.recordTypes, td.Name, names)
		case stmt.TypeAliasDecl:
			if nt, ok := k.Target.(stmt.NamedType); ok {
				aliases[td.Name] = nt.Name
			}
		}
	}
	resolveRecordAliases(in.recordTypes, aliases)
}

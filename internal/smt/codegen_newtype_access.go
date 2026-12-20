package smt

import "fmt"

// newtypeAccessorParam names the newtype accessor's parameter; no AILANG
// identifier can contain $.
const newtypeAccessorParam = "$ail_newtype"

// newtypeRecordAccessors returns, for each newtype-record ADT among adtNames
// (one constructor with one field whose sort is a declared record, e.g.
// `type Box = Box({quote: string})`), one accessor per record field that takes
// the newtype:
//
//	(define-fun quote (($ail_newtype Box)) String (quote (Box_0 $ail_newtype)))
//
// The type checker reads `b.quote` on a Box as a projection through the
// constructor (internal/types/field_access_deferred.go), and the runtime
// unwraps the same way. encodeRecordAccess emits `(quote b)` whatever b's
// sort, which Z3 rejected as a sort mismatch when b is a Box (#2743). Z3
// resolves an overloaded name by its argument sorts, so this accessor serves
// the Box case while `(quote r)` on the record keeps the datatype selector.
// Box stays its own sort: nothing here equates it with its record.
//
// Only ADTs declared in this program are passed (a sort declared before has
// its accessors already), and only once the datatypes are emitted.
func newtypeRecordAccessors(adtNames []string, adtTypes map[string][]ADTVariant, ctx *SMTContext) []string {
	var decls []string
	for _, typeName := range adtNames {
		if !ctx.DeclaredTypes[typeName] {
			continue
		}
		variants := adtTypes[typeName]
		if len(variants) != 1 || len(variants[0].Fields) != 1 {
			continue
		}
		field := variants[0].Fields[0]
		rec := activeRecordTypes[field.Sort]
		if rec == nil || !ctx.DeclaredTypes[rec.SortName] {
			continue
		}
		for _, name := range rec.FieldNames {
			// The parameter is not named x: a field called x would be shadowed
			// by it inside the body.
			qName := smtRecordAccessor(name)
			decls = append(decls, fmt.Sprintf("(define-fun %s ((%s %s)) %s (%s (%s %s)))",
				qName, newtypeAccessorParam, typeName, rec.FieldSorts[name], qName, field.Name, newtypeAccessorParam))
		}
	}
	return decls
}

package smt

import (
	"maps"
	"slices"
)

// encodedTable is one of the maps that decide which operations the encoder
// translates.
type encodedTable struct {
	keys    func() []string
	without func(key string, fn func())
}

func tableOf[V any](m map[string]V) encodedTable {
	return encodedTable{
		keys: func() []string { return slices.Sorted(maps.Keys(m)) },
		without: func(key string, fn func()) {
			v, ok := m[key]
			if !ok {
				panic("no such entry: " + key)
			}
			delete(m, key)
			defer func() { m[key] = v }()
			fn()
		},
	}
}

var encodedTables = map[string]encodedTable{
	"op":      tableOf(BuiltinToSMTOp),
	"string":  tableOf(StringBuiltinSpecial),
	"list":    tableOf(ListBuiltinSpecial),
	"reclist": tableOf(RecursiveListBuiltins),
	"numeric": tableOf(NumericBuiltinSpecial),
	"bitwise": tableOf(bitwiseSMTOps),
	"opaque":  tableOf(opaqueBuiltins),
	"hof":     tableOf(knownHOFBuiltins),

	"std/string":       tableOf(StdlibStringToSMT),
	"std/string extra": tableOf(stdlibStringExtra),
	"std/list":         tableOf(StdlibListToSMT),
	"std/list hof":     tableOf(knownHOFStdlib),
	"std/option":       tableOf(StdlibOptionToSMT),
	"std/math":         tableOf(StdlibMathToSMT),
}

// EncodedOperations lists every operation the encoder translates, as "table:name".
func EncodedOperations() []string {
	var out []string
	for name, table := range encodedTables {
		for _, key := range table.keys() {
			out = append(out, name+":"+key)
		}
	}
	slices.Sort(out)
	return out
}

// WithoutEncodedOperation runs fn with one operation removed from its table.
func WithoutEncodedOperation(table, key string, fn func()) { encodedTables[table].without(key, fn) }

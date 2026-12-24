// Package types implements AILANG's type system.
//
// # String() Contract
//
// Type.String() is for DIAGNOSTIC output ONLY. It may truncate on:
//   - Deeply nested types (>100 levels)
//   - Cyclic types (mu-types, recursive ADTs)
//
// No algorithmic logic may depend on String() output.
// For structural operations, use:
//   - types.Equal(a, b) for equality
//   - traverse.CollectFreeVars(t) for variable collection
//   - traverse.Occurs(name, t) for occurs check
//
// For safe stringification that handles cycles, use SafeTypeString().
package types

import (
	"fmt"
	"sort"
	"strings"
)

// Type represents a type in the AILANG type system
type Type interface {
	String() string
	Equals(Type) bool
	Substitute(map[string]Type) Type
}

// Basic types

// TVar represents a type variable
type TVar struct {
	Name string
}

func (t *TVar) String() string {
	return t.Name
}

func (t *TVar) Equals(other Type) bool {
	if o, ok := other.(*TVar); ok {
		return t.Name == o.Name
	}
	return false
}

func (t *TVar) Substitute(subs map[string]Type) Type {
	if sub, ok := subs[t.Name]; ok {
		return sub
	}
	return t
}

// TCon represents a type constructor (int, bool, string, etc.)
//
// Module is the defining module of a nominal type (M-V1-NOMINAL-TYPE-IDENTITY):
// two TCons denote the same type only when Name AND Module agree. It is empty
// only for module-less names (primitives, structural heads); see nominal.go.
// String() renders the bare Name, so display and interface hashes are unchanged.
type TCon struct {
	Name   string
	Module string
}

func (t *TCon) String() string {
	return t.Name
}

func (t *TCon) Equals(other Type) bool {
	if o, ok := other.(*TCon); ok {
		return NominalSame(t, o)
	}
	return false
}

func (t *TCon) Substitute(subs map[string]Type) Type {
	return t
}

// TList represents a list type.
//
// Deprecated: Use TApp("list", T) instead. The [T] syntax in source code
// normalizes to TApp("list", T) during parsing (DX-17 Phase 2).
// TList will be removed in v0.7.0. Use the AsList helper to check if
// a type is a list without depending on the internal representation.
type TList struct {
	Element Type
}

func (t *TList) String() string {
	return fmt.Sprintf("[%s]", t.Element.String())
}

func (t *TList) Equals(other Type) bool {
	if o, ok := other.(*TList); ok {
		return t.Element.Equals(o.Element)
	}
	return false
}

func (t *TList) Substitute(subs map[string]Type) Type {
	return &TList{Element: t.Element.Substitute(subs)}
}

// TArray represents an array type with O(1) indexed access
type TArray struct {
	Element Type
}

func (t *TArray) String() string {
	return fmt.Sprintf("Array[%s]", t.Element.String())
}

func (t *TArray) Equals(other Type) bool {
	if o, ok := other.(*TArray); ok {
		return t.Element.Equals(o.Element)
	}
	return false
}

func (t *TArray) Substitute(subs map[string]Type) Type {
	return &TArray{Element: t.Element.Substitute(subs)}
}

// TMap represents a map type Map[K, V] with O(1) lookup
type TMap struct {
	Key   Type
	Value Type
}

func (t *TMap) String() string {
	return fmt.Sprintf("Map[%s, %s]", t.Key.String(), t.Value.String())
}

func (t *TMap) Equals(other Type) bool {
	if o, ok := other.(*TMap); ok {
		return t.Key.Equals(o.Key) && t.Value.Equals(o.Value)
	}
	return false
}

func (t *TMap) Substitute(subs map[string]Type) Type {
	return &TMap{Key: t.Key.Substitute(subs), Value: t.Value.Substitute(subs)}
}

// TTuple represents a tuple type
type TTuple struct {
	Elements []Type
}

func (t *TTuple) String() string {
	elems := make([]string, len(t.Elements))
	for i, e := range t.Elements {
		elems[i] = e.String()
	}
	return fmt.Sprintf("(%s)", strings.Join(elems, ", "))
}

func (t *TTuple) Equals(other Type) bool {
	if o, ok := other.(*TTuple); ok {
		if len(t.Elements) != len(o.Elements) {
			return false
		}
		for i := range t.Elements {
			if !t.Elements[i].Equals(o.Elements[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func (t *TTuple) Substitute(subs map[string]Type) Type {
	elems := make([]Type, len(t.Elements))
	for i, e := range t.Elements {
		elems[i] = e.Substitute(subs)
	}
	return &TTuple{Elements: elems}
}

// TRecord represents a record type with row polymorphism
type TRecord struct {
	Fields     map[string]Type
	Row        Type   // Row variable for extensibility
	TypeName   string // M-CROSS-MODULE: Nominal type name (e.g., "ArrivalState") when unified with TCon
	TypeModule string // SOUND-1: Defining module of TypeName (e.g., "std/regex", "pkg/a")

	groundMemo uint32 // #1787: cached isGroundType answer; see ground.go
}

func (t *TRecord) String() string {
	return fmt.Sprintf("{ %s }", strings.Join(recordFieldStrings(t.Fields, t.Row, "..."), ", "))
}

// recordFieldStrings renders a record's fields and then its row. A concrete
// row contributes only the labels the fields do not already have, then its
// tail: a closed record literal carries its fields again in a tail-less Row,
// and printing that rendered `{ self: α1, ...{self: α1} }`; an agreeing or
// not-yet-unified duplicate printed the field twice (#2221/#2288 reviews).
func recordFieldStrings(fieldTypes map[string]Type, row Type, tailMark string) []string {
	if r, ok := row.(*Row); ok {
		all := rowSuffixLabels(r, fieldTypes)
		for name, typ := range fieldTypes {
			all[name] = typ
		}
		fields := sortedFieldStrings(all)
		if r.Tail != nil {
			fields = append(fields, tailMark+r.Tail.String())
		}
		return fields
	}
	fields := sortedFieldStrings(fieldTypes)
	if row != nil {
		fields = append(fields, tailMark+row.String())
	}
	return fields
}

// sortedFieldStrings renders record fields as "name: type" in label order.
// Map order is random per iteration, and the rendering feeds the compile-cache
// key (alias bodies are part of the stored interface, which it hashes), so an unsorted print gave a
// module importing a record alias a new key on every run — it was never served
// from cache (v0.45.0 regression, reported by Daneel 2026-09-28).
func sortedFieldStrings(fields map[string]Type) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]string, 0, len(names)+1)
	for _, name := range names {
		out = append(out, fmt.Sprintf("%s: %s", name, fields[name].String()))
	}
	return out
}

func (t *TRecord) Equals(other Type) bool {
	if o, ok := other.(*TRecord); ok {
		if len(t.Fields) != len(o.Fields) {
			return false
		}
		for name, typ := range t.Fields {
			if oTyp, ok := o.Fields[name]; !ok || !typ.Equals(oTyp) {
				return false
			}
		}
		// Check row
		if t.Row == nil && o.Row == nil {
			return true
		}
		if t.Row != nil && o.Row != nil {
			return t.Row.Equals(o.Row)
		}
		return false
	}
	return false
}

func (t *TRecord) Substitute(subs map[string]Type) Type {
	fields := make(map[string]Type)
	for name, typ := range t.Fields {
		fields[name] = typ.Substitute(subs)
	}

	var row Type
	if t.Row != nil {
		row = t.Row.Substitute(subs)
	}

	// M-CROSS-MODULE / SOUND-1: Preserve (TypeModule, TypeName) through substitution
	return &TRecord{Fields: fields, Row: row, TypeName: t.TypeName, TypeModule: t.TypeModule}
}

// TRecordOpen marks an open record for subsumption (field access)
// Example: {x: α | ρ} where we only know field 'x' exists
// This is a compatibility shim for M-R5; will be replaced by TRecord2 in Day 2
type TRecordOpen struct {
	Fields map[string]Type // Known fields (subset)
	Row    Type            // Row variable for unknown fields
}

func (t *TRecordOpen) String() string {
	return fmt.Sprintf("{ %s }", strings.Join(recordFieldStrings(t.Fields, t.Row, "| "), ", "))
}

func (t *TRecordOpen) Equals(other Type) bool {
	if o, ok := other.(*TRecordOpen); ok {
		// Must have same fields
		if len(t.Fields) != len(o.Fields) {
			return false
		}
		for name, typ := range t.Fields {
			if oTyp, ok := o.Fields[name]; !ok || !typ.Equals(oTyp) {
				return false
			}
		}
		// Check row variables
		if t.Row == nil && o.Row == nil {
			return true
		}
		if t.Row != nil && o.Row != nil {
			return t.Row.Equals(o.Row)
		}
		return false
	}
	return false
}

func (t *TRecordOpen) Substitute(subs map[string]Type) Type {
	fields := make(map[string]Type)
	for name, typ := range t.Fields {
		fields[name] = typ.Substitute(subs)
	}

	var row Type
	if t.Row != nil {
		row = t.Row.Substitute(subs)
	}

	// A row bound to fields folds into them (unification_record_rows.go).
	return recordWithRow(fields, row)
}

// TApp represents type application (e.g., Maybe[int])
type TApp struct {
	Constructor Type
	Args        []Type
}

func (t *TApp) String() string {
	args := make([]string, len(t.Args))
	for i, a := range t.Args {
		args[i] = a.String()
	}
	return fmt.Sprintf("%s[%s]", t.Constructor.String(), strings.Join(args, ", "))
}

func (t *TApp) Equals(other Type) bool {
	if o, ok := other.(*TApp); ok {
		if !t.Constructor.Equals(o.Constructor) {
			return false
		}
		if len(t.Args) != len(o.Args) {
			return false
		}
		for i := range t.Args {
			if !t.Args[i].Equals(o.Args[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func (t *TApp) Substitute(subs map[string]Type) Type {
	args := make([]Type, len(t.Args))
	for i, a := range t.Args {
		args[i] = a.Substitute(subs)
	}
	return &TApp{
		Constructor: t.Constructor.Substitute(subs),
		Args:        args,
	}
}

// EffectType represents an effect
type EffectType interface {
	String() string
	Equals(EffectType) bool
}

// SimpleEffect represents a basic effect (IO, FS, Net, etc.)
type SimpleEffect struct {
	Name string
}

func (e *SimpleEffect) String() string {
	return e.Name
}

func (e *SimpleEffect) Equals(other EffectType) bool {
	if o, ok := other.(*SimpleEffect); ok {
		return e.Name == o.Name
	}
	return false
}

// EffectRowOld represents a row of effects (for row polymorphism) - DEPRECATED
type EffectRowOld struct {
	Effects []EffectType
	Row     *EffectVar // Row variable for extensibility
}

func (e *EffectRowOld) String() string {
	effects := make([]string, len(e.Effects))
	for i, eff := range e.Effects {
		effects[i] = eff.String()
	}

	if e.Row != nil {
		effects = append(effects, fmt.Sprintf("...%s", e.Row.String()))
	}

	return fmt.Sprintf("{%s}", strings.Join(effects, ", "))
}

func (e *EffectRowOld) Equals(other EffectType) bool {
	if o, ok := other.(*EffectRowOld); ok {
		if len(e.Effects) != len(o.Effects) {
			return false
		}
		for i := range e.Effects {
			if !e.Effects[i].Equals(o.Effects[i]) {
				return false
			}
		}
		// Check row
		if e.Row == nil && o.Row == nil {
			return true
		}
		if e.Row != nil && o.Row != nil {
			return e.Row.Equals(o.Row)
		}
		return false
	}
	return false
}

// EffectVar represents an effect variable
type EffectVar struct {
	Name string
}

func (e *EffectVar) String() string {
	return e.Name
}

func (e *EffectVar) Equals(other EffectType) bool {
	if o, ok := other.(*EffectVar); ok {
		return e.Name == o.Name
	}
	return false
}

// TypeScheme represents a polymorphic type scheme
type TypeScheme struct {
	TypeVars   []string
	EffectVars []string
	Type       Type
}

func (t *TypeScheme) String() string {
	vars := append(t.TypeVars, t.EffectVars...)
	if len(vars) > 0 {
		return fmt.Sprintf("∀%s. %s", strings.Join(vars, " "), t.Type.String())
	}
	return t.Type.String()
}

// Instantiate creates a fresh instance of the type scheme
func (t *TypeScheme) Instantiate() Type {
	subs := make(map[string]Type)
	for _, v := range t.TypeVars {
		subs[v] = NewTypeVar()
	}
	return t.Type.Substitute(subs)
}

// Common predefined types
var (
	TInt    = &TCon{Name: "int"}
	TFloat  = &TCon{Name: "float"}
	TString = &TCon{Name: "string"}
	TBool   = &TCon{Name: "bool"}
	TUnit   = &TCon{Name: "()"}
	TBytes  = &TCon{Name: "bytes"}
)

// Common effects
var (
	EffectIO    = &SimpleEffect{Name: "IO"}
	EffectFS    = &SimpleEffect{Name: "FS"}
	EffectNet   = &SimpleEffect{Name: "Net"}
	EffectDB    = &SimpleEffect{Name: "DB"}
	EffectRand  = &SimpleEffect{Name: "Rand"}
	EffectClock = &SimpleEffect{Name: "Clock"}
	EffectTrace = &SimpleEffect{Name: "Trace"}
	EffectAsync = &SimpleEffect{Name: "Async"}

	// M-COG-RUNTIME (v0.21.x) — Cognitive OS substrate effects.
	// Labels locked across M-COG-RUNTIME / M-COG-MEMORY / M-COG-MESH; do not rename.
	EffectDOM = &SimpleEffect{Name: "DOM"} // structured browser-DOM patches (scoped regions)
	EffectMsg = &SimpleEffect{Name: "Msg"} // runtime messaging fabric (wraps internal/messaging/)
	EffectCog = &SimpleEffect{Name: "Cog"} // Subscribe drain pump (M-COG-RUNTIME-BROWSER M4)
)

// Type variable generator
var typeVarCounter int

// NewTypeVar creates a fresh type variable
func NewTypeVar() Type {
	typeVarCounter++
	return &TVar{Name: fmt.Sprintf("t%d", typeVarCounter)}
}

// NewEffectVar creates a fresh effect variable
func NewEffectVar() *EffectVar {
	typeVarCounter++
	return &EffectVar{Name: fmt.Sprintf("e%d", typeVarCounter)}
}

// TypeClass represents a type class
type TypeClass struct {
	Name       string
	TypeParam  string
	Superclass string // Optional superclass
	Methods    map[string]*TypeScheme
}

// Instance represents a type class instance
type Instance struct {
	ClassName string
	Type      Type
	Methods   map[string]Type
}

// Constraint represents a type class constraint
type Constraint struct {
	Class string
	Type  Type
	// Literal marks a Num constraint whose variable carries an integer
	// literal, directly or through a callee's literal-carrying variable
	// (#2378): the binding's int body is wrong at float there, so it has a
	// numeric variant over that variable. Exported with the scheme, so an
	// importer knows which of an imported binding's variables have variants.
	Literal bool
}

func (c *Constraint) String() string {
	return fmt.Sprintf("%s[%s]", c.Class, c.Type.String())
}

// Qualified represents a qualified type (type with constraints)
type Qualified struct {
	Constraints []Constraint
	Type        Type
}

func (q *Qualified) String() string {
	if len(q.Constraints) == 0 {
		return q.Type.String()
	}

	constraints := make([]string, len(q.Constraints))
	for i, c := range q.Constraints {
		constraints[i] = c.String()
	}

	return fmt.Sprintf("(%s) => %s", strings.Join(constraints, ", "), q.Type.String())
}

// Result type for type checking
type Result struct {
	Type   Type
	Errors []error
}

// Error types
type TypeError struct {
	Message string
	Pos     string
}

func (e *TypeError) Error() string {
	return fmt.Sprintf("%s: %s", e.Pos, e.Message)
}

// UnificationError represents a unification failure
type UnificationError struct {
	Type1 Type
	Type2 Type
	Pos   string
}

func (e *UnificationError) Error() string {
	return fmt.Sprintf("%s: cannot unify %s with %s", e.Pos, e.Type1, e.Type2)
}

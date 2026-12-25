package stmt

import "fmt"

// ResolvedType is a fully-resolved type with no type variables.
// Type projection is a pure function: same input always produces same output.
// If a type variable is encountered, projection MUST error (no silent defaults).
type ResolvedType interface {
	resolvedType()
	GoString() string // the type spelled as Go would (IR debugging, %#v and lower's tests)
}

// PrimitiveType represents a basic type.
type PrimitiveType struct {
	Kind PrimitiveKind
}

func (PrimitiveType) resolvedType() {}
func (p PrimitiveType) GoString() string {
	switch p.Kind {
	case PrimInt:
		return "int64"
	case PrimFloat:
		return "float64"
	case PrimBool:
		return "bool"
	case PrimString:
		return "string"
	case PrimUnit:
		return "struct{}"
	default:
		return "interface{}"
	}
}

// PrimitiveKind enumerates primitive types.
type PrimitiveKind int

const (
	PrimInt PrimitiveKind = iota
	PrimFloat
	PrimBool
	PrimString
	PrimUnit
)

// NamedType references a user-defined type (ADT or record) by name.
type NamedType struct {
	Name    string // Type name (e.g., "Color", "Position")
	Pointer bool   // Whether to use pointer semantics (true for ADTs)

	// Args are the type arguments of an applied type (`Option[Color]`), known
	// only when projected from an inferred type. The VM/evaluator bridge check
	// reads them; nothing is specialised on them.
	Args []ResolvedType
}

func (NamedType) resolvedType() {}
func (n NamedType) GoString() string {
	if n.Pointer {
		return "*" + n.Name
	}
	return n.Name
}

// StructType is a record type without a name, by the types of its fields. It
// appears only in NamedType.Args; anywhere else such a record is an InterfaceType.
type StructType struct {
	Fields []ResolvedType // in field-name order
}

func (StructType) resolvedType()      {}
func (s StructType) GoString() string { return "struct" }

// SliceKind says which AILANG type a SliceType stands for. The VM does not need
// to know, because its values carry a tag. Code that packs elements does.
type SliceKind uint8

const (
	SliceUnknown SliceKind = iota // built without saying; treat as unusable
	SliceList
	SliceArray
	SliceBytes // Elem says int, but the value is a byte string
)

// SliceType represents a list, an array or bytes.
type SliceType struct {
	Elem ResolvedType
	Of   SliceKind
}

func (SliceType) resolvedType() {}
func (s SliceType) GoString() string {
	return "[]" + s.Elem.GoString()
}

// FuncType represents a function type.
type FuncType struct {
	Params []ResolvedType
	Return ResolvedType
}

func (FuncType) resolvedType() {}
func (f FuncType) GoString() string {
	result := "func("
	for i, p := range f.Params {
		if i > 0 {
			result += ", "
		}
		result += p.GoString()
	}
	result += ") " + f.Return.GoString()
	return result
}

// TupleType represents a tuple (compiled as a struct).
type TupleType struct {
	Elems []ResolvedType
}

func (TupleType) resolvedType() {}
func (t TupleType) GoString() string {
	return fmt.Sprintf("Tuple%d", len(t.Elems))
}

// InterfaceType represents an unresolved or dynamic type (interface{}).
// This should be used sparingly — only at boundaries where type info is lost.
type InterfaceType struct{}

func (InterfaceType) resolvedType() {}
func (InterfaceType) GoString() string {
	return "interface{}"
}

// MapType represents a map[string]interface{} (AILANG's Map type).
type MapType struct{}

func (MapType) resolvedType() {}
func (MapType) GoString() string {
	return "map[string]interface{}"
}

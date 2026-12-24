package bytecode

import "slices"

// ADTType describes one algebraic data type: the module that declares it, its
// name, and its constructors in declaration order. It is immutable and shared
// by every value of the type.
//
// Only a value that leaves the VM needs it (internal/vm/convert.go), and `show`
// and map keys, which need the constructor's name. Dispatch and equality use
// ADTObj.Tag alone, so two descriptions of one type (the image's own and the
// one a Go builtin uses) are interchangeable.
type ADTType struct {
	Module string
	Name   string
	Ctors  []string
	// Handle marks a type whose one constructor holds an integer that names a
	// host resource. Its shape is checked before the host sees it.
	Handle bool
}

// NewADTType returns the description of the type name that module declares.
func NewADTType(module, name string, ctors ...string) *ADTType {
	return &ADTType{Module: module, Name: name, Ctors: ctors, Handle: hostHandles[adtKey{module, name}]}
}

// Ordinal returns the position of a constructor, or false when the type has
// no such constructor.
func (t *ADTType) Ordinal(ctor string) (int, bool) {
	i := slices.Index(t.Ctors, ctor)
	return i, i >= 0
}

type adtKey struct{ module, name string }

var hostHandles = map[adtKey]bool{
	{"std/terminal", "TerminalSession"}: true,
	{"std/process", "ProcessHandle"}:    true,
	{"std/stream", "StreamSource"}:      true,
	{"std/stream", "StreamConn"}:        true,
}

// The standard types whose values Go code builds on the VM. Constructor order
// is the declaration order in std/, which the compiler numbers tags by; a test
// compares the two (internal/vm/std_adt_test.go).
var (
	OptionType   = NewADTType("std/option", "Option", "Some", "None")
	ResultType   = NewADTType("std/result", "Result", "Ok", "Err")
	JSONType     = NewADTType("std/json", "Json", "JNull", "JBool", "JNumber", "JString", "JArray", "JObject", "JInt")
	XMLNodeType  = NewADTType("std/xml", "XmlNode", "Element", "Text", "Comment")
	NodeKindType = NewADTType("std/xml", "NodeKind", "KindElement", "KindText", "KindComment")
)

// StdADTTypes lists the types above. Every other std type is found in the
// embedded library source (internal/vm/std_adt.go).
var StdADTTypes = []*ADTType{OptionType, ResultType, JSONType, XMLNodeType, NodeKindType}

// ADTObj is an instance of an algebraic data type. Tag is the constructor's
// position in its type; it is NOT globally unique. Type disambiguation is the
// compiler's responsibility (§4.3).
//
// The size matters: 40 bytes share an allocation class with 48, so the type
// costs nothing per value, but a seventh word would cost 16 bytes.
type ADTObj struct {
	Tag    int
	Type   *ADTType
	Fields []Value
}

// Ctor returns the constructor's name ("Some", "Circle").
func (a *ADTObj) Ctor() string {
	if a.Type == nil || a.Tag < 0 || a.Tag >= len(a.Type.Ctors) {
		return ""
	}
	return a.Type.Ctors[a.Tag]
}

// NewADT constructs a value of type t with its tag-th constructor.
func NewADT(t *ADTType, tag int, fields ...Value) Value {
	return Value{Tag: TagADT, Obj: &ADTObj{Tag: tag, Type: t, Fields: fields}}
}

// UntypedADT constructs a value whose type is not known, for tests of code that
// does not look at the type. It cannot leave the VM.
func UntypedADT(tag int, ctor string, fields []Value) Value {
	ctors := make([]string, max(tag, 0)+1)
	if tag >= 0 {
		ctors[tag] = ctor
	}
	return NewADT(&ADTType{Ctors: ctors}, tag, fields...)
}

// AsADT returns the underlying ADT object.
func (v Value) AsADT() *ADTObj {
	if v.Tag != TagADT {
		panic("bytecode: AsADT called on " + v.Tag.String())
	}
	return v.Obj.(*ADTObj)
}

package eval

import (
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/pcoll"
)

// Value represents a runtime value in AILANG
type Value interface {
	Type() string
	String() string
}

// IntValue represents an integer value
type IntValue struct {
	Value int
}

func (i *IntValue) Type() string   { return "int" }
func (i *IntValue) String() string { return fmt.Sprintf("%d", i.Value) }

// FloatValue represents a floating-point value
type FloatValue struct {
	Value float64
}

func (f *FloatValue) Type() string { return "float" }
func (f *FloatValue) String() string {
	s := fmt.Sprintf("%g", f.Value)
	// Ensure at least one decimal point for floats (5 -> 5.0)
	if !strings.Contains(s, ".") && !strings.Contains(s, "e") && !strings.Contains(s, "E") {
		s = s + ".0"
	}
	return s
}

// StringValue represents a string value
type StringValue struct {
	Value string
}

func (s *StringValue) Type() string   { return "string" }
func (s *StringValue) String() string { return s.Value }

// BytesValue represents raw binary data (e.g., file content, uploads).
type BytesValue struct {
	Value    []byte
	Filename string // original filename from upload (empty if not from upload)
	MimeType string // detected or declared MIME type (empty if unknown)
}

func (b *BytesValue) Type() string { return "bytes" }
func (b *BytesValue) String() string {
	if b.Filename != "" {
		return fmt.Sprintf("<bytes:%d:%s:%s>", len(b.Value), b.MimeType, b.Filename)
	}
	if len(b.Value) <= 32 {
		return fmt.Sprintf("<bytes:%x>", b.Value)
	}
	return fmt.Sprintf("<bytes:%x...>", b.Value[:32])
}

// BoolValue represents a boolean value
type BoolValue struct {
	Value bool
}

func (b *BoolValue) Type() string { return "bool" }
func (b *BoolValue) String() string {
	if b.Value {
		return "true"
	}
	return "false"
}

// UnitValue represents the unit value ()
type UnitValue struct{}

func (u *UnitValue) Type() string   { return "unit" }
func (u *UnitValue) String() string { return "()" }

// listPrependBuf is a shared backing array that grows backwards toward index 0,
// enabling O(1) amortized persistent Cons without mutating any existing list.
//
// Each ListValue pointing into buf exposes Elements = buf[prepIdx:len(buf):len(buf)]
// (cap == len so appends always reallocate). head tracks the lowest claimed
// index atomically; a Cons on a ListValue claims slot prepIdx-1 via CAS. If the
// CAS succeeds, this branch owns slot prepIdx-1 exclusively; if another branch
// already claimed it (or the buffer is full), Cons allocates a fresh doubled
// buffer and preserves full immutability.
type listPrependBuf struct {
	buf  []Value
	head atomic.Int64
}

// ListValue represents an immutable list of values
type ListValue struct {
	Elements []Value
	prep     *listPrependBuf
	prepIdx  int
}

// Cons returns a new ListValue with head prepended to l in O(1) amortized time.
// Never mutates l or any sibling branch sharing l's backing buffer.
func (l *ListValue) Cons(head Value) *ListValue {
	if l != nil && l.prep != nil && l.prepIdx > 0 {
		nextIdx := l.prepIdx - 1
		if l.prep.head.CompareAndSwap(int64(l.prepIdx), int64(nextIdx)) {
			buf := l.prep.buf
			buf[nextIdx] = head
			return &ListValue{
				Elements: buf[nextIdx:len(buf):len(buf)],
				prep:     l.prep,
				prepIdx:  nextIdx,
			}
		}
	}
	var old []Value
	if l != nil {
		old = l.Elements
	}
	newLen := len(old) + 1
	newCap := newLen * 2
	if newCap < 8 {
		newCap = 8
	}
	buf := make([]Value, newCap)
	start := newCap - newLen
	buf[start] = head
	copy(buf[start+1:], old)
	pb := &listPrependBuf{buf: buf}
	pb.head.Store(int64(start))
	return &ListValue{
		Elements: buf[start:newCap:newCap],
		prep:     pb,
		prepIdx:  start,
	}
}

func (l *ListValue) Type() string { return "list" }
func (l *ListValue) String() string {
	var b strings.Builder
	b.WriteByte('[')
	for i, elem := range l.Elements {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(elem.String())
	}
	b.WriteByte(']')
	return b.String()
}

// ArrayValue represents an array with O(1) indexed access.
//
// It has two backing stores, and exactly one is used (M-NUMERICS-VEC-ARRAY D1):
// an array whose elements are all floats is packed into floats []float64
// (8 bytes per element instead of a boxed *FloatValue each); every other array
// uses elems. The constructors pick the store, and a type-correct program never
// puts a non-float into an Array[float], so the store does not change after
// construction. The fields are private so every consumer goes through the
// accessors below and cannot silently miss the packed store.
type ArrayValue struct {
	elems  []Value
	floats []float64
}

// NewArray takes ownership of elems. A non-empty slice whose elements are all
// *FloatValue is packed.
func NewArray(elems []Value) *ArrayValue {
	if len(elems) == 0 {
		return &ArrayValue{elems: elems}
	}
	floats := make([]float64, len(elems))
	for i, e := range elems {
		f, ok := e.(*FloatValue)
		if !ok {
			return &ArrayValue{elems: elems}
		}
		floats[i] = f.Value
	}
	return &ArrayValue{floats: floats}
}

// NewArrayCopy builds an array from src without taking ownership: an all-float
// src is packed, anything else is copied.
func NewArrayCopy(src []Value) *ArrayValue {
	if a := NewArray(src); a.floats != nil {
		return a
	}
	elems := make([]Value, len(src))
	copy(elems, src)
	return &ArrayValue{elems: elems}
}

// NewFloatArray takes ownership of xs and returns a packed array (an empty xs
// gives the boxed empty array, so both empty arrays look the same).
func NewFloatArray(xs []float64) *ArrayValue {
	if len(xs) == 0 {
		return &ArrayValue{elems: []Value{}}
	}
	return &ArrayValue{floats: xs}
}

// Len returns the number of elements.
func (a *ArrayValue) Len() int {
	if a.floats != nil {
		return len(a.floats)
	}
	return len(a.elems)
}

// Packed reports whether the array uses the unboxed float store.
func (a *ArrayValue) Packed() bool { return a.floats != nil }

// Floats returns the packed store, or (nil, false) for a boxed array. The
// slice is shared and must not be modified.
func (a *ArrayValue) Floats() ([]float64, bool) {
	return a.floats, a.floats != nil
}

// Elements returns the elements as boxed values. For a boxed array this is the
// shared backing slice and must not be modified; for a packed array it is a
// fresh slice.
func (a *ArrayValue) Elements() []Value {
	if a.floats == nil {
		return a.elems
	}
	out := make([]Value, len(a.floats))
	for i, x := range a.floats {
		out[i] = &FloatValue{Value: x}
	}
	return out
}

func (a *ArrayValue) Type() string { return "array" }
func (a *ArrayValue) String() string {
	var b strings.Builder
	b.WriteString("#[")
	for i := 0; i < a.Len(); i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		elem, _ := a.Get(int64(i))
		b.WriteString(elem.String())
	}
	b.WriteByte(']')
	return b.String()
}

// Get returns the element at index i, or (nil, false) if out of bounds.
func (a *ArrayValue) Get(i int64) (Value, bool) {
	if i < 0 || i >= int64(a.Len()) {
		return nil, false
	}
	if a.floats != nil {
		return &FloatValue{Value: a.floats[i]}, true
	}
	return a.elems[i], true
}

// Set returns a new array with the element at index i replaced. An index out
// of bounds returns (nil, false): the caller must report it, never compute on
// the unchanged array (M-NUMERICS D5).
func (a *ArrayValue) Set(i int64, v Value) (*ArrayValue, bool) {
	if i < 0 || i >= int64(a.Len()) {
		return nil, false
	}
	if a.floats != nil {
		if f, ok := v.(*FloatValue); ok {
			floats := make([]float64, len(a.floats))
			copy(floats, a.floats)
			floats[i] = f.Value
			return &ArrayValue{floats: floats}, true
		}
	}
	// Copy-on-write
	newElements := make([]Value, a.Len())
	copy(newElements, a.Elements())
	newElements[i] = v
	return NewArray(newElements), true
}

// MapValue represents an immutable persistent ordered map with O(log n) lookup,
// insert, and remove, and O(n) deterministic sorted iteration (Axiom A1).
// The zero value is a valid empty map.
type MapValue struct {
	tree pcoll.Map[*MapEntry]
}

// MapEntry stores the original key and value for a map entry
type MapEntry struct {
	Key   Value
	Value Value
}

// NewMap returns an empty MapValue.
func NewMap() *MapValue {
	return &MapValue{}
}

// NewMapFromGoMap builds a balanced persistent MapValue from a Go map keyed by
// canonical keys.
func NewMapFromGoMap(entries map[string]*MapEntry) *MapValue {
	return &MapValue{tree: pcoll.FromGoMap(entries)}
}

// NewMapFromEntries builds a MapValue from entries by canonical key, the last of
// each key winning. It reorders entries.
func NewMapFromEntries(entries []pcoll.Entry[*MapEntry]) *MapValue {
	return &MapValue{tree: pcoll.FromEntries(entries)}
}

func (m *MapValue) Type() string { return "map" }

func (m *MapValue) String() string {
	if m.tree.Len() == 0 {
		return "Map{}"
	}
	var b strings.Builder
	b.WriteString("Map{")
	first := true
	m.tree.ForEach(func(_ string, entry *MapEntry) bool {
		if !first {
			b.WriteString(", ")
		}
		first = false
		b.WriteString(entry.Key.String())
		b.WriteString(": ")
		b.WriteString(entry.Value.String())
		return true
	})
	b.WriteByte('}')
	return b.String()
}

// ForEach calls fn for every entry in ascending canonical key order.
// Stops early if fn returns false.
func (m *MapValue) ForEach(fn func(canonKey string, entry *MapEntry) bool) {
	m.tree.ForEach(fn)
}

// GetCanonical looks up an entry by its canonical key string. O(log n).
func (m *MapValue) GetCanonical(canonKey string) (*MapEntry, bool) {
	return m.tree.Get(canonKey)
}

// SortedKeys returns all canonical keys in ascending sorted order. O(n).
func (m *MapValue) SortedKeys() []string {
	return m.tree.Keys()
}

// Lookup returns the value for a key. O(log n). A key that cannot be encoded (a
// function, say) is an error, never a silent miss (CLAUDE.md §2).
func (m *MapValue) Lookup(key Value) (Value, bool, error) {
	k, err := MapKey(key)
	if err != nil {
		return nil, false, err
	}
	entry, ok := m.tree.Get(k)
	if !ok {
		return nil, false, nil
	}
	return entry.Value, true, nil
}

// Insert returns a new map with the key-value pair added/updated. O(log n) persistent.
func (m *MapValue) Insert(key, val Value) (*MapValue, error) {
	k, err := MapKey(key)
	if err != nil {
		return nil, err
	}
	return &MapValue{tree: m.tree.Set(k, &MapEntry{Key: key, Value: val})}, nil
}

// Remove returns a new map without the given key. O(log n) persistent.
func (m *MapValue) Remove(key Value) (*MapValue, error) {
	k, err := MapKey(key)
	if err != nil {
		return nil, err
	}
	next, removed := m.tree.Delete(k)
	if !removed {
		return m, nil // key not present, return unchanged
	}
	return &MapValue{tree: next}, nil
}

// Size returns the number of entries. O(1).
func (m *MapValue) Size() int {
	return m.tree.Len()
}

// TupleValue represents a tuple of values
type TupleValue struct {
	Elements []Value
}

func (t *TupleValue) Type() string { return "tuple" }
func (t *TupleValue) String() string {
	var b strings.Builder
	b.WriteByte('(')
	for i, elem := range t.Elements {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(elem.String())
	}
	b.WriteByte(')')
	return b.String()
}

// RecordValue represents a record (struct) value
type RecordValue struct {
	Fields map[string]Value
}

func (r *RecordValue) Type() string { return "record" }
func (r *RecordValue) String() string {
	// Sort keys for deterministic output (Go map iteration is non-deterministic)
	keys := make([]string, 0, len(r.Fields))
	for k := range r.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(k)
		b.WriteString(": ")
		b.WriteString(r.Fields[k].String())
	}
	b.WriteByte('}')
	return b.String()
}

// ContractSpec represents a requires/ensures contract for a function (M-VERIFY-CONTRACTS)
type ContractSpec struct {
	Kind     string      // "requires" or "ensures"
	Expr     interface{} // The contract expression (ast.Expr or core.CoreExpr)
	Message  string      // Auto-generated message from source (e.g., "limit > 0")
	Location string      // Source location for error messages (e.g., "api.ail:15")
	Function string      // Declaring function, named in violation messages and trace events
}

// FunctionValue represents a function value
type FunctionValue struct {
	Params           []string
	Body             interface{} // Can be ast.Expr, core.CoreExpr, or typedast.TypedNode
	Env              *Environment
	Resolver         GlobalResolver  // M-DX-XPKG-RESOLVE: resolver from defining module (for cross-package calls)
	module           *moduleTypes    // Type info of the defining module, for the function literals in Body
	Typed            bool            // Whether Body is typed
	EffectBudgets    map[string]int  // Budget max limits per effect (from @limit annotation)
	EffectMinBudgets map[string]int  // Budget min limits per effect (from @min annotation, M-DX25 M4)
	EffectRandMode   string          // Declared Rand mode (os/seeded/crypto) from the effect row; "" / "os" = no mode push (M-EFFECT-REPLAY-CONTRACTS)
	EffectClockMode  string          // Declared Clock mode ("pinned") from the effect row; "" = default wall, no push (M-EFFECT-CLOCK-NET-FS-MODES)
	EffectFSMode     string          // Declared FS mode ("fixture") from the effect row; "" = default real, no push (M-EFFECT-CLOCK-NET-FS-MODES)
	EffectNetMode    string          // Declared Net mode ("recorded") from the effect row; "" = default live, no push (M-EFFECT-CLOCK-NET-FS-MODES)
	EffectNetScope   string          // Declared Net scope ("public") from the effect row; "" = bare Net, no push (M-NET-SCOPE-PUBLIC)
	Preconditions    []*ContractSpec // requires blocks (M-VERIFY-CONTRACTS)
	Postconditions   []*ContractSpec // ensures blocks (M-VERIFY-CONTRACTS)

	// IsZeroArgExport marks functions that have a single implicit unit parameter
	// injected by the parser for `export func name() -> T` syntax (M-ZERO-ARG /
	// S-CALL0). External callers (apiserver, WASM ailangCall, bytecode entrypoint)
	// pass zero args; CallFunction injects a UnitValue automatically when this
	// flag is set. See design_docs/planned/v0_22_0/m-zero-arg-invocation-surfaces.md.
	IsZeroArgExport bool
}

func (f *FunctionValue) Type() string   { return "function" }
func (f *FunctionValue) String() string { return "<function>" }

// isZeroArgUnitInjection reports whether the call needs an implicit unit
// argument. Returns true when the caller passed no arguments and the function
// has the parser's zero-arg-export shape (single param named "_") -- see
// internal/parser/parser_func.go for the parser's injection convention. Used by
// CoreEvaluator.CallFunction (M-ZERO-ARG-SURFACES, v0.22.0).
func isZeroArgUnitInjection(fn *FunctionValue, args []Value) bool {
	return len(args) == 0 && len(fn.Params) == 1 && fn.Params[0] == "_"
}

// BuiltinFunction represents a built-in function
type BuiltinFunction struct {
	Name string
	Fn   func(args []Value) (Value, error)

	// Foreign is set on a function of the program that runs on another
	// engine: it is that engine's own value, so that a function which comes
	// back home is unwrapped. nil for a built-in (foreign.go).
	Foreign any
}

func (b *BuiltinFunction) Type() string {
	if b.Foreign != nil {
		return "function"
	}
	return "builtin"
}

func (b *BuiltinFunction) String() string {
	if b.Foreign != nil {
		return "<function>"
	}
	return fmt.Sprintf("<builtin: %s>", b.Name)
}

// ErrorValue represents an error value
type ErrorValue struct {
	Message string
}

func (e *ErrorValue) Type() string   { return "error" }
func (e *ErrorValue) String() string { return fmt.Sprintf("Error: %s", e.Message) }

// TaggedValue represents an ADT constructor at runtime
type TaggedValue struct {
	ModulePath string  // Module where type is defined (e.g., "std/option") - prevents ambiguity
	TypeName   string  // The ADT name (e.g., "Option")
	CtorName   string  // Constructor name (e.g., "Some", "None")
	Fields     []Value // Constructor field values
}

func (t *TaggedValue) Type() string { return t.TypeName }
func (t *TaggedValue) String() string {
	if len(t.Fields) == 0 {
		return t.CtorName
	}
	var b strings.Builder
	b.WriteString(t.CtorName)
	b.WriteByte('(')
	for i, field := range t.Fields {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(field.String())
	}
	b.WriteByte(')')
	return b.String()
}

// ConstructorClosure represents an ADT constructor that takes arguments
// When applied, it creates a TaggedValue with the provided fields.
// This is used in the test harness to inject constructor bindings.
type ConstructorClosure struct {
	TypeName string // The ADT name (e.g., "Option")
	CtorName string // Constructor name (e.g., "Some")
	Arity    int    // Number of fields expected
}

func (c *ConstructorClosure) Type() string { return "constructor" }
func (c *ConstructorClosure) String() string {
	return fmt.Sprintf("<constructor %s/%d>", c.CtorName, c.Arity)
}

// Apply creates a TaggedValue from the provided arguments
func (c *ConstructorClosure) Apply(args []Value) (*TaggedValue, error) {
	if len(args) != c.Arity {
		return nil, fmt.Errorf("constructor %s expects %d arguments, got %d", c.CtorName, c.Arity, len(args))
	}
	return &TaggedValue{
		TypeName: c.TypeName,
		CtorName: c.CtorName,
		Fields:   args,
	}, nil
}

// RefCell allows self/mutual recursion via indirection
// Used in LetRec evaluation for function-first semantics (OCaml/Haskell style)
type RefCell struct {
	Val      Value // The actual value (once initialized)
	Init     bool  // Has the value been set?
	Visiting bool  // Currently being evaluated? (for cycle detection)
}

// IndirectValue defers to the cell at read-time
// Environment bindings point to IndirectValue during LetRec evaluation
type IndirectValue struct {
	Cell *RefCell
}

func (iv *IndirectValue) Type() string { return "indirect" }
func (iv *IndirectValue) String() string {
	if iv.Cell.Init {
		return iv.Cell.Val.String()
	}
	return "<uninitialized>"
}

// Force resolves the indirection, checking for initialization and cycles
func (iv *IndirectValue) Force() (Value, error) {
	if !iv.Cell.Init {
		if iv.Cell.Visiting {
			return nil, fmt.Errorf("RT_REC_001: recursive value used before initialization (non-function RHS). Consider making it a function or introducing laziness")
		}
		return nil, fmt.Errorf("RT_REC_002: uninitialized recursive binding; this indicates an internal ordering bug")
	}
	return iv.Cell.Val, nil
}

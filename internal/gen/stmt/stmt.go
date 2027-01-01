// Package stmt defines the Statement IR — the ONLY representation that code
// generation emitters see. No emitter may import internal/core directly.
//
// Statement IR is target-agnostic: it knows about variable declarations,
// if/switch control flow, function calls, and field access — concepts that
// exist in every target language. It does NOT know about Go's interface{},
// Rust's Box<dyn Any>, or C's void*.
//
// The IR is produced by lowering passes in internal/gen/lower/ that transform
// Core AST + CoreTypeInfo into this representation.
package stmt

// Program represents a complete compilation unit ready for emission.
type Program struct {
	Package   string       // Target package/module name
	TypeDecls []TypeDecl   // ADT and record type declarations
	FuncDecls []FuncDecl   // Function declarations
	Imports   []ImportSpec // Required imports (e.g., "fmt", "strings")
}

// TypeDecl declares a named type.
type TypeDecl struct {
	Module   string // Defining module ("" for single-module / unqualified IR)
	Name     string
	Kind     TypeDeclKind
	Exported bool
}

// TypeDeclKind distinguishes ADTs from records.
type TypeDeclKind interface {
	typeDeclKind()
}

// ADTDecl declares an algebraic data type with variants.
type ADTDecl struct {
	Variants []ADTVariant
	Params   int // number of type parameters
}

func (ADTDecl) typeDeclKind() {}

// ADTVariant is one constructor of an ADT.
type ADTVariant struct {
	Tag    string         // Constructor name (e.g., "Some", "None")
	Fields []ResolvedType // Field types (empty for nullary constructors)

	// Params says which fields are just a type parameter, whose type in Fields
	// is erased: the position of the parameter, or -1. It is nil if none is.
	Params []int
}

// Param is the position of the type parameter that field i is, or -1.
func (v ADTVariant) Param(i int) int {
	if v.Params == nil {
		return -1
	}
	return v.Params[i]
}

// RecordDecl declares a record (struct) type.
type RecordDecl struct {
	Fields []RecordField
}

func (RecordDecl) typeDeclKind() {}

// RecordField is a named field in a record.
type RecordField struct {
	Name string
	Type ResolvedType
}

// TypeAliasDecl declares a type alias.
type TypeAliasDecl struct {
	Target ResolvedType
}

func (TypeAliasDecl) typeDeclKind() {}

// FuncDecl declares a function.
type FuncDecl struct {
	Name       string       // Function name (already namespaced by module)
	Params     []Param      // Parameters
	ReturnType ResolvedType // Return type
	Body       []Stmt       // Function body statements
	Return     Expr         // Final return expression
	Exported   bool         // Whether this function is public
	Module     string       // Source module name
	File       string       // Source file path (for diagnostics; optional)
	Line       int          // Source line of the func declaration (for diagnostics; 0 = unknown)

	// LowerError is non-empty when the lower pass caught a panic or error
	// while lowering this function's body. The bytecode compiler will skip
	// normal compilation of such functions and mark the prototype as
	// EvalOnly with this reason, so the bridge dispatches the call to the
	// evaluator at runtime. Body/Return may be empty or partial in this
	// case — consumers should not traverse them.
	LowerError string

	// Value is true for a top-level value binding (`let base = 40 + 1`),
	// which lowers as a nullary function. A reference to it means its
	// value, not a function: the bytecode compiler calls it (M-VM-COVERAGE
	// G3). Module-level bindings cannot carry effects, so evaluating the
	// initialiser at each reference gives the evaluator's value.
	Value bool

	// StubSignature is true when Params/ReturnType are placeholders, as on
	// a LowerError stub whose real types were never computed. Consumers
	// that reason about the signature must treat it as unknown.
	StubSignature bool

	// Inferred is the function's types.Type, nil if it is not known. The VM
	// checks what Go code passes to the function against it.
	Inferred any

	// FrameMode is the dynamic frame the function's signature declares
	// (@limit/@min budgets, a non-os Rand mode, Net[scope=public]); nil when
	// it declares none. A backend must push it on entry and pop it on every
	// exit — dropping it silently disables the budget or mode (#1545, #2797).
	FrameMode *FrameMode
}

// FrameMode is a function's declared dynamic frame. See FuncDecl.FrameMode.
type FrameMode struct {
	Limits    map[string]int // @limit budgets, by effect
	Mins      map[string]int // @min budgets, by effect
	RandMode  string         // "seeded" or "crypto"; "" = none
	ClockMode string         // "pinned"; "" = none
	FSMode    string         // "fixture"; "" = none
	NetMode   string         // "recorded"; "" = none
	NetScope  string         // "public"; "" = none

	// The contract to check when the function starts and when it returns
	// (lower.AddContracts); empty unless the run asked for it.
	Requires, Ensures []ContractClause
}

// ContractClause is a requires or ensures clause.
type ContractClause struct {
	Check                       string // the function of the same module that computes it
	Function, Message, Location string // what a violation says
}

// Param is a function parameter.
type Param struct {
	Name string
	Type ResolvedType
}

// ImportSpec represents a required import.
type ImportSpec struct {
	Path  string // e.g., "strings", "fmt"
	Alias string // optional alias
}

// --- Statements ---

// Stmt is a statement in a function body.
type Stmt interface {
	stmt()
}

// VarDecl declares a variable with an initial value.
type VarDecl struct {
	Name  string
	Type  ResolvedType // may be nil if type is inferred
	Value Expr
	Line  int // source line (0 = unknown)

	// RecGroup is non-empty when this declaration is one binding of a local
	// `letrec`. It lists every name bound by that letrec, in source order;
	// the group's VarDecls are emitted consecutively. Every member's Value
	// may reference every name in the group, so a consumer must bind the
	// group names BEFORE it resolves any of the values. Resolving a group
	// name inside a value to an outer or top-level binding of the same name
	// is a miscompile (M-VM-COVERAGE G1b).
	RecGroup []string
}

func (VarDecl) stmt() {}

// IfStmt is a conditional branch.
type IfStmt struct {
	Cond Expr
	Then []Stmt
	Else []Stmt // may be empty or contain another IfStmt for else-if chains
	Line int    // source line (0 = unknown)
}

func (IfStmt) stmt() {}

// SwitchStmt dispatches on a value (used for ADT tag matching).
type SwitchStmt struct {
	Scrutinee Expr
	ADTModule string // Defining module of ADTName ("" for unqualified)
	ADTName   string // The ADT type name (e.g., "Color") — helps emitters generate typed constants
	Cases     []SwitchCase
	Default   []Stmt // may be empty; if non-empty, must end in panic or return
	Line      int    // source line (0 = unknown)
}

func (SwitchStmt) stmt() {}

// SwitchCase is one arm of a switch.
type SwitchCase struct {
	Tag      string    // ADT variant tag to match
	Bindings []Binding // Variables bound from the matched variant's fields
	Body     []Stmt
}

// Binding captures a field extraction from an ADT match.
type Binding struct {
	Name       string       // Variable name to bind
	FieldIndex int          // Which field of the variant (0-based)
	Type       ResolvedType // Type of the extracted field
}

// AssignStmt assigns a value to an existing variable.
type AssignStmt struct {
	Name  string
	Value Expr
	Line  int // source line (0 = unknown)
}

func (AssignStmt) stmt() {}

// ReturnStmt returns a value from a function.
type ReturnStmt struct {
	Value Expr
	Line  int // source line (0 = unknown)
}

func (ReturnStmt) stmt() {}

// ExprStmt wraps an expression used as a statement (e.g., function call for side effects).
type ExprStmt struct {
	Value Expr
	Line  int // source line (0 = unknown)
}

func (ExprStmt) stmt() {}

// MatchFail is the trap at the end of a match whose arms are not closed by an
// unguarded catch-all: control reaches it only when no arm matched. It raises
// RT002 (errors.MatchFailureError) and never completes normally — a match
// that fell off its last arm used to yield Unit, which failed later at an
// unrelated site (M-V1-MATCH-EXHAUSTIVENESS M0).
//
// Scrutinee is read for its shape only (constructor tag, list length), never
// its payload. File/Line/Col locate the match; 0 means unknown.
type MatchFail struct {
	Scrutinee Expr
	File      string
	Line      int
	Col       int
}

func (MatchFail) stmt() {}

// --- Expressions ---

// Expr is an expression that produces a value.
type Expr interface {
	expr()
}

// LitInt is an integer literal.
type LitInt struct{ Value int64 }

func (LitInt) expr() {}

// LitFloat is a float literal.
type LitFloat struct{ Value float64 }

func (LitFloat) expr() {}

// LitBool is a boolean literal.
type LitBool struct{ Value bool }

func (LitBool) expr() {}

// LitString is a string literal.
type LitString struct{ Value string }

func (LitString) expr() {}

// LitUnit is the unit value.
type LitUnit struct{}

func (LitUnit) expr() {}

// VarRef references a local variable.
type VarRef struct{ Name string }

func (VarRef) expr() {}

// GlobalRef references a module-qualified function or value.
type GlobalRef struct {
	Module string // Source module
	Name   string // Function/value name
}

func (GlobalRef) expr() {}

// BinOp is a binary operation.
type BinOp struct {
	Op    BinOpKind
	Left  Expr
	Right Expr
	Pos   string // "file:line:col", set for / and % only (RT001 reports it)
}

func (BinOp) expr() {}

// BinOpKind enumerates binary operators.
type BinOpKind int

const (
	OpAdd BinOpKind = iota
	OpSub
	OpMul
	OpDiv
	OpMod
	OpEq
	OpNeq
	OpLt
	OpLte
	OpGt
	OpGte
	OpAnd
	OpOr
	OpConcat // string concatenation
	OpBitAnd
	OpBitXor
	OpBitOr
	OpShl
	OpShr
	OpUshr
)

// UnOp is a unary operation.
type UnOp struct {
	Op      UnOpKind
	Operand Expr
}

func (UnOp) expr() {}

// UnOpKind enumerates unary operators.
type UnOpKind int

const (
	OpNeg UnOpKind = iota
	OpNot
	OpBitNot
)

// Call invokes a function.
type Call struct {
	Func Expr   // The function to call (VarRef, GlobalRef, or Lambda)
	Args []Expr // Arguments

	// Name is what a deep trace calls the function (core.CalleeName). It is empty
	// for a call the lowering made up, which no trace shows.
	Name string
	// Redact names the IFC labels of the values this call passes or returns
	// (core.App.TraceRedact), or is empty. No trace may show a value while such
	// a call runs, so whoever rewrites a call must keep it.
	Redact string
}

func (Call) expr() {}

// FieldAccess accesses a field of a record.
//
// KnownFields, when non-empty, lists the record's full field set (in
// lexicographic order) as inferred by the type checker. The bytecode
// compiler uses this to resolve the GET_FIELD index for anonymous /
// row-polymorphic records that never produced an explicit TypeDecl.
// Added for M-BYTECODE-MULTIMODULE M3.
//
// RecordType, when non-empty, names the receiver's declared record type
// (e.g. "V" for `v: V`), whose sorted field list the compiler takes from
// its TypeDecl table. With neither hint the compiler resolves the field by
// name at runtime — it never guesses a slot from another type that merely
// shares the field name (ailang#1354, #1355).
//
// Ctor, when non-empty, names the constructor whose argument Field ("_0", "_1")
// is. The access is then only reached for a value of that constructor.
type FieldAccess struct {
	Record      Expr
	Field       string
	KnownFields []string
	RecordType  string
	Ctor        string
}

func (FieldAccess) expr() {}

// RecordLit constructs a record value.
type RecordLit struct {
	TypeName string // The record type name
	Fields   []FieldInit
}

func (RecordLit) expr() {}

// FieldInit initializes one field of a record literal.
type FieldInit struct {
	Name  string
	Value Expr
}

// RecordUpdate creates a new record with some fields changed.
//
// KnownFields and RecordType describe the base record's type exactly as
// they do on FieldAccess. With neither, the compiler updates by name at
// runtime instead of guessing the base's shape (ailang#1354, #1355).
type RecordUpdate struct {
	Base        Expr
	Fields      []FieldInit
	KnownFields []string
	RecordType  string
}

func (RecordUpdate) expr() {}

// ListLit constructs a list value.
type ListLit struct {
	ElemType ResolvedType // Element type
	Elems    []Expr
}

func (ListLit) expr() {}

// Cons prepends an element to a list.
type Cons struct {
	Head Expr
	Tail Expr
}

func (Cons) expr() {}

// TupleLit constructs a tuple value.
type TupleLit struct {
	Elems []Expr
}

func (TupleLit) expr() {}

// ArrayLit constructs an array value.
type ArrayLit struct {
	ElemType ResolvedType
	Elems    []Expr
}

func (ArrayLit) expr() {}

// ADTConstructor constructs an ADT variant.
type ADTConstructor struct {
	TypeModule string // Defining module of TypeName ("" for unqualified)
	TypeName   string // The ADT type name (e.g., "Option")
	Tag        string // The variant tag (e.g., "Some")
	Args       []Expr // Constructor arguments
}

func (ADTConstructor) expr() {}

// Lambda is an anonymous function.
type Lambda struct {
	Params    []Param
	Body      []Stmt
	Return    Expr
	FrameMode *FrameMode // as FuncDecl.FrameMode
	Ctor      bool       // a constructor used as a value
	Inferred  any        // as FuncDecl.Inferred
}

func (Lambda) expr() {}

// TypeAssert asserts a value to a specific type (used at interface{} boundaries).
type TypeAssert struct {
	Value Expr
	Type  ResolvedType
}

func (TypeAssert) expr() {}

// IfExpr is a conditional expression (if/then/else that returns a value).
type IfExpr struct {
	Cond Expr
	Then Expr
	Else Expr
}

func (IfExpr) expr() {}

// BuiltinCall calls a builtin/stdlib function by name.
type BuiltinCall struct {
	Name string // Builtin name (e.g., "_str_trim", "_list_map")
	Args []Expr

	Redact string // as Call.Redact
}

func (BuiltinCall) expr() {}

// Names a BuiltinCall uses for the cell of a recursive value that is not a
// function literal (lower/rec_value.go). No program can write them.
const (
	CellNew = "$cell_new" // () -> an empty cell
	CellGet = "$cell_get" // cell -> its value; RT_REC_001 while it is empty
	CellSet = "$cell_set" // cell, value -> value, now in the cell
)

// ADTTagEq reports whether Value — an ADT value — carries the variant Tag.
// It is the expression form of one SwitchStmt case test, emitted by the
// match lowering wherever a constructor pattern sits in a position the
// switch cannot reach (a list element, a cons head, a tuple slot, a nested
// constructor argument, an if-chain arm).
//
// TypeName names the ADT when the lowering knows it; empty defers to the
// backend's deterministic tag→type inference (the same contract as
// SwitchStmt.ADTName). ADT values are not records: a tag check must never
// be spelled as FieldAccess{Field: "Tag"}, which the bytecode compiler can
// only realize as a by-name record lookup that rejects ADT values (#1503).
type ADTTagEq struct {
	Value      Expr
	TypeModule string
	TypeName   string
	Tag        string
}

func (ADTTagEq) expr() {}

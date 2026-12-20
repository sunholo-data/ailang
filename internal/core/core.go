package core

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// Core AST - A-Normal Form with explicit recursion
// All complex expressions are decomposed into let-bindings

// CoreNode is the base for all Core AST nodes
type CoreNode struct {
	NodeID   uint64  // Stable identifier assigned by elaborator
	CoreSpan ast.Pos // Position in Core AST
	OrigSpan ast.Pos // Original surface position for diagnostics
}

// CoreExpr is the base interface for Core expressions
type CoreExpr interface {
	ID() uint64
	Span() ast.Pos         // Core span
	OriginalSpan() ast.Pos // Surface origin
	String() string
	coreExpr()
}

// Expr is a simplified interface for core expressions (used by REPL)
type Expr interface {
	String() string
}

// Ensure CoreNode implements base methods
func (n CoreNode) ID() uint64            { return n.NodeID }
func (n CoreNode) Span() ast.Pos         { return n.CoreSpan }
func (n CoreNode) OriginalSpan() ast.Pos { return n.OrigSpan }

// Atomic expressions (can appear in any position)

// Var represents a variable reference
type Var struct {
	CoreNode
	Name string
}

func (v *Var) coreExpr()      {}
func (v *Var) String() string { return v.Name }

// GlobalRef represents a cross-module reference
type GlobalRef struct {
	Module string // e.g., "math/gcd"
	Name   string // e.g., "gcd"
}

// VarGlobal represents a reference to an imported symbol
type VarGlobal struct {
	CoreNode
	Ref GlobalRef
}

func (v *VarGlobal) coreExpr()      {}
func (v *VarGlobal) String() string { return fmt.Sprintf("%s.%s", v.Ref.Module, v.Ref.Name) }

// Lit represents a literal value
type Lit struct {
	CoreNode
	Kind  LitKind
	Value interface{}
}

type LitKind int

const (
	IntLit LitKind = iota
	FloatLit
	StringLit
	BoolLit
	UnitLit
)

func (l *Lit) coreExpr()      {}
func (l *Lit) String() string { return fmt.Sprintf("%v", l.Value) }

// Lambda represents a function value
type Lambda struct {
	CoreNode
	Params []string
	Body   CoreExpr
}

// Lam is a simplified lambda for REPL (single param)
type Lam struct {
	CoreNode
	Param string
	Body  Expr
}

func (l *Lam) String() string {
	return fmt.Sprintf("λ%s. %s", l.Param, l.Body)
}

func (l *Lambda) coreExpr() {}
func (l *Lambda) String() string {
	return fmt.Sprintf("λ%v. %s", l.Params, l.Body)
}

// Complex expressions (must be let-bound in ANF)

// Let represents a non-recursive let binding
type Let struct {
	CoreNode
	Name  string
	Value CoreExpr // Any expression with atomic operands, including a nested let (#2388); see elaborate.VerifyANF
	Body  CoreExpr
}

func (l *Let) coreExpr() {}
func (l *Let) String() string {
	return fmt.Sprintf("let %s = %s in %s", l.Name, l.Value, l.Body)
}

// LetRec represents mutually recursive bindings
type LetRec struct {
	CoreNode
	Bindings []RecBinding
	Body     CoreExpr
}

type RecBinding struct {
	Name  string
	Value CoreExpr // Usually Lambda for recursion
}

func (l *LetRec) coreExpr() {}
func (l *LetRec) String() string {
	return fmt.Sprintf("let rec %v in %s", l.Bindings, l.Body)
}

// App represents function application (in ANF, args are atomic)
type App struct {
	CoreNode
	Func CoreExpr
	Args []CoreExpr // All must be atomic in ANF
	// TraceRedact names the IFC labels ("secret", "pii,secret") a value
	// entering or leaving this call carries; "" when none. Set by
	// MarkTraceRedactions after the static IFC pass. The evaluator records no
	// trace value for the dynamic extent of a marked call (M-TRACE-LABEL-AWARE).
	TraceRedact string
}

func (a *App) coreExpr() {}
func (a *App) String() string {
	return fmt.Sprintf("%s(%v)", a.Func, a.Args)
}

// If represents conditional (in ANF, condition is atomic)
type If struct {
	CoreNode
	Cond CoreExpr // Must be atomic in ANF
	Then CoreExpr
	Else CoreExpr
	// TestCheck marks an `if` synthesized from a bare non-final expression in a
	// test body (#604/#614), so diagnostics describe it accurately instead of
	// blaming an `if` the user never wrote.
	TestCheck bool
}

func (i *If) coreExpr() {}
func (i *If) String() string {
	return fmt.Sprintf("if %s then %s else %s", i.Cond, i.Then, i.Else)
}

// Match represents pattern matching
type Match struct {
	CoreNode
	Scrutinee  CoreExpr // Must be atomic in ANF
	Arms       []MatchArm
	Exhaustive bool // Set by elaborator/typechecker
}

type MatchArm struct {
	Pattern CorePattern
	Guard   CoreExpr // Optional; any expression with atomic operands, like a body
	Body    CoreExpr
}

func (m *Match) coreExpr() {}
func (m *Match) String() string {
	return fmt.Sprintf("match %s { %v }", m.Scrutinee, m.Arms)
}

// BinOp represents binary operations (in ANF, operands are atomic)
type BinOp struct {
	CoreNode
	Op    string
	Left  CoreExpr // Must be atomic in ANF
	Right CoreExpr // Must be atomic in ANF
}

func (b *BinOp) coreExpr() {}
func (b *BinOp) String() string {
	return fmt.Sprintf("(%s %s %s)", b.Left, b.Op, b.Right)
}

// UnOp represents unary operations (in ANF, operand is atomic)
type UnOp struct {
	CoreNode
	Op      string
	Operand CoreExpr // Must be atomic in ANF
}

func (u *UnOp) coreExpr() {}
func (u *UnOp) String() string {
	return fmt.Sprintf("%s%s", u.Op, u.Operand)
}

// Record represents record construction (fields are atomic in ANF)
type Record struct {
	CoreNode
	Fields map[string]CoreExpr // All values must be atomic
}

func (r *Record) coreExpr() {}
func (r *Record) String() string {
	return fmt.Sprintf("{%v}", r.Fields)
}

// RecordAccess represents field access (record is atomic in ANF)
type RecordAccess struct {
	CoreNode
	Record CoreExpr // Must be atomic in ANF
	Field  string
}

func (r *RecordAccess) coreExpr() {}
func (r *RecordAccess) String() string {
	return fmt.Sprintf("%s.%s", r.Record, r.Field)
}

// RecordUpdate represents functional record update: {base | field: value}
// Base is atomic, Updates contains atomic values for fields to update
type RecordUpdate struct {
	CoreNode
	Base    CoreExpr            // Must be atomic in ANF
	Updates map[string]CoreExpr // All values must be atomic
}

func (r *RecordUpdate) coreExpr() {}
func (r *RecordUpdate) String() string {
	updates := []string{}
	for k, v := range r.Updates {
		updates = append(updates, fmt.Sprintf("%s: %s", k, v))
	}
	return fmt.Sprintf("{%s | %s}", r.Base, strings.Join(updates, ", "))
}

// List represents list construction (elements are atomic in ANF)
type List struct {
	CoreNode
	Elements []CoreExpr // All must be atomic in ANF
}

func (l *List) coreExpr() {}
func (l *List) String() string {
	return fmt.Sprintf("[%v]", l.Elements)
}

// Array represents array construction with O(1) indexed access
type Array struct {
	CoreNode
	Elements []CoreExpr // All must be atomic in ANF
}

func (a *Array) coreExpr() {}
func (a *Array) String() string {
	return fmt.Sprintf("#[%v]", a.Elements)
}

// Tuple represents tuple construction (elements are atomic in ANF)
type Tuple struct {
	CoreNode
	Elements []CoreExpr // All must be atomic in ANF
}

func (t *Tuple) coreExpr() {}
func (t *Tuple) String() string {
	parts := make([]string, len(t.Elements))
	for i, elem := range t.Elements {
		parts[i] = elem.String()
	}
	return fmt.Sprintf("(%s)", strings.Join(parts, ", "))
}

// Intrinsic operations (replaces BinOp/UnOp after lowering)

// IntrinsicOp represents built-in operations
type IntrinsicOp int

const (
	OpAdd IntrinsicOp = iota
	OpSub
	OpMul
	OpDiv
	OpMod
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpConcat // for ++ string concatenation
	OpAnd    // for && boolean and
	OpOr     // for || boolean or
	OpNot    // for unary not
	OpNeg    // for unary negation

	// Bitwise operators
	OpBitwiseAnd // for & bitwise AND
	OpBitwiseXor // for ^ bitwise XOR
	OpBitwiseNot // for ~ bitwise NOT (unary)
	OpShiftLeft  // for << left shift
	OpShiftRight // for >> right shift
)

// Intrinsic represents a built-in operation that will be lowered
type Intrinsic struct {
	CoreNode
	Op   IntrinsicOp
	Args []CoreExpr // [left, right] for binary, [operand] for unary
}

func (i *Intrinsic) coreExpr() {}
func (i *Intrinsic) String() string {
	opStr := map[IntrinsicOp]string{
		OpAdd: "+", OpSub: "-", OpMul: "*", OpDiv: "/", OpMod: "%",
		OpEq: "==", OpNe: "!=", OpLt: "<", OpLe: "<=", OpGt: ">", OpGe: ">=",
		OpConcat: "++", OpAnd: "&&", OpOr: "||", OpNot: "not", OpNeg: "-",
		OpBitwiseAnd: "&", OpBitwiseXor: "^", OpBitwiseNot: "~",
		OpShiftLeft: "<<", OpShiftRight: ">>",
	}
	if len(i.Args) == 1 {
		return fmt.Sprintf("%s%s", opStr[i.Op], i.Args[0])
	}
	return fmt.Sprintf("(%s %s %s)", i.Args[0], opStr[i.Op], i.Args[1])
}

// Patterns for matching

type CorePattern interface {
	patternNode()
	String() string
}

type VarPattern struct {
	Name string
}

func (v *VarPattern) patternNode()   {}
func (v *VarPattern) String() string { return v.Name }

type LitPattern struct {
	Value interface{}
}

func (l *LitPattern) patternNode()   {}
func (l *LitPattern) String() string { return fmt.Sprintf("%v", l.Value) }

type ConstructorPattern struct {
	Name string // canonical constructor name (an import alias is resolved away)
	Args []CorePattern
	// TypeName is the ADT the elaborator resolved Name to in this module's
	// scope ("" = not in scope; matched by name, #323). It lets the
	// typechecker tell apart same-named constructors of different ADTs, e.g.
	// `import M (Arrived as TripArrived)` next to a local Arrived (#1478).
	TypeName string
	// TypeModule is the defining module of TypeName (M-V1-NOMINAL-TYPE-IDENTITY):
	// the pattern's ADT is the nominal type (TypeModule, TypeName).
	TypeModule string
	// Pos is the pattern's source position, for diagnostics only (the
	// typechecker's TC_AMBIGUOUS_CTOR_001 points at the pattern).
	Pos ast.Pos
}

func (c *ConstructorPattern) patternNode() {}
func (c *ConstructorPattern) String() string {
	return fmt.Sprintf("%s(%v)", c.Name, c.Args)
}

type ListPattern struct {
	Elements []CorePattern
	Tail     *CorePattern // For ... patterns
}

func (l *ListPattern) patternNode() {}
func (l *ListPattern) String() string {
	return fmt.Sprintf("[%v]", l.Elements)
}

type RecordPattern struct {
	Fields map[string]CorePattern
	// Rest is true when the source pattern used the open form `{field, ...}`,
	// signalling that the matched record may carry additional (unlisted) fields.
	// When false, the pattern is closed `{field}` and the scrutinee must have
	// EXACTLY the listed fields. This flag is honored by the type checker
	// (checkPattern) to keep lambda parameters open when the user wrote `...`.
	Rest bool
}

func (r *RecordPattern) patternNode() {}
func (r *RecordPattern) String() string {
	if r.Rest {
		return fmt.Sprintf("{%v, ...}", r.Fields)
	}
	return fmt.Sprintf("{%v}", r.Fields)
}

type WildcardPattern struct{}

func (w *WildcardPattern) patternNode()   {}
func (w *WildcardPattern) String() string { return "_" }

type TuplePattern struct {
	Elements []CorePattern
}

func (t *TuplePattern) patternNode() {}
func (t *TuplePattern) String() string {
	parts := make([]string, len(t.Elements))
	for i, elem := range t.Elements {
		parts[i] = elem.String()
	}
	return fmt.Sprintf("(%s)", strings.Join(parts, ", "))
}

// ProgramFlags tracks compilation state
type ProgramFlags struct {
	Lowered bool // Set after OpLowering pass
	Linked  bool // Set after linking
	// LocalsUnique is set by UniqueProgramLocals. Passes that work on the
	// type-checked names (numeric variants, #2378) must run before it.
	LocalsUnique bool
}

// Program represents a Core program
type Program struct {
	Decls []CoreExpr           // Top-level declarations
	Meta  map[string]*DeclMeta // Metadata for top-level declarations
	Flags ProgramFlags         // Compilation state flags
	// NumVariantMissing: an exported binding's numeric variant this module
	// could not compile, by name, and why (#2378, pipeline/numeric_variants.go),
	// so an importer that needs it can name the actual cause.
	NumVariantMissing map[string]string
	// InlineRowVariants maps an inline test name ("<func>_test_<n>") to the
	// numeric variant ("<func>$numF", etc.) that row instantiates (#2392), so
	// `ailang test` calls the variant whose body matches the row's types.
	InlineRowVariants map[string]string
}

// DeclMeta contains metadata for top-level declarations
type DeclMeta struct {
	Name        string
	IsExport    bool
	IsPure      bool
	SID         string      // Source ID for tracing
	Contracts   []*Contract // M-VERIFY: Contract clauses (requires/ensures)
	VerifyDepth int         // Per-function SMT verify depth override (0 = use global default)
	// VariantOf names the binding this one is a numeric variant of (#2378,
	// pipeline/numeric_variants.go): the same declaration compiled with some
	// of its Num type variables at float. Its contracts are that binding's, so
	// a verifier counts and proves them once, on the binding itself.
	VariantOf string

	// ShowResidue lists the `show` calls ShowNormalizer deliberately left in
	// this function because the argument type has no encodable equivalent
	// (M-SMT-INTERP-SHOW M3).
	//
	// It exists because the SMT layer cannot derive this itself: encodable.go
	// has no CoreTypeInfo and no source provenance, so without a note it can
	// only say "unencodable builtin: show" — which sends readers hunting a
	// `show` call that, for an interpolation, does not appear in the source.
	// The pass DOES know the type, by construction, so it records it here and
	// the diagnostic reports a measured fact rather than a guess.
	ShowResidue []ShowResidueNote
}

// ShowResidueNote records one `show` application left unrewritten, and why.
//
// It carries the argument TYPE only. It deliberately does NOT claim where the
// call came from: the same Core shape is produced both by a `"${x}"` hole and
// by an explicit user `show(x)` call, and nothing in Core distinguishes them.
// Claiming an origin would misdiagnose the explicit case.
type ShowResidueNote struct {
	// ArgType is the argument's type as resolved from CoreTypeInfo, e.g. "float".
	ArgType string
}

// ContractKind distinguishes between requires and ensures contracts.
// M-VERIFY: This mirrors ast.ContractKind but lives in core for codegen.
type ContractKind int

const (
	RequiresKind  ContractKind = iota // Precondition - checked at function entry
	EnsuresKind                       // Postcondition - checked before return
	InvariantKind                     // Type/module invariant
)

// String returns the string representation of ContractKind
func (k ContractKind) String() string {
	switch k {
	case RequiresKind:
		return "requires"
	case EnsuresKind:
		return "ensures"
	case InvariantKind:
		return "invariant"
	default:
		return "unknown"
	}
}

// Contract represents a single contract clause (requires/ensures).
// M-VERIFY: Contracts are predicates that get compiled to runtime checks.
type Contract struct {
	Kind     ContractKind // requires, ensures, or invariant
	Expr     CoreExpr     // The predicate expression (elaborated to Core)
	Message  string       // User-provided or auto-generated message
	Location string       // Source location "file.ail:42"
}

// Dictionary-passing nodes for type class resolution

// DictAbs represents dictionary abstraction at binders
// Used for polymorphic functions with type class constraints
type DictAbs struct {
	CoreNode
	Params []DictParam // Dictionary parameters in canonical order
	Body   CoreExpr    // Body with dictionaries available
}

func (d *DictAbs) coreExpr() {}
func (d *DictAbs) String() string {
	params := ""
	for i, p := range d.Params {
		if i > 0 {
			params += ", "
		}
		params += fmt.Sprintf("%s: %s[%s]", p.Name, p.ClassName, p.Type)
	}
	return fmt.Sprintf("DictAbs([%s], %s)", params, d.Body)
}

// DictApp represents dictionary application at use sites
// All method calls through type classes become DictApp nodes
type DictApp struct {
	CoreNode
	Dict   CoreExpr   // Dictionary reference (must be a Var in ANF)
	Method string     // Method name: "add", "eq", "lt", etc.
	Args   []CoreExpr // Method arguments
}

func (d *DictApp) coreExpr() {}
func (d *DictApp) String() string {
	args := ""
	for i, a := range d.Args {
		if i > 0 {
			args += ", "
		}
		args += a.String()
	}
	return fmt.Sprintf("DictApp(%s.%s, [%s])", d.Dict, d.Method, args)
}

// DictRef represents a reference to a built-in dictionary
type DictRef struct {
	CoreNode
	ClassName string // e.g., "Num", "Ord"
	TypeName  string // Normalized type: "Int", "Float", etc.
}

func (d *DictRef) coreExpr() {}
func (d *DictRef) String() string {
	return fmt.Sprintf("dict_%s_%s", d.ClassName, d.TypeName)
}

// DictParam represents a dictionary parameter in DictAbs
type DictParam struct {
	Name      string // e.g., "dict_Num_α"
	ClassName string // e.g., "Num"
	Type      string // String representation of type
}

// DictValue represents a runtime dictionary for type class methods
type DictValue struct {
	TypeClass string                 // Type class name (e.g., "Num", "Eq")
	Type      string                 // Type the instance is for (e.g., "Int", "Float")
	Methods   map[string]interface{} // Method implementations
	Provides  []string               // Other instances this provides (e.g., Ord provides Eq)
}

// Forall represents a bounded universal quantifier in the Core IR.
// Encodes to (forall ((Var Int)) (=> (and (>= Var Lo) (< Var Hi)) Body)) in SMT-LIB.
// Only integer quantifiers are supported.
type Forall struct {
	CoreNode
	Var  string   // Bound variable
	Lo   CoreExpr // Lower bound (inclusive)
	Hi   CoreExpr // Upper bound (exclusive)
	Body CoreExpr // Quantified body (boolean predicate)
}

func (f *Forall) coreExpr() {}
func (f *Forall) String() string {
	return fmt.Sprintf("(forall %s: %s..%s => %s)", f.Var, f.Lo, f.Hi, f.Body)
}

// Helper to check if expression is atomic (for ANF verification)
func IsAtomic(expr CoreExpr) bool {
	switch expr.(type) {
	case *Var, *Lit, *Lambda, *DictRef, *VarGlobal:
		return true
	default:
		return false
	}
}

// Pretty provides a basic string representation of Core programs
// This is a stub implementation for testing purposes
func Pretty(prog *Program) string {
	var parts []string
	for i, decl := range prog.Decls {
		parts = append(parts, fmt.Sprintf("decl_%d: %s", i, decl.String()))
	}
	return fmt.Sprintf("Program(\n  %s\n)", strings.Join(parts, "\n  "))
}

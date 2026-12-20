package ast

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Expression nodes

// Identifier represents a variable or function name.
//
// Usage example:
//
//	ident := &ast.Identifier{
//	    Name: "factorial",
//	    Pos:  p.curToken.Pos,
//	}
//
// Common pattern in parser:
//
//	if p.curTokenIs(lexer.IDENT) {
//	    return &ast.Identifier{Name: p.curToken.Literal, Pos: p.curToken.Pos}
//	}
//
// Type assertions:
//
//	ident, ok := expr.(*ast.Identifier)
//	if ok {
//	    fmt.Println("Variable name:", ident.Name)
//	}
type Identifier struct {
	Name string
	Pos  Pos

	// ResolveAsBuiltin marks an identifier a DESUGAR synthesized to reach a
	// $builtin function, rather than one the user wrote. The elaborator
	// resolves it straight to $builtin.<Name>, bypassing normal name
	// resolution, so no binding a user can introduce is able to capture it.
	//
	// It exists because the interpolation desugar inserts calls the source
	// does not contain (parser_literals.go): a `show` around each hole and the
	// `concat_String` joins between parts. Ordinary resolution
	// consults globalEnv and then local bindings, so the moment a module's own
	// top-level definitions are allowed to win over builtins — the natural fix
	// for the `export func show` shadowing bug — a user's `show` would take
	// over every "${x}" hole in the program, silently.
	//
	// Only meaningful in expression position; Identifier is also a pattern
	// node, where this field is ignored.
	ResolveAsBuiltin bool
}

func (i *Identifier) String() string { return i.Name }
func (i *Identifier) Position() Pos  { return i.Pos }
func (i *Identifier) exprNode()      {}
func (i *Identifier) patternNode()   {}

// Hole represents a typed hole expression (`_?` or `?name`) used for
// type-directed synthesis: unifies with any expected type and reports TC_HOLE
// with the resolved expected type and in-scope bindings (M-AI-PREFERRED-LANGUAGE M3).
type Hole struct {
	Name string // "" for anonymous `_?`, or identifier for `?name`
	Pos  Pos
}

func (h *Hole) String() string {
	if h.Name == "" {
		return "_?"
	}
	return "?" + h.Name
}
func (h *Hole) Position() Pos { return h.Pos }
func (h *Hole) exprNode()     {}

// Literal represents a literal value.
//
// ⚠️ CRITICAL GOTCHA: Lexer returns int64 for integers, NOT int!
//
// Usage example:
//
//	lit := &ast.Literal{
//	    Kind:  ast.IntLit,
//	    Value: int64(42),  // ⚠️ Must be int64, not int!
//	    Pos:   p.curToken.Pos,
//	}
//
// Type assertions (CORRECT):
//
//	lit := expr.(*ast.Literal)
//	if lit.Kind == ast.IntLit {
//	    val := lit.Value.(int64)  // ✅ CORRECT - int64
//	    fmt.Println("Integer:", val)
//	}
//
// Type assertions (WRONG):
//
//	val := lit.Value.(int)  // ❌ WRONG - will panic! Lexer returns int64
//
// Common parser pattern:
//
//	case lexer.INT:
//	    val, _ := strconv.ParseInt(p.curToken.Literal, 10, 64)
//	    return &ast.Literal{Kind: ast.IntLit, Value: val, Pos: p.curToken.Pos}
type Literal struct {
	Kind  LiteralKind
	Value interface{}
	Pos   Pos
}

type LiteralKind int

const (
	IntLit LiteralKind = iota
	FloatLit
	StringLit
	BoolLit
	UnitLit
)

func (l *Literal) String() string {
	if l.Kind == StringLit {
		if s, ok := l.Value.(string); ok {
			escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
			return `"` + escaped + `"`
		}
	}
	if l.Kind == FloatLit {
		if f, ok := l.Value.(float64); ok {
			return FormatFloat(f)
		}
	}
	return fmt.Sprintf("%v", l.Value)
}

// FormatFloat is the one canonical AILANG spelling of a float64: it re-parses
// to the same value AND as a float, never an int literal. Whole numbers keep a
// decimal point ("4.0", not "4" — #1448). Non-finite values have no literal
// form, so they print as the float expression that produces them. The source
// formatter (internal/format) delegates here.
func FormatFloat(v float64) string {
	switch {
	case math.IsNaN(v):
		return "(0.0 / 0.0)"
	case math.IsInf(v, 1):
		return "(1.0 / 0.0)"
	case math.IsInf(v, -1):
		return "(-1.0 / 0.0)"
	}
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

func (l *Literal) Position() Pos { return l.Pos }
func (l *Literal) exprNode()     {}
func (l *Literal) patternNode()  {}

// BinaryOp represents a binary operation
type BinaryOp struct {
	Left  Expr
	Op    string
	Right Expr
	Pos   Pos
}

func (b *BinaryOp) String() string {
	return fmt.Sprintf("(%s %s %s)", b.Left, b.Op, b.Right)
}
func (b *BinaryOp) Position() Pos { return b.Pos }
func (b *BinaryOp) exprNode()     {}

// UnaryOp represents a unary operation
type UnaryOp struct {
	Op   string
	Expr Expr
	Pos  Pos
}

func (u *UnaryOp) String() string {
	return fmt.Sprintf("(%s %s)", u.Op, u.Expr)
}
func (u *UnaryOp) Position() Pos { return u.Pos }
func (u *UnaryOp) exprNode()     {}

// Lambda represents a lambda expression.
//
// Usage example:
//
//	lambda := &ast.Lambda{
//	    Params: []*ast.Param{
//	        {Name: "x", Type: nil, Pos: pos1},
//	        {Name: "y", Type: nil, Pos: pos2},
//	    },
//	    Body:    bodyExpr,
//	    Effects: []EffectAnnotation{{Name: "IO"}},
//	    Pos:     p.curToken.Pos,
//	}
//
// Common parser pattern:
//
//	// Parse: \x y. x + y
//	p.nextToken() // skip \
//	params := p.parseParams()
//	p.expectToken(lexer.DOT)
//	body := p.parseExpression(LOWEST)
//	return &ast.Lambda{Params: params, Body: body, Pos: startPos}
type Lambda struct {
	Params  []*Param
	Body    Expr
	Effects []EffectAnnotation // Effect annotations with optional budgets
	Pos     Pos
}

type Param struct {
	Name    string
	Pattern Pattern // Optional irrefutable destructuring pattern (e.g. \(a, b). body); nil for plain identifier params
	Type    Type
	Pos     Pos
}

func (l *Lambda) String() string {
	params := []string{}
	for _, p := range l.Params {
		if p.Pattern != nil {
			params = append(params, p.Pattern.String())
		} else {
			params = append(params, p.Name)
		}
	}
	return fmt.Sprintf("\\%s. %s", strings.Join(params, " "), l.Body)
}
func (l *Lambda) Position() Pos { return l.Pos }
func (l *Lambda) exprNode()     {}

// FuncLit represents an anonymous function literal (func expression)
// Syntax: func(x: int, y: int) -> int { x + y }
// This desugars to Lambda in the elaboration phase
type FuncLit struct {
	Params     []*Param
	ReturnType Type               // Optional return type annotation
	Effects    []EffectAnnotation // Effect annotations with optional budgets
	Body       Expr
	Pos        Pos
}

func (f *FuncLit) String() string {
	params := []string{}
	for _, p := range f.Params {
		if p.Type != nil {
			params = append(params, fmt.Sprintf("%s: %s", p.Name, p.Type))
		} else {
			params = append(params, p.Name)
		}
	}
	retType := ""
	if f.ReturnType != nil {
		retType = fmt.Sprintf(" -> %s", f.ReturnType)
	}
	effects := FormatEffects(f.Effects)
	if effects != "" {
		effects = " " + effects
	}
	return fmt.Sprintf("func(%s)%s%s { %s }", strings.Join(params, ", "), retType, effects, f.Body)
}
func (f *FuncLit) Position() Pos { return f.Pos }
func (f *FuncLit) exprNode()     {}

// FuncCall represents a function application.
//
// Usage example:
//
//	call := &ast.FuncCall{
//	    Func: &ast.Identifier{Name: "factorial", Pos: pos},
//	    Args: []ast.Expr{
//	        &ast.Literal{Kind: ast.IntLit, Value: int64(5), Pos: pos},
//	    },
//	    Pos: p.curToken.Pos,
//	}
//
// Common parser pattern:
//
//	// Parse: factorial(5)
//	func := p.parseExpression(CALL) // parses "factorial"
//	p.nextToken() // move to LPAREN
//	args := p.parseCallArguments() // parses "(5)"
//	return &ast.FuncCall{Func: func, Args: args, Pos: startPos}
type FuncCall struct {
	Func Expr
	Args []Expr
	Pos  Pos
}

func (f *FuncCall) String() string {
	args := []string{}
	for _, a := range f.Args {
		args = append(args, a.String())
	}
	return fmt.Sprintf("(%s %s)", f.Func, strings.Join(args, " "))
}
func (f *FuncCall) Position() Pos { return f.Pos }
func (f *FuncCall) exprNode()     {}

// Let represents a let binding
type Let struct {
	Name   string
	Type   Type // Optional type annotation
	Value  Expr
	Body   Expr
	IsTry  bool // True for `let x = expr?` Result/Option propagation (M-AI-GO-TO-LANGUAGE M2)
	TryPos Pos  // Position of trailing `?` token when IsTry is true
	Pos    Pos
}

func (l *Let) String() string {
	trySuffix := ""
	if l.IsTry {
		trySuffix = "?"
	}
	return fmt.Sprintf("(let %s = %s%s in %s)", l.Name, l.Value, trySuffix, l.Body)
}
func (l *Let) Position() Pos { return l.Pos }
func (l *Let) exprNode()     {}

// LetPattern represents a destructuring let binding (M-SYNTAX-ERGONOMICS-V1 E1).
// Syntax: let (a, b) = expr[?] [in body]
// Elaborates to a single-arm core.Match on the irrefutable tuple/record pattern.
type LetPattern struct {
	Pattern Pattern
	Type    Type // Optional type annotation
	Value   Expr
	Body    Expr
	IsTry   bool // True for `let (a, b) = expr?` Result/Option propagation
	TryPos  Pos  // Position of trailing `?` token when IsTry is true
	Pos     Pos
}

func (l *LetPattern) String() string {
	trySuffix := ""
	if l.IsTry {
		trySuffix = "?"
	}
	return fmt.Sprintf("(let %s = %s%s in %s)", l.Pattern, l.Value, trySuffix, l.Body)
}
func (l *LetPattern) Position() Pos { return l.Pos }
func (l *LetPattern) exprNode()     {}

// LetRec represents a recursive let binding
// Syntax: letrec name = value in body
// The name is in scope in the value expression (for recursion)
type LetRec struct {
	Name  string
	Type  Type // Optional type annotation
	Value Expr
	Body  Expr
	Pos   Pos
}

func (l *LetRec) String() string {
	return fmt.Sprintf("(letrec %s = %s in %s)", l.Name, l.Value, l.Body)
}
func (l *LetRec) Position() Pos { return l.Pos }
func (l *LetRec) exprNode()     {}

// Block represents a sequence of expressions separated by semicolons
// The last expression is the return value, others are evaluated for effects
type Block struct {
	Exprs []Expr
	Pos   Pos
}

func (b *Block) String() string {
	var parts []string
	for _, expr := range b.Exprs {
		parts = append(parts, expr.String())
	}
	return fmt.Sprintf("{ %s }", strings.Join(parts, "; "))
}
func (b *Block) Position() Pos { return b.Pos }
func (b *Block) exprNode()     {}

// If represents a conditional expression
type If struct {
	Condition Expr
	Then      Expr
	Else      Expr
	Pos       Pos
	// TestCheck marks an `if` synthesized by test-body folding (#604/#614) for a
	// bare non-final expression (not a user `if` or `assert`), so diagnostics
	// name it as a discarded expression instead of blaming an `if`.
	TestCheck bool
}

func (i *If) String() string {
	return fmt.Sprintf("(if %s then %s else %s)", i.Condition, i.Then, i.Else)
}
func (i *If) Position() Pos { return i.Pos }
func (i *If) exprNode()     {}

// Match represents pattern matching
type Match struct {
	Expr  Expr
	Cases []*Case
	Pos   Pos
}

type Case struct {
	Pattern Pattern
	Guard   Expr // Optional guard clause
	Body    Expr
	Pos     Pos
}

func (m *Match) String() string {
	cases := []string{}
	for _, c := range m.Cases {
		cases = append(cases, fmt.Sprintf("%s => %s", c.Pattern, c.Body))
	}
	return fmt.Sprintf("(match %s { %s })", m.Expr, strings.Join(cases, " | "))
}
func (m *Match) Position() Pos { return m.Pos }
func (m *Match) exprNode()     {}

// List represents a list literal.
//
// Usage example:
//
//	list := &ast.List{
//	    Elements: []ast.Expr{
//	        &ast.Literal{Kind: ast.IntLit, Value: int64(1), Pos: pos},
//	        &ast.Literal{Kind: ast.IntLit, Value: int64(2), Pos: pos},
//	        &ast.Literal{Kind: ast.IntLit, Value: int64(3), Pos: pos},
//	    },
//	    Pos: p.curToken.Pos,
//	}
//
// Common parser pattern:
//
//	// Parse: [1, 2, 3]
//	p.nextToken() // skip [
//	elements := []ast.Expr{}
//	for !p.curTokenIs(lexer.RBRACKET) {
//	    elements = append(elements, p.parseExpression(LOWEST))
//	    if p.peekTokenIs(lexer.COMMA) {
//	        p.nextToken() // move to comma
//	        p.nextToken() // move past comma
//	    }
//	}
//	p.nextToken() // skip ]
//	return &ast.List{Elements: elements, Pos: startPos}
type List struct {
	Elements []Expr
	Pos      Pos
}

func (l *List) String() string {
	elems := []string{}
	for _, e := range l.Elements {
		elems = append(elems, e.String())
	}
	return fmt.Sprintf("[%s]", strings.Join(elems, ", "))
}
func (l *List) Position() Pos { return l.Pos }
func (l *List) exprNode()     {}

// Array represents an array literal #[1, 2, 3]
// Arrays provide O(1) indexed access unlike linked lists
type Array struct {
	Elements []Expr
	Pos      Pos
}

func (a *Array) String() string {
	elems := []string{}
	for _, e := range a.Elements {
		elems = append(elems, e.String())
	}
	return fmt.Sprintf("#[%s]", strings.Join(elems, ", "))
}
func (a *Array) Position() Pos { return a.Pos }
func (a *Array) exprNode()     {}

// Tuple represents a tuple
type Tuple struct {
	Elements []Expr
	Pos      Pos
}

func (t *Tuple) String() string {
	elems := []string{}
	for _, e := range t.Elements {
		elems = append(elems, e.String())
	}
	return fmt.Sprintf("(%s)", strings.Join(elems, ", "))
}
func (t *Tuple) Position() Pos { return t.Pos }
func (t *Tuple) exprNode()     {}

// Record represents a record literal
type Record struct {
	Fields []*Field
	Pos    Pos
}

type Field struct {
	Name  string
	Value Expr
	Pos   Pos
}

func (r *Record) String() string {
	fields := []string{}
	for _, f := range r.Fields {
		fields = append(fields, fmt.Sprintf("%s: %s", f.Name, f.Value))
	}
	return fmt.Sprintf("{ %s }", strings.Join(fields, ", "))
}
func (r *Record) Position() Pos { return r.Pos }
func (r *Record) exprNode()     {}

// RecordAccess represents field access
type RecordAccess struct {
	Record Expr
	Field  string
	Pos    Pos
}

func (r *RecordAccess) String() string {
	return fmt.Sprintf("%s.%s", r.Record, r.Field)
}
func (r *RecordAccess) Position() Pos { return r.Pos }
func (r *RecordAccess) exprNode()     {}

// RecordUpdate represents functional record update: {base | field: value, ...}
type RecordUpdate struct {
	Base   Expr     // The base record expression
	Fields []*Field // Fields to update
	Pos    Pos
}

func (r *RecordUpdate) String() string {
	fields := []string{}
	for _, f := range r.Fields {
		fields = append(fields, fmt.Sprintf("%s: %s", f.Name, f.Value))
	}
	return fmt.Sprintf("{ %s | %s }", r.Base, strings.Join(fields, ", "))
}
func (r *RecordUpdate) Position() Pos { return r.Pos }
func (r *RecordUpdate) exprNode()     {}

// Error represents a parse error node (placeholder for error recovery)
type Error struct {
	Pos Pos
	Msg string
}

func (e *Error) exprNode()       {}
func (e *Error) Literal() string { return "<error>" }
func (e *Error) Position() Pos   { return e.Pos }
func (e *Error) String() string {
	if e.Msg != "" {
		return fmt.Sprintf("<error: %s>", e.Msg)
	}
	return "<error>"
}

// QuasiQuote represents typed quasiquotes
type QuasiQuote struct {
	Kind           string // sql, html, regex, json, shell, url
	Template       string
	Interpolations []*Interpolation
	Pos            Pos
}

type Interpolation struct {
	Name string
	Expr Expr
	Type Type // Optional type annotation
	Pos  Pos
}

func (q *QuasiQuote) String() string {
	return fmt.Sprintf("%s\"\"\"%s\"\"\"", q.Kind, q.Template)
}
func (q *QuasiQuote) Position() Pos { return q.Pos }
func (q *QuasiQuote) exprNode()     {}

// Channel operations
type Send struct {
	Channel Expr
	Value   Expr
	Pos     Pos
}

func (s *Send) String() string {
	return fmt.Sprintf("%s <- %s", s.Channel, s.Value)
}
func (s *Send) Position() Pos { return s.Pos }
func (s *Send) exprNode()     {}

type Recv struct {
	Channel Expr
	Pos     Pos
}

func (r *Recv) String() string {
	return fmt.Sprintf("<- %s", r.Channel)
}
func (r *Recv) Position() Pos { return r.Pos }
func (r *Recv) exprNode()     {}

// ForallExpr represents a bounded universal quantifier: forall i: lo..hi => body
// Used in contract clauses (requires/ensures) for element-wise properties.
// Only integer quantifiers are supported.
type ForallExpr struct {
	Var  string // Bound variable name
	Lo   Expr   // Lower bound (inclusive)
	Hi   Expr   // Upper bound (exclusive)
	Body Expr   // Quantified body (boolean predicate)
	Pos  Pos
}

func (f *ForallExpr) exprNode() {}
func (f *ForallExpr) String() string {
	return fmt.Sprintf("forall %s: %s..%s => %s", f.Var, f.Lo, f.Hi, f.Body)
}
func (f *ForallExpr) Position() Pos { return f.Pos }

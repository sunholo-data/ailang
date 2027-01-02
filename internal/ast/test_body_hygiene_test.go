package ast

import (
	"fmt"
	"strings"
	"testing"
)

func synthShow(arg Expr, pos Pos) *FuncCall {
	return &FuncCall{
		Func: &Identifier{Name: "show", ResolveAsBuiltin: true, Pos: pos},
		Args: []Expr{arg},
		Pos:  pos,
	}
}

func synthConcat(left, right Expr, pos Pos) *FuncCall {
	return &FuncCall{
		Func: &Identifier{Name: "concat_String", ResolveAsBuiltin: true, Pos: pos},
		Args: []Expr{left, right},
		Pos:  pos,
	}
}

func strLit(s string, pos Pos) *Literal {
	return &Literal{Kind: StringLit, Value: s, Pos: pos}
}

func interpCall(pos Pos, parts ...Expr) *FuncCall {
	if len(parts) == 1 {
		return parts[0].(*FuncCall)
	}
	acc := parts[0]
	for _, p := range parts[1:] {
		acc = synthConcat(acc, p, pos)
	}
	return acc.(*FuncCall)
}

// unreadableNestedInterp builds the AST for `"x${"a${"}"}b"}y"` (a string
// literal containing '}' two interpolation holes deep).
func unreadableNestedInterp(pos Pos) *FuncCall {
	inner := interpCall(pos, strLit("a", pos), synthShow(strLit("}", pos), pos), strLit("b", pos))
	return interpCall(pos, strLit("x", pos), synthShow(inner, pos), strLit("y", pos))
}

// readableInterp builds the AST for `"a${x}b"`.
func readableInterp(pos Pos) *FuncCall {
	return interpCall(pos, strLit("a", pos), synthShow(&Identifier{Name: "x", Pos: pos}, pos), strLit("b", pos))
}

type unhandledTestExpr struct{ Pos }

func (u *unhandledTestExpr) String() string { return "<unhandled>" }
func (u *unhandledTestExpr) Position() Pos  { return u.Pos }
func (u *unhandledTestExpr) exprNode()      {}

type unhandledTestPattern struct{ Pos }

func (u *unhandledTestPattern) String() string { return "<unhandled-pat>" }
func (u *unhandledTestPattern) Position() Pos  { return u.Pos }
func (u *unhandledTestPattern) patternNode()   {}

func TestInterpolationParts(t *testing.T) {
	pos := Pos{Line: 1, Column: 1}
	x := &Identifier{Name: "x", Pos: pos}
	y := &Identifier{Name: "y", Pos: pos}

	t.Run("valid shapes", func(t *testing.T) {
		single := synthShow(x, pos)
		parts, ok := InterpolationParts(single)
		if !ok || len(parts) != 1 || parts[0] != single {
			t.Fatalf("single hole: got (%v, %v)", parts, ok)
		}

		chain := interpCall(pos, strLit("a", pos), synthShow(x, pos), strLit("b", pos), synthShow(y, pos))
		parts, ok = InterpolationParts(chain)
		if !ok || len(parts) != 4 {
			t.Fatalf("chain: got (%d parts, %v), want (4, true)", len(parts), ok)
		}
	})

	t.Run("rejected hand-written shapes", func(t *testing.T) {
		cases := map[string]*FuncCall{
			"user show": {
				Func: &Identifier{Name: "show", ResolveAsBuiltin: false, Pos: pos},
				Args: []Expr{x},
			},
			"show wrong arity": {
				Func: &Identifier{Name: "show", ResolveAsBuiltin: true, Pos: pos},
				Args: []Expr{x, y},
			},
			"user concat_String": {
				Func: &Identifier{Name: "concat_String", ResolveAsBuiltin: false, Pos: pos},
				Args: []Expr{strLit("a", pos), synthShow(x, pos)},
			},
			"concat_String wrong arity": {
				Func: &Identifier{Name: "concat_String", ResolveAsBuiltin: true, Pos: pos},
				Args: []Expr{strLit("a", pos)},
			},
			"non-identifier func": {
				Func: &Literal{Kind: IntLit, Value: int64(1)},
				Args: []Expr{strLit("a", pos), synthShow(x, pos)},
			},
			"pure literals without hole": synthConcat(strLit("a", pos), strLit("b", pos), pos),
			"empty text part":            synthConcat(strLit("", pos), synthShow(x, pos), pos),
			"adjacent text parts":        synthConcat(synthConcat(strLit("a", pos), strLit("b", pos), pos), synthShow(x, pos), pos),
			"non-string literal value":   synthConcat(&Literal{Kind: StringLit, Value: 42}, synthShow(x, pos), pos),
			"int literal operand":        synthConcat(&Literal{Kind: IntLit, Value: int64(1)}, synthShow(x, pos), pos),
			"right-nested concat":        synthConcat(strLit("a", pos), synthConcat(synthShow(x, pos), strLit("b", pos), pos), pos),
		}
		for name, call := range cases {
			if parts, ok := InterpolationParts(call); ok {
				t.Errorf("%s: expected ok=false, got parts=%v", name, parts)
			}
		}
	})
}

func TestUnreadableInterpolationHole_BasicAndNorm(t *testing.T) {
	pos := Pos{Line: 3, Column: 4}

	// Non-FuncCall or wrong arity returns readable.
	for _, nonHole := range []Expr{
		nil,
		strLit("}", pos),
		&Identifier{Name: "x", Pos: pos},
		&FuncCall{Func: &Identifier{Name: "show", ResolveAsBuiltin: true}, Args: nil},
		&FuncCall{Func: &Identifier{Name: "show", ResolveAsBuiltin: true}, Args: []Expr{nil}},
	} {
		if text, ok := UnreadableInterpolationHole(nonHole, nil); !ok || text != "" {
			t.Errorf("non-hole %T: got (%q, %v), want (\"\", true)", nonHole, text, ok)
		}
	}

	// Depth 0 strings with braces/quotes, non-string literals, and leaves are readable.
	for _, safeHole := range []Expr{
		strLit("}{\"", pos),
		&Literal{Kind: StringLit, Value: 123},
		&Literal{Kind: IntLit, Value: int64(7)},
		&Identifier{Name: "x", Pos: pos},
		&Hole{Pos: pos},
		&Error{Pos: pos},
		interpCall(pos, strLit("a", pos), synthShow(strLit("plain", pos), pos), strLit("b", pos)),
	} {
		if text, ok := UnreadableInterpolationHole(synthShow(safeHole, pos), nil); !ok || text != "" {
			t.Errorf("safe hole %v: got (%q, %v), want (\"\", true)", safeHole, text, ok)
		}
	}

	// Depth 1 strings containing '{', '}', or '"' are unreadable.
	for _, ch := range []string{"{", "}", `"`} {
		inner := interpCall(pos, strLit("a", pos), synthShow(strLit("x"+ch+"y", pos), pos), strLit("b", pos))
		text, ok := UnreadableInterpolationHole(synthShow(inner, pos), nil)
		if ok || text == "" {
			t.Errorf("depth-1 %q: got (%q, %v), want non-empty text and ok=false", ch, text, ok)
		}
	}

	// normMismatch rejects depth-0 strings, nested interpolation text parts, and nested hole strings.
	hasCombine := func(s string) bool { return strings.Contains(s, "NFC") }
	if _, ok := UnreadableInterpolationHole(synthShow(strLit("needsNFC", pos), pos), hasCombine); ok {
		t.Error("expected normMismatch on depth-0 string to return ok=false")
	}
	nestedText := interpCall(pos, strLit("needsNFC", pos), synthShow(&Identifier{Name: "x"}, pos))
	if _, ok := UnreadableInterpolationHole(synthShow(nestedText, pos), hasCombine); ok {
		t.Error("expected normMismatch on nested interpolation text literal to return ok=false")
	}
	nestedHole := interpCall(pos, strLit("ok", pos), synthShow(strLit("needsNFC", pos), pos))
	if _, ok := UnreadableInterpolationHole(synthShow(nestedHole, pos), hasCombine); ok {
		t.Error("expected normMismatch on nested interpolation hole string to return ok=false")
	}
	if _, ok := UnreadableInterpolationHole(synthShow(strLit("clean", pos), pos), hasCombine); !ok {
		t.Error("expected clean string with normMismatch to return ok=true")
	}
}

func TestFindUnreadableInHole_EveryExprNode(t *testing.T) {
	pos := Pos{Line: 5, Column: 1}
	bad := strLit("}", pos)
	okLeaf := &Identifier{Name: "ok", Pos: pos}

	type nodeCase struct {
		name  string
		bad   Expr
		clean Expr
	}
	cases := []nodeCase{
		{"FuncCall func", &FuncCall{Func: bad, Args: []Expr{okLeaf}}, &FuncCall{Func: okLeaf, Args: []Expr{okLeaf}}},
		{"FuncCall arg", &FuncCall{Func: okLeaf, Args: []Expr{okLeaf, bad}}, &FuncCall{Func: okLeaf, Args: []Expr{okLeaf}}},
		{"Block", &Block{Exprs: []Expr{okLeaf, bad}}, &Block{Exprs: []Expr{okLeaf}}},
		{"BinaryOp left", &BinaryOp{Left: bad, Op: "+", Right: okLeaf}, &BinaryOp{Left: okLeaf, Op: "+", Right: okLeaf}},
		{"BinaryOp right", &BinaryOp{Left: okLeaf, Op: "+", Right: bad}, &BinaryOp{Left: okLeaf, Op: "+", Right: okLeaf}},
		{"UnaryOp", &UnaryOp{Op: "!", Expr: bad}, &UnaryOp{Op: "!", Expr: okLeaf}},
		{"Lambda", &Lambda{Body: bad}, &Lambda{Body: okLeaf}},
		{"FuncLit", &FuncLit{Body: bad}, &FuncLit{Body: okLeaf}},
		{"Let value", &Let{Name: "x", Value: bad, Body: okLeaf}, &Let{Name: "x", Value: okLeaf, Body: okLeaf}},
		{"Let body", &Let{Name: "x", Value: okLeaf, Body: bad}, &Let{Name: "x", Value: okLeaf, Body: okLeaf}},
		{"LetPattern value", &LetPattern{Value: bad, Body: okLeaf}, &LetPattern{Value: okLeaf, Body: okLeaf}},
		{"LetPattern body", &LetPattern{Value: okLeaf, Body: bad}, &LetPattern{Value: okLeaf, Body: okLeaf}},
		{"LetRec value", &LetRec{Name: "f", Value: bad, Body: okLeaf}, &LetRec{Name: "f", Value: okLeaf, Body: okLeaf}},
		{"LetRec body", &LetRec{Name: "f", Value: okLeaf, Body: bad}, &LetRec{Name: "f", Value: okLeaf, Body: okLeaf}},
		{"If cond", &If{Condition: bad, Then: okLeaf, Else: okLeaf}, &If{Condition: okLeaf, Then: okLeaf, Else: okLeaf}},
		{"If then", &If{Condition: okLeaf, Then: bad, Else: okLeaf}, &If{Condition: okLeaf, Then: okLeaf, Else: okLeaf}},
		{"If else", &If{Condition: okLeaf, Then: okLeaf, Else: bad}, &If{Condition: okLeaf, Then: okLeaf, Else: okLeaf}},
		{"Match scrutinee", &Match{Expr: bad, Cases: []*Case{{Body: okLeaf}}}, &Match{Expr: okLeaf, Cases: []*Case{{Guard: okLeaf, Body: okLeaf}}}},
		{"Match guard", &Match{Expr: okLeaf, Cases: []*Case{{Guard: bad, Body: okLeaf}}}, &Match{Expr: okLeaf, Cases: []*Case{{Guard: okLeaf, Body: okLeaf}}}},
		{"Match body", &Match{Expr: okLeaf, Cases: []*Case{{Guard: okLeaf, Body: bad}}}, &Match{Expr: okLeaf, Cases: []*Case{{Guard: okLeaf, Body: okLeaf}}}},
		{"List", &List{Elements: []Expr{okLeaf, bad}}, &List{Elements: []Expr{okLeaf}}},
		{"Array", &Array{Elements: []Expr{okLeaf, bad}}, &Array{Elements: []Expr{okLeaf}}},
		{"Tuple", &Tuple{Elements: []Expr{okLeaf, bad}}, &Tuple{Elements: []Expr{okLeaf}}},
		{"Record", &Record{Fields: []*Field{{Name: "a", Value: bad}}}, &Record{Fields: []*Field{{Name: "a", Value: okLeaf}}}},
		{"RecordAccess", &RecordAccess{Record: bad, Field: "a"}, &RecordAccess{Record: okLeaf, Field: "a"}},
		{"RecordUpdate base", &RecordUpdate{Base: bad, Fields: []*Field{{Name: "a", Value: okLeaf}}}, &RecordUpdate{Base: okLeaf, Fields: []*Field{{Name: "a", Value: okLeaf}}}},
		{"RecordUpdate field", &RecordUpdate{Base: okLeaf, Fields: []*Field{{Name: "a", Value: bad}}}, &RecordUpdate{Base: okLeaf, Fields: []*Field{{Name: "a", Value: okLeaf}}}},
		{"QuasiQuote", &QuasiQuote{Interpolations: []*Interpolation{{Expr: bad}}}, &QuasiQuote{Interpolations: []*Interpolation{{Expr: okLeaf}}}},
		{"Send channel", &Send{Channel: bad, Value: okLeaf}, &Send{Channel: okLeaf, Value: okLeaf}},
		{"Send value", &Send{Channel: okLeaf, Value: bad}, &Send{Channel: okLeaf, Value: okLeaf}},
		{"Recv", &Recv{Channel: bad}, &Recv{Channel: okLeaf}},
		{"Forall lo", &ForallExpr{Var: "i", Lo: bad, Hi: okLeaf, Body: okLeaf}, &ForallExpr{Var: "i", Lo: okLeaf, Hi: okLeaf, Body: okLeaf}},
		{"Forall hi", &ForallExpr{Var: "i", Lo: okLeaf, Hi: bad, Body: okLeaf}, &ForallExpr{Var: "i", Lo: okLeaf, Hi: okLeaf, Body: okLeaf}},
		{"Forall body", &ForallExpr{Var: "i", Lo: okLeaf, Hi: okLeaf, Body: bad}, &ForallExpr{Var: "i", Lo: okLeaf, Hi: okLeaf, Body: okLeaf}},
		{"AssertStmt", &AssertStmt{Condition: bad}, &AssertStmt{Condition: okLeaf}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !findUnreadableInHole(tc.bad, 1, nil) {
				t.Errorf("%s: expected bad tree to be unreadable at depth 1", tc.name)
			}
			if findUnreadableInHole(tc.clean, 1, nil) {
				t.Errorf("%s: expected clean tree to be readable at depth 1", tc.name)
			}
		})
	}

	t.Run("unhandled node panics", func(t *testing.T) {
		defer func() {
			r := recover()
			if r == nil || !strings.Contains(fmt.Sprint(r), "unhandled expression node") {
				t.Fatalf("expected panic on unhandled node, got %v", r)
			}
		}()
		findUnreadableInHole(&unhandledTestExpr{}, 1, nil)
	})
}

func TestInterpolationHygieneError_ScopingRules(t *testing.T) {
	checkHole := func(p Expr) (string, bool) { return UnreadableInterpolationHole(p, nil) }
	p1 := Pos{File: "t.ail", Line: 1, Column: 1}
	p2 := Pos{File: "t.ail", Line: 2, Column: 1}
	p3 := Pos{File: "t.ail", Line: 3, Column: 1}
	bad := unreadableNestedInterp(p3)
	good := readableInterp(p3)
	lit1 := &Literal{Kind: IntLit, Value: int64(1), Pos: p1}

	t.Run("no builtin binder in scope allows unreadable hole", func(t *testing.T) {
		body := []Expr{&Let{Name: "other", Value: lit1, Pos: p1}, bad}
		if err := InterpolationHygieneError(body, checkHole); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("readable hole allowed even with both builtins bound", func(t *testing.T) {
		body := []Expr{
			&Let{Name: "show", Value: lit1, Pos: p1},
			&Let{Name: "concat_String", Value: lit1, Pos: p2},
			good,
		}
		if err := InterpolationHygieneError(body, checkHole); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("both show and concat_String sorted in error", func(t *testing.T) {
		body := []Expr{
			&Let{Name: "show", Value: lit1, Pos: p1},
			&Let{Name: "concat_String", Value: lit1, Pos: p2},
			bad,
			bad, // second statement verifies early exit on w.err != nil
		}
		err := InterpolationHygieneError(body, checkHole)
		if err == nil {
			t.Fatal("expected hygiene error")
		}
		msg := err.Error()
		want := "`concat_String` (bound at t.ail:2:1) and `show` (bound at t.ail:1:1)"
		if !strings.Contains(msg, want) {
			t.Fatalf("error missing sorted bindings %q:\n%s", want, msg)
		}
	})

	t.Run("shadowing restores outer position on block exit", func(t *testing.T) {
		body := []Expr{
			&Let{Name: "show", Value: lit1, Pos: p1},
			&Block{Exprs: []Expr{&Let{Name: "show", Value: lit1, Pos: p2}, lit1}},
			bad,
		}
		err := InterpolationHygieneError(body, checkHole)
		if err == nil || !strings.Contains(err.Error(), "t.ail:1:1") || strings.Contains(err.Error(), "t.ail:2:1") {
			t.Fatalf("expected outer binding position t.ail:1:1, got %v", err)
		}
	})

	t.Run("inner block binding does not leak out", func(t *testing.T) {
		body := []Expr{
			&Block{Exprs: []Expr{&Let{Name: "show", Value: lit1, Pos: p1}, lit1}},
			bad,
		}
		if err := InterpolationHygieneError(body, checkHole); err != nil {
			t.Fatalf("unexpected error after inner block popped: %v", err)
		}
	})

	t.Run("statement let and let-pattern do not capture own RHS", func(t *testing.T) {
		if err := InterpolationHygieneError([]Expr{&Let{Name: "show", Value: bad, Pos: p1}}, checkHole); err != nil {
			t.Fatalf("statement let RHS should not be captured: %v", err)
		}
		if err := InterpolationHygieneError([]Expr{
			&LetPattern{Pattern: &Identifier{Name: "show", Pos: p1}, Value: bad, Pos: p1},
		}, checkHole); err != nil {
			t.Fatalf("statement let-pattern RHS should not be captured: %v", err)
		}
		// Subsequent statement IS captured by statement let-pattern.
		if err := InterpolationHygieneError([]Expr{
			&LetPattern{Pattern: &Identifier{Name: "show", Pos: p1}, Value: lit1, Pos: p1},
			bad,
		}, checkHole); err == nil {
			t.Fatal("expected statement let-pattern to capture subsequent statement")
		}
	})

	t.Run("statement let rec captures own RHS", func(t *testing.T) {
		if err := InterpolationHygieneError([]Expr{&LetRec{Name: "show", Value: bad, Pos: p1}}, checkHole); err == nil {
			t.Fatal("expected statement let rec to capture its own RHS")
		}
	})

	t.Run("expression let, let-pattern, let-rec scoping", func(t *testing.T) {
		if err := InterpolationHygieneError([]Expr{&Let{Name: "show", Value: bad, Body: lit1, Pos: p1}}, checkHole); err != nil {
			t.Fatalf("expr let RHS should not be captured: %v", err)
		}
		if err := InterpolationHygieneError([]Expr{&Let{Name: "show", Value: lit1, Body: bad, Pos: p1}}, checkHole); err == nil {
			t.Fatal("expr let Body should be captured")
		}
		if err := InterpolationHygieneError([]Expr{
			&LetPattern{Pattern: &Identifier{Name: "show", Pos: p1}, Value: bad, Body: lit1, Pos: p1},
		}, checkHole); err != nil {
			t.Fatalf("expr let-pattern RHS should not be captured: %v", err)
		}
		if err := InterpolationHygieneError([]Expr{
			&LetPattern{Pattern: &Identifier{Name: "show", Pos: p1}, Value: lit1, Body: bad, Pos: p1},
		}, checkHole); err == nil {
			t.Fatal("expr let-pattern Body should be captured")
		}
		if err := InterpolationHygieneError([]Expr{&LetRec{Name: "show", Value: bad, Body: lit1, Pos: p1}}, checkHole); err == nil {
			t.Fatal("expr let rec Value should be captured")
		}
		if err := InterpolationHygieneError([]Expr{&LetRec{Name: "show", Value: lit1, Body: bad, Pos: p1}}, checkHole); err == nil {
			t.Fatal("expr let rec Body should be captured")
		}
	})

	t.Run("lambda and funclit params capture body only", func(t *testing.T) {
		ps := []*Param{nil, {Name: "show", Pos: p1}}
		patPs := []*Param{{Pattern: &Identifier{Name: "concat_String", Pos: p2}, Pos: p2}}
		for _, fn := range []Expr{
			&Lambda{Params: ps, Body: bad},
			&Lambda{Params: patPs, Body: bad},
			&FuncLit{Params: ps, Body: bad},
			&FuncLit{Params: patPs, Body: bad},
		} {
			if err := InterpolationHygieneError([]Expr{fn}, checkHole); err == nil {
				t.Errorf("%T: expected param binder to capture body", fn)
			}
		}
		// Param binding must not leak to sibling expression.
		if err := InterpolationHygieneError([]Expr{&Lambda{Params: ps, Body: lit1}, bad}, checkHole); err != nil {
			t.Fatalf("lambda param leaked out of scope: %v", err)
		}
	})

	t.Run("match arm pattern captures guard and body only", func(t *testing.T) {
		pat := &Identifier{Name: "show", Pos: p1}
		if err := InterpolationHygieneError([]Expr{&Match{Expr: bad, Cases: []*Case{{Pattern: pat, Body: lit1}}}}, checkHole); err != nil {
			t.Fatalf("match scrutinee should not be captured: %v", err)
		}
		if err := InterpolationHygieneError([]Expr{&Match{Expr: lit1, Cases: []*Case{{Pattern: pat, Guard: bad, Body: lit1}}}}, checkHole); err == nil {
			t.Fatal("match guard should be captured")
		}
		if err := InterpolationHygieneError([]Expr{&Match{Expr: lit1, Cases: []*Case{{Pattern: pat, Body: bad}}}}, checkHole); err == nil {
			t.Fatal("match body should be captured")
		}
		if err := InterpolationHygieneError([]Expr{&Match{Expr: lit1, Cases: []*Case{{Pattern: pat, Body: lit1}, {Body: bad}}}}, checkHole); err != nil {
			t.Fatalf("first match arm binder leaked into second arm: %v", err)
		}
	})

	t.Run("forall var captures body only", func(t *testing.T) {
		if err := InterpolationHygieneError([]Expr{&ForallExpr{Var: "show", Lo: bad, Hi: bad, Body: lit1, Pos: p1}}, checkHole); err != nil {
			t.Fatalf("forall bounds should not be captured: %v", err)
		}
		if err := InterpolationHygieneError([]Expr{&ForallExpr{Var: "show", Lo: lit1, Hi: lit1, Body: bad, Pos: p1}}, checkHole); err == nil {
			t.Fatal("forall body should be captured")
		}
	})

	t.Run("nested binder inside readable outer interpolation hole", func(t *testing.T) {
		outer := interpCall(p1, strLit("outer:", p1), synthShow(&Let{Name: "show", Value: lit1, Body: bad, Pos: p2}, p2))
		if err := InterpolationHygieneError([]Expr{outer}, checkHole); err == nil {
			t.Fatal("expected walker to recurse into outer interpolation hole")
		}
	})
}

func TestInterpolationHygieneError_EveryExprContainer(t *testing.T) {
	checkHole := func(p Expr) (string, bool) { return UnreadableInterpolationHole(p, nil) }
	pos := Pos{Line: 2, Column: 1}
	bad := unreadableNestedInterp(pos)
	leaf := &Identifier{Name: "ok", Pos: pos}
	bindShow := &Let{Name: "show", Value: &Literal{Kind: IntLit, Value: int64(1), Pos: pos}, Pos: pos}

	containers := map[string]Expr{
		"Block":              &Block{Exprs: []Expr{&Hole{}, &Error{}, nil, bad}},
		"BinaryOp":           &BinaryOp{Left: leaf, Op: "==", Right: bad},
		"UnaryOp":            &UnaryOp{Op: "!", Expr: bad},
		"Lambda":             &Lambda{Body: bad},
		"FuncLit":            &FuncLit{Body: bad},
		"FuncCall func":      &FuncCall{Func: bad, Args: []Expr{leaf}},
		"FuncCall arg":       &FuncCall{Func: leaf, Args: []Expr{bad}},
		"If":                 &If{Condition: leaf, Then: leaf, Else: bad},
		"Match":              &Match{Expr: leaf, Cases: []*Case{{Body: bad}}},
		"List":               &List{Elements: []Expr{bad}},
		"Array":              &Array{Elements: []Expr{bad}},
		"Tuple":              &Tuple{Elements: []Expr{bad}},
		"Record":             &Record{Fields: []*Field{{Name: "a", Value: bad}}},
		"RecordAccess":       &RecordAccess{Record: bad, Field: "a"},
		"RecordUpdate base":  &RecordUpdate{Base: bad, Fields: []*Field{{Name: "a", Value: leaf}}},
		"RecordUpdate field": &RecordUpdate{Base: leaf, Fields: []*Field{{Name: "a", Value: bad}}},
		"QuasiQuote":         &QuasiQuote{Interpolations: []*Interpolation{{Expr: bad}}},
		"Send":               &Send{Channel: leaf, Value: bad},
		"Recv":               &Recv{Channel: bad},
		"ForallExpr":         &ForallExpr{Var: "i", Lo: leaf, Hi: leaf, Body: bad},
		"AssertStmt":         &AssertStmt{Condition: bad},
	}

	for name, container := range containers {
		t.Run(name, func(t *testing.T) {
			if err := InterpolationHygieneError([]Expr{bindShow, container}, checkHole); err == nil {
				t.Fatalf("%s: walker did not reach unreadable interpolation inside container", name)
			}
		})
	}

	t.Run("unhandled node panics", func(t *testing.T) {
		defer func() {
			r := recover()
			if r == nil || !strings.Contains(fmt.Sprint(r), "unhandled expression node") {
				t.Fatalf("expected panic on unhandled node, got %v", r)
			}
		}()
		_ = InterpolationHygieneError([]Expr{&unhandledTestExpr{}}, checkHole)
	})
}

func TestWalkPatternBinders_AllPatterns(t *testing.T) {
	pos := func(line int) Pos { return Pos{Line: line, Column: 1} }
	pat := &TuplePattern{
		Elements: []Pattern{
			&Identifier{Name: "a", Pos: pos(1)},
			&ConsPattern{
				Head: &Identifier{Name: "b", Pos: pos(2)},
				Tail: &ListPattern{
					Elements: []Pattern{&Identifier{Name: "c", Pos: pos(3)}},
					Rest:     &Identifier{Name: "d", Pos: pos(4)},
				},
			},
			&RecordPattern{
				Fields: []*FieldPattern{{Name: "f", Pattern: &Identifier{Name: "e", Pos: pos(5)}}},
			},
			&ConstructorPattern{
				Name:     "Some",
				Patterns: []Pattern{&Identifier{Name: "g", Pos: pos(6)}, &WildcardPattern{}, &Literal{Kind: IntLit, Value: int64(0)}, nil},
			},
		},
	}
	got := map[string]int{}
	walkPatternBinders(pat, func(name string, p Pos) { got[name] = p.Line })
	for i, name := range []string{"a", "b", "c", "d", "e", "g"} {
		if got[name] != i+1 {
			t.Errorf("binder %q line=%d, want %d (got=%v)", name, got[name], i+1, got)
		}
	}

	defer func() {
		r := recover()
		if r == nil || !strings.Contains(fmt.Sprint(r), "unhandled pattern node") {
			t.Fatalf("expected panic on unhandled pattern, got %v", r)
		}
	}()
	walkPatternBinders(&unhandledTestPattern{}, func(string, Pos) {})
}

func TestReservedBinderAndTestBodyHelpers(t *testing.T) {
	p1 := Pos{File: "t.ail", Line: 4, Column: 2}
	p2 := Pos{File: "t.ail", Line: 9, Column: 2}
	nested := nestedBlock(foldIdent("c"), foldIdent("v"))

	// ReservedBinderInTestBody fires only when BOTH `unreachable` is bound and a nested check exists.
	withBoth := []Expr{
		&Let{Name: "unreachable", Value: foldIdent("x"), Pos: p1},
		&Let{Name: "unreachable", Value: foldIdent("y"), Pos: p2}, // first occurrence wins
		nested,
	}
	gotPos, ok := ReservedBinderInTestBody(withBoth)
	if !ok || gotPos != p1 {
		t.Fatalf("ReservedBinderInTestBody(withBoth) = (%v, %v), want (%v, true)", gotPos, ok, p1)
	}
	if msg := ReservedBinderMessage(gotPos); !strings.Contains(msg, "`unreachable`") || !strings.Contains(msg, "t.ail:4:2") {
		t.Fatalf("ReservedBinderMessage unexpected: %q", msg)
	}
	if _, ok := ReservedBinderInTestBody([]Expr{&Let{Name: "unreachable", Value: foldIdent("x"), Pos: p1}}); ok {
		t.Error("ReservedBinderInTestBody should be false when there are no nested checks")
	}
	if _, ok := ReservedBinderInTestBody([]Expr{nested}); ok {
		t.Error("ReservedBinderInTestBody should be false when unreachable is not bound")
	}

	// NestedCheckMessages returns rendered messages in order.
	msgs := NestedCheckMessages([]Expr{nested}, func(e Expr) string { return "R:" + e.String() })
	if len(msgs) != 1 || !strings.Contains(msgs[0], "`R:c`") {
		t.Fatalf("NestedCheckMessages = %v, want single rendered message", msgs)
	}

	// TestBodyBinders finds named binders across let, params (including nil), and patterns.
	body := []Expr{
		&Lambda{
			Params: []*Param{nil, {Name: "show", Pos: p1}, {Pattern: &Identifier{Name: "concat_String", Pos: p2}}},
			Body:   foldIdent("x"),
		},
	}
	bound := TestBodyBinders(body, "show", "concat_String")
	if bound["show"] != p1 || bound["concat_String"] != p2 {
		t.Fatalf("TestBodyBinders = %v, want show@%v concat_String@%v", bound, p1, p2)
	}

	// TestBodyInspect visits nodes including inside effectful function literals.
	visited := 0
	effBody := []Expr{&FuncLit{Effects: []EffectAnnotation{{Name: "IO"}}, Body: foldIdent("inner")}}
	TestBodyInspect(effBody, func(Expr) { visited++ })
	if visited < 2 {
		t.Fatalf("TestBodyInspect visited %d nodes, want >= 2", visited)
	}
}

package ast

import (
	"strings"
	"testing"
)

// #614: the AST the compiler type-checks and the harness prints. End-to-end
// fixtures (internal/testing/testdata/assert/nested_block_*.ail) pin the
// runner's verdict; these pin the lowering's shape.

// isHaltingCheck reports whether e is `if cond then () else unreachable(msg)`
// and returns cond and msg.
func isHaltingCheck(e Expr) (Expr, string, bool) {
	iff, ok := e.(*If)
	if !ok {
		return nil, "", false
	}
	if lit, ok := iff.Then.(*Literal); !ok || lit.Kind != UnitLit {
		return nil, "", false
	}
	call, ok := iff.Else.(*FuncCall)
	if !ok || len(call.Args) != 1 {
		return nil, "", false
	}
	id, ok := call.Func.(*Identifier)
	if !ok || id.Name != "unreachable" || !id.ResolveAsBuiltin {
		return nil, "", false
	}
	msg, _ := call.Args[0].(*Literal).Value.(string)
	return iff.Condition, msg, true
}

func nestedBlock(exprs ...Expr) *Block { return &Block{Exprs: exprs, Pos: Pos{Line: 2}} }

// TestNestedBlockChecksAtEveryDepth lowers a discarded expression in a block at
// depth 1 (if arm), 2 (match arm in that block) and 3 (let value in that arm).
func TestNestedBlockChecksAtEveryDepth(t *testing.T) {
	d3 := nestedBlock(foldIdent("c3"), foldIdent("n"))
	d2 := nestedBlock(foldIdent("c2"), &Let{Name: "k", Value: d3, Body: foldIdent("k")})
	d1 := nestedBlock(foldIdent("c1"), &Match{Expr: foldIdent("o"), Cases: []*Case{{Body: d2}}})
	body := []Expr{&If{Condition: foldIdent("t"), Then: d1, Else: foldIdent("f")}}

	folded, checks := FoldTestBody(body)
	if checks != nil {
		t.Fatalf("a single top-level expression keeps the legacy path, got checks %v", checks)
	}
	g1 := folded.(*If).Then.(*Block)
	if c, _, ok := isHaltingCheck(g1.Exprs[0]); !ok || c.(*Identifier).Name != "c1" {
		t.Fatalf("depth 1 not lowered: %v", g1.Exprs[0])
	}
	g2 := g1.Exprs[1].(*Match).Cases[0].Body.(*Block)
	if c, _, ok := isHaltingCheck(g2.Exprs[0]); !ok || c.(*Identifier).Name != "c2" {
		t.Fatalf("depth 2 not lowered: %v", g2.Exprs[0])
	}
	g3 := g2.Exprs[1].(*Let).Value.(*Block)
	if c, msg, ok := isHaltingCheck(g3.Exprs[0]); !ok || c.(*Identifier).Name != "c3" ||
		!strings.Contains(msg, "test check failed: `c3`") {
		t.Fatalf("depth 3 not lowered: %v", g3.Exprs[0])
	}
	// The block's final expression is its value, not a check.
	if _, _, ok := isHaltingCheck(g3.Exprs[1]); ok {
		t.Fatalf("a block's final expression was turned into a check")
	}
	// The parser's AST is untouched.
	if _, _, ok := isHaltingCheck(d1.Exprs[0]); ok {
		t.Fatalf("the input block was mutated")
	}
}

// TestNestedBlockBindingsAreNotChecks: a statement-let scopes the rest of the
// block and must stay a binding.
func TestNestedBlockBindingsAreNotChecks(t *testing.T) {
	inner := nestedBlock(&Let{Name: "a", Value: foldIdent("x")}, &LetRec{Name: "f", Value: foldIdent("g")}, foldIdent("a"))
	folded, _ := FoldTestBody([]Expr{inner})
	if folded != inner {
		t.Fatalf("a block with nothing discarded must be returned unchanged, got %v", folded)
	}
}

// TestNestedChecksUseTheRenderer: the harness passes its source printer so a
// failure quotes AILANG, not the AST's debug spelling.
func TestNestedChecksUseTheRenderer(t *testing.T) {
	body := []Expr{nestedBlock(foldIdent("c"), foldIdent("v"))}
	folded, _ := FoldTestBodyRendered(body, func(Expr) string { return "RENDERED" })
	_, msg, ok := isHaltingCheck(folded.(*Block).Exprs[0])
	if !ok || !strings.Contains(msg, "`RENDERED`") {
		t.Fatalf("want the renderer's text in the message, got %q", msg)
	}
}

// TestNestedLoweringReachesEveryChild walks a block through every node kind
// that can hold an expression, so a missing case is a failure here rather than
// a silently unlowered block in a user's test.
func TestNestedLoweringReachesEveryChild(t *testing.T) {
	blk := func() Expr { return nestedBlock(foldIdent("c"), foldIdent("v")) }
	holders := map[string]Expr{
		"BinaryOp":     &BinaryOp{Left: foldIdent("a"), Op: "==", Right: blk()},
		"UnaryOp":      &UnaryOp{Op: "!", Expr: blk()},
		"Lambda":       &Lambda{Body: blk()},
		"FuncLit":      &FuncLit{Body: blk()},
		"FuncCall":     &FuncCall{Func: foldIdent("f"), Args: []Expr{blk()}},
		"Let":          &Let{Name: "x", Value: blk(), Body: foldIdent("x")},
		"LetPattern":   &LetPattern{Value: blk(), Body: foldIdent("x")},
		"LetRec":       &LetRec{Name: "x", Value: blk(), Body: foldIdent("x")},
		"If":           &If{Condition: blk(), Then: foldIdent("a"), Else: foldIdent("b")},
		"Match guard":  &Match{Expr: foldIdent("o"), Cases: []*Case{{Guard: blk(), Body: foldIdent("a")}}},
		"List":         &List{Elements: []Expr{blk()}},
		"Array":        &Array{Elements: []Expr{blk()}},
		"Tuple":        &Tuple{Elements: []Expr{blk()}},
		"Record":       &Record{Fields: []*Field{{Name: "a", Value: blk()}}},
		"RecordAccess": &RecordAccess{Record: blk(), Field: "a"},
		"RecordUpdate": &RecordUpdate{Base: foldIdent("r"), Fields: []*Field{{Name: "a", Value: blk()}}},
		"QuasiQuote":   &QuasiQuote{Interpolations: []*Interpolation{{Expr: blk()}}},
		"Send":         &Send{Channel: foldIdent("ch"), Value: blk()},
		"Recv":         &Recv{Channel: blk()},
		"ForallExpr":   &ForallExpr{Lo: foldIdent("lo"), Hi: foldIdent("hi"), Body: blk()},
		"AssertStmt":   &AssertStmt{Condition: blk()},
	}
	for name, h := range holders {
		t.Run(name, func(t *testing.T) {
			// The lowerer copies a node only when a block beneath it was
			// lowered, so a fresh node is the evidence. (String() is not: it
			// does not render match guards or quasiquote holes.)
			got := (&checkLowerer{}).expr(h)
			if got == h {
				t.Fatalf("%s: the block beneath it was not lowered", name)
			}
			if again := (&checkLowerer{}).expr(h); again == h {
				t.Fatalf("%s: lowering mutated its input", name)
			}
		})
	}
}

// TestEffectfulFunctionLiteralsAreLoweredUnlessCallerVisible: a function
// literal a pure test body cannot call (`! {IO}`) is left alone; one it CAN
// call — a ghost effect (`! {Debug}`) or an effect row variable — is lowered,
// or a false check inside it would be hidden.
func TestEffectfulFunctionLiteralsAreLoweredUnlessCallerVisible(t *testing.T) {
	blk := func() Expr { return nestedBlock(foldIdent("c"), foldIdent("v")) }
	cases := map[string]struct {
		effs  []EffectAnnotation
		lower bool
	}{
		"IO":       {[]EffectAnnotation{{Name: "IO"}}, false},
		"Debug":    {[]EffectAnnotation{{Name: "Debug"}}, true},
		"row var":  {[]EffectAnnotation{{Name: "e", IsRowVar: true}}, true},
		"Debug+IO": {[]EffectAnnotation{{Name: "Debug"}, {Name: "IO"}}, false},
	}
	for name, tc := range cases {
		for _, fn := range []Expr{&FuncLit{Effects: tc.effs, Body: blk()}, &Lambda{Effects: tc.effs, Body: blk()}} {
			got := (&checkLowerer{}).expr(fn)
			if lowered := got != fn; lowered != tc.lower {
				t.Errorf("%s %T: lowered=%v, want %v", name, fn, lowered, tc.lower)
			}
		}
	}
}

package compiler

import (
	"fmt"
	"math/rand"
	"reflect"
	"runtime"
	"testing"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// inlineAllRuns is inlineCtorTemps without its shortcuts: it tries every suffix
// of the pending run on every statement.
func inlineAllRuns(stmts []stmt.Stmt) []stmt.Stmt {
	reads := map[string]int{}
	v := &freeVarVisitor{tally: func(name string) { reads[name]++ }}
	for _, s := range stmts {
		v.visitStmt(s)
	}
	out := []stmt.Stmt{}
next:
	for _, s := range stmts {
		start := len(out)
		for start > 0 && isPendingTemp(out[start-1], reads) {
			start--
		}
		for lo := start; lo < len(out); lo++ {
			if merged, ok := absorbTemps(out[lo:], s); ok {
				out = append(out[:lo], merged)
				continue next
			}
		}
		out = append(out, s)
	}
	return out
}

// The shortcuts skip only runs that cannot move: on random blocks the result is
// that of trying them all.
func TestInlineCtorTempsTriesEnough(t *testing.T) {
	rng := rand.New(rand.NewSource(1)) // #nosec G404 -- a repeatable test
	moved := 0
	for i := range 40000 {
		var unread []string
		var expr func(depth int) stmt.Expr
		expr = func(depth int) stmt.Expr {
			if len(unread) > 0 && rng.Intn(3) == 0 {
				k := 0 // mostly in declaration order, which can move
				if rng.Intn(6) == 0 {
					k = rng.Intn(len(unread))
				}
				name := unread[k]
				if rng.Intn(15) > 0 { // else it may be read again
					unread = append(append([]string(nil), unread[:k]...), unread[k+1:]...)
				}
				return stmt.VarRef{Name: name}
			}
			if depth == 0 {
				return []stmt.Expr{stmt.VarRef{Name: "x"}, stmt.LitInt{Value: 1}}[rng.Intn(2)]
			}
			many := func() []stmt.Expr {
				es := make([]stmt.Expr, 1+rng.Intn(3))
				for i := range es {
					es[i] = expr(depth - 1)
				}
				return es
			}
			switch rng.Intn(10) {
			case 0:
				return stmt.TupleLit{Elems: many()}
			case 1:
				return stmt.ADTConstructor{Args: many()}
			case 2:
				return stmt.RecordLit{Fields: []stmt.FieldInit{{Name: "b", Value: expr(depth - 1)}, {Name: "a", Value: expr(depth - 1)}}}
			case 3:
				return stmt.Call{Func: stmt.VarRef{Name: "f"}, Args: many()}
			case 4:
				return stmt.BinOp{Op: []stmt.BinOpKind{stmt.OpAdd, stmt.OpAnd, stmt.OpGt}[rng.Intn(3)], Left: expr(depth - 1), Right: expr(depth - 1)}
			case 5:
				return stmt.Lambda{Params: []stmt.Param{{Name: "p"}}, Return: expr(depth - 1)}
			case 6:
				return stmt.Cons{Head: expr(depth - 1), Tail: expr(depth - 1)}
			default:
				return stmt.ListLit{Elems: many()}
			}
		}
		var stmts []stmt.Stmt
		for j := range 2 + rng.Intn(9) {
			switch rng.Intn(8) {
			case 0:
				stmts = append(stmts, stmt.ExprStmt{Value: expr(2)})
			case 1:
				stmts = append(stmts, stmt.IfStmt{Cond: expr(1), Then: []stmt.Stmt{stmt.ExprStmt{Value: expr(1)}}})
			case 2:
				stmts = append(stmts, stmt.VarDecl{Name: "x", Value: expr(2)})
			default:
				name := fmt.Sprintf("$tmp%d", j)
				stmts = append(stmts, stmt.VarDecl{Name: name, Value: expr(2)})
				unread = append(unread, name)
			}
		}
		stmts = append(stmts, stmt.ReturnStmt{Value: expr(3)})
		got, want := inlineCtorTemps(stmts), inlineAllRuns(stmts)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("block %d\n%+v\nbecame\n%+v\nwant\n%+v", i, stmts, got, want)
		}
		if len(got) < len(stmts) {
			moved++
		}
	}
	if moved < 5000 {
		t.Errorf("temps moved in only %d blocks: the test shows little", moved)
	}
}

// TST-STARTUP-03: twice as many temps take about twice the memory, whether
// they move into the statement that reads them or not. Trying every run of them
// on every statement took the square.
func TestInlineCtorTempsCostIsLinear(t *testing.T) {
	block := func(n int, read func([]stmt.Expr) stmt.Expr) []stmt.Stmt {
		var stmts []stmt.Stmt
		var elems []stmt.Expr
		for i := range n {
			name := fmt.Sprintf("$tmp%d", i)
			stmts = append(stmts, stmt.VarDecl{Name: name, Value: stmt.Call{Func: stmt.GlobalRef{Name: "f"}}})
			elems = append(elems, stmt.VarRef{Name: name})
		}
		return append(stmts, stmt.ReturnStmt{Value: read(elems)})
	}
	for name, tc := range map[string]struct {
		read  func([]stmt.Expr) stmt.Expr
		moves bool
	}{
		"list":    {func(es []stmt.Expr) stmt.Expr { return stmt.ListLit{Elems: es} }, true},
		"call":    {func(es []stmt.Expr) stmt.Expr { return stmt.Call{Func: stmt.GlobalRef{Name: "g"}, Args: es} }, false},
		"closure": {func(es []stmt.Expr) stmt.Expr { return stmt.Lambda{Return: stmt.ListLit{Elems: es}} }, false},
	} {
		cost := func(n int) float64 {
			stmts := block(n, tc.read)
			if moved := len(inlineCtorTemps(stmts)) == 1; moved != tc.moves {
				t.Fatalf("%s: moved %v, want %v", name, moved, tc.moves)
			}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			inlineCtorTemps(stmts)
			runtime.ReadMemStats(&after)
			return float64(after.TotalAlloc - before.TotalAlloc)
		}
		if small, large := cost(200), cost(400); large > 3*small {
			t.Errorf("%s: %.0f bytes for 400 temps, %.0f for 200: %.1f times", name, large, small, large/small)
		}
	}
}

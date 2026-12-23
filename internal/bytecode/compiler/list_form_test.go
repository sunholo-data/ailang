package compiler

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// A position becomes part of a list instruction only when it fits in its byte.
// Any other call must stay a builtin call, not wrap around to another position.
func TestListFormPositions(t *testing.T) {
	xs := stmt.VarRef{Name: "xs"}
	for _, c := range []struct {
		name string
		pos  stmt.Expr
		op   bytecode.OpCode
		ok   bool
	}{
		{"_list_get", stmt.LitInt{Value: 0}, bytecode.OpListGet, true},
		{"_list_tail", stmt.LitInt{Value: 255}, bytecode.OpListTail, true},
		{"_list_get", stmt.LitInt{Value: 256}, 0, false},
		{"_list_get", stmt.LitInt{Value: -1}, 0, false},
		{"_list_tail", stmt.LitInt{Value: -1}, 0, false},
		{"_list_tail", stmt.VarRef{Name: "n"}, 0, false},
		{"_array_get", stmt.LitInt{Value: 0}, 0, false},
	} {
		op, n, ok := listForm(stmt.BuiltinCall{Name: c.name, Args: []stmt.Expr{xs, c.pos}})
		if op != c.op || ok != c.ok {
			t.Errorf("%s at %v: %s %d %t, want %s %t", c.name, c.pos, op, n, ok, c.op, c.ok)
		}
		if lit, isLit := c.pos.(stmt.LitInt); ok && (!isLit || int64(n) != lit.Value) {
			t.Errorf("%s at %v: position %d", c.name, c.pos, n)
		}
	}
	if op, _, ok := listForm(stmt.BuiltinCall{Name: "_len", Args: []stmt.Expr{xs}}); !ok || op != bytecode.OpListLen {
		t.Errorf("_len: %s %t", op, ok)
	}
}

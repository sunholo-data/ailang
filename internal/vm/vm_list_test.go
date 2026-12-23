package vm

import (
	"fmt"
	"math/rand"
	"runtime"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// runList runs LIST_LEN, LIST_GET or LIST_TAIL with constant n on v.
func runList(op bytecode.OpCode, v bytecode.Value, n uint8) (bytecode.Value, error) {
	proto := &bytecode.FuncPrototype{Name: "f", NumParams: 1, NumRegs: 2, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(op, 1, 0, n), bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
	}}
	return NewVM(&bytecode.BytecodeImage{Prototypes: []*bytecode.FuncPrototype{proto}}).Run(proto, []bytecode.Value{v})
}

// listsOf returns the integers [0, n) as every kind of list the VM builds.
func listsOf(n int) map[string]bytecode.Value {
	elems := make([]bytecode.Value, n)
	cons := bytecode.NewList(nil)
	for i := range elems {
		elems[i] = bytecode.NewInt(int64(i))
		cons = cons.Cons(bytecode.NewInt(int64(n - 1 - i)))
	}
	out := map[string]bytecode.Value{
		"plain": bytecode.NewList(elems), "whole": bytecode.NewWholeList(append([]bytecode.Value{}, elems...)), "cons": cons,
	}
	if n > 0 {
		out["range"] = bytecode.NewRangeList(0, n)
	}
	return out
}

// TST-LISTPAT-03: a tail acts as a fresh list of the same elements for every
// reader, and taking it changes nothing about the list it came from.
func TestListTailActsAsAFreshList(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for round := 0; round < 60; round++ {
		n := r.Intn(30)
		for kind, xs := range listsOf(n) {
			k := r.Intn(n + 1)
			tail, err := runList(bytecode.OpListTail, xs, uint8(k))
			if err != nil {
				t.Fatal(err)
			}
			if k < n && r.Intn(2) == 0 { // a tail of a tail
				if tail, err = runList(bytecode.OpListTail, tail, 1); err != nil {
					t.Fatal(err)
				}
				k++
			}
			fresh := listsOf(n)["plain"].AsList()[k:]
			want := bytecode.NewList(append([]bytecode.Value{}, fresh...))
			name := fmt.Sprintf("%s %d of %d", kind, k, n)
			same := func(what string, got, want bytecode.Value) {
				t.Helper()
				if eq, err := runtimeEqChecked(got, want); err != nil || !eq || !got.Equal(want) || got.String() != want.String() {
					t.Fatalf("%s: %s = %v, want %v", name, what, got, want)
				}
			}
			same("tail", tail, want)
			if got := tail.View().Len(); got != n-k {
				t.Fatalf("%s: length %d", name, got)
			}
			for i := 0; i < n-k; i++ {
				at, err := runList(bytecode.OpListGet, tail, uint8(i))
				if err != nil {
					t.Fatal(err)
				}
				same("element", at, want.AsList()[i])
			}
			nine := bytecode.NewInt(9)
			a, b := tail.Cons(nine), tail.Cons(bytecode.NewInt(8))
			same("cons", a, want.Cons(nine))
			same("second cons", b, want.Cons(bytecode.NewInt(8)))
			ev, err := BytecodeToEval(tail)
			if err != nil {
				t.Fatal(err)
			}
			back, err := EvalToBytecode(ev)
			if err != nil {
				t.Fatal(err)
			}
			same("through the evaluator", back, want)
			same("source", xs, listsOf(n)["plain"])
		}
	}
}

// An array must not take over the storage of a list it holds only part of.
func TestArrayFromTailCopies(t *testing.T) {
	whole := bytecode.NewWholeList([]bytecode.Value{bytecode.NewString("a"), bytecode.NewString("b")})
	tail := whole.ListTail(1)
	arr, err := builtinArrayFromList([]bytecode.Value{tail})
	if err != nil {
		t.Fatal(err)
	}
	if got := arr.AsArray(); got.Len() != 1 || got.At(0).AsString() != "b" || &got.Elems[0] == &whole.AsList()[1] {
		t.Errorf("array from a tail: %v, sharing %t", arr, &got.Elems[0] == &whole.AsList()[1])
	}
}

// TST-LISTPAT-04: what is not a list, or not in it, gives the builtin's answer.
func TestListOpsFallBackToTheBuiltin(t *testing.T) {
	two := bytecode.NewList([]bytecode.Value{bytecode.NewInt(1), bytecode.NewInt(2)})
	for _, v := range []bytecode.Value{two, two.ListTail(1), bytecode.NewList(nil), bytecode.NewRangeList(4, 2),
		bytecode.NewString("héé"), bytecode.NewTuple([]bytecode.Value{two}), bytecode.NewInt(3)} {
		for _, n := range []uint8{0, 1, 2, 3, 255} {
			for _, c := range []struct {
				op   bytecode.OpCode
				fn   BuiltinFunc
				args []bytecode.Value
			}{
				{bytecode.OpListLen, builtinLen, []bytecode.Value{v}},
				{bytecode.OpListGet, builtinListGet, []bytecode.Value{v, bytecode.NewInt(int64(n))}},
				{bytecode.OpListTail, builtinListTail, []bytecode.Value{v, bytecode.NewInt(int64(n))}},
			} {
				got, err := runList(c.op, v, n)
				want, wantErr := c.fn(c.args)
				if wantErr != nil {
					if err == nil || err.(*VMError).Msg != wantErr.Error() {
						t.Errorf("%s %v %d: %v, want %v", c.op, v, n, err, wantErr)
					}
				} else if err != nil || !got.Equal(want) {
					t.Errorf("%s %v %d = %v, %v; want %v", c.op, v, n, got, err, want)
				}
			}
		}
	}
}

// TST-LISTPAT-02: walking a list by its tail allocates nothing per element.
func TestListWalkDoesNotAllocate(t *testing.T) {
	// sum(xs, acc) = if len(xs) == 0 then acc else sum(tail(xs), acc + head(xs))
	proto := &bytecode.FuncPrototype{Name: "sum", NumParams: 2, NumRegs: 8, NestedProtos: []int{0}, Instructions: []bytecode.Instruction{
		bytecode.EncodeABC(bytecode.OpListLen, 2, 0, 0),
		bytecode.EncodeABC(bytecode.OpEqI, 2, 2, 0),
		bytecode.EncodeASBx(bytecode.OpJumpIfFalse, 2, 1),
		bytecode.EncodeABC(bytecode.OpReturn, 1, 0, 0),
		bytecode.EncodeABC(bytecode.OpListGet, 3, 0, 0),
		bytecode.EncodeABC(bytecode.OpListTail, 5, 0, 1),
		bytecode.EncodeABC(bytecode.OpAdd, 6, 1, 3),
		bytecode.EncodeABC(bytecode.OpTailCallDirect, 4, 2, 0),
	}}
	img := &bytecode.BytecodeImage{Prototypes: []*bytecode.FuncPrototype{proto}}
	if err := img.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"plain", "cons", "range"} {
		walk := func(n int) uint64 {
			xs := listsOf(n)[kind]
			best := ^uint64(0)
			for i := 0; i < 5; i++ {
				var m0, m1 runtime.MemStats
				runtime.ReadMemStats(&m0)
				got, err := NewVM(img).Run(proto, []bytecode.Value{xs, bytecode.NewInt(0)})
				runtime.ReadMemStats(&m1)
				if err != nil || got.Int != int64(n)*int64(n-1)/2 {
					t.Fatalf("sum of %d = %v, %v", n, got, err)
				}
				best = min(best, m1.TotalAlloc-m0.TotalAlloc)
			}
			return best
		}
		if small, large := walk(1000), walk(100_000); large > small+4096 {
			t.Errorf("%s: walking 1,000 elements allocated %d bytes, 100,000 allocated %d", kind, small, large)
		}
	}
}

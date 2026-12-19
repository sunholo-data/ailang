package repl

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

// Issue #2560: parametric record aliases (including recursive ones like Stream[a])
// must register their type parameter lists in ModuleRegistry for both local and
// imported aliases, matching internal/pipeline/.
func TestRegistryParametricRecordAlias_Local(t *testing.T) {
	reg := NewModuleRegistry()
	src := `module test/poly_local
type Box[a] = { val: a }
type Stream[a] = { head: a, tail: () -> Stream[a] }
type Grow[a] = { next: () -> Grow[[a]], v: a }

export func unbox(b: Box[int]) -> int = b.val
export func unboxPoly[a](b: Box[a]) -> a = b.val
export func makeAndUnbox(n: int) -> int {
  let b: Box[int] = { val: n };
  unbox(b)
}
export func hd(s: Stream[int]) -> int = s.head
export func from(n: int) -> Stream[int] = { head: n, tail: \u. from(n + 1) }
export func second(n: int) -> int = hd((from(n).tail)())
export func depth(g: Grow[int]) -> int = g.v
export func checkGrow() -> int {
  let _ = depth;
  1
}
`
	if _, err := reg.LoadModule("test/poly_local", src); err != nil {
		t.Fatalf("LoadModule failed: %v", err)
	}

	got, err := reg.InvokeExport("test/poly_local", "makeAndUnbox", []eval.Value{&eval.IntValue{Value: 42}})
	if err != nil {
		t.Fatalf("InvokeExport(makeAndUnbox) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 42 {
		t.Fatalf("makeAndUnbox(42) = %#v, want IntValue(42)", got)
	}

	got, err = reg.InvokeExport("test/poly_local", "second", []eval.Value{&eval.IntValue{Value: 10}})
	if err != nil {
		t.Fatalf("InvokeExport(second) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 11 {
		t.Fatalf("second(10) = %#v, want IntValue(11)", got)
	}
}

// Issue #2560: cross-module field access on parametric record aliases (direct
// import and through an `export import` facade with `as` rename).
func TestRegistryParametricRecordAlias_CrossModule(t *testing.T) {
	reg := NewModuleRegistry()
	defs := `module lib/stream
export type Box[a] = { val: a }
export type Stream[a] = { head: a, tail: () -> Stream[a] }
export func box[a](x: a) -> Box[a] = { val: x }
export func from(n: int) -> Stream[int] = { head: n, tail: \u. from(n + 1) }
`
	if _, err := reg.LoadModule("lib/stream", defs); err != nil {
		t.Fatalf("load lib/stream: %v", err)
	}

	consumer := `module app/consumer
import lib/stream (Box, Stream, box, from)
export func readBox(n: int) -> int {
  let b: Box[int] = box(n);
  b.val
}
export func readHead(n: int) -> int {
  let s: Stream[int] = from(n);
  s.head
}
export func readSecond(n: int) -> int {
  let s: Stream[int] = from(n);
  (s.tail)().head
}
`
	if _, err := reg.LoadModule("app/consumer", consumer); err != nil {
		t.Fatalf("load app/consumer: %v", err)
	}

	for _, tc := range []struct {
		fn   string
		arg  int
		want int
	}{
		{"readBox", 7, 7},
		{"readHead", 5, 5},
		{"readSecond", 5, 6},
	} {
		got, err := reg.InvokeExport("app/consumer", tc.fn, []eval.Value{&eval.IntValue{Value: tc.arg}})
		if err != nil {
			t.Fatalf("InvokeExport(%s) failed: %v", tc.fn, err)
		}
		if iv, ok := got.(*eval.IntValue); !ok || iv.Value != tc.want {
			t.Fatalf("%s(%d) = %#v, want IntValue(%d)", tc.fn, tc.arg, got, tc.want)
		}
	}

	// Also verify through a facade re-exporting Box as Container.
	facade := `module lib/box_facade
export import lib/stream (Box as Container, box)
`
	if _, err := reg.LoadModule("lib/box_facade", facade); err != nil {
		t.Fatalf("load lib/box_facade: %v", err)
	}
	viaFacade := `module app/via_facade
import lib/box_facade (Container, box)
export func unwrap(n: int) -> int {
  let c: Container[int] = box(n);
  c.val
}
`
	if _, err := reg.LoadModule("app/via_facade", viaFacade); err != nil {
		t.Fatalf("load app/via_facade: %v", err)
	}
	got, err := reg.InvokeExport("app/via_facade", "unwrap", []eval.Value{&eval.IntValue{Value: 99}})
	if err != nil {
		t.Fatalf("InvokeExport(unwrap) failed: %v", err)
	}
	if iv, ok := got.(*eval.IntValue); !ok || iv.Value != 99 {
		t.Fatalf("unwrap(99) = %#v, want IntValue(99)", got)
	}
}

// Issue #2560: registering alias params must preserve arity checking.
func TestRegistryParametricRecordAlias_WrongArityRejected(t *testing.T) {
	reg := NewModuleRegistry()
	src := `module test/poly_arity
type Box[a] = { val: a }
export func bad(b: Box[int, string]) -> int = b.val
`
	_, err := reg.LoadModule("test/poly_arity", src)
	if err == nil || !strings.Contains(err.Error(), "TC_ALIAS_ARITY_001") {
		t.Fatalf("expected TC_ALIAS_ARITY_001, got: %v", err)
	}
}

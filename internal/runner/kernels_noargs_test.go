package runner

import (
	"context"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

const kernelNoArgs = `import std/array as A
import std/list as L
import std/math (copysign, intToFloat, isNaN)
import std/option (Option, Some, None)
type C = {re: float, im: float}
type Mode = Slow(int) | Fast(int, float) | Off
pure func nan() -> float = 0.0 / 0.0
pure func inf() -> float = 1.0 / 0.0
pure func negInf() -> float = -1.0 / 0.0
pure func negZero() -> float = -0.0
pure func big() -> int = 4611686018427387904 * 2
pure func title() -> string = "naïve"
pure func zero() -> C = {re: 0.0, im: -0.0}
pure func primes() -> [int] = [2, 3, 5, 7]
pure func grid() -> [[int]] = [[1], [], [2, 3]]
pure func table() -> Array[float] = A.fromList([0.5, nan(), inf()])
pure func mode() -> Mode = Fast(3, 0.5)
pure func some() -> Option[int] = Some(9)
pure func none() -> Option[int] = None
pure func pair() -> (int, C) = (4, zero())
-- the sign of NaN shows in copysign
pure func floats(n: int) -> (float, float, float, float, float, bool) =
  (nan(), inf() * intToFloat(n), negInf(), copysign(1.0, nan()), copysign(1.0, -nan()), isNaN(inf() + negInf()) && 1.0 / negZero() == negInf())
export pure func go_floats(n: int) -> (float, float, float, float, float, bool) = floats(n)
pure func values(n: int) -> (int, string, C, [int], [[int]], Array[float], (Mode, Option[int], Option[int], (int, C))) =
  (big() + n, title(), zero(), n :: primes(), grid(), table(), (mode(), some(), none(), pair()))
export pure func go_values(n: int) -> (int, string, C, [int], [[int]], Array[float], (Mode, Option[int], Option[int], (int, C))) = values(n)
-- in a loop, with lists that are made and freed in each turn
pure func turns(n: int, acc: int, xs: [int]) -> (int, [int]) =
  if n <= 0 then (acc, xs) else turns(n - 1, acc * 31 + L.foldl(\s x. s + x, n, primes()) + L.length(grid()), L.take(5, n :: primes()))
export pure func go_turns(n: int) -> (int, [int]) = turns(n, 0, [])
-- real work without an argument, which the VM enters directly
pure func work() -> int = L.foldl(\s i. s * 7 + i % 13, 1, L.range(0, 200))
export pure func go_work(n: int) -> int = work()
pure func made() -> [C] = L.map(\i. {re: intToFloat(i), im: inf()}, L.range(0, 50))
export pure func go_made(n: int) -> [C] = made()
-- errors
pure func bad() -> int = 1 / 0
pure func maybe(n: int) -> int = if n % 2 == 0 then bad() else n
export pure func go_maybe(n: int) -> int = maybe(n)
pure func badLoop() -> int = L.foldl(\s i. s + 10 / (i - 5), 0, L.range(0, 9))
export pure func go_badLoop(n: int) -> int = badLoop()
pure func past() -> int = A.get(A.fromList([1, 2]), 2)
pure func unused(n: int) -> int = { let x = past(); n }
export pure func go_unused(n: int) -> int = unused(n)
-- a unit that is written out, named, and handed on, among other parameters
pure func mixed(a: int, u: (), b: float, v: ()) -> float = if a <= 0 then b else mixed(a - 1, v, b + inner(u, a), u)
pure func inner(u: (), a: int) -> float = if a % 2 == 0 then half() else also(u)
pure func half() -> float = 0.5
pure func also(u: ()) -> float = half() * 3.0
export pure func go_mixed(n: int) -> float = mixed(n, (), 0.25, ())
-- endless but for the limit, and a call without arguments at the limit
pure func again() -> int = 1 + again()
export pure func go_again(n: int) -> int = again()
pure func deep(n: int) -> int = if n <= 0 then one() else 1 + deep(n - 1)
pure func one() -> int = 1
export pure func go_deep(n: int) -> int = deep(n)
`

var noArgFuncs = []string{"floats", "values", "turns", "work", "made", "maybe", "badLoop", "unused", "mixed", "again", "deep"}

// TestKernelNoArguments: functions without arguments give the VM's results,
// errors and recursion limit.
func TestKernelNoArguments(t *testing.T) {
	e := kernelProgram(t, "noargs", kernelNoArgs)
	mustCompile(t, e, append([]string{"nan", "inf", "negInf", "negZero", "big", "title", "zero", "primes", "grid", "table", "mode",
		"some", "none", "pair", "bad", "past", "inner", "half", "also", "one"}, noArgFuncs...)...)
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range noArgFuncs {
			failed := false
			for _, n := range []int64{0, 1, 2, 3, 7, 300} {
				failed = sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n)) || failed
			}
			want := fn == "maybe" || fn == "badLoop" || fn == "unused" || fn == "again"
			if failed != want {
				t.Errorf("%s fails: %v, want %v", fn, failed, want)
			}
		}
		// To the frame: the last call is the one without arguments.
		for n := int64(vm.DefaultMaxStack) - 15; n < int64(vm.DefaultMaxStack)+5; n++ {
			on.renew()
			sameOnBoth(t, on, "go_deep", bytecode.NewInt(n))
		}
	}
}

// TestKernelNoArgumentsAreEntered: the test above would pass if compiled code
// gave up and left each call to the VM. sameOnBoth also cannot tell NaNs apart.
func TestKernelNoArgumentsAreEntered(t *testing.T) {
	e := kernelProgram(t, "noargs", kernelNoArgs+`
pure func counted(i: int) -> int = 1
pure func loop0(n: int, acc: int) -> int = if n <= 0 then acc else loop0(n - 1, acc + one())
pure func loop1(n: int, acc: int) -> int = if n <= 0 then acc else loop1(n - 1, acc + counted(n))
`)
	m, err := kernel.Compile(e.Source, kernel.Options{All: true, Types: e.Image.ADTTypes})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	call := func(fn string, args ...bytecode.Value) (bytecode.Value, uint64) {
		t.Helper()
		before := m.Work()
		v, out, err := m.Funcs["bench/noargs."+fn].Call(context.Background(), args, 1, vm.DefaultMaxStack)
		if out != kernel.Done || err != nil {
			t.Fatalf("%s ends with %v, %v", fn, out, err)
		}
		return v, m.Work() - before
	}
	want, err := kernelCall(t, e, nil, context.Background(), "go_work", bytecode.NewInt(0))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := call("work", bytecode.Unit()); v.Int != want.Int {
		t.Errorf("work gives %v, want %v", v, want)
	}
	call("made", bytecode.Unit())
	call("mixed", bytecode.NewInt(9), bytecode.Unit(), bytecode.NewFloat(1), bytecode.Unit())
	bits := func(v bytecode.Value) uint64 { return uint64(v.Int) }
	plain, err := kernelCall(t, e, nil, context.Background(), "nan", bytecode.Unit())
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := call("nan", bytecode.Unit()); bits(v) != bits(plain) {
		t.Errorf("NaN is %#x, on the VM %#x", bits(v), bits(plain))
	}
	// A call without arguments is work like any other: interrupts depend on it.
	_, none := call("loop0", bytecode.NewInt(100), bytecode.NewInt(0))
	_, one := call("loop1", bytecode.NewInt(100), bytecode.NewInt(0))
	if none != one || none < 200 {
		t.Errorf("100 calls without arguments count as %d, with one as %d", none, one)
	}
	// The recursion limit counts such calls, and not only the machine's stack.
	before := m.Work()
	if _, out, _ := m.Funcs["bench/noargs.again"].Call(context.Background(), []bytecode.Value{bytecode.Unit()}, 1, 100); out != kernel.Limit || m.Work()-before > 100 {
		t.Errorf("again ends with %v after %d calls, want the limit at 100", out, m.Work()-before)
	}
	// Only a unit fits.
	if _, out, _ := m.Funcs["bench/noargs.work"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(0)}, 1, 100); out != kernel.Skipped {
		t.Errorf("work(0) ends with %v", out)
	}
}

// TestKernelUnitElsewhereIsRefused: a unit takes no place in memory, so one
// inside another value stays on the VM.
func TestKernelUnitElsewhereIsRefused(t *testing.T) {
	e := kernelProgram(t, "units", `import std/list as L
import std/option (Option, Some, None)
type Box[a] = Box(a) | Empty
pure func result(n: int) -> () = ()
export pure func go_result(n: int) -> () = result(n)
pure func inList(u: (), n: int) -> int = L.length(L.sortBy(\a b. 0, L.map(\i. u, L.range(0, n))))
export pure func go_inList(n: int) -> int = inList((), n)
pure func literal(u: (), n: int) -> int = L.length([u, u]) + n
export pure func go_literal(n: int) -> int = literal((), n)
pure func inTuple(u: (), n: int) -> int = match (u, n) { (_, k) => k }
export pure func go_inTuple(n: int) -> int = inTuple((), n)
pure func inBox(u: (), n: int) -> int = match (if n > 2 then Box(u) else Empty) { Box(_) => 1, Empty => 0 }
export pure func go_inBox(n: int) -> int = inBox((), n)
pure func inOption(u: (), n: int) -> bool = match (if n > 2 then None else Some(u)) { Some(_) => true, None => false }
export pure func go_inOption(n: int) -> bool = inOption((), n)
pure func matched(u: (), n: int) -> int = match u { _ => n }
export pure func go_matched(n: int) -> int = matched((), n)
pure func folded(u: (), n: int) -> int = { let r = L.foldl(\a i. a, u, L.range(0, n)); also(r, n) }
pure func also(u: (), n: int) -> int = n
export pure func go_folded(n: int) -> int = folded((), n)
pure func counted(u: (), n: int) -> int = L.foldl(\s x. s + 1, 0, L.map(\i. u, L.range(0, n)))
export pure func go_counted(n: int) -> int = counted((), n)
pure func bound(n: int) -> int = { let u = (); also(u, n) }
export pure func go_bound(n: int) -> int = bound(n)
`)
	why := kernel.Explain(e.Source)
	for _, fn := range []string{"result", "inList", "literal", "inTuple", "inBox", "inOption"} {
		if r := why["bench/units."+fn]; !strings.Contains(r, "()") && !strings.Contains(r, "struct{}") {
			t.Errorf("%s: refused with %q, want a word about ()", fn, r)
		}
	}
	on := bothEngines(t, e)
	for _, fn := range []string{"result", "inList", "literal", "inTuple", "inBox", "inOption", "matched", "folded", "counted", "bound"} {
		t.Log(fn, why["bench/units."+fn])
		for n := range int64(6) {
			sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n))
		}
	}
}

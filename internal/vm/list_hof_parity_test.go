package vm

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

// The VM ports of _list_any/_list_findIndex/_list_foldr/_list_mapAccumL/
// _list_takeMap/_list_takeFlatMap
// (builtins_hof_list.go) must agree with the evaluator's registered Impl on
// every input. Each case runs one Go callback through both engines' calling
// conventions and compares results, call counts and call order.

type hofParityCase struct {
	name string
	ir   string // VM HOF name; the registry name drops one leading "_"
	vm   HOFBuiltinFunc
	// cb is the callback, over bytecode values (converted for the evaluator)
	cb   func(args []bytecode.Value) (bytecode.Value, error)
	args []bytecode.Value // without the closure
	fnAt int              // position of the closure among the arguments
}

func TestListHOFParityWithEvaluator(t *testing.T) {
	eq := func(want int64) func([]bytecode.Value) (bytecode.Value, error) {
		return func(a []bytecode.Value) (bytecode.Value, error) { return bytecode.NewBool(a[0].Int == want), nil }
	}
	digits := func(a []bytecode.Value) (bytecode.Value, error) { // foldr: acc*10 + x
		return bytecode.NewInt(a[1].Int*10 + a[0].Int), nil
	}
	running := func(a []bytecode.Value) (bytecode.Value, error) { // mapAccumL: (st*x, st+x)
		return bytecode.NewTuple([]bytecode.Value{bytecode.NewInt(a[0].Int * a[1].Int), bytecode.NewInt(a[0].Int + a[1].Int)}), nil
	}
	double := func(a []bytecode.Value) (bytecode.Value, error) { return bytecode.NewInt(a[0].Int * 2), nil }
	upTo := func(a []bytecode.Value) (bytecode.Value, error) { // takeFlatMap: x -> [0..x mod 3), a range or []
		if n := int(a[0].Int % 3); n > 0 {
			return bytecode.NewRangeList(0, n), nil
		}
		return ints(), nil
	}
	tail := bytecode.NewRangeList(0, 9)
	lists := []bytecode.Value{tail.ListTail(2), ints(), ints(4), ints(1, 7, 7, 3), ints(3, 1, 4, 1, 5, 9, 2, 6)}
	var cases []hofParityCase
	for i, xs := range lists {
		for _, want := range []int64{1, 7, 42} {
			cases = append(cases,
				hofParityCase{fmt.Sprintf("any/%d/%d", i, want), "__list_any", hofBuiltinListAny, eq(want), []bytecode.Value{xs}, 0},
				hofParityCase{fmt.Sprintf("findIndex/%d/%d", i, want), "__list_findIndex", hofBuiltinListFindIndex, eq(want), []bytecode.Value{xs}, 0})
		}
		cases = append(cases,
			hofParityCase{fmt.Sprintf("foldr/%d", i), "__list_foldr", hofBuiltinListFoldr, digits, []bytecode.Value{bytecode.NewInt(0), xs}, 0},
			hofParityCase{fmt.Sprintf("mapAccumL/%d", i), "__list_mapAccumL", hofBuiltinListMapAccumL, running, []bytecode.Value{bytecode.NewInt(1), xs}, 0})
		for _, n := range []int64{-1, 0, 1, 2, 3, 99, math.MaxInt64} {
			cases = append(cases,
				hofParityCase{fmt.Sprintf("takeMap/%d/%d", i, n), "__list_takeMap", hofBuiltinListTakeMap, double, []bytecode.Value{i64(n), xs}, 1},
				hofParityCase{fmt.Sprintf("takeFlatMap/%d/%d", i, n), "__list_takeFlatMap", hofBuiltinListTakeFlatMap, upTo, []bytecode.Value{i64(n), xs}, 1})
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var vmTrace, evTrace []string
			caller := mockCaller(func(a []bytecode.Value) (bytecode.Value, error) {
				vmTrace = append(vmTrace, fmt.Sprint(a))
				return c.cb(a)
			})
			vmOut, err := c.vm(caller, slices.Insert(slices.Clone(c.args), c.fnAt, dummyClosure))
			if err != nil {
				t.Fatalf("vm: %v", err)
			}

			spec, ok := builtins.GetSpec(c.ir[1:])
			if !ok {
				t.Fatalf("%s is not registered for the evaluator", c.ir[1:])
			}
			ctx := effects.NewEffContext(nil)
			callN := func(_ eval.Value, args []eval.Value) (eval.Value, error) {
				bargs := make([]bytecode.Value, len(args))
				for i, a := range args {
					if bargs[i], err = EvalToBytecode(a); err != nil {
						return nil, err
					}
				}
				evTrace = append(evTrace, fmt.Sprint(bargs))
				r, err := c.cb(bargs)
				if err != nil {
					return nil, err
				}
				return BytecodeToEval(r)
			}
			ctx.FnCallerN = callN
			ctx.FnCaller = func(fn eval.Value, arg eval.Value) (eval.Value, error) { return callN(fn, []eval.Value{arg}) }
			var evArgs []eval.Value
			for _, a := range c.args {
				ea, err := BytecodeToEval(a)
				if err != nil {
					t.Fatal(err)
				}
				evArgs = append(evArgs, ea)
			}
			evArgs = slices.Insert(evArgs, c.fnAt, eval.Value(&eval.BuiltinFunction{Name: "cb"}))
			evOut, err := spec.Impl(ctx, evArgs)
			if err != nil {
				t.Fatalf("evaluator: %v", err)
			}

			vmAsEval, err := BytecodeToEvalForDisplay(vmOut)
			if err != nil {
				t.Fatal(err)
			}
			if vmAsEval.String() != evOut.String() {
				t.Errorf("result: vm %s, evaluator %s", vmAsEval, evOut)
			}
			if strings.Join(vmTrace, ";") != strings.Join(evTrace, ";") {
				t.Errorf("callback calls differ:\n vm  %v\n eval %v", vmTrace, evTrace)
			}
		})
	}
}

func TestListHOFErrors(t *testing.T) {
	boom := fmt.Errorf("boom")
	failing := mockCaller(func([]bytecode.Value) (bytecode.Value, error) { return bytecode.Value{}, boom })
	notBool := mockCaller(func([]bytecode.Value) (bytecode.Value, error) { return bytecode.NewInt(1), nil })
	for _, f := range []HOFBuiltinFunc{hofBuiltinListAny, hofBuiltinListFindIndex} {
		if _, err := f(failing, []bytecode.Value{dummyClosure, ints(1)}); err == nil || !strings.Contains(err.Error(), "boom") {
			t.Errorf("callback error not propagated: %v", err)
		}
		if _, err := f(notBool, []bytecode.Value{dummyClosure, ints(1)}); err == nil || !strings.Contains(err.Error(), "must return bool") {
			t.Errorf("non-bool predicate: %v", err)
		}
		if _, err := f(notBool, []bytecode.Value{dummyClosure, bytecode.NewInt(1)}); err == nil {
			t.Error("non-list accepted")
		}
	}
	if _, err := hofBuiltinListMapAccumL(notBool, []bytecode.Value{dummyClosure, bytecode.NewInt(0), ints(1)}); err == nil || !strings.Contains(err.Error(), "pair") {
		t.Errorf("non-pair step: %v", err)
	}
	if _, err := hofBuiltinListFoldr(failing, []bytecode.Value{dummyClosure, bytecode.NewInt(0), ints(1)}); err == nil {
		t.Error("foldr swallowed a callback error")
	}
}

// The callbacks must cost no heap allocation of the builtin's own, however long
// the input (#1501).
func TestTakeAllocatesPerCallNotPerElement(t *testing.T) {
	same := mockCaller(func(a []bytecode.Value) (bytecode.Value, error) { return a[0], nil })
	one := ints(7)
	single := mockCaller(func([]bytecode.Value) (bytecode.Value, error) { return one, nil })
	for _, c := range []struct {
		name   string
		f      HOFBuiltinFunc
		caller ClosureCaller
	}{{"takeMap", hofBuiltinListTakeMap, same}, {"takeFlatMap", hofBuiltinListTakeFlatMap, single}} {
		args := []bytecode.Value{i64(10000), dummyClosure, bytecode.NewRangeList(0, 20000)}
		if got := testing.AllocsPerRun(10, func() {
			if _, err := c.f(c.caller, args); err != nil {
				t.Fatal(err)
			}
		}); got > 4 {
			t.Errorf("%s over 10000 elements: %v allocations, want a constant few", c.name, got)
		}
	}
	// A prefix of a long range must not build the range (32 MB here; kept small
	// so that a regression fails the test and not the machine).
	long := mockCaller(func([]bytecode.Value) (bytecode.Value, error) { return bytecode.NewRangeList(0, 1<<20), nil })
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	out, err := hofBuiltinListTakeFlatMap(long, []bytecode.Value{i64(3), dummyClosure, ints(1, 2)})
	runtime.ReadMemStats(&after)
	if err != nil || out.String() != "[0, 1, 2]" {
		t.Errorf("takeFlatMap over a long range = %.80s, %v", out, err)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 8<<20 {
		t.Errorf("a 3-element prefix of a long range allocated %d bytes", n)
	}
}

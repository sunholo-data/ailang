package runner

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/pipeline"
	program "github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

// kernelProgram compiles the module bench/<name> to an image of all its functions.
func kernelProgram(tb testing.TB, name, src string) *entryImage {
	tb.Helper()
	dir := filepath.Join(tb.TempDir(), "bench")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		tb.Fatal(err)
	}
	tb.Chdir(filepath.Dir(dir))
	file := "bench/" + name + ".ail"
	src = "module bench/" + name + "\n" + src
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		tb.Fatal(err)
	}
	res, err := pipeline.Run(pipeline.Config{Mode: pipeline.ModeCheck, TransientRoot: true}, pipeline.Source{Filename: file, Code: src})
	if err != nil {
		tb.Fatalf("%v\n%s", err, src)
	}
	prog, err := lowerResult(res, name)
	if err != nil {
		tb.Fatal(err)
	}
	img, err := compiler.Compile(prog)
	if err != nil {
		tb.Fatal(err)
	}
	return &entryImage{Code: &program.Code{Image: img, Source: prog}}
}

// kernelCall runs fn, whose body should be one call: that is where the VM enters
// compiled code. o is nil for the plain VM.
func kernelCall(tb testing.TB, e *entryImage, o *kernel.Options, ctx context.Context, fn string, args ...bytecode.Value) (bytecode.Value, error) {
	tb.Helper()
	machine := vm.NewVM(e.Image)
	machine.Effects = &effects.EffContext{GoCtx: ctx}
	if o != nil {
		defer attachKernels(machine, e, nil, *o).close()
	}
	for _, p := range e.Image.Prototypes {
		if strings.HasSuffix(p.Name, "."+fn) && strings.HasPrefix(p.Name, "bench/") {
			return machine.Run(p, args)
		}
	}
	tb.Fatalf("no function %s", fn)
	return bytecode.Value{}, nil
}

// engines are a VM that enters compiled code and one that does not. They are kept
// between calls, because compiling takes most of the time, but only until an error:
// a VM does not enter a compiled function again after that.
type engines struct {
	image           *entryImage
	plain, compiled *vm.VM
	free            func()
	heat            *vm.Heat      // nil: compile everything at once
	stress          bool          // free memory at every chance, and overwrite it
	patience        time.Duration // if not 0, skip a call that takes the VM longer
	skipped         int
	modules         int // compiled so far, up to the last renew
}

func bothEngines(tb testing.TB, e *entryImage) *engines { return enginesWith(tb, e, false) }

func enginesWith(tb testing.TB, e *entryImage, stress bool) *engines {
	b := &engines{image: e, free: func() {}, stress: stress}
	b.renew()
	tb.Cleanup(func() { b.free() })
	return b
}

func (b *engines) renew() {
	b.free()
	b.plain, b.compiled = vm.NewVM(b.image.Image), vm.NewVM(b.image.Image)
	for _, m := range []*vm.VM{b.plain, b.compiled} {
		m.Effects = &effects.EffContext{GoCtx: context.Background()}
	}
	k := attachKernels(b.compiled, b.image, b.heat, kernel.Options{Stress: b.stress})
	b.free = func() { b.modules += len(k.modules); k.close() }
}

func sameOnBoth(tb testing.TB, on *engines, fn string, args ...bytecode.Value) (failed bool) {
	tb.Helper()
	i := slices.IndexFunc(on.image.Image.Prototypes, func(p *bytecode.FuncPrototype) bool {
		return strings.HasPrefix(p.Name, "bench/") && strings.HasSuffix(p.Name, "."+fn)
	})
	if i < 0 {
		tb.Fatalf("no function %s", fn)
	}
	if on.patience > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), on.patience)
		defer cancel()
		on.plain.Effects = &effects.EffContext{GoCtx: ctx}
	}
	a, errA := on.plain.Run(on.image.Image.Prototypes[i], args)
	if on.patience > 0 && errA != nil && strings.Contains(errA.Error(), context.DeadlineExceeded.Error()) {
		on.skipped++
		on.renew()
		return false
	}
	b, errB := on.compiled.Run(on.image.Image.Prototypes[i], args)
	if errA != nil || errB != nil {
		on.renew()
	}
	if fmt.Sprint(errA) != fmt.Sprint(errB) {
		tb.Fatalf("%s: errors differ\n vm:       %v\n compiled: %v", fn, errA, errB)
	}
	if errA == nil && (a.Tag != b.Tag || vm.Show(a) != vm.Show(b)) {
		tb.Fatalf("%s: results differ\n vm:       %s\n compiled: %s", fn, vm.Show(a), vm.Show(b))
	}
	return errA != nil
}

func mustCompile(tb testing.TB, e *entryImage, fns ...string) {
	tb.Helper()
	why := kernel.Explain(e.Source)
	for _, fn := range fns {
		found := false
		for name, reason := range why {
			if strings.HasPrefix(name, "bench/") && strings.HasSuffix(name, "."+fn) {
				found = true
				if reason != "" {
					tb.Errorf("%s is not compiled: %s", fn, reason)
				}
			}
		}
		if !found {
			tb.Errorf("no word about %s", fn)
		}
	}
}

func intArray(xs ...int64) bytecode.Value { return bytecode.NewIntArray(xs) }

// TestKernelOperators is TST-KERNEL-02: every operator on edge values.
func TestKernelOperators(t *testing.T) {
	ops := []struct{ name, sig, body string }{
		{"add", "a: int, b: int) -> int", "a + b"}, {"sub", "a: int, b: int) -> int", "a - b"},
		{"mul", "a: int, b: int) -> int", "a * b"}, {"div", "a: int, b: int) -> int", "a / b"},
		{"rem", "a: int, b: int) -> int", "a % b"}, {"shl", "a: int, b: int) -> int", "a << b"},
		{"shr", "a: int, b: int) -> int", "a >> b"}, {"bor", "a: int, b: int) -> int", "bitwiseOr(a, b)"},
		{"neg", "a: int, b: int) -> int", "-a - (if b > 0 then b else 0)"},
		{"short", "a: int, b: int) -> bool", "b != 0 && a / b > 1"},
		{"either", "a: int, b: int) -> bool", "b == 0 || a % b == 1"},
		{"consts", "a: int, b: int) -> int", "a / 7 + b % 10 + a / -1 + (a >> 3) + absInt(b)"},
		{"fadd", "a: float, b: float) -> float", "a + b * 2.0"}, {"fdiv", "a: float, b: float) -> float", "a / b"},
		{"fneg", "a: float, b: float) -> float", "-a - b"}, {"flt", "a: float, b: float) -> bool", "a < b"},
		{"feq", "a: float, b: float) -> bool", "a == b"}, {"fne", "a: float, b: float) -> bool", "a != b"},
		{"fge", "a: float, b: float) -> bool", "a >= b"},
		{"toint", "a: float, b: float) -> int", "floatToInt(a) + floatToInt(b)"},
		{"fmath2", "a: float, b: float) -> float", "pow(a, b) + atan2(a, b) + asin(a) + acos(b) + sinh(a) + cosh(b) + asinh(a) + acosh(b) + atanh(a) + expm1(b) + log1p(a) + tanh(b)"},
		{"fspec1", "a: float, b: float) -> float", "lgamma(a) + erf(a) + erfc(b) + log2(a) + cbrt(b)"},
		{"fspec2", "a: float, b: float) -> float", "hypot(a, b) + copysign(a, b)"},
		{"fisinf", "a: float, b: float) -> bool", "isInf(a) || isInf(b)"},
		{"fisfin", "a: float, b: float) -> bool", "isFinite(a) && isFinite(b)"},
		{"fpow", "a: float, b: float) -> float", "pow(a, b)"},
		{"fatan2", "a: float, b: float) -> float", "atan2(a, b)"},
		{"fmath", "a: float, b: float) -> float", "sqrt(a) + sin(b) + exp(a) * log(b) + floor(a) + round(b) + absFloat(a)"},
	}
	src := "import std/math (bitwiseOr, absInt, floatToInt, sqrt, sin, exp, log, floor, round, absFloat, pow, atan2, asin, acos, sinh, cosh, asinh, acosh, atanh, expm1, log1p, tanh, lgamma, erf, erfc, log2, cbrt, hypot, copysign, isInf, isFinite)\n"
	var names []string
	for _, o := range ops {
		src += fmt.Sprintf("pure func %s(%s = %s\nexport pure func go_%s(%s = %s(a, b)\n", o.name, o.sig, o.body, o.name, o.sig, o.name)
		names = append(names, o.name)
	}
	e := kernelProgram(t, "ops", src)
	mustCompile(t, e, names...)
	on := bothEngines(t, e)
	ints := []int64{0, 1, -1, 2, 7, 63, 64, 65, -64, math.MaxInt64, math.MinInt64, 1 << 40, -1234567}
	floats := []float64{0, math.Copysign(0, -1), 1.5, -2.25, math.Inf(1), math.Inf(-1), math.NaN(), 1e308, 5e-324, 1 << 63, -(1 << 63), 9.3e18}
	failed := 0
	for _, o := range ops {
		check := func(a, b bytecode.Value) {
			if sameOnBoth(t, on, "go_"+o.name, a, b) {
				failed++
			}
		}
		if strings.Contains(o.sig, "a: int") {
			for _, a := range ints {
				for _, b := range ints {
					check(bytecode.NewInt(a), bytecode.NewInt(b))
				}
			}
			continue
		}
		for _, a := range floats {
			for _, b := range floats {
				check(bytecode.NewFloat(a), bytecode.NewFloat(b))
			}
		}
	}
	if failed < 50 {
		t.Errorf("only %d failing calls: the error paths are not covered", failed)
	}
}

const kernelLists = `import std/array as A
import std/list as L
type P = {x: float, n: int, ok: bool}
type Grade = Low | Mid | High deriving (Eq)
type Shape = Dot | Circle(float) | Rect(float, float)
type Item = {g: Grade, s: Shape, n: int}

pure func grade(n: int) -> Grade = if n % 3 == 0 then Low else if n % 3 == 1 then Mid else High
pure func shape(n: int) -> Shape = if n % 3 == 0 then Dot else if n % 3 == 1 then Circle(intToFloat(n)) else Rect(1.5, intToFloat(n))
pure func area(s: Shape) -> float = match s { Dot => 0.0, Circle(r) => r * r * 3.0, Rect(w, h) if w > h => w, Rect(w, h) => w * h }
pure func items(n: int) -> [Item] = L.map(\i. {g: grade(i), s: shape(i / 2), n: i}, L.range(0, n))
export pure func go_items(n: int) -> [Item] = items(n)
pure func graded(n: int) -> (float, Grade) =
  L.foldl(\s it. match s { (t, g) => (t + area(it.s) + (match it.g { Low => 1.0, _ => 0.5 }), if it.g == g || it.g != High then it.g else g) }, (0.0, High), items(n))
export pure func go_graded(n: int) -> (float, Grade) = graded(n)
pure func only(g: Grade) -> int = match g { Low => 1, Mid => 10 / 0, High => 3 }
pure func partial(n: int) -> int = L.foldl(\s i. s + only(grade(i * 3 / 2)), 0, L.range(0, n))
export pure func go_partial(n: int) -> int = partial(n)
pure func dot(n: int) -> int = L.foldl(\s x. s + x, 0, L.zipWith(\a b. a * 3 - b + n, L.range(0, n), L.map(\i. i * i, L.range(0, 5))))
export pure func go_dot(n: int) -> int = dot(n)
pure func unasked(n: int) -> int = L.foldl(\t x. t + x, 0, L.zipWith(\a b. a + b, L.range(0, 1), L.map(\it. match it.g { Low => 1, Mid => 2, High => 10 / (n - 4) }, items(n))))
export pure func go_unasked(n: int) -> int = unasked(n)
pure func unasked2(n: int) -> int = L.foldl(\t x. t + x, 0, L.zipWith(\a b. a + b, L.range(0, 1), L.map(\it. match it.g { Low => 1, _ => 10 / (n - 4) }, items(n))))
export pure func go_unasked2(n: int) -> int = unasked2(n)
pure func failing(n: int) -> int = L.length(L.zipWith(\a b. 10 / (a - b), L.range(0, n), L.range(3, 9)))
export pure func go_failing(n: int) -> int = failing(n)
pure func count(xs: [Shape], n: int) -> int = L.foldl(\s x. match x { Dot => s, Circle(_) => s + n, Rect(_, h) => s + floatToInt(h) }, 0, xs)
export pure func go_count(n: int) -> int = count(L.map(shape, L.range(0, n)), n)

-- The error of a map comes before the errors of what uses its elements.
pure func order(n: int) -> int =
  L.foldl(\s v. s + 10 / v, 0, L.map(\i. 100 / (5 - i), L.range(-3, n)))
export pure func go_order(n: int) -> int = order(n)
pure func unused(n: int) -> int = { let xs = L.map(\i. 1 / (i - 2), L.range(0, n)); n }
export pure func go_unused(n: int) -> int = unused(n)

-- zip never asks for the element that fails, and it fails all the same.
pure func hidden(n: int) -> int = L.foldl(\s p. match p { (x, y) => s + x * y }, 0, L.zip(L.map(\i. 9 / (i - 3), L.range(0, n)), [1, 2]))
export pure func go_hidden(n: int) -> int = hidden(n)

-- The list made in each turn is longer than the last, over a list that stays.
pure func longer(a: [int], n: int) -> int =
  if n == 0 then L.foldl(\s x. s * 31 + x, 7, a)
  else {
    let t = L.map(\x. x * n, L.range(0, 60 - n));
    if L.foldl(\s x. s + x, n, t) % 3 == 0 then longer(L.map(\x. x + L.length(t), a), n - 1) else longer(a, n - 1)
  }
export pure func go_longer(n: int) -> int = longer(L.range(0, 50), n)

-- Two lists that take turns to change.
pure func turns(a: [int], b: [int], n: int) -> int =
  if n == 0 then L.foldl(\s x. s * 31 + x, 7, a) + L.foldl(\s x. s * 17 + x, 3, b)
  else if n % 2 == 0 then turns(L.map(\x. x + n, a), b, n - 1)
  else turns(a, L.map(\x. x * 2 + n, b), n - 1)
export pure func go_turns(n: int) -> int = turns(L.range(0, 50), L.range(3, 40), n)

-- One list changes in some turns only, and others are made in between.
pure func some(a: [int], b: [int], n: int) -> [int] =
  if n == 0 then L.map(\p. match p { (x, y) => x * 3 + y }, L.zip(a, b))
  else {
    let t = L.map(\x. x * n, b);
    if L.foldl(\s x. s + x, 0, t) % 3 == 0 then some(a, b, n - 1) else some(L.map(\x. x + 1, a), b, n - 1)
  }
export pure func go_some(n: int) -> [int] = some(L.range(0, 9), L.range(5, 20), n)

pure func sum(xs: [int], acc: int) -> int = match xs { [] => acc, x :: rest => sum(rest, acc * 3 + x) }
export pure func go_sum(n: int) -> int = sum(L.map(\i. i * i, L.range(0, n)), 1)

pure func step(p: P, k: int) -> P = {p | x: p.x * 1.5 + intToFloat(k), n: p.n + k, ok: not p.ok}
pure func walk(ps: [P], n: int) -> [P] = if n <= 0 then ps else walk(L.map(\p. step(p, n), ps), n - 1)
export pure func go_walk(n: int) -> [P] =
  walk(L.map(\i. {x: intToFloat(i), n: i, ok: i % 2 == 0}, L.range(0, n)), n % 7)

pure func acc(xs: [int], n: int) -> ([int], (int, bool)) =
  L.mapAccumL(\s x. match s { (t, b) => (t * x + n, (t + x, not b)) }, (n, true), xs)
export pure func go_acc(n: int) -> ([int], (int, bool)) = acc(L.range(0, n), n)

pure func grow(n: int) -> Array[int] =
  L.foldl(\a i. A.fromList(L.map(\x. x * 3 + i, A.toList(a))), A.fromList(L.range(0, 64)), L.range(0, n))
export pure func go_grow(n: int) -> Array[int] = grow(n)

pure func nested(n: int) -> [int] =
  L.map(\i. L.foldl(\s j. s + i * j, 0, L.map(\k. k + i, L.range(0, i))), L.range(0, n))
export pure func go_nested(n: int) -> [int] = nested(n)

pure func deep(n: int, k: int) -> int = if n <= 0 then A.get(A.fromList([k, 1]), 0) else 1 + deep(n - 1, k)
export pure func go_deep(n: int, k: int) -> int = deep(n, k)
`

func TestKernelLists(t *testing.T) {
	for _, stress := range []bool{false, true} {
		t.Run(fmt.Sprint("stress=", stress), func(t *testing.T) { kernelListsOn(t, stress) })
	}
}

func kernelListsOn(t *testing.T, stress bool) {
	src := strings.Replace(kernelLists, "import std/list as L\n", "import std/list as L\nimport std/math (intToFloat, floatToInt)\n", 1)
	e := kernelProgram(t, "lists", src)
	mustCompile(t, e, "order", "unused", "hidden", "longer", "some", "sum", "step", "walk", "acc", "grow", "nested", "deep",
		"items", "graded", "partial", "dot", "unasked", "unasked2", "failing", "count", "area", "shape")
	mustCompile(t, e, "turns")
	on := enginesWith(t, e, stress)
	for _, fn := range []string{"order", "unused", "hidden", "longer", "turns", "some", "sum", "walk", "acc", "grow", "nested", "items", "graded", "partial", "dot", "unasked", "unasked2", "failing", "count"} {
		for _, n := range []int64{0, 1, 2, 3, 4, 5, 6, 7, 40, 41} {
			sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n))
		}
	}
	// The recursion limit, to the frame.
	for n := int64(vm.DefaultMaxStack) - 15; n < int64(vm.DefaultMaxStack)+5; n++ {
		on.renew() // near the limit the VM takes over, which is no error
		sameOnBoth(t, on, "go_deep", bytecode.NewInt(n), bytecode.NewInt(4))
	}
}

// TestKernelMemoryLimit is TST-KERNEL-10: compiled code that runs out of memory
// must not show.
func TestKernelMemoryLimit(t *testing.T) {
	e := kernelProgram(t, "mem", `import std/array as A
import std/list as L
pure func total(a: Array[int], n: int) -> int = L.foldl(\s i. s + A.get(a, i), n, L.range(0, A.length(a)))
export pure func go_total(a: Array[int], n: int) -> int = total(a, n)
pure func make(n: int) -> Array[int] = A.fromList(L.map(\i. i * 2, L.range(0, n)))
export pure func go_make(n: int) -> Array[int] = make(n)
pure func one(i: int) -> int = L.length(A.toList(A.fromList(L.map(\k. k + i, L.range(0, 200)))))
pure func folds(n: int) -> int = L.foldl(\s i. s + L.length(A.toList(make(200))) + i, 0, L.range(0, n))
pure func maps(n: int) -> int = L.length(L.map(\i. A.get(make(200), i % 200), L.range(0, n)))
pure func tails(n: int) -> int = if n == 0 then one(n) else if A.get(make(200), 3) == n then 5 else tails(n - 1)
`)
	mustCompile(t, e, "total", "make", "folds", "maps", "tails")
	small := &kernel.Options{MaxPages: 2}
	// 5,000 turns that each make and drop a list of 200 fit in 128 KB.
	loops, err := kernel.Compile(e.Source, *small)
	if err != nil {
		t.Fatal(err)
	}
	defer loops.Close()
	for _, fn := range []string{"folds", "maps", "tails"} {
		if _, out, err := loops.Funcs["bench/mem."+fn].Call(context.Background(), []bytecode.Value{bytecode.NewInt(5000)}, 1, 1000); out != kernel.Done || err != nil {
			t.Errorf("%s: %v, %v: memory is not given back", fn, out, err)
		}
	}
	ctx := context.Background()
	big := intArray(make([]int64, 100_000)...)
	if v, err := kernelCall(t, e, small, ctx, "go_total", big, bytecode.NewInt(5)); err != nil || v.Int != 5 {
		t.Errorf("arguments that do not fit: %v, %v", v, err)
	}
	if v, err := kernelCall(t, e, small, ctx, "go_make", bytecode.NewInt(50_000)); err != nil || v.AsArray().Len() != 50_000 {
		t.Errorf("an array that does not fit: %v", err)
	}
	m, err := kernel.Compile(e.Source, *small)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for fn, args := range map[string][]bytecode.Value{"total": {big, bytecode.NewInt(5)}, "make": {bytecode.NewInt(50_000)}} {
		if _, out, err := m.Funcs["bench/mem."+fn].Call(ctx, args, 1, 1000); out != kernel.Limit || err != nil {
			t.Errorf("%s: %v, %v: the limit was not met, so this test proves nothing", fn, out, err)
		}
	}
}

const kernelEndless = `import std/list as L
pure func spin(n: int, k: int) -> int = if n == -1 then k else spin((n + 1) % 1000, k + n)
export pure func go_spin(n: int, k: int) -> int = spin(n, k)
pure func count(n: int, k: int) -> int = L.foldl(\s i. s * 3 + i, k, L.range(0, n))
export pure func go_count(n: int, k: int) -> int = count(n, k)
`

// orExit ends the process if the test takes too long. Nothing less ends one whose
// compiled code never comes back to Go.
func orExit(t *testing.T) (stop func()) {
	timer := time.AfterFunc(60*time.Second, func() {
		fmt.Fprintf(os.Stderr, "FAIL: %s: compiled code did not stop\n", t.Name())
		os.Exit(1)
	})
	return func() { timer.Stop() }
}

// TestKernelStops is TST-KERNEL-08: a cancelled run ends, also inside a loop.
func TestKernelStops(t *testing.T) {
	defer orExit(t)()
	e := kernelProgram(t, "endless", kernelEndless)
	for fn, n := range map[string]int64{"go_spin": 0, "go_count": 1 << 50} {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		start := time.Now()
		_, err := kernelCall(t, e, &kernel.Options{}, ctx, fn, bytecode.NewInt(n), bytecode.NewInt(1))
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: %v", fn, err)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%s stopped only after %v", fn, took)
		}
	}
}

// TestKernelLetsGoRun is TST-KERNEL-06: a long compiled loop does not hold up a
// collection. Without poll this waits for the whole loop.
func TestKernelLetsGoRun(t *testing.T) {
	defer orExit(t)()
	e := kernelProgram(t, "endless", kernelEndless)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() {
		_, err := kernelCall(t, e, &kernel.Options{}, ctx, "go_spin", bytecode.NewInt(0), bytecode.NewInt(1))
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	collected := make(chan bool)
	go func() { runtime.GC(); close(collected) }()
	select {
	case <-collected:
	case <-time.After(20 * time.Second):
		t.Error("a collection could not run during a compiled loop")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("the loop ended by itself: %v", err)
	}
}

// TestKernelNotWorthwhile: a short loop over a long array costs more here than
// on the VM, because the array is copied each time. Such a function is left.
func TestKernelNotWorthwhile(t *testing.T) {
	e := kernelProgram(t, "short", `import std/array as A
import std/list as L
pure func near(a: Array[int], i: int) -> int = L.foldl(\s k. s + A.get(a, i + k), 0, L.range(0, 3))
export pure func go_near(a: Array[int], i: int) -> int = near(a, i)
-- Looking for elements is no more work for the VM than for compiled code.
pure func free(rows: Array[[int]], i: int) -> [int] = L.filter(\d. not L.contains(A.get(rows, i), d), L.range(20, 50))
pure func rowIs(rows: Array[[int]], i: int) -> bool = L.contains(A.toList(rows), L.take(99, A.get(rows, i)) ++ [99])
`)
	m, err := kernel.Compile(e.Source, kernel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	a := intArray(make([]int64, 100_000)...)
	rows := make([]bytecode.Value, 80)
	for i := range rows {
		rows[i] = randomInts(rand.New(rand.NewSource(1)), 100, 9)
	}
	for fn, arg := range map[string]bytecode.Value{"near": a, "free": bytecode.NewArray(rows), "rowIs": bytecode.NewArray(rows)} {
		f, calls := m.Funcs["bench/short."+fn], 0
		for ; f.Worthwhile() && calls < 5000; calls++ {
			if _, out, err := f.Call(context.Background(), []bytecode.Value{arg, bytecode.NewInt(1)}, 1, 1000); out != kernel.Done || err != nil {
				t.Fatal(out, err)
			}
		}
		if calls > 200 {
			t.Errorf("%s: still in use after %d calls", fn, calls)
		}
	}
}

// TestKernelRandomPrograms makes programs from a fixed seed and compares every
// function on random arguments.
func TestKernelRandomPrograms(t *testing.T) {
	for _, stress := range []bool{false, true} {
		t.Run(fmt.Sprint("stress=", stress), func(t *testing.T) {
			randomPrograms(t, stress, false)
		})
	}
	// Results and errors do not depend on when something is compiled.
	t.Run("hot", func(t *testing.T) { randomPrograms(t, false, true) })
}

func randomPrograms(t *testing.T, stress, hot bool) {
	programs := 60
	if n, err := strconv.Atoi(os.Getenv("KERNEL_PROGRAMS")); err == nil {
		programs = n
	}
	compiled, functions, calls, failed, skipped, modules := 0, 0, 0, 0, 0, 0
	reasons := map[string]int{}
	first, _ := strconv.Atoi(os.Getenv("KERNEL_SEED"))
	for seed := first; seed < first+programs; seed++ {
		g := &programGen{r: rand.New(rand.NewSource(int64(seed)))}
		src := g.program()
		e := kernelProgram(t, "random", src)
		if os.Getenv("KERNEL_SEED") != "" {
			fmt.Fprintln(os.Stderr, "seed", seed)
		}
		on, why := enginesWith(t, e, stress), kernel.Explain(e.Source)
		on.patience = 2 * time.Second
		if hot { // compile at another moment in each program
			on.heat = &vm.Heat{From: seed % 7, Every: 1 + seed%5, Due: 1 + seed%4, Budget: 5 * (1 + seed%3)}
			on.renew()
		}
		for i, f := range g.funcs {
			functions++
			if why["bench/random."+f.name] == "" {
				compiled++
			} else {
				reasons[why["bench/random."+f.name]]++
			}
			for range 6 {
				calls++
				func() {
					defer func() {
						if t.Failed() {
							t.Logf("seed %d, function %d\n%s", seed, i, src)
						}
					}()
					if sameOnBoth(t, on, "go_"+f.name, bytecode.NewInt(g.smallInt()), bytecode.NewInt(g.smallInt())) {
						failed++
					}
				}()
			}
		}
		skipped += on.skipped
		on.free() // not at the end of the test: hundreds of engines fill the machine
		on.free = func() {}
		modules += on.modules
	}
	t.Logf("%d of %d functions compiled, %d calls, %d of them errors, %d too slow on the VM, %d modules", compiled, functions, calls, failed, skipped, modules)
	for r, n := range reasons {
		t.Logf("%3d %s", n, r)
	}
	if compiled < functions*8/10 || failed == 0 || failed > calls*8/10 || skipped > calls/10 || modules < programs {
		t.Error("the generator no longer covers what it should")
	}
}

const kernelNested = `import std/array as A
import std/list as L
type Row = [int]
type Two = {a: [int], b: Array[int], n: int}
pure func build(n: int, acc: [int]) -> [int] = if n == 0 then acc else build(n - 1, n * n :: acc)
export pure func go_build(n: int) -> [int] = build(n, [])
pure func twice(xs: [int], n: int) -> ([int], [int], [int]) = { let a = 1 :: xs; let b = 2 :: xs; (a, 3 :: a, if n > 3 then b else xs) }
export pure func go_twice(n: int) -> ([int], [int], [int]) = twice(build(n, []), n)
pure func rows(n: int) -> [Row] = L.map(\i. build(i, [i]), L.range(0, n))
export pure func go_rows(n: int) -> [Row] = rows(n)
pure func split(xs: [int]) -> ([int], [int]) = match xs { [] => ([], []), x :: rest => { let (a, b) = split(rest); (x :: b, a) } }
export pure func go_split(n: int) -> ([int], [int]) = split(build(n, []))
pure func pivot(best: Row, others: [Row], seen: [Row]) -> (Row, [Row]) = match others {
  [] => (best, seen),
  r :: rest => if L.headOr(r, 0) % 5 > L.headOr(best, 0) % 5 then pivot(r, rest, best :: seen) else pivot(best, rest, r :: seen)
}
export pure func go_pivot(n: int) -> (Row, [Row]) = pivot([7, n], rows(n), [])
pure func churn(rs: [Row], n: int) -> [Row] = if n == 0 then rs else churn(L.map(\r. n :: L.take(20, r), L.reverse(rs)), n - 1)
export pure func go_churn(n: int) -> [Row] = churn(rows(n), n * 9)
pure func place(n: int, left: int, placed: [int]) -> [[int]] = if left == 0 then [placed] else
  L.flatMap(\c. place(n, left - 1, c :: placed), L.filter(\c. L.all(\p. p != c && (p + c) % 7 != 3, placed), L.range(0, n)))
export pure func go_place(n: int) -> [[int]] = place(n % 6, n % 6, [])
pure func evens(rs: [Row]) -> [Row] = L.filter(\r. L.length(1 :: r) % 2 == 0, L.map(\r. L.map(\x. x + 1, r), rs))
export pure func go_evens(n: int) -> [Row] = evens(rows(n))
pure func two(t: Two, k: int) -> Two = if k == 0 then t else two({t | a: k :: t.a, b: A.fromList(t.a), n: t.n + A.length(t.b)}, k - 1)
export pure func go_two(n: int) -> Two = two({a: [], b: A.fromList([n]), n: 0}, n)
pure func ends(xs: [int], k: int) -> [int] = [L.headOr(xs, -1), L.lastOr(xs, -2), L.nthOr(xs, k, -3), L.nthOr(xs, -k, -4)] ++ L.drop(k, xs) ++ L.take(k, xs) ++ L.drop(-k, xs) ++ L.take(-k, xs)
export pure func go_ends(n: int) -> [int] = ends(build(n, []), n / 2)
pure func early(n: int) -> (bool, bool) = (L.any(\x. 12 / (x - 4) == 6, L.range(0, n)), L.all(\x. 12 / (x - 5) < 0, L.range(0, n)))
export pure func go_early(n: int) -> (bool, bool) = early(n)
pure func scan(n: int) -> ([Row], int) = L.mapAccumL(\s i. (build(s % 5, [i]), (s * 3 + 1) % 1000), 1, L.range(0, n))
export pure func go_scan(n: int) -> ([Row], int) = scan(n)
pure func carry(n: int) -> ([int], [Row]) = L.mapAccumL(\s i. (L.length(s), build(i, []) :: s), [], L.range(0, n))
export pure func go_carry(n: int) -> ([int], [Row]) = carry(n)
pure func gather(n: int) -> [Row] = L.foldl(\acc r. if L.length(r) % 3 == 0 then acc else (n :: r) :: acc, [], rows(n))
export pure func go_gather(n: int) -> [Row] = gather(n)
pure func shared(rs: [Row]) -> [[Row]] = L.map(\r. [r, r, L.headOr(rs, [])], rs)
export pure func go_shared(n: int) -> [[Row]] = shared(rows(n))
pure func given(rs: [Row], n: int) -> (Row, int) = (L.headOr(L.reverse(rs), []), L.foldl(\s r. s * 3 + L.length(r), n, rs))
export pure func go_given(n: int) -> (Row, int) = { let r = [n, 2]; given([r, r, [], r], n) }
pure func repeat(n: int) -> [[Row]] = { let rs = L.map(\i. [i], L.range(0, n)); L.map(\i. rs, L.range(0, n)) }
export pure func go_repeat(n: int) -> [[Row]] = repeat(n)
pure func both(xs: [int]) -> ([int], Array[int]) = { let a = A.fromList(xs); (A.toList(a), a) }
export pure func go_both(n: int) -> ([int], Array[int]) = both(build(n, []))
`

// TestKernelNestedLists covers M-KERNEL-LIST-MEMORY: [], ::, lists in lists,
// and more than one list in a value.
func TestKernelNestedLists(t *testing.T) {
	fns := []string{"build", "twice", "rows", "split", "pivot", "churn", "place", "evens", "two", "ends", "early", "scan", "carry", "gather", "shared", "given", "repeat", "both"}
	e := kernelProgram(t, "nested", kernelNested)
	mustCompile(t, e, fns...)
	for _, stress := range []bool{false, true} {
		on := enginesWith(t, e, stress)
		for _, fn := range fns {
			for _, n := range []int64{0, 1, 2, 3, 4, 5, 6, 7, 11, 40, 95} {
				sameOnBoth(t, on, "go_"+fn, bytecode.NewInt(n))
			}
		}
	}
	// A result that holds one list of lists a million times is copied out once.
	many, err := kernel.Compile(e.Source, kernel.Options{All: true})
	if err != nil {
		t.Fatal(err)
	}
	defer many.Close()
	v, out, err := many.Funcs["bench/nested.repeat"].Call(context.Background(), []bytecode.Value{bytecode.NewInt(1000)}, 1, 1000)
	if out != kernel.Done || err != nil || v.ListLen() != 1000 || &v.AsList()[0].AsList()[0] != &v.AsList()[999].AsList()[0] {
		t.Errorf("repeat: %v, %v: a shared list of lists was copied out more than once", out, err)
	}
	// A loop that replaces its lists of lists 30,000 times fits in 256 KB.
	m, err := kernel.Compile(e.Source, kernel.Options{MaxPages: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	small := bytecode.NewList([]bytecode.Value{bytecode.NewList([]bytecode.Value{bytecode.NewInt(1)}), bytecode.NewList([]bytecode.Value{bytecode.NewInt(2)})})
	if v, out, err := m.Funcs["bench/nested.churn"].Call(context.Background(), []bytecode.Value{small, bytecode.NewInt(30_000)}, 1, 1000); out != kernel.Done || err != nil || v.ListLen() != 2 {
		t.Errorf("churn: %v, %v: memory is not given back", out, err)
	}
}

// TestKernelRemainderInBranch: with i64.rem_s, wazero 1.12.0's compiler on arm64
// gave 5, 0, 215, 0 for four equal calls of this. So one call is not enough.
func TestKernelRemainderInBranch(t *testing.T) {
	e := kernelProgram(t, "branch", `import std/list as L
import std/math (floatToInt)
pure func f(a: int) -> int = L.length(L.range(0, (if a == 100 then floatToInt(1.5) else a % 7)))
export pure func go_f(a: int) -> int = f(a)
`)
	mustCompile(t, e, "f")
	on := bothEngines(t, e)
	for _, a := range []int64{5, 5, 5, 5, 100, 100, 3, 3} {
		sameOnBoth(t, on, "go_f", bytecode.NewInt(a))
	}
}

// TestKernelArrayFloatOps verifies VM-vs-WASM parity for all 10 std/array float kernels,
// including empty arrays, NaNs, anti-FMA cancellation, shape mismatches, and zero dims.
func TestKernelArrayFloatOps(t *testing.T) {
	e := kernelProgram(t, "arrfloat", `import std/array as A
pure func k_sum(a: Array[float]) -> float = A.sum(a)
export pure func go_sum(a: Array[float]) -> float = k_sum(a)
pure func k_dot(a: Array[float], b: Array[float]) -> float = A.dot(a, b)
export pure func go_dot(a: Array[float], b: Array[float]) -> float = k_dot(a, b)
pure func k_argmax(a: Array[float]) -> int = A.argmax(a)
export pure func go_argmax(a: Array[float]) -> int = k_argmax(a)
pure func k_scale(s: float, a: Array[float]) -> Array[float] = A.scale(s, a)
export pure func go_scale(s: float, a: Array[float]) -> Array[float] = k_scale(s, a)
pure func k_add(a: Array[float], b: Array[float]) -> Array[float] = A.add(a, b)
export pure func go_add(a: Array[float], b: Array[float]) -> Array[float] = k_add(a, b)
pure func k_sub(a: Array[float], b: Array[float]) -> Array[float] = A.sub(a, b)
export pure func go_sub(a: Array[float], b: Array[float]) -> Array[float] = k_sub(a, b)
pure func k_mul(a: Array[float], b: Array[float]) -> Array[float] = A.mul(a, b)
export pure func go_mul(a: Array[float], b: Array[float]) -> Array[float] = k_mul(a, b)
pure func k_axpy(s: float, x: Array[float], y: Array[float]) -> Array[float] = A.axpy(s, x, y)
export pure func go_axpy(s: float, x: Array[float], y: Array[float]) -> Array[float] = k_axpy(s, x, y)
pure func k_matvec(a: Array[float], r: int, c: int, x: Array[float]) -> Array[float] = A.matvec(a, r, c, x)
export pure func go_matvec(a: Array[float], r: int, c: int, x: Array[float]) -> Array[float] = k_matvec(a, r, c, x)
pure func k_matmul(a: Array[float], m: int, k: int, b: Array[float], n: int) -> Array[float] = A.matmul(a, m, k, b, n)
export pure func go_matmul(a: Array[float], m: int, k: int, b: Array[float], n: int) -> Array[float] = k_matmul(a, m, k, b, n)
`)
	mustCompile(t, e, "k_sum", "k_dot", "k_argmax", "k_scale", "k_add", "k_sub", "k_mul", "k_axpy", "k_matvec", "k_matmul")
	on := bothEngines(t, e)
	fa := func(xs ...float64) bytecode.Value { return bytecode.NewFloatArray(xs) }
	eps := math.Ldexp(1, -27)
	empty := bytecode.NewArray(nil)

	// Reductions & NaN / anti-FMA edge cases
	vecs := []bytecode.Value{
		empty,
		fa(),
		fa(0, math.Copysign(0, -1)),
		fa(1, 2, 3, 4),
		fa(math.NaN(), math.NaN()),
		fa(math.NaN(), -math.Inf(1), 1.5, math.NaN(), 1.5),
		fa(5.0, math.NaN(), 5.0),
		fa(1, 1+eps),
		fa(-1, 1-eps),
	}
	for _, v := range vecs {
		sameOnBoth(t, on, "go_sum", v)
		sameOnBoth(t, on, "go_argmax", v)
		sameOnBoth(t, on, "go_scale", bytecode.NewFloat(-2.5), v)
		for _, w := range vecs {
			sameOnBoth(t, on, "go_dot", v, w)
			sameOnBoth(t, on, "go_add", v, w)
			sameOnBoth(t, on, "go_sub", v, w)
			sameOnBoth(t, on, "go_mul", v, w)
			sameOnBoth(t, on, "go_axpy", bytecode.NewFloat(1+eps), v, w)
		}
	}

	// matvec parity (valid, zero dims, anti-FMA, mismatches, negatives)
	mvCases := []struct {
		a          bytecode.Value
		rows, cols int64
		x          bytecode.Value
	}{
		{fa(1, 2, 3, 4, 5, 6), 2, 3, fa(10, 20, 30)},
		{fa(1, 1+eps), 1, 2, fa(-1, 1-eps)},
		{empty, 2, 0, empty},
		{empty, 0, 2, fa(1, 2)},
		{empty, 0, 0, empty},
		{fa(1, 2, 3), 2, 2, fa(1, 2)},
		{fa(1, 2), 1, 2, fa(1)},
		{fa(1, 2), -1, 2, fa(1, 2)},
		{fa(1, 2), 1, -2, fa(1)},
		{empty, math.MaxInt64, 2, empty},
	}
	for _, tc := range mvCases {
		sameOnBoth(t, on, "go_matvec", tc.a, bytecode.NewInt(tc.rows), bytecode.NewInt(tc.cols), tc.x)
	}

	// matmul parity (valid, k==0, m==0, n==0, anti-FMA, mismatches, negatives)
	mmCases := []struct {
		a       bytecode.Value
		m, k, n int64
		b       bytecode.Value
	}{
		{fa(1, 2, 3, 4, 5, 6), 2, 3, 2, fa(7, 8, 9, 10, 11, 12)},
		{fa(1, 1+eps), 1, 2, 1, fa(-1, 1-eps)},
		{empty, 2, 0, 3, empty},
		{empty, 0, 2, 3, fa(1, 2, 3, 4, 5, 6)},
		{fa(1, 2, 3, 4), 2, 2, 0, empty},
		{fa(1, 2, 3), 2, 2, 1, fa(1, 2)},
		{fa(1, 2), 1, 2, 2, fa(1, 2)},
		{empty, -1, 0, 0, empty},
		{empty, math.MaxInt64, 0, 2, empty},
	}
	for _, tc := range mmCases {
		sameOnBoth(t, on, "go_matmul", tc.a, bytecode.NewInt(tc.m), bytecode.NewInt(tc.k), tc.b, bytecode.NewInt(tc.n))
	}
}

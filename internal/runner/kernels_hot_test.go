package runner

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

// The programs of these tests spend their time in different ways. Every main is
// a function that cannot be compiled, because it returns ().
const kernelHot = `import std/list as L
import std/io (println)
pure func burn(n: int, acc: int) -> int = if n == 0 then acc else burn(n - 1, (acc * 31 + n) % 1000003)
pure func leaf(n: int) -> int = n * 3 + 1
pure func ending(n: int) -> [int] = L.map(\x. leaf(x) + n, L.range(0, 100))
pure func outer(n: int) -> int = burn(10, n) + burn(20, n)
pure func once(n: int) -> int = 1 + L.foldl(\s i. (s + leaf(i)) % 1000003, 0, L.range(0, n))
pure func all(n: int) -> int = n
pure func cold(n: int) -> int = burn(3, n)

export pure func sums(n: int) -> int = L.foldl(\s i. (s + outer(i)) % 1000003, 0, L.range(0, n))
export func callsOften(n: int) -> () ! {IO} = if n == 0 then println(show(cold(1))) else { let _ = outer(n); callsOften(n - 1) }
export func endsInMap(n: int) -> () ! {IO} = if n == 0 then println("") else { let _ = ending(n); endsInMap(n - 1) }
export func thenOnce(n: int) -> () ! {IO} = { let _ = L.foldl(\s i. s + i, 0, L.range(0, n)); println(show(once(n))) }
export func onlyOnce(n: int) -> () ! {IO} = println(show(once(n)))
export func onceInLambda(n: int) -> () ! {IO} = { let _ = L.foldl(\s i. s + i, 0, L.range(0, n)); L.forEachE(\k. println(show(once(k))), [n]) }
export func callsAll(n: int) -> () ! {IO} = if n < 0 then println(show(all(n))) else if n == 0 then () else { let _ = outer(n); callsAll(n - 1) }
export func inLambda(n: int) -> () ! {IO} = L.forEachE(\i. println(show(outer(i))), L.range(0, n))
export func localLoop(n: int) -> () ! {IO} = { letrec go = \i s. if i == 0 then s else go(i - 1, (s + leaf(i)) % 1000); println(show(go(n, 0))) }
`

func hotRun(t *testing.T, e *entryImage, fn string, n int64) *kernels {
	t.Helper()
	return hotRunWith(t, e, vm.UsualHeat, fn, n)
}

func hotRunWith(t *testing.T, e *entryImage, heat vm.Heat, fn string, n int64) *kernels {
	t.Helper()
	machine := vm.NewVM(e.Image)
	machine.Effects = effects.NewEffContext(nil)
	machine.Effects.Grant(effects.NewCapability("IO"))
	machine.Effects.GoCtx = context.Background()
	k := attachKernels(machine, e, &heat, kernel.Options{})
	t.Cleanup(k.close)
	i := slices.IndexFunc(e.Image.Prototypes, func(p *bytecode.FuncPrototype) bool { return p.Name == "bench/hot."+fn })
	if _, err := machine.Run(e.Image.Prototypes[i], []bytecode.Value{bytecode.NewInt(n)}); err != nil {
		t.Fatal(err)
	}
	return k
}

// TestKernelHotOnly says for each program which modules it makes, and which
// functions in them can be entered.
func TestKernelHotOnly(t *testing.T) {
	e := kernelProgram(t, "hot", kernelHot)
	for _, c := range []struct {
		fn      string
		n       int64
		modules string
		why     string
	}{
		{"callsOften", 3000, "burn outer", "main calls cold too, once and for little"},
		{"endsInMap", 2000, "ending", "ending has no frame while it runs, only its lambda"},
		{"thenOnce", 60_000, "once", "once is called once, late, by a busy function that is refused"},
		{"onceInLambda", 60_000, "once", "the same, called by a lambda of that function"},
		{"onlyOnce", 60_000, "", "once is busy, but there is no other call to gain from"},
		{"inLambda", 2000, "burn outer", "a lambda of a refused function calls it"},
		{"localLoop", 60_000, "", "a local function that calls itself"},
		{"callsOften", 700, "", "enough calls to sample, but not to compile"},
		{"callsOften", 200, "", "6,000 calls are too few"},
	} {
		t.Run(fmt.Sprint(c.fn, c.n), func(t *testing.T) {
			k := hotRun(t, e, c.fn, c.n)
			var modules []string
			for _, m := range k.modules {
				var names []string
				for _, name := range slices.Sorted(maps.Keys(m.Funcs)) {
					names = append(names, strings.TrimPrefix(name, "bench/hot."))
				}
				modules = append(modules, strings.Join(names, " "))
			}
			if got := strings.Join(modules, " | "); got != c.modules {
				t.Errorf("compiled %q, want %q: %s", got, c.modules, c.why)
			}
			if c.modules != "" {
				m := k.modules[0]
				f := m.Funcs[slices.Sorted(maps.Keys(m.Funcs))[0]]
				args := []bytecode.Value{bytecode.NewInt(1), bytecode.NewInt(1)}[:f.Params()]
				if _, out, _ := f.Call(context.Background(), args, 1, 100); out != kernel.Done {
					t.Errorf("the module does not work before close: %v", out)
				}
				k.close()
				if _, out, _ := f.Call(context.Background(), args, 1, 100); out == kernel.Done {
					t.Error("close leaves a module open")
				}
			}
			if short := c.n <= 700; short != (k.c == nil) {
				t.Errorf("looked at functions: %v; a short program must not pay for that, and others must", !short)
			}
		})
	}
}

// TestKernelHotOnlyLooksAtFew: a program pays for the functions in which its time
// goes, not for the others it has.
func TestKernelHotOnlyLooksAtFew(t *testing.T) {
	src := kernelHot
	for i := range 300 {
		src += fmt.Sprintf("pure func more%d(n: int) -> int = show(n) == \"%d\" |> (\\b. if b then 1 else burn(n, %d))\n", i, i, i)
	}
	calls := "0"
	for i := range 300 {
		calls += fmt.Sprintf(" + more%d(n)", i)
	}
	src = strings.Replace(src, "pure func all(n: int) -> int = n\n", "pure func all(n: int) -> int = "+calls+"\n", 1)
	k := hotRun(t, kernelProgram(t, "hot", src), "callsAll", 3000)
	if n := len(k.c.Refused()); n == 0 || n > 10 {
		t.Errorf("%d functions refused, so looked at", n)
	}
}

// TestKernelHotPhases: a program that goes from one busy function to the next
// compiles each of them, up to a budget. It says when that is used up.
func TestKernelHotPhases(t *testing.T) {
	src, run := "", ""
	for i := range 14 {
		src += fmt.Sprintf(`pure func burn%d(n: int, acc: int) -> int = if n == 0 then acc else burn%d(n - 1, (acc * 31 + n) %% 1000003)
pure func phase%d(n: int, acc: int) -> int = if n == 0 then acc else { let a = burn%d(9, acc); 0 + phase%d(n - 1, a) }
func twice%d(n: int) -> () ! {IO} = if n == 0 then () else { let _ = phase%d(90, n); twice%d(n - 1) }
`, i, i, i, i, i, i, i, i)
		run += fmt.Sprintf("twice%d(n); ", i)
	}
	src += "export func phases(n: int) -> () ! {IO} = { " + run + "() }\n"
	e := kernelProgram(t, "hot", src)
	for _, c := range []struct {
		heat    vm.Heat
		modules int
	}{
		{vm.UsualHeat, 14},
		{vm.Heat{Every: 7, Due: 1, Budget: 15}, 3}, // two functions and the module itself make 5 each
		{vm.Heat{Every: 7, Due: 1, Budget: 14}, 2},
		{vm.Heat{Every: 7, Due: 1, Budget: 1}, 1}, // the first is free
		{vm.Heat{Every: 7, Due: 1, Budget: 1000}, 14},
		{vm.Heat{Every: 7, Due: 1, Price: 3000, Budget: 1000}, 2}, // more than a phase pays for
	} {
		if n := len(hotRunWith(t, e, c.heat, "phases", 60).modules); n != c.modules {
			t.Errorf("%+v: %d modules, want %d", c.heat, n, c.modules)
		}
	}
	for want, budget := range map[string]int{
		"": 1000,
		"compile-trace: stopped after 3 modules: the next one would go past the budget (15 of 17 used)\n": 17,
	} {
		t.Setenv(envCompileTrace, "1")
		out := stderrOf(t, func() { hotRunWith(t, e, vm.Heat{Every: 7, Due: 1, Budget: budget}, "phases", 60) })
		var got string
		for line := range strings.Lines(out) {
			if strings.Contains(line, "stopped") {
				got += line
			}
		}
		if got != want {
			t.Errorf("with a budget of %d the trace says %q, want %q", budget, got, want)
		}
	}
}

// oneFunc is a compiler that knows one function, and counts.
type oneFunc struct {
	proto                  int
	other                  int // is worth compiling too, and then proto comes along again
	outcome                vm.CompiledOutcome
	worth, compiles, calls int
}

func (o *oneFunc) Worth(proto int) bool  { o.worth++; return proto == o.proto || proto == o.other }
func (o *oneFunc) Size(protos []int) int { return len(protos) }
func (o *oneFunc) Compile([]int) (map[int]vm.CompiledFunc, error) {
	o.compiles++
	if o.proto < 0 {
		return nil, nil
	}
	return map[int]vm.CompiledFunc{o.proto: o}, nil
}
func (o *oneFunc) Call(context.Context, []bytecode.Value, int, int) (bytecode.Value, vm.CompiledOutcome, error) {
	o.calls++
	return bytecode.NewInt(5), o.outcome, nil
}

// TestKernelHotKeepsVerdicts: the VM asks once about a function, does not enter
// again one that it left, and with "always" compiles one time, also for nothing.
func TestKernelHotKeepsVerdicts(t *testing.T) {
	e := kernelProgram(t, "hot", kernelHot)
	at := func(fn string) int {
		return slices.IndexFunc(e.Image.Prototypes, func(p *bytecode.FuncPrototype) bool { return p.Name == "bench/hot."+fn })
	}
	run := func(o *oneFunc, use func(*vm.VM)) {
		t.Helper()
		machine := vm.NewVM(e.Image)
		machine.Effects = effects.NewEffContext(nil)
		machine.Effects.Grant(effects.NewCapability("IO"))
		use(machine)
		if _, err := machine.Run(e.Image.Prototypes[at("callsOften")], []bytecode.Value{bytecode.NewInt(2000)}); err != nil {
			t.Fatal(err)
		}
	}
	hot := vm.Heat{Every: 3, Due: 2, Budget: 100}
	stays := &oneFunc{proto: at("outer"), other: -1, outcome: vm.CompiledDone}
	run(stays, func(m *vm.VM) { m.CompileHot(stays, hot) })
	if stays.calls < 1900 || stays.compiles != 1 || stays.worth > 12 {
		t.Errorf("a function that stays compiled: %+v", stays)
	}
	again := &oneFunc{proto: at("outer"), other: at("burn"), outcome: vm.CompiledLast}
	run(again, func(m *vm.VM) { m.CompileHot(again, vm.Heat{Every: 3, Due: 200, Budget: 100}) })
	if again.calls != 1 || again.compiles != 2 {
		t.Errorf("a function that was left comes with the next module: %+v", again)
	}
	last := &oneFunc{proto: at("outer"), other: at("cold"), outcome: vm.CompiledDone}
	run(last, func(m *vm.VM) { m.CompileHot(last, vm.Heat{Every: 3, Due: 2, Budget: 1}) })
	if last.compiles != 1 {
		t.Errorf("a guess is compiled after the last time: %+v", last)
	}
	for _, all := range []bool{false, true} {
		leaves, nothing := &oneFunc{proto: at("outer"), other: -1, outcome: vm.CompiledLast}, &oneFunc{proto: -1, other: -1}
		for _, o := range []*oneFunc{leaves, nothing} {
			run(o, func(m *vm.VM) {
				if all {
					m.CompileAll(o)
				} else {
					m.CompileHot(o, hot)
				}
			})
		}
		if leaves.calls != 1 || leaves.compiles != 1 {
			t.Errorf("all=%v: a function that is not worth entering again: %+v", all, leaves)
		}
		if want := map[bool]int{true: 1}[all]; nothing.compiles != want {
			t.Errorf("all=%v: nothing to compile: %+v", all, nothing)
		}
	}
}

// TestKernelHotAtOnce: VMs that run one program at the same time compile each for
// itself. The race detector watches what they share.
func TestKernelHotAtOnce(t *testing.T) {
	e := kernelProgram(t, "hot", kernelHot)
	at := slices.IndexFunc(e.Image.Prototypes, func(p *bytecode.FuncPrototype) bool { return p.Name == "bench/hot.sums" })
	results := make(chan string, 6)
	for range cap(results) {
		go func() {
			machine := vm.NewVM(e.Image)
			machine.Effects = &effects.EffContext{GoCtx: context.Background()}
			k := attachKernels(machine, e, &vm.UsualHeat, kernel.Options{})
			defer k.close()
			v, err := machine.Run(e.Image.Prototypes[at], []bytecode.Value{bytecode.NewInt(3000)})
			results <- fmt.Sprint(v.Int, err, len(k.modules))
		}()
	}
	first := <-results
	for range cap(results) - 1 {
		if r := <-results; r != first {
			t.Errorf("%s and %s", first, r)
		}
	}
	if !strings.HasSuffix(first, " 1") {
		t.Errorf("%s: nothing was compiled, so this test proves nothing", first)
	}
}

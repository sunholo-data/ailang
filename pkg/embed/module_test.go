package embed

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
)

func writeModules(t *testing.T, dir string, sources map[string]string) {
	t.Helper()
	for name, src := range sources {
		file := filepath.Join(dir, filepath.FromSlash(name)+".ail")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("module "+name+"\n"+src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// bothEngines runs a test on the VM, where it also checks that nothing was left to
// the evaluator, and on the evaluator.
func bothEngines(t *testing.T, sources map[string]string, test func(t *testing.T, e *Engine, dir string)) {
	for _, name := range []string{"vm", "evaluator"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeModules(t, dir, sources)
			e := New(dir)
			defer e.Close()
			if name == "evaluator" {
				e.UseEvaluator()
			}
			test(t, e, dir)
			for path, m := range e.modules {
				if onVM := m.program != nil && m.inst == nil; onVM != (name == "vm") {
					t.Errorf("module %s ran on the wrong engine", path)
				}
			}
		})
	}
}

// answering is an AI handler for one call: it gives the call's own answer.
type answering struct {
	effects.AIHandler
	answer           string
	entered, release chan struct{}
}

func (a *answering) Call(string) (string, error) {
	if a.entered != nil {
		close(a.entered)
		<-a.release
	}
	return a.answer, nil
}

func withAnswer(a *answering) func(interface{}) {
	a.AIHandler = effects.NewStubAIHandler()
	return func(ctx interface{}) { ctx.(*effects.EffContext).AI = effects.NewAIContext(a) }
}

func aiContext() *effects.EffContext {
	ctx := effects.NewEffContext(nil)
	ctx.Grant(effects.NewCapability("AI"))
	return ctx
}

// TST-ONEENG-07: calls that run at the same time each have their own context, and
// share the top-level values.
func TestEngine_ConcurrentCalls(t *testing.T) {
	bothEngines(t, map[string]string{
		"table": "import std/debug (log)\nlet offset = { let _ = log(\"computed\"); 1000 }\nexport func shifted(n: int) -> int { n + offset }\n",
		"app":   "import std/ai (call)\nimport table (shifted)\nexport func work(n: int) -> string ! {AI} { let who = call(\"\"); \"${who}:${show(shifted(n))}\" }\n",
	}, func(t *testing.T, e *Engine, _ string) {
		ctx := aiContext()
		var log bytes.Buffer
		effects.DebugSink{W: &log}.Attach(ctx.Debug)
		e.SetEffContext(ctx)
		var wg sync.WaitGroup
		for i := range 100 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				who := fmt.Sprintf("caller%d", i)
				v, err := e.CallPrepared(withAnswer(&answering{answer: who}), "app", "work", i)
				if got, _ := ToString(v); err != nil || got != fmt.Sprintf("%s:%d", who, 1000+i) {
					t.Errorf("call %d: %q, %v", i, got, err)
				}
			}()
		}
		wg.Wait()
		if strings.Count(log.String(), "computed") != 1 {
			t.Errorf("the top-level value was not computed once: %q", log.String())
		}
	})
}

// TST-ONEENG-08: a call that runs while its module is replaced ends on the program
// that it began with. The next call uses the new one.
func TestEngine_ReloadDuringACall(t *testing.T) {
	source := func(version string) map[string]string {
		return map[string]string{
			"lib": "export func version() -> string { \"" + version + "\" }\n",
			"app": "import std/ai (call)\nimport lib (version)\nexport func work() -> string ! {AI} { let who = call(\"\"); \"${who} ${version()}\" }\n",
		}
	}
	bothEngines(t, source("old"), func(t *testing.T, e *Engine, dir string) {
		e.SetEffContext(aiContext())
		running := &answering{answer: "first", entered: make(chan struct{}), release: make(chan struct{})}
		type outcome struct {
			v   eval.Value
			err error
		}
		first := make(chan outcome, 1)
		go func() {
			v, err := e.CallPrepared(withAnswer(running), "app", "work")
			first <- outcome{v, err}
		}()
		select {
		case <-running.entered:
		case done := <-first:
			t.Fatalf("the first call ended early: %v, %v", done.v, done.err)
		}
		writeModules(t, dir, source("new"))
		e.InvalidateModule("lib")
		next, err := e.CallPrepared(withAnswer(&answering{answer: "second"}), "app", "work")
		if got, _ := ToString(next); err != nil || got != "second new" {
			t.Errorf("the next call: %q, %v", got, err)
		}
		close(running.release)
		done := <-first
		if got, _ := ToString(done.v); done.err != nil || got != "first old" {
			t.Errorf("the running call: %q, %v", got, done.err)
		}
	})
}

// A module that does not compile with a change to one that it imports keeps its
// previous version, until a change repairs it. The changed module itself does not.
func TestEngine_ReloadThatBreaksAnImporter(t *testing.T) {
	app := "import lib (one)\nexport func two() -> int { one() + 1 }\n"
	bothEngines(t, map[string]string{"lib": "export func one() -> int { 1 }\n", "app": app}, func(t *testing.T, e *Engine, dir string) {
		two := func(want int) {
			t.Helper()
			v, err := e.Call("app", "two")
			if got, _ := ToInt(v); err != nil || got != want {
				t.Errorf("two() = %d, %v, want %d", got, err, want)
			}
		}
		two(2)
		writeModules(t, dir, map[string]string{"lib": "export func one() -> string { \"1\" }\n"})
		e.InvalidateModule("lib")
		two(2)
		writeModules(t, dir, map[string]string{"lib": "export func one() -> int { 10 }\n"})
		e.InvalidateModule("lib")
		two(11)
		writeModules(t, dir, map[string]string{"app": "export func two() -> int { \"\" }\n"})
		e.InvalidateModule("app")
		if v, err := e.Call("app", "two"); err == nil || !strings.Contains(err.Error(), "compilation error") {
			t.Errorf("a module that does not compile gave %v, %v", v, err)
		}
	})
}

const hostValues = `import std/option (Option, Some, None)
export type Shape = Dot | Circle(float)
export type Point = {x: float, y: float}
export type Box[a] = {inside: a}
export func half(x: float) -> float { x / 2.0 }
export func inc(n: int) -> int { n + 1 }
export func width(p: Point) -> float { p.x + p.y }
export func opened(b: Box[float]) -> float { b.inside / 4.0 }
export func yOf(p: {y: int | r}) -> int { p.y }
export func area(s: Shape) -> float { match s { Dot => 0.0, Circle(r) => r * 2.0 } }
export func circle(r: float) -> Shape { Circle(r) }
export func orZero(o: Option[int]) -> int { match o { Some(n) => n, None => 0 } }
export func pair(p: (int, string)) -> string { match p { (n, s) => "${s}${show(n)}" } }
export func total(xs: [float]) -> float { match xs { [] => 0.0, x :: rest => x + total(rest) } }
export func same[a](x: a) -> a { x }
export func nothing() -> int { 7 }
export func adder(a: int) -> (int) -> int { \b. a + b }
export func apply(f: (int) -> int, n: int) -> int { f(n) }
`

// Compiled code relies on the types of its arguments, which Go code does not
// know. A value of another type is an error, and never a wrong result.
func TestEngine_HostValues(t *testing.T) {
	record := func(kv ...interface{}) map[string]interface{} {
		m := map[string]interface{}{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	bothEngines(t, map[string]string{"host": hostValues}, func(t *testing.T, e *Engine, _ string) {
		onVM := !e.evaluator
		call := func(name string, args ...interface{}) string {
			v, err := e.CallPreserveFloats("host", name, args...)
			if err != nil {
				return "error: " + err.Error()
			}
			return eval.Show(v)
		}
		dot, err := e.Call("host", "circle", 1.5)
		if err != nil {
			t.Fatal(err)
		}
		add, err := e.Call("host", "adder", 5)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ got, want string }{
			{call("half", 3.0), "1.5"},
			{call("inc", 3), "4"},
			{call("width", record("x", 1.5, "y", 2.5)), "4.0"},
			{call("width", record("a", "extra", "x", 1.5, "y", 2.5)), "4.0"}, // sorts before x
			{call("opened", record("a", 0, "inside", 2.0)), "0.5"},
			{call("yOf", record("x", 1, "y", 2, "z", 3)), "2"},
			{call("area", dot), "3.0"},
			{call("total", []float64{1.5, 2}), "3.5"},
			{call("same", record("k", []int{1})), "{k: [1]}"},
			{call("nothing"), "7"},
			{call("adder", 1, 2), "3"},
			{call("apply", add, 2), "7"},
		} {
			if c.got != c.want {
				t.Errorf("got %s, want %s", c.got, c.want)
			}
		}
		// The evaluator gives other errors, or finds some of these out too late.
		for _, c := range []struct{ got, want string }{
			{call("half", 3), "1.5"},
			{call("width", record("x", 1, "y", 2)), "3.0"},
			{call("total", []int{1, 2}), "3.0"},
			{call("opened", record("inside", 2)), "0.5"},
			{call("nothing", record()), "7"}, // what serve-api sends for ()
			{call("inc", "3"), "error: argument 1: expected int, got string"},
			{call("inc", 3.5), "error: argument 1: expected int, got float"},
			{call("width", record("x", 1.5)), "error: argument 1: record has no field: y"},
			{call("width", record("x", 1.5, "y", "2")), "error: argument 1.y: expected float, got string"},
			{call("width", 3), "error: argument 1: expected { x: float, y: float }, got int"},
			{call("orZero", 4), "error: argument 1: expected Option[int], got int"},
			{call("orZero", nil), "error: argument 1: expected Option[int], got unit"},
			{call("orZero", dot), "error: argument 1: expected Option[int], got Shape"},
			{call("area", record("r", 1)), "error: argument 1: expected Shape, got record"},
			{call("pair", []int{1, 2}), "error: argument 1: expected (int, string), got list"},
			{call("total", []interface{}{1, "x"}), "error: argument 1[1]: expected float, got string"},
			{call("apply", 1, 2), "error: argument 1: expected"},
			{call("inc"), "error: function expects 1 arguments, got 0"},
		} {
			if onVM && !strings.HasPrefix(c.got, c.want) {
				t.Errorf("got %s, want %s", c.got, c.want)
			}
		}
		if _, err := e.Call("host", "absent"); err == nil || !strings.Contains(err.Error(), "function absent not found in module") || !strings.Contains(err.Error(), "available: [adder apply area") && onVM {
			t.Errorf("a missing function: %v", err)
		}
	})
}

// Imports are found under the engine's directory, wherever the process runs. And
// modules of the standard library can be called.
func TestEngine_FindsModules(t *testing.T) {
	bothEngines(t, map[string]string{
		"deep/lib": "export func one() -> int { 1 }\n",
		"deep/app": "import deep/lib (one)\nexport func two() -> int { one() + 1 }\n",
	}, func(t *testing.T, e *Engine, _ string) {
		t.Chdir(t.TempDir())
		if v, err := e.Call("deep/app", "two"); err != nil || eval.Show(v) != "2" {
			t.Errorf("two() = %v, %v", v, err)
		}
		if v, err := e.Call("std/string", "toUpper", "abc"); err != nil || eval.Show(v) != `"ABC"` && eval.Show(v) != "ABC" {
			t.Errorf("toUpper = %v, %v", v, err)
		}
		if err := e.Load("deep/none"); err == nil || !strings.Contains(err.Error(), "deep/none") {
			t.Errorf("a missing module: %v", err)
		}
		if names, err := e.ListExports("deep/app"); err != nil || fmt.Sprint(names) != "[two]" || !e.HasExport("deep/app", "two") || e.HasExport("deep/app", "one") {
			t.Errorf("exports: %v, %v", names, err)
		}
	})
}

// Contracts are checked if the context says so, also if it is set after the
// module was loaded.
func TestEngine_Contracts(t *testing.T) {
	bothEngines(t, map[string]string{
		"c": "export func pos(n: int) -> int ! {} requires { n > 0 } { n }\n",
	}, func(t *testing.T, e *Engine, _ string) {
		if _, err := e.Call("c", "pos", 0); err != nil {
			t.Errorf("without checks: %v", err)
		}
		ctx := effects.NewEffContext(nil)
		ctx.Contracts = effects.NewContractContextWithMode(effects.ContractModePanic)
		e.SetEffContext(ctx)
		if _, err := e.Call("c", "pos", 0); err == nil || !strings.Contains(err.Error(), "requires failed in pos") {
			t.Errorf("with checks: %v", err)
		}
	})
}

func TestEngine_EvalSeveral(t *testing.T) {
	e := New(t.TempDir())
	for code, want := range map[string]string{
		"let x = 3\nx + 1": "4",
		"1 + 1\n2 + 2":     "(2, 4)",
	} {
		if v, err := e.Eval(code); err != nil || v.String() != want {
			t.Errorf("Eval(%q) = %v, %v, want %s", code, v, err, want)
		}
	}
}

func TestEngine_EvalErrors(t *testing.T) {
	e := New(t.TempDir())
	for code, want := range map[string]string{
		"1 / 0":        "RT001: integer division by zero",
		"1 +":          "compilation error",
		"-- a comment": "there is no expression",
		"nowhere(1)":   "nowhere",
	} {
		if v, err := e.Eval(code); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Eval(%q) = %v, %v, want %q", code, v, err, want)
		}
	}
	_ = e.Close()
	if _, err := e.Eval("1"); !errors.Is(err, errClosed) {
		t.Errorf("after Close: %v", err)
	}
}

// A record inside a constructor, a list or the result of a Go function is found
// by its position too. And `Point` is another type in each module.
func TestEngine_NestedHostValues(t *testing.T) {
	bothEngines(t, map[string]string{
		"lib": "export type Point = {x: float, y: float}\nexport type Pin = Pin(Point) | Off\nexport type Line = {from: Point}\n" +
			"export func xOf(p: Pin) -> float { match p { Pin(q) => q.x + 0.5, Off => 0.0 } }\nexport func start(l: Line) -> float { l.from.x + 0.5 }\n",
		"app": "import std/option (Option, Some, None)\nimport lib (Pin, Line, xOf, start)\nexport type Point = {a: float}\n" +
			"export func pin(p: Pin) -> float { xOf(p) }\nexport func line(l: Line) -> float { start(l) }\nexport func own(p: Point) -> float { p.a + 0.5 }\n" +
			"export func some(o: Option[{x: float}]) -> float { match o { Some(p) => p.x + 0.5, None => 0.0 } }\n" +
			"export func first(ls: [Line]) -> float { match ls { [] => 0.0, l :: _ => start(l) } }\n" +
			"export func made(f: (int) -> {x: float}) -> float { let p = f(1); p.x + 0.5 }\n",
	}, func(t *testing.T, e *Engine, _ string) {
		record := func(kv ...any) eval.Value {
			fields := map[string]eval.Value{"a": &eval.FloatValue{Value: 9}} // sorts before x
			for i := 0; i < len(kv); i += 2 {
				fields[kv[i].(string)] = kv[i+1].(eval.Value)
			}
			return &eval.RecordValue{Fields: fields}
		}
		ctor := func(module, typ, name string, fields ...eval.Value) eval.Value {
			return &eval.TaggedValue{ModulePath: module, TypeName: typ, CtorName: name, Fields: fields}
		}
		returns := func(v eval.Value) eval.Value {
			return &eval.BuiltinFunction{Name: "make", Fn: func([]eval.Value) (eval.Value, error) { return v, nil }}
		}
		call := func(name string, arg eval.Value) string {
			v, err := e.CallPreserveFloats("app", name, arg)
			if err != nil {
				return "error: " + err.Error()
			}
			return eval.Show(v)
		}
		one, text := &eval.FloatValue{Value: 1}, &eval.StringValue{Value: "1"}
		point := record("x", one, "y", one)
		for _, c := range []struct{ got, want string }{
			{call("pin", ctor("lib", "Pin", "Pin", point)), "1.5"},
			{call("line", record("from", point)), "1.5"},
			{call("own", point), "9.5"},
			{call("some", ctor("std/option", "Option", "Some", point)), "1.5"},
			{call("first", &eval.ListValue{Elements: []eval.Value{record("from", point)}}), "1.5"},
			{call("made", returns(point)), "1.5"},
		} {
			if c.got != c.want {
				t.Errorf("got %s, want %s", c.got, c.want)
			}
		}
		for _, c := range []struct{ got, want string }{
			{call("pin", ctor("lib", "Pin", "Pin", record("x", one))), "error: argument 1.Pin[0]: record has no field: y"},
			{call("pin", ctor("lib", "Pin", "Pin")), "error: argument 1: Pin has 1 fields, got 0"},
			{call("some", ctor("std/option", "Option", "Some", record("x", text))), "error: argument 1.Some[0].x: expected float, got string"},
			{call("made", returns(record("x", text))), "error: argument 1: result of make.x: expected float, got string"},
		} {
			if !e.evaluator && c.got != c.want {
				t.Errorf("got %s, want %s", c.got, c.want)
			}
		}
	})
}

// A function that a program returns finds record fields by position, as any
// compiled code does, so what Go passes to it is checked like the arguments of an
// export.
// Go code may call a function that it got from AILANG code on many goroutines.
func TestEngine_ReturnedFunctionOnManyGoroutines(t *testing.T) {
	dir := t.TempDir()
	writeModules(t, dir, map[string]string{"app/h": "export func adder(n: int) -> (int -> int) = \\x. x + n\n"})
	e := New(dir)
	defer e.Close()
	f, err := e.Call("app/h", "adder", 5)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 500 {
				if v, err := e.GetCallValueN()(f, []eval.Value{&eval.IntValue{Value: i}}); err != nil || v.String() != strconv.Itoa(i+5) {
					t.Errorf("adder(5)(%d) = %v, %v", i, v, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestEngine_ReturnedFunctionChecksItsArguments(t *testing.T) {
	bothEngines(t, map[string]string{"app/h": `
export type Box = {w: int, z: int}
export func pick(n: int) -> (Box -> int) = \r. r.z + n
func named(r: Box) -> int = r.z
export func top(n: int) -> (Box -> int) = named
export func rec(n: int) -> (Box -> int) = letrec go = \r. if r.w > 0 then go({r | w: 0}) else r.z in go
export func half(n: int) -> (float -> float) = \x. x / 2.0
export func plus(n) = \x. x + n
export func nested(n: int) -> ([(string, Box)] -> int) = \ps. match ps { (_, b) :: _ => b.z, [] => n }
`}, func(t *testing.T, e *Engine, dir string) {
		call := func(name string, arg interface{}) (eval.Value, error) {
			f, err := e.Call("app/h", name, 0)
			if err != nil {
				t.Fatal(err)
			}
			v, err := FromGo(arg)
			if err != nil {
				t.Fatal(err)
			}
			return e.GetCallValueN()(f, []eval.Value{v})
		}
		for _, name := range []string{"pick", "top", "rec"} {
			for _, box := range []map[string]interface{}{
				{"w": 1, "z": 2}, {"a": 100, "w": 1, "z": 2}, {"w": 1, "x": 50, "z": 2},
			} {
				if got, err := call(name, box); err != nil || got.String() != "2" {
					t.Errorf("%s(%v) = %v, %v, want 2", name, box, got, err)
				}
			}
			if _, err := call(name, map[string]interface{}{"w": 1}); err == nil || !strings.Contains(err.Error(), "no field: z") {
				t.Errorf("%s without z: %v", name, err)
			}
		}
		pair := []interface{}{[]interface{}{"k", map[string]interface{}{"a": 9, "w": 1, "z": 2}}}
		if got, err := call("nested", pair); err == nil && got.String() != "2" {
			t.Errorf("nested = %v, want 2 or an error", got)
		}
		if got, err := call("half", 2.5); err != nil || got.String() != "1.25" {
			t.Errorf("half(2.5) = %v, %v", got, err)
		}
		// Its number may be of either type. The compiler takes int if no use says so.
		f, err := e.Call("app/h", "plus", 1.25)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := e.GetCallValueN()(f, []eval.Value{&eval.FloatValue{Value: 2.5}}); err != nil || got.String() != "3.75" {
			t.Errorf("plus(1.25)(2.5) = %v, %v", got, err)
		}
	})
}

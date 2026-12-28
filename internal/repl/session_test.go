package repl

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/trace"
)

func mustLoad(t *testing.T, reg *ModuleRegistry, name, code string) {
	t.Helper()
	if _, err := reg.LoadModule(name, "module "+name+"\n"+code); err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
}

// While a module is loaded again and again, calls of it and of what imports it, new
// names at the prompt and functions the host holds all go on. Each call sees one
// version of the whole program.
func TestSession_CallsDuringLoads(t *testing.T) {
	s := newSession()
	lib := func(n int) string {
		return fmt.Sprintf("export func f(x: int) -> int = x + %d\nexport func g(x: int) -> int = x + %d\nexport func adder(n: int) -> (int -> int) = \\x. x + n\n", n, n)
	}
	mustLoad(t, s.reg, "lib/a", lib(0))
	mustLoad(t, s.reg, "app/b", "import lib/a (f, g)\nexport func same(x: int) -> int = f(x) - g(x)\n")
	held, err := s.reg.InvokeExport("lib/a", "adder", []eval.Value{&eval.IntValue{Value: 5}})
	if err != nil {
		t.Fatal(err)
	}
	loads := make(chan error)
	go func() {
		defer close(loads)
		for i := 1; i <= 10; i++ {
			if _, err := s.reg.LoadModule("lib/a", "module lib/a\n"+lib(i)); err != nil {
				loads <- err
			}
		}
	}()
	one := []eval.Value{&eval.IntValue{Value: 1}}
	for done := false; !done; {
		select {
		case err := <-loads:
			if err != nil {
				t.Error(err)
			}
			done = true
		default:
		}
		if v, err := s.reg.InvokeExport("app/b", "same", one); err != nil || v.String() != "0" {
			t.Fatalf("same = %v, %v", v, err)
		}
		if v, err := s.repl.ApplyClosure(held, one); err != nil || v.String() != "6" {
			t.Fatalf("held function = %v, %v", v, err)
		}
	}
	if v, err := s.reg.InvokeExport("lib/a", "f", []eval.Value{&eval.IntValue{Value: 1}}); err != nil || v.String() != "11" {
		t.Errorf("f after the last load = %v, %v", v, err)
	}
}

// Code that a session does not need any more goes, however often a module is loaded.
func TestSession_ReloadDoesNotKeepOldCode(t *testing.T) {
	reg := NewModuleRegistry()
	var first int
	for i := range 20 {
		mustLoad(t, reg, "lib/a", fmt.Sprintf("export func f(x: int) -> int = x + %d\nfunc h(x: int) -> int = x\n", i))
		live := reg.session.LiveFunctions()
		if i == 0 {
			first = live
		} else if live != first {
			t.Fatalf("after load %d the session has %d functions, want %d", i+1, live, first)
		}
	}
}

// Tracing may begin after the modules are loaded and functions are given out.
func TestSession_TracingBeginsLater(t *testing.T) {
	s := newSession()
	mustLoad(t, s.reg, "lib/a", "func inner(x: int) -> int = x + 1\nexport func f(x: int) -> int = inner(x)\nexport func mk(n: int) -> (int -> int) = \\x. inner(x) + n\n")
	one := []eval.Value{&eval.IntValue{Value: 1}}
	held, err := s.reg.InvokeExport("lib/a", "mk", one)
	if err != nil {
		t.Fatal(err)
	}
	s.repl.HandleCommand(":import lib/a", io.Discard)
	calls := func(what string, run func() (eval.Value, error)) {
		t.Helper()
		if _, err := run(); err != nil {
			t.Fatal(err)
		}
		ctx := s.repl.GetEffContext()
		ctx.Trace = trace.NewCollectorWithTier(trace.TierDeep)
		defer func() { ctx.Trace = nil }()
		v, err := run()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range ctx.Trace.Events() {
			if e.Function != nil && e.Function.Name == "inner" {
				n++
			}
		}
		if n == 0 {
			t.Errorf("%s = %v: the trace has no call of inner", what, v)
		}
	}
	calls("export", func() (eval.Value, error) { return s.reg.InvokeExport("lib/a", "f", one) })
	calls("held function", func() (eval.Value, error) { return s.repl.ApplyClosure(held, one) })
	calls("prompt", func() (eval.Value, error) {
		var out strings.Builder
		s.repl.ProcessExpression("f(1)", &out)
		if !strings.Contains(stripANSI(out.String()), "2 :: Int") {
			return nil, fmt.Errorf("prompt: %s", out.String())
		}
		return nil, nil
	})
}

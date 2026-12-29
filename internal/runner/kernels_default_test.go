package runner

import (
	"errors"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

const hotEnoughProgram = `module main
import std/io (println)
pure func burn(n: int, acc: int) -> int = if n == 0 then acc else burn(n - 1, (acc * 31 + n) % 1000003)
pure func many(n: int, acc: int) -> int = if n == 0 then acc else many(n - 1, (acc + burn(50, n)) % 1000003)
func rounds(n: int) -> () ! {IO} = if n == 0 then () else { println(show(many(500, n))); rounds(n - 1) }
export func main() -> () ! {IO} = rounds(20)
`

// Compiled code is on unless AILANG_COMPILE says otherwise. Where the system
// cannot run it, a program that did not ask for it runs on the VM, and one that
// did gets an error, and not the evaluator.
func TestKernelIsTheDefault(t *testing.T) {
	run := loadRun(t, map[string]string{"main.ail": hotEnoughProgram})
	t.Setenv("AILANG_COMPILE_TRACE", "1")
	t.Setenv("AILANG_COMPILE", "off")
	want := run(theDefault)
	if strings.Contains(want, "compile-trace") || !strings.HasSuffix(want, "exit 0") {
		t.Fatalf("off: %s", want)
	}
	output, _, _ := strings.Cut(want, "--stderr--")
	real := available
	t.Cleanup(func() { available = real })
	forbidden := func() error { return errors.New("no executable memory here") }
	for _, c := range []struct {
		name, compile string
		available     func() error
		compiled      bool
		fails         bool
	}{
		{"default", "", real, true, false},
		{"on", "on", real, true, false},
		{"default, not available", "", forbidden, false, false},
		{"on, not available", "on", forbidden, false, true},
		{"always, not available", "always", forbidden, false, true},
		{"off, not available", "off", forbidden, false, false},
		{"a wrong value", "yes", real, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("AILANG_COMPILE", c.compile)
			available = c.available
			got := run(theDefault)
			if c.fails {
				why := "no executable memory here"
				if c.compile == "yes" {
					why = "want off, on or always"
				}
				if strings.HasSuffix(got, "exit 0") || !strings.Contains(got, why) || strings.HasPrefix(got, output) {
					t.Errorf("want an error that says why:\n%s", got)
				}
				return
			}
			if !strings.HasPrefix(got, output+"--stderr--") || !strings.HasSuffix(got, "exit 0") {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			if strings.Contains(got, ": compiled\n") != c.compiled {
				t.Errorf("compiled should be %v:\n%s", c.compiled, got)
			}
			if c.compile == "" && !c.compiled && strings.Count(got, "no executable memory here") != 1 {
				t.Errorf("the trace should say once why nothing is compiled:\n%s", got)
			}
		})
	}
}

// A fault of the compiler stops a program that asked for compiled code. Another
// one gets a warning and the VM's result.
func TestKernelCompilerFault(t *testing.T) {
	e := kernelProgram(t, "hot", kernelHot)
	for _, optional := range []bool{true, false} {
		machine := vm.NewVM(e.Image)
		machine.Effects = effects.NewEffContext(nil)
		k := attachKernels(machine, e, &vm.UsualHeat, kernel.Options{MaxPages: 1 << 20}) // more than there can be
		k.optional = optional
		t.Cleanup(k.close)
		var got bytecode.Value
		var err error
		warned := captureStderr(t, func() {
			for _, p := range e.Image.Prototypes {
				if p.Name == "bench/hot.sums" {
					got, err = machine.Run(p, []bytecode.Value{bytecode.NewInt(20000)})
				}
			}
		})
		if optional {
			want, vmErr := kernelCall(t, e, nil, t.Context(), "sums", bytecode.NewInt(20000))
			if err != nil || vmErr != nil || got.String() != want.String() {
				t.Errorf("got %v, %v, want %v, %v", got, err, want, vmErr)
			}
			if strings.Count(warned, "Please report this") != 1 {
				t.Errorf("want one warning:\n%s", warned)
			}
		} else if err == nil || warned != "" {
			t.Errorf("error %v, stderr %q", err, warned)
		}
	}
}

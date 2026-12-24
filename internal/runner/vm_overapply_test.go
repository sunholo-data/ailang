package runner

import (
	"path/filepath"
	"strings"
	"testing"
)

// A curried lambda passed where a two-parameter function is expected is
// called with two arguments. The evaluator applies them one after another;
// the VM refused (`expects 1 args, got 2`). Under --bytecode the failure came
// after "start" was printed, so the run exited 1 instead of falling back.
// Covers the three VM call sites: a HOF builtin's callback (foldl), a
// tail call (apply2) and a non-tail call (applyPlus).
func TestCurriedCallbackOverApplication(t *testing.T) {
	source := `module curried_callbacks
import std/list (foldl)
import std/io (println)

func apply2(f: (int, int) -> int, a: int, b: int) -> int = f(a, b)

func applyPlus(f: (int, int) -> int, a: int, b: int) -> int = f(a, b) + 1

export func main() -> () ! {IO} = {
  println("start");
  println(show(foldl(\acc. \x. acc + x, 0, [1, 2, 3])));
  println(show(apply2(\x. \y. x * 10 + y, 1, 2)));
  println(show(applyPlus(\x. \y. x * 10 + y, 3, 4)))
}
`
	file := filepath.Join(t.TempDir(), "curried_callbacks.ail")
	const want = "start\n6\n12\n35\n"
	for _, engine := range allEngines {
		t.Run(engine, func(t *testing.T) {
			if got := runOnEngine(t, file, source, engine); got != want {
				t.Fatalf("stdout = %q, want %q", got, want)
			}
		})
	}
}

// A fault inside such a call reads as it does on the evaluator.
func TestCurriedCallFails(t *testing.T) {
	file := writeProgram(t, "curried_fails.ail", `module curried_fails
export func inner(n: int) -> int { let f = \a. \b. _list_head(if a == b then [] else [a]); f(n, n) + 1 }
export func last(n: int) -> int { let f = \a. \b. _list_head(if a == b then [] else [a]); f(n, n) }
`)
	for _, entry := range []string{"inner", "last"} {
		want := runWithDefault(t, true, Options{Filename: file, Entry: entry, Quiet: true, Evaluator: true})
		got := runWithDefault(t, true, Options{Filename: file, Entry: entry, Quiet: true, BytecodeMode: true, StrictBytecode: true})
		if text := vmErrorPlace.ReplaceAllString(got.errOut, ""); got.code != 1 || !strings.HasSuffix(want.errOut, text) || !strings.Contains(text, "execution failed: _list_head: empty list") {
			t.Errorf("%s: VM %+v, evaluator %+v", entry, got, want)
		}
	}
}

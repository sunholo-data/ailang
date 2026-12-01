package pipeline

import (
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/stdlibindex"
	"github.com/sunholo-data/ailang/internal/types"
)

// An effectful function passed where a pure one is expected (#1958) names the
// effect and the fix. The name-collision note ("`map` is also exported by
// std/option, std/result — import it with an alias") pointed at the wrong fix:
// no other `map` accepts an IO function either. Found in the CP climb, where a
// banked Haiku solution that passed on v0.56 failed this way (#2074 notes).
func TestEffectArgumentHint(t *testing.T) {
	orig := types.ImportSuggester
	types.ImportSuggester = stdlibindex.Modules // as cmd/ailang wires it
	defer func() { types.ImportSuggester = orig }()

	const header = "module effect_arg\nimport std/io (println)\n"
	for _, tt := range []struct {
		name, src string
		want      []string
		notWant   []string
	}{
		{"IO lambda into map names mapE", `import std/list (map)
export func main() -> () ! {IO} {
  let ys = map(\x. { println(show(x)); x + 1 }, [1, 2]);
  println(show(ys))
}`, []string{"argument 1 of `map` performs {IO}", "use `mapE` from std/list"}, []string{"also exported by", "as mapAlt"}},
		{"IO lambda into foldl names foldlE", `import std/list (foldl)
export func main() -> () ! {IO} {
  let s = foldl(\acc x. { println(show(x)); acc + x }, 0, [1, 2]);
  println(show(s))
}`, []string{"`foldl` performs {IO}", "use `foldlE` from std/list"}, []string{"also exported by"}},
		{"own function with an explicitly pure parameter suggests an effect row", `func twice(f: int -> int ! {}, x: int) -> int = f(f(x))
export func main() -> () ! {IO} = println(show(twice(\x. { println("hi"); x + 1 }, 1)))`,
			[]string{"argument 1 of `twice` performs {IO}", "give that parameter an effect row, e.g. `a -> b ! {IO}`"}, []string{"E` from"}},
		{"a named effectful function into map names mapE", `import std/list (map)
export func main() -> () ! {IO} {
  let _ = map(println, ["a", "b"]);
  ()
}`, []string{"argument 1 of `map` performs {IO}", "use `mapE` from std/list"}, []string{"also exported by"}},
		{"a pure function into an IO parameter is not blamed on the argument", `pure func inc(x: int) -> int = x + 1
func run(f: int -> int ! {IO}, x: int) -> int ! {IO} = f(x)
export func main() -> () ! {IO} = println(show(run(inc, 1)))`,
			[]string{"failed to unify parameter 0"}, []string{"takes a pure function", "performs {IO}"}},
		{"a non-effect failure keeps the collision note", `import std/list (map)
export func main() -> () ! {IO} = println(show(map(\x. x + 1, "abc")))`,
			[]string{"also exported by"}, []string{"takes a pure function"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := checkModuleSource(t, "effect_arg", header+tt.src+"\n")
			if err == nil {
				t.Fatal("expected a type error")
			}
			msg := err.Error()
			for _, w := range tt.want {
				if !strings.Contains(msg, w) {
					t.Errorf("error lacks %q:\n%s", w, msg)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(msg, w) {
					t.Errorf("error should not contain %q:\n%s", w, msg)
				}
			}
		})
	}
}

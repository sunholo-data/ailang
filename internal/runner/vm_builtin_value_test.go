package runner

import (
	"os"
	"path/filepath"
	"testing"
)

// Issue #2311: passing a builtin as a first-class function value (e.g.
// `map(intToFloat, [1, 2, 3])`) must compile and run identically on both
// the evaluator and `--bytecode --strict-bytecode`.
func TestVMBuiltinAsFunctionValue_Parity(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "issue 2311 repro map intToFloat and foldl",
			src: "module m/main\n" +
				"import std/math (intToFloat)\n" +
				"import std/list (map, foldl)\n" +
				"import std/io (println)\n" +
				"export func main() -> () ! {IO} = println(show(foldl(\\a x. a + x, 0.0, map(intToFloat, [1, 2, 3]))))\n",
			want: "6.0\n",
		},
		{
			name: "map with show and floatToInt builtins",
			src: "module m/main\n" +
				"import std/math (floatToInt)\n" +
				"import std/list (map)\n" +
				"import std/io (println)\n" +
				"export func main() -> () ! {IO} {\n" +
				"  println(show(map(show, [1, 2, 3])));\n" +
				"  println(show(map(floatToInt, [1.9, 2.1, 3.7])))\n" +
				"}\n",
			want: "[\"1\", \"2\", \"3\"]\n[1, 2, 3]\n",
		},
		{
			name: "let-bound and returned builtin value",
			src: "module m/main\n" +
				"import std/math (intToFloat)\n" +
				"import std/io (println)\n" +
				"func pick(b: bool) -> (int -> float) = if b then intToFloat else \\x. 0.0\n" +
				"export func main() -> () ! {IO} {\n" +
				"  let f = intToFloat;\n" +
				"  let g = pick(true);\n" +
				"  println(show(f(4) + g(5)))\n" +
				"}\n",
			want: "9.0\n",
		},
		{
			name: "binary builtin passed to foldl",
			src: "module m/main\n" +
				"import std/list (foldl)\n" +
				"import std/io (println)\n" +
				"export func main() -> () ! {IO} = println(show(foldl(concat_String, \"\", [\"a\", \"b\", \"c\"])))\n",
			want: "abc\n",
		},
		{
			name: "effectful wired builtin passed as callback",
			src: "module m/main\n" +
				"import std/io (println)\n" +
				"func apply(f: string -> () ! {IO}, s: string) -> () ! {IO} = f(s)\n" +
				"export func main() -> () ! {IO} = apply(println, \"hello\")\n",
			want: "hello\n",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			if err := os.MkdirAll("m", 0o755); err != nil {
				t.Fatal(err)
			}
			entry := filepath.Join(root, "m", "main.ail")
			if err := os.WriteFile(entry, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			runOnEngines(t, entry, c.want, []string{"eval", "strict-bytecode"})
		})
	}
}

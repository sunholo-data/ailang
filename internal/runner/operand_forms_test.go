package runner

import (
	"path/filepath"
	"testing"
)

// TST-OPFORM-02: constants on the right in every operator and width, and calls
// whose arguments are folded, print the same on both engines.
func TestOperandFormsOnBothEngines(t *testing.T) {
	src := `module forms
import std/io (println)
import std/list (map, range)

pure func ops(n: int) -> [int] =
  [n + 1, n - 1, n * 3, n / 7, n % 7, n / -1, n % -5, n & 15, n << 3, n >> 2, n + 127, n + 128, n - 128, n - 129, n % 1000003]
pure func cmps(n: int) -> [bool] = [n == 3, n != 3, n < 3, n <= 3, n > 3, n >= 3, n > 200, not (n < 3)]
pure func pick(a: int, b: int, c: int) -> int = a * 100 + b * 10 + c
pure func shadow(n: int) -> int {
  let t = n + 1;
  let n = 5;
  pick(t, n, 1)
}
pure func nest(n: int) -> int = pick(pick(n - 1, n + 1, n), n * n, pick(n, n, n - 2))
pure func band(n: int) -> int = if n < 0 then 0 else if n == 0 then 1 else if n >= 10 then 3 else 2
pure func count(i: int, acc: int) -> int = if i <= 0 then acc else count(i - 1, acc + i)
pure func half(x: float) -> float = x * 0.5 + 1.0

export func main() -> () ! {IO} {
  println(show(map(ops, [0, 1, -1, 100, -100, 9223372036854775807])));
  println(show(map(cmps, [2, 3, 4])));
  println(show(map(shadow, [1, 7])));
  println(show(map(nest, [2, 5])));
  println(show(map(band, [-4, 0, 5, 10])));
  println(show((count(100000, 0), half(3.0))))
}
`
	t.Chdir(t.TempDir())
	file := filepath.Join(".", "forms.ail")
	want := runOnEngine(t, file, src, "eval")
	if got := runOnEngine(t, file, src, "strict"); got != want {
		t.Errorf("VM printed\n%s\nevaluator printed\n%s", got, want)
	}
	if len(want) < 400 {
		t.Errorf("the program printed only %q", want)
	}
}

package runner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestKernelBranchPairs puts every two operations that may trap in the two
// branches of an if, and uses the result as a number and as a length. wazero
// 1.12.0 on arm64 got one such pair wrong, from the second call on, see
// TestKernelFloatToIntInBranch.
func TestKernelBranchPairs(t *testing.T) {
	ops := []string{
		"5", "a + b", "a / b", "a % b", "a / 7", "a % 7", "a ^ b", "a << b", "floatToInt(x)", "floatToInt(x / 2.0)",
		"A.get(ys, a)", "L.length(L.range(0, b))", "L.nthOr([a, b], a, 3)", "back(a, b)",
	}
	var src strings.Builder
	src.WriteString("import std/array as A\nimport std/list as L\nimport std/math (floatToInt, intToFloat)\n" +
		"pure func back(n: int, b: int) -> int = if n <= 0 then b else back(n - 1, b) + 1\n")
	var names []string
	for i, p := range ops {
		for j, q := range ops {
			name := fmt.Sprintf("p%d_%d", i, j)
			names = append(names, name)
			pick := fmt.Sprintf("(if a > b then %s else %s)", p, q)
			fmt.Fprintf(&src, "pure func %s(a: int, b: int, x: float, ys: Array[int]) -> ([int], int, int) = (L.range(0, %s %% 50), L.foldl(\\s i. s + i, 0, L.range(0, %s %% 40)), a + %s)\n", name, pick, pick, pick)
			fmt.Fprintf(&src, "export pure func go_%s(a: int, b: int) -> ([int], int, int) = %s(a, b, intToFloat(b) + 1.5, A.fromList([4, 9, 2, 7, 6, 5, 8]))\n", name, name)
		}
	}
	e := kernelProgram(t, "pairs", src.String())
	mustCompile(t, e, names...)
	on := bothEngines(t, e)
	for _, name := range names {
		for _, in := range [][2]int64{{5, 3}, {5, 3}, {3, 5}, {3, 5}, {5, 3}, {3, 0}, {0, 3}, {6, 6}, {3, 5}} {
			sameOnBoth(t, on, "go_"+name, bytecode.NewInt(in[0]), bytecode.NewInt(in[1]))
		}
	}
}

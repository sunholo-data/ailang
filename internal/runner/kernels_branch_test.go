package runner

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestKernelBranchPairs puts every two operations that may trap in the two
// branches of an if, and uses the result as a number and as a length. wazero
// 1.12.0 on arm64 got one such pair wrong, from the second call on, see
// TestKernelRemainderInBranch.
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

// TestKernelBitAndWithZero compares a & b with zero in every way, on either
// side, as a branch, and inside library functions. wazero 1.12.0 joins the two
// into one instruction and gets 0 < (a & b) wrong (its issue 2620).
func TestKernelBitAndWithZero(t *testing.T) {
	conds := []string{}
	for _, op := range []string{"<", "<=", ">", ">=", "==", "!="} {
		conds = append(conds, "0 "+op+" (a & b)", "(a & b) "+op+" 0", "z "+op+" m", "m "+op+" z")
	}
	var src strings.Builder
	src.WriteString("import std/array as A\nimport std/list as L\n")
	names := []string{"lists"}
	for i, cond := range conds {
		name := fmt.Sprintf("c%d", i)
		names = append(names, name)
		fmt.Fprintf(&src, "pure func %s(a: int, b: int) -> int = {\n  let z = 0;\n  let m = a & b;\n  if %s then 1 else z - 7\n}\nexport pure func go_%s(a: int, b: int) -> int = %s(a, b)\n", name, cond, name, name)
	}
	src.WriteString("pure func lists(a: int, b: int) -> ([int], int, int) = (L.range(0, a & b), L.nthOr([4, 5, 6], a & b, 9), L.length(L.take(a & b, [1, 2, 3])))\n" +
		"export pure func go_lists(a: int, b: int) -> ([int], int, int) = lists(a, b)\n")
	e := kernelProgram(t, "bitand", src.String())
	mustCompile(t, e, names...)
	on := bothEngines(t, e)
	for _, name := range names {
		for _, in := range [][2]int64{{5, 7}, {8, 7}, {0, 0}, {-1, 2}, {2, 1}} {
			sameOnBoth(t, on, "go_"+name, bytecode.NewInt(in[0]), bytecode.NewInt(in[1]))
		}
	}
	for _, name := range names[1:] {
		sameOnBoth(t, on, "go_"+name, bytecode.NewInt(-1), bytecode.NewInt(-2))
		sameOnBoth(t, on, "go_"+name, bytecode.NewInt(-1), bytecode.NewInt(-1<<63))
	}
}

// TestKernelRandomIntegers compares functions that are nothing but integer
// operations and branches. That is where a code generator joins and reorders
// instructions, and the programs of TestKernelRandomPrograms have few of them.
func TestKernelRandomIntegers(t *testing.T) {
	first, _ := strconv.Atoi(os.Getenv("KERNEL_SEED"))
	for seed := first; seed < first+4; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		pick := func(xs ...string) string { return xs[r.Intn(len(xs))] }
		var number, cond func(depth int) string
		number = func(depth int) string {
			if depth <= 0 || r.Intn(5) == 0 {
				return pick("a", "b", "c", "a", "b", "c", "0", "1", "2", "7", "255", "4294967295")
			}
			switch r.Intn(8) {
			case 0, 1:
				return fmt.Sprintf("(if %s then %s else %s)", cond(depth-1), number(depth-1), number(depth-1))
			case 2:
				return "bitwiseOr(" + number(depth-1) + ", " + number(depth-1) + ")"
			case 3:
				return "(" + number(depth-1) + pick(" << ", " >> ", " / ", " % ") + pick("1", "3", "31", "63") + ")"
			}
			return "(" + number(depth-1) + pick(" + ", " - ", " * ", " & ", " & ", " ^ ") + number(depth-1) + ")"
		}
		cond = func(depth int) string {
			if depth > 0 && r.Intn(4) == 0 {
				return "(" + cond(depth-1) + pick(" && ", " || ") + cond(depth-1) + ")"
			}
			x, y := number(depth), number(depth)
			switch r.Intn(6) {
			case 0:
				x = "0"
			case 1:
				y = "0"
			}
			return "(" + x + pick(" < ", " <= ", " > ", " >= ", " == ", " != ") + y + ")"
		}
		var src strings.Builder
		src.WriteString("import std/math (bitwiseOr)\n")
		var names []string
		for i := range 150 {
			name := fmt.Sprintf("n%d", i)
			names = append(names, name)
			fmt.Fprintf(&src, "pure func %s(a: int, b: int, c: int) -> int = if %s then %s else %s\n", name, cond(2), number(3), number(3))
			fmt.Fprintf(&src, "export pure func go_%s(a: int, b: int, c: int) -> int = %s(a, b, c)\n", name, name)
		}
		e := kernelProgram(t, "integers", src.String())
		mustCompile(t, e, names...)
		on := bothEngines(t, e)
		ints := []int64{0, 1, 2, 5, 8, -1, -2, 255, 1 << 31, 1 << 32, math.MaxInt64, math.MinInt64}
		for _, name := range names {
			for range 12 {
				in := func() bytecode.Value { return bytecode.NewInt(ints[r.Intn(len(ints))]) }
				sameOnBoth(t, on, "go_"+name, in(), in(), in())
			}
		}
	}
}

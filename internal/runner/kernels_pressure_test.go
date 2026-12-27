package runner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestKernelRegisterPressure divides while more values are live than the CPU has
// registers. wazero 1.12.0 on arm64 then loses the quotient of a remainder
// (wazero issue 2588, fixed after that release in 2508).
func TestKernelRegisterPressure(t *testing.T) {
	for _, op := range []string{"i % m", "i / m", "(i * 7) % (m + 1) + i / m", "floatToInt(intToFloat(i) / 2.0) % m", "if i % 2 == 0 then i % m else i / m", "i % 7"} {
		for _, live := range []int{4, 12, 20, 24, 28, 34, 40} {
			var params, args, lets, sum strings.Builder
			for k := range live {
				fmt.Fprintf(&params, ", v%d: int", k)
				fmt.Fprintf(&args, ", n + %d", k)
				fmt.Fprintf(&lets, "let w%d = v%d * %d; ", k, k, k+3)
				fmt.Fprintf(&sum, " + w%d", k)
			}
			e := kernelProgram(t, "pressure", fmt.Sprintf(`import std/list as L
import std/math (floatToInt, intToFloat)
pure func f(n: int, m: int%s) -> int = { %slet s = L.foldl(\s i. if s > 1000000 then s - i else s * 2 + (%s), 1, L.range(0, n)); s%s }
export pure func go_f(n: int, m: int) -> int = f(n, m%s)
`, &params, &lets, op, &sum, &args))
			mustCompile(t, e, "f")
			on := bothEngines(t, e)
			for _, in := range [][2]int64{{1, 13}, {4, 13}, {5, 13}, {40, 7}, {40, 7}, {9, -4}, {3, 0}} {
				sameOnBoth(t, on, "go_f", bytecode.NewInt(in[0]), bytecode.NewInt(in[1]))
			}
		}
	}
}

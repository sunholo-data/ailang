package runner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

// Each function recurses through a callback that compiled code writes in place.
// R stands for the recursive call.
var recursiveCallbacks = map[string]string{
	"plain":     `1 + R`,
	"map":       `match L.map(\x. R + x, [1]) { [v] => v, _ => 0 }`,
	"filter":    `L.length(L.filter(\x. R + x >= 0, [1]))`,
	"foldl":     `L.foldl(\s x. s + x + R, 0, [1])`,
	"any":       `if L.any(\x. R + x > 0, [1]) then 1 else 0`,
	"all":       `if L.all(\x. R + x > 0, [1]) then 1 else 0`,
	"sortBy":    `match L.sortBy(\x y. x - y + R * 0, [2, 1]) { [v, _] => v, _ => 0 }`,
	"flatMap":   `L.length(L.flatMap(\x. [R + x], [1]))`,
	"named":     `match L.map(callee, [n]) { [v] => v, _ => 0 }`,
	"partition": `match L.partition(\x. R + x >= 0, [1]) { (a, _) => L.length(a) }`,
	"zipWith":   `match L.zipWith(\x y. R + x + y, [1], [2]) { [v] => v, _ => 0 }`,
	"mapAccumL": `match L.mapAccumL(\s x. (R + x, s), 0, [1]) { (_, s) => s }`,
	"nested":    `L.foldl(\s x. s + L.foldl(\t y. t + y + R, 0, [x]), 0, [1])`,
	"leaves":    `R + L.foldl(\s x. s + L.foldl(\t y. t + L.foldl(\u z. u + L.foldl(\w q. w + q, 0, [z]), 0, [y]), 0, [x]), 0, [1])`,
}

// The recursion limit is the same with and without compiled code, also if the
// recursion goes through callbacks that need no call in compiled code.
func TestKernelDepthThroughCallbacks(t *testing.T) {
	const limit = 1000
	for name, body := range recursiveCallbacks {
		t.Run(name, func(t *testing.T) {
			e := kernelProgram(t, "depth", fmt.Sprintf("import std/list as L\npure func down(n: int) -> int = if n == 0 then 0 else %s\npure func callee(n: int) -> int = down(n - 1) + 1\nexport pure func go(n: int) -> int = down(n) + 1\n",
				strings.ReplaceAll(body, "R", "down(n - 1)")))
			mustCompile(t, e, "down")
			run := func(compiled bool, n int64) string {
				machine := vm.NewVM(e.Image)
				machine.MaxStack = limit
				machine.Effects = &effects.EffContext{GoCtx: t.Context()}
				if compiled {
					defer attachKernels(machine, e, nil, kernel.Options{}).close()
				}
				for _, p := range e.Image.Prototypes {
					if p.Name == "bench/depth.go" {
						v, err := machine.Run(p, []bytecode.Value{bytecode.NewInt(n)})
						if err != nil && !strings.Contains(err.Error(), "RT_REC_003") {
							t.Fatal(err)
						}
						return fmt.Sprint(v, err != nil)
					}
				}
				t.Fatal("no go")
				return ""
			}
			lo, hi := int64(0), int64(2*limit) // the VM is fine with lo and not with hi
			for lo+1 < hi {
				if mid := (lo + hi) / 2; strings.HasSuffix(run(false, mid), "false") {
					lo = mid
				} else {
					hi = mid
				}
			}
			t.Logf("%d levels, %.1f calls each", lo, limit/float64(lo))
			for _, n := range []int64{1, lo / 2, lo - 30, lo - 9, lo - 3, lo - 2, lo - 1, lo, lo + 1, lo + 2, lo + 9, lo * 2, lo * 5} {
				if want, got := run(false, n), run(true, n); got != want {
					t.Errorf("%d levels of at most %d: got %s, want %s", n, lo, got, want)
				}
			}
		})
	}
}

package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/types"
)

// buildFloatRecordModule2903 generates a deterministic float/record-heavy AILANG
// engineering module matching PLE-Bench thermal/structural simulation workloads
// (#2903): nominal record aliases, record literals, field accesses, record
// updates, float literals & arithmetic, conditionals, and cross-function calls.
//
// Line count formula: 4 header lines + numFuncs * (3 + 4*letsPerFunc) lines.
//   - (4, 142)   = 2,288 lines
//   - (8, 142)   = 4,572 lines
//   - (16, 142)  = 9,140 lines
//   - (208, 10)  = 9,156 lines (many-function shape)
func buildFloatRecordModule2903(numFuncs, letsPerFunc int) (string, int) {
	var b strings.Builder
	b.WriteString("module m\n")
	b.WriteString("type ThermalNode = { temp: float, flow: float, power: float, cost: float, loss: float, eff: float }\n")
	b.WriteString("type FrameJoint = { fx: float, fy: float, moment: float, drift: float, ratio: float }\n")
	b.WriteString("pure func clampPos(x: float, lo: float) -> float = if x < lo then lo else x\n")

	for fn := 0; fn < numFuncs; fn++ {
		fmt.Fprintf(&b, "export pure func step_%d(in0: ThermalNode, j0: FrameJoint, scale: float) -> ThermalNode {\n", fn)
		b.WriteString("  let n0 = { in0 | temp: in0.temp + 0.25 * scale, flow: clampPos(in0.flow, 0.1) };\n")
		for k := 1; k <= letsPerFunc; k++ {
			prev := k - 1
			c1 := fmt.Sprintf("%.4f", 1.01+float64(k%17)*0.0125)
			c2 := fmt.Sprintf("%.4f", 0.35+float64((fn+k)%13)*0.025)
			fmt.Fprintf(&b, "  let q%d = (n%d.temp * n%d.flow * %s) + (j0.fx * %s) - (n%d.loss / (n%d.eff + 0.5));\n",
				k, prev, prev, c1, c2, prev, prev)
			fmt.Fprintf(&b, "  let j%d = { fx: j0.fx + q%d * 0.01, fy: j0.fy - q%d * 0.005, moment: j0.moment + q%d, drift: j0.drift + 0.001, ratio: q%d / (n%d.power + 1.0) };\n",
				k, k, k, k, k, prev)
			if fn > 0 && k%6 == 0 {
				dep := fn - 1
				fmt.Fprintf(&b, "  let sub%d = step_%d(n%d, j%d, %s);\n", k, dep, prev, k, c2)
				fmt.Fprintf(&b, "  let n%d = { sub%d | power: n%d.power + q%d * 0.5, cost: sub%d.cost + j%d.ratio * 1.25, loss: n%d.loss + 0.02 };\n",
					k, k, prev, k, k, k, prev)
			} else {
				fmt.Fprintf(&b, "  let adj%d = if q%d > n%d.power then q%d * 0.85 else n%d.power * 0.95;\n",
					k, k, prev, k, prev)
				fmt.Fprintf(&b, "  let n%d = { n%d | temp: n%d.temp + 0.01 * adj%d, power: adj%d, cost: n%d.cost + j%d.moment * 0.1, eff: clampPos(n%d.eff - 0.0005, 0.2) };\n",
					k, prev, prev, k, k, prev, k, prev)
			}
		}
		fmt.Fprintf(&b, "  n%d\n}\n", letsPerFunc)
	}
	src := b.String()
	return src, strings.Count(src, "\n")
}

func runColdCheck2903(tb testing.TB, src string) time.Duration {
	tb.Helper()
	prev := types.SetEnvVarCrossCheck(false)
	defer types.SetEnvVarCrossCheck(prev)
	dir := tb.TempDir()
	fpath := filepath.Join(dir, "m.ail")
	if err := os.WriteFile(fpath, []byte(src), 0o644); err != nil {
		tb.Fatal(err)
	}
	start := time.Now()
	res, err := Run(Config{
		DryLink:      true,
		NoCache:      true,
		RelaxModules: true,
	}, Source{
		Code:     src,
		Filename: fpath,
	})
	elapsed := time.Since(start)
	if err != nil {
		tb.Fatalf("check returned error: %v", err)
	}
	if len(res.Errors) > 0 {
		tb.Fatalf("check reported errors: %v", res.Errors)
	}
	return elapsed
}

// TestCheckPerf2903_FloatRecordScaling is a regression test for #2903:
// `ailang check` previously scaled quadratically O(n^2) on large float/record-heavy
// modules (7.1s at ~4,560 lines, 25.7s at ~9,120 lines), tripping the 10s check
// deadline. Targets from #2903: <1.5s on ~4,500 lines and <3.5s on ~9,100 lines.
func TestCheckPerf2903_FloatRecordScaling(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 4500/9100-line scaling check in -short mode")
	}

	// 1) ~4,572 lines (8 functions x 142 lets) — target < 1.5s (#2903)
	src4500, lines4500 := buildFloatRecordModule2903(8, 142)
	dur4500 := runColdCheck2903(t, src4500)
	t.Logf("4500-line float/record module (%d lines): %v", lines4500, dur4500)
	if dur4500 > 1500*time.Millisecond {
		t.Fatalf("check on %d-line float/record module took %v (target < 1.5s, #2903)", lines4500, dur4500)
	}

	// 2) ~9,140 lines (16 functions x 142 lets) — target < 3.5s (#2903)
	src9100, lines9100 := buildFloatRecordModule2903(16, 142)
	dur9100 := runColdCheck2903(t, src9100)
	ratio := float64(dur9100) / float64(max(dur4500, time.Millisecond))
	t.Logf("9100-line float/record module (%d lines): %v (2x ratio: %.2fx)", lines9100, dur9100, ratio)
	if dur9100 > 3500*time.Millisecond {
		t.Fatalf("check on %d-line float/record module took %v (target < 3.5s, #2903)", lines9100, dur9100)
	}

	// 3) ~9,156 lines across 208 top-level functions — verifies cross-declaration scaling (< 3.5s)
	srcMany, linesMany := buildFloatRecordModule2903(208, 10)
	durMany := runColdCheck2903(t, srcMany)
	t.Logf("9100-line many-funcs module (%d lines, 208 funcs): %v", linesMany, durMany)
	if durMany > 3500*time.Millisecond {
		t.Fatalf("check on %d-line 208-func module took %v (target < 3.5s, #2903)", linesMany, durMany)
	}
}

// BenchmarkCheckFloatRecordModule4500 measures cold `ailang check` throughput
// on a ~4,572-line float/record-heavy module (#2903).
func BenchmarkCheckFloatRecordModule4500(b *testing.B) {
	prev := types.SetEnvVarCrossCheck(false)
	defer types.SetEnvVarCrossCheck(prev)
	src, lines := buildFloatRecordModule2903(8, 142)
	b.ReportMetric(float64(lines), "lines")
	dir := b.TempDir()
	fpath := filepath.Join(dir, "m.ail")
	if err := os.WriteFile(fpath, []byte(src), 0o644); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := Run(Config{
			DryLink:      true,
			NoCache:      true,
			RelaxModules: true,
		}, Source{
			Code:     src,
			Filename: fpath,
		})
		if err != nil || len(res.Errors) > 0 {
			b.Fatalf("check failed: err=%v errs=%v", err, res.Errors)
		}
	}
}

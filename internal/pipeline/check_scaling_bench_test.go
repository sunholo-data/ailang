package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/types"
)

// generateFloatRecordModule produces a realistic float/record-heavy engineering
// module with targetBlocks repeated sections of record types, helper functions,
// let-bindings, float arithmetic, record updates, and match/if expressions.
// Each block is 20 lines (plus a 24-line preamble), so:
//   - 56 blocks  = 1,144 lines
//   - 113 blocks = 2,284 lines
//   - 227 blocks = 4,564 lines
//   - 455 blocks = 9,124 lines
func generateFloatRecordModule(blocks int) string {
	var b strings.Builder
	b.Grow(blocks * 640)
	b.WriteString(`module scale_bench

export type ZoneMode = Cooling | Heating | Economizer | Bypass

export type NodeState = {
  id: int,
  tempC: float,
  humidity: float,
  flowLps: float,
  powerKw: float,
  costUsd: float,
  loadFrac: float,
  mode: ZoneMode
}

pure func clampF(x: float, lo: float, hi: float) -> float {
  if x < lo then lo else if x > hi then hi else x
}

pure func modeFactor(m: ZoneMode) -> float {
  match m {
    Cooling => 1.08,
    Heating => 1.15,
    Economizer => 0.62,
    Bypass => 0.25
  }
}

pure func makeBaseState(id: int, tempC: float) -> NodeState =
  { id: id, tempC: tempC, humidity: 0.45, flowLps: 120.0, powerKw: 18.5, costUsd: 0.0, loadFrac: 0.5, mode: Cooling }
`)

	for i := 0; i < blocks; i++ {
		mode := []string{"Cooling", "Heating", "Economizer", "Bypass"}[i%4]
		prev := "makeBaseState(0, 22.5)"
		if i > 0 {
			prev = fmt.Sprintf("step%d(makeBaseState(%d, %.2f))", i-1, i, 18.0+float64(i%12)*0.75)
		}
		fmt.Fprintf(&b, `
export type Metrics%d = {
  enthalpy: float,
  cop: float,
  dpUsd: float,
  margin: float
}

pure func evalMetrics%d(s: NodeState, ambient: float) -> Metrics%d {
  let dt = s.tempC - ambient;
  let mf = modeFactor(s.mode);
  let enthalpy = 1.006 * s.tempC + s.humidity * (2501.0 + 1.86 * s.tempC);
  let load = clampF((dt * s.flowLps * 0.0012 + 1.5) * mf, 0.1, 450.0);
  let cop = if dt > 4.0 then 4.2 / (1.0 + 0.03 * dt) else 5.6 - 0.1 * s.loadFrac;
  let dpUsd = (load / cop) * 0.142 + s.powerKw * 0.08;
  { enthalpy: enthalpy, cop: cop, dpUsd: dpUsd, margin: 1.0 - s.loadFrac }
}

pure func step%d(s: NodeState) -> NodeState {
  let base = if s.tempC > 26.0 then { s | mode: Cooling } else { s | mode: %s };
  let m = evalMetrics%d(base, %.2f);
  { base | tempC: base.tempC - m.margin * 0.4, powerKw: m.dpUsd * 1.15, costUsd: base.costUsd + m.dpUsd, loadFrac: clampF(m.cop / 6.0, 0.05, 1.0) }
}
`, i, i, i, i, mode, i, 14.0+float64(i%15)*0.6)
		_ = prev
	}

	b.WriteString("\nexport pure func runAll(initTemp: float) -> float {\n")
	b.WriteString("  let s0 = makeBaseState(0, initTemp);\n")
	for i := 0; i < blocks; i++ {
		if i == 0 {
			fmt.Fprintf(&b, "  let r%d = step%d(s0);\n", i, i)
		} else {
			fmt.Fprintf(&b, "  let r%d = step%d(r%d);\n", i, i, i-1)
		}
	}
	fmt.Fprintf(&b, "  r%d.costUsd\n}\n", blocks-1)
	return b.String()
}

func runCheckScalingCase(b *testing.B, blocks int) {
	prev := types.SetEnvVarCrossCheck(false)
	defer types.SetEnvVarCrossCheck(prev)
	src := generateFloatRecordModule(blocks)
	lines := strings.Count(src, "\n") + 1
	dir := b.TempDir()
	path := filepath.Join(dir, "scale_bench.ail")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		b.Fatal(err)
	}
	b.Setenv("AILANG_NO_CACHE", "1")
	b.Chdir(dir)
	b.ReportMetric(float64(lines), "lines")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Run(Config{Mode: ModeCheck, DryLink: true}, Source{Code: src, Filename: "scale_bench.ail"})
		if err != nil {
			b.Fatalf("check failed for %d blocks (%d lines): %v", blocks, lines, err)
		}
	}
}

func BenchmarkCheckScaling(b *testing.B) {
	for _, tc := range []struct {
		name   string
		blocks int
	}{
		{"1k_lines", 46},
		{"2k_lines", 94},
		{"4k_lines", 189},
	} {
		b.Run(tc.name, func(b *testing.B) {
			runCheckScalingCase(b, tc.blocks)
		})
	}
}

// TestCheckScaling2903 guards against the O(n²) `ailang check` cliff on large
// record-heavy modules (#2903): twice the lines must cost about twice the work.
// Work is bytes allocated, which repeats to within 1% on a loaded machine.
// Measured on 2026-12-23: 180 and 387 MB (2.2x); 605 and 2,063 MB (3.4x) with
// the fix reverted.
func TestCheckScaling2903(t *testing.T) {
	measure := func(blocks int) (mb uint64) {
		t.Run(fmt.Sprintf("blocks_%d", blocks), func(t *testing.T) {
			mb = checkAllocMB(t, generateFloatRecordModule(blocks), "scale_bench.ail")
		})
		return mb
	}
	half, full := measure(189), measure(379)
	if half == 0 || full == 0 {
		t.Fatalf("nothing measured: %d and %d MB", half, full)
	}
	ratio := float64(full) / float64(half)
	t.Logf("%d MB, then %d MB for twice the lines: %.2fx", half, full, ratio)
	if ratio > 2.7 {
		t.Errorf("twice the lines allocated %.2fx as much, limit 2.7x", ratio)
	}
	if full > 800 {
		t.Errorf("check allocated %d MB, budget 800 MB", full)
	}
}

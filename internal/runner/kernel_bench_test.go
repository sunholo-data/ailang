package runner

import (
	"context"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/kernel"
	"github.com/sunholo-data/ailang/internal/vm"
)

// Compiled numeric kernel benchmarks (M-WASM-NUMERIC-KERNELS Phase 3).
// Each workload compiles bytecode and WebAssembly once before timing and
// verifies that every target function actually compiled (no silent fallback
// to the plain VM) and returned the exact answer produced by the plain VM.
// tools/perf_sweep.sh banks their ns/op and B/op as the kernel_* metrics.

// kernelBlurSource is the frozen image smooth + Sobel edge workload from
// benchmarks/numeric/blur.ail with a pure int-digest entry for benchmarking.
const kernelBlurSource = `
import std/array as A
import std/list (foldl, map, range)
import std/math (absInt, clampInt, minInt)

pure func image(w: int, h: int) -> Array[int] = A.fromList(map(\i. {
  let x = i % w
  let y = i / w;
  (x * x + y * y * 3 + (x ^ y) * 7) % 256
}, range(0, w * h)))

pure func at(img: Array[int], w: int, h: int, x: int, y: int) -> int =
  A.get(img, clampInt(y, 0, h - 1) * w + clampInt(x, 0, w - 1))

pure func smooth(img: Array[int], w: int, h: int, x: int, y: int) -> int =
  (at(img, w, h, x - 1, y - 1) + 2 * at(img, w, h, x, y - 1) + at(img, w, h, x + 1, y - 1) +
   2 * at(img, w, h, x - 1, y) + 4 * at(img, w, h, x, y) + 2 * at(img, w, h, x + 1, y) +
   at(img, w, h, x - 1, y + 1) + 2 * at(img, w, h, x, y + 1) + at(img, w, h, x + 1, y + 1)) / 16

pure func edge(img: Array[int], w: int, h: int, x: int, y: int) -> int {
  let gx = at(img, w, h, x + 1, y - 1) + 2 * at(img, w, h, x + 1, y) + at(img, w, h, x + 1, y + 1) -
           at(img, w, h, x - 1, y - 1) - 2 * at(img, w, h, x - 1, y) - at(img, w, h, x - 1, y + 1)
  let gy = at(img, w, h, x - 1, y + 1) + 2 * at(img, w, h, x, y + 1) + at(img, w, h, x + 1, y + 1) -
           at(img, w, h, x - 1, y - 1) - 2 * at(img, w, h, x, y - 1) - at(img, w, h, x + 1, y - 1)
  minInt(255, absInt(gx) + absInt(gy))
}

pure func smoothAll(img: Array[int], w: int, h: int) -> Array[int] =
  A.fromList(map(\i. smooth(img, w, h, i % w, i / w), range(0, w * h)))

pure func edges(img: Array[int], w: int, h: int) -> Array[int] =
  A.fromList(map(\i. edge(img, w, h, i % w, i / w), range(0, w * h)))

pure func repeat(img: Array[int], w: int, h: int, n: int) -> Array[int] =
  if n == 0 then img else repeat(smoothAll(img, w, h), w, h, n - 1)

export pure func blurDigest(w: int) -> int {
  let h = (w * 3) / 4
  let out = edges(repeat(image(w, h), w, h, 4), w, h)
  foldl(\acc p. (acc * 31 + p) % 1000000007, 7, A.toList(out))
}
`

// kernelNBodySource is the frozen solar-system N-body workload from
// benchmarks/numeric/nbody.ail with a pure int-digest entry for benchmarking.
const kernelNBodySource = `
import std/list (foldl, map)
import std/math (sqrt, round, floatToInt)

type Body = { x: float, y: float, z: float, vx: float, vy: float, vz: float, mass: float }
type Vec = { x: float, y: float, z: float }

pure func bodies() -> [Body] =
  [{ x: 0.0, y: 0.0, z: 0.0, vx: 0.0, vy: 0.0, vz: 0.0, mass: 39.47841760435743 },
   { x: 4.841431442464721, y: -1.1603200440274284, z: -0.10362204447112311, vx: 0.606326392995832, vy: 2.81198684491626, vz: -0.02521836165988763, mass: 0.03769367487038949 },
   { x: 8.34336671824458, y: 4.124798564124305, z: -0.4035234171143214, vx: -1.0107743461787924, vy: 1.8256623712304119, vz: 0.008415761376584154, mass: 0.011286326131968767 },
   { x: 12.894369562139131, y: -15.111151401698631, z: -0.22330757889265573, vx: 1.0827910064415354, vy: 0.8687130181696082, vz: -0.010832637401363636, mass: 0.0017237240570597112 },
   { x: 15.379697114850917, y: -25.919314609987964, z: 0.17925877295037118, vx: 0.979090732243898, vy: 0.5946989986476762, vz: -0.034755955504078104, mass: 0.0020336868699246304 }]

pure func pull(b: Body, acc: Vec, o: Body) -> Vec {
  let dx = o.x - b.x
  let dy = o.y - b.y
  let dz = o.z - b.z
  let d2 = dx * dx + dy * dy + dz * dz
  if d2 == 0.0 then acc else {
    let k = o.mass / (d2 * sqrt(d2));
    { x: acc.x + dx * k, y: acc.y + dy * k, z: acc.z + dz * k }
  }
}

pure func advance(all: [Body], dt: float, b: Body) -> Body {
  let a = foldl(\acc o. pull(b, acc, o), { x: 0.0, y: 0.0, z: 0.0 }, all)
  let vx = b.vx + a.x * dt
  let vy = b.vy + a.y * dt
  let vz = b.vz + a.z * dt;
  { x: b.x + vx * dt, y: b.y + vy * dt, z: b.z + vz * dt, vx: vx, vy: vy, vz: vz, mass: b.mass }
}

pure func runSteps(all: [Body], dt: float, n: int) -> [Body] =
  if n == 0 then all else runSteps(map(\b. advance(all, dt, b), all), dt, n - 1)

pure func kinetic(b: Body) -> float = 0.5 * b.mass * (b.vx * b.vx + b.vy * b.vy + b.vz * b.vz)

pure func potential(b: Body, others: [Body]) -> float = foldl(\e o. {
  let dx = b.x - o.x
  let dy = b.y - o.y
  let dz = b.z - o.z
  e - b.mass * o.mass / sqrt(dx * dx + dy * dy + dz * dz)
}, 0.0, others)

pure func energy(all: [Body]) -> float = match all {
  [] => 0.0,
  b :: rest => kinetic(b) + potential(b, rest) + energy(rest)
}

export pure func nbodyEnergy(steps: int) -> int =
  floatToInt(round(energy(runSteps(bodies(), 0.01, steps)) * 1e+09))
`

// kernelAlignSource is the frozen Smith-Waterman workload from
// benchmarks/numeric/align.ail with a pure int entry for benchmarking.
const kernelAlignSource = `
import std/list (foldl, map, mapAccumL, range, zip)
import std/math (maxInt)

type Left = { diag: int, left: int, best: int }

pure func sequence(n: int, seed: int) -> [int] {
  let (xs, _) = mapAccumL(\s _. {
    let next = (s * 1103515245 + 12345) % 2147483648;
    ((next >> 16) % 4, next)
  }, seed, range(0, n))
  xs
}

pure func nextRow(c: int, b: [int], above: [int], best: int) -> ([int], int) {
  let (row, end) = mapAccumL(\s (d, up). {
    let hit = s.diag + (if c == d then 3 else -3)
    let score = maxInt(0, maxInt(hit, maxInt(up, s.left) - 2));
    (score, { diag: up, left: score, best: maxInt(s.best, score) })
  }, { diag: 0, left: 0, best: best }, zip(b, above));
  (row, end.best)
}

pure func score(a: [int], b: [int]) -> int {
  let (_, best) = foldl(\(above, best) c. nextRow(c, b, above, best), (map(\_. 0, b), 0), a)
  best
}

export pure func alignScore(n: int) -> int =
  score(sequence(n, 1), sequence(n, 2))
`

type kernelBenchWorkload struct {
	name      string
	entry     string
	arg       int64
	want      int64
	checkWant bool
	mustFns   []string
	e         *entryImage
	proto     *bytecode.FuncPrototype
	machine   *vm.VM
	attached  *kernels
}

func compileKernelBench(tb testing.TB, name, src, entry string, arg, want int64, checkWant bool, mustFns ...string) *kernelBenchWorkload {
	tb.Helper()
	if err := kernel.Available(); err != nil {
		tb.Skipf("compiled kernels unavailable: %v", err)
	}
	// Strip any leading "module ..." line because kernelProgram prepends "module bench/<name>".
	e := kernelProgram(tb, name, stripModuleHeader(src))
	mustCompile(tb, e, mustFns...)

	var proto *bytecode.FuncPrototype
	for _, p := range e.Image.Prototypes {
		if p.Name == "bench/"+name+"."+entry {
			proto = p
			break
		}
	}
	if proto == nil {
		tb.Fatalf("entry %q not found in bench/%s", entry, name)
	}

	machine := vm.NewVM(e.Image)
	machine.Effects = &effects.EffContext{GoCtx: context.Background()}
	attached := attachKernels(machine, e, nil, kernel.Options{})
	tb.Cleanup(attached.close)

	w := &kernelBenchWorkload{
		name:      name,
		entry:     entry,
		arg:       arg,
		want:      want,
		checkWant: checkWant,
		mustFns:   mustFns,
		e:         e,
		proto:     proto,
		machine:   machine,
		attached:  attached,
	}
	// Warm up once so Wasm compilation runs outside b.Loop() and verify the
	// kernel module actually loaded and produced the expected answer.
	got := w.runOnce(tb)
	if len(attached.modules) == 0 {
		tb.Fatalf("%s: no compiled kernel module attached; benchmark would silently time plain VM", name)
	}
	if !w.checkWant {
		w.want = got
		w.checkWant = true
	}
	return w
}

func stripModuleHeader(src string) string {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if strings.HasPrefix(trimmed, "module ") {
			return strings.Join(lines[i+1:], "\n")
		}
		break
	}
	return src
}

func (w *kernelBenchWorkload) runOnce(tb testing.TB) int64 {
	tb.Helper()
	got, err := w.machine.Run(w.proto, []bytecode.Value{bytecode.NewInt(w.arg)})
	if err != nil {
		tb.Fatalf("%s: %v", w.name, err)
	}
	if got.Tag != bytecode.TagInt {
		tb.Fatalf("%s: got tag %v, want int", w.name, got.Tag)
	}
	if w.checkWant && got.Int != w.want {
		tb.Fatalf("%s: got %d, want %d", w.name, got.Int, w.want)
	}
	return got.Int
}

func benchKernel(b *testing.B, w *kernelBenchWorkload) {
	b.ReportAllocs()
	for b.Loop() {
		w.runOnce(b)
	}
}

func BenchmarkKernelFib25(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "kfib", vmBenchSource, "fib", 25, 75025, true, "fib"))
}

func BenchmarkKernelTailLoop1M(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "kloop", vmBenchSource, "tailLoop", 1_000_000, tailLoopWant(1_000_000), true, "tailLoop", "loop"))
}

func BenchmarkKernelLifeScalar(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "klifes", vmLifeSource, "scalar", 20, vmLifeWant20, true, "scalar"))
}

func BenchmarkKernelLifePacked(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "klifep", vmLifeSource, "packed", 500, vmLifeWant500, true, "packed"))
}

func BenchmarkKernelBlur(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "kblur", kernelBlurSource, "blurDigest", 128, 0, false, "blurDigest", "smoothAll", "edges", "repeat"))
}

func BenchmarkKernelNBody(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "knbody", kernelNBodySource, "nbodyEnergy", 10_000, 0, false, "nbodyEnergy", "runSteps", "advance", "pull"))
}

func BenchmarkKernelAlign(b *testing.B) {
	benchKernel(b, compileKernelBench(b, "kalign", kernelAlignSource, "alignScore", 250, 0, false, "alignScore", "score", "nextRow"))
}

// TestKernelBenchWorkloadsCompileAndMatchVM verifies every compiled-kernel
// perf-sweep workload compiles its target functions (no silent fallback to VM)
// and returns the exact same integer digest as the plain VM.
func TestKernelBenchWorkloadsCompileAndMatchVM(t *testing.T) {
	if err := kernel.Available(); err != nil {
		t.Skipf("compiled kernels unavailable: %v", err)
	}
	cases := []struct {
		name    string
		src     string
		entry   string
		arg     int64
		mustFns []string
	}{
		{"kfib", vmBenchSource, "fib", 15, []string{"fib"}},
		{"kloop", vmBenchSource, "tailLoop", 1000, []string{"tailLoop", "loop"}},
		{"klifes", vmLifeSource, "scalar", 2, []string{"scalar"}},
		{"klifep", vmLifeSource, "packed", 2, []string{"packed"}},
		{"kblur", kernelBlurSource, "blurDigest", 32, []string{"blurDigest", "smoothAll", "edges", "repeat"}},
		{"knbody", kernelNBodySource, "nbodyEnergy", 100, []string{"nbodyEnergy", "runSteps", "advance", "pull"}},
		{"kalign", kernelAlignSource, "alignScore", 40, []string{"alignScore", "score", "nextRow"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := compileKernelBench(t, tc.name, tc.src, tc.entry, tc.arg, 0, false, tc.mustFns...)
			compiledAns := w.want

			plain := vm.NewVM(w.e.Image)
			plain.Effects = &effects.EffContext{GoCtx: context.Background()}
			got, err := plain.Run(w.proto, []bytecode.Value{bytecode.NewInt(tc.arg)})
			if err != nil {
				t.Fatalf("plain VM %s: %v", tc.name, err)
			}
			if got.Tag != bytecode.TagInt || got.Int != compiledAns {
				t.Fatalf("%s: compiled=%d != plain VM=%v", tc.name, compiledAns, got)
			}
		})
	}
}

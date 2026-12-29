package runner

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// M-VM-SINGLE-ENGINE Phase 0: deterministic fixed-seed generated parity corpus
// covering records, ADTs, closures, effects (capabilities, budgets, traces,
// recursion limits), and failing operations. Every generated program runs on
// both the tree-walking evaluator and the strict bytecode VM (zero fallback).

const (
	parityGenSeed          = 20261228
	parityRecordCases      = 48
	parityADTCases         = 48
	parityClosureCases     = 48
	parityEffectCases      = 12
	parityFailingCases     = 32
	parityBatchPartMaxCase = 16
)

var (
	parityVMPosition = regexp.MustCompile(`^ \(in \S+ at (\S+:\d+|line \d+)\)$|^ \(in \S+\)$`)
	parityStoppedAt  = regexp.MustCompile(`vm: \S+ stopped at ip \d+, op \S+\n`)
)

func assertEngineOutputParity(t *testing.T, label, file, src string, wantLines int) {
	t.Helper()
	evalOut := runOnEngine(t, file, src, "eval")
	vmOut := runOnEngine(t, file, src, "strict")
	evalLines := strings.Split(evalOut, "\n")
	if len(evalLines) != wantLines+1 {
		t.Fatalf("%s: evaluator printed %d lines, want %d\n%s", label, len(evalLines)-1, wantLines, evalOut)
	}
	if vmOut != evalOut {
		vmLines := strings.Split(vmOut, "\n")
		for i := 0; i < len(evalLines) || i < len(vmLines); i++ {
			var a, b string
			if i < len(evalLines) {
				a = evalLines[i]
			}
			if i < len(vmLines) {
				b = vmLines[i]
			}
			if a != b {
				t.Fatalf("%s: evaluator vs strict-VM differ at line %d:\n  eval: %q\n  vm:   %q", label, i+1, a, b)
			}
		}
	}
}

func buildBatchedModule(mod, header string, decls, calls []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n\n%s\n", mod, header)
	for _, d := range decls {
		b.WriteString(d)
		b.WriteString("\n\n")
	}
	var parts []string
	for lo := 0; lo < len(calls); lo += parityBatchPartMaxCase {
		hi := min(lo+parityBatchPartMaxCase, len(calls))
		part := fmt.Sprintf("part%d", len(parts))
		fmt.Fprintf(&b, "func %s() -> () ! {IO} {\n  %s\n}\n\n", part, strings.Join(calls[lo:hi], ";\n  "))
		parts = append(parts, "  "+part+"()")
	}
	fmt.Fprintf(&b, "export func main() -> () ! {IO} {\n%s\n}\n", strings.Join(parts, ";\n"))
	return b.String()
}

// TestParityGenerated_Records generates 48 deterministic record programs
// exercising construction, field access, single/multi/nested record updates,
// row-polymorphic helpers, records in tuples/lists, equality, and show.
func TestParityGenerated_Records(t *testing.T) {
	rng := rand.New(rand.NewSource(parityGenSeed + 1))
	const header = `import std/io (println)

type Inner = { p: int, q: int } deriving (Eq)
type Box = { a: int, b: string, inner: Inner, flag: bool } deriving (Eq)

func mkBox(a: int, b: string, p: int, q: int, flag: bool) -> Box = { a: a, b: b, inner: { p: p, q: q }, flag: flag }
func getA[r](x: { a: int | r }) -> int = x.a
func bumpA(r: Box, d: int) -> Box = { r | a: r.a + d }
func swapInner(r: Box) -> Box = { r | inner: { p: r.inner.q, q: r.inner.p } }`

	decls := make([]string, 0, parityRecordCases)
	calls := make([]string, 0, parityRecordCases)
	tags := []string{"alpha", "beta", "gamma", "delta"}

	for i := 0; i < parityRecordCases; i++ {
		a := rng.Intn(40) - 20
		p := rng.Intn(30) - 10
		q := rng.Intn(30) - 10
		d := rng.Intn(9) + 1
		tag := tags[rng.Intn(len(tags))]
		flag := rng.Intn(2) == 0
		shape := i % 6

		var body string
		switch shape {
		case 0: // multi-field update + original immutability check
			body = fmt.Sprintf(`let r0 = mkBox(%d, %q, %d, %d, %t);
  let r1 = { r0 | a: r0.a + %d, flag: not r0.flag };
  show((r0.a, r1.a, r0.flag, r1.flag, r0 == r1, r0 == mkBox(%d, %q, %d, %d, %t)))`,
				a, tag, p, q, flag, d, a, tag, p, q, flag)
		case 1: // nested record update + chain
			body = fmt.Sprintf(`let r0 = mkBox(%d, %q, %d, %d, %t);
  let r1 = { r0 | inner: { r0.inner | p: r0.inner.p + %d } };
  let r2 = swapInner(r1);
  show((r0.inner.p, r1.inner.p, r2.inner.p, r2.inner.q, r1 != r2))`,
				a, tag, p, q, flag, d)
		case 2: // row-polymorphic access over distinct record shapes
			body = fmt.Sprintf(`let r1 = { a: %d, extra: %q };
  let r2 = mkBox(%d, %q, %d, %d, %t);
  let r3 = { a: %d, z: true, w: %d };
  show((getA(r1), getA(r2), getA(r3), getA(bumpA(r2, %d))))`,
				a, tag, a+1, tag, p, q, flag, p+q, d, d)
		case 3: // records inside lists and tuples with show + equality
			body = fmt.Sprintf(`let r0 = mkBox(%d, %q, %d, %d, %t);
  let r1 = bumpA(r0, %d);
  let xs = [r0, r1];
  let (p0, p1) = (r0, r1);
  show((xs == [r0, r1], xs == [r1, r0], p0.a + p1.a, show(r1.inner)))`,
				a, tag, p, q, flag, d)
		case 4: // conditional update + field projection
			body = fmt.Sprintf(`let r0 = mkBox(%d, %q, %d, %d, %t);
  let r1 = if r0.flag then bumpA(swapInner(r0), %d) else { r0 | b: "alt", a: r0.inner.p - r0.inner.q };
  show((r1.a, r1.b, r1.inner.p, r1.inner.q))`,
				a, tag, p, q, flag, d)
		default: // record pattern matching in match expression
			body = fmt.Sprintf(`let r0 = mkBox(%d, %q, %d, %d, %t);
  match r0 {
    { a: x, inner: { p: u, q: v }, flag: true } => show((x + u, v, r0.b)),
    { a: x, inner: { p: u, q: v }, flag: false } => show((x - v, u, r0.b))
  }`, a, tag, p, q, flag)
		}
		decls = append(decls, fmt.Sprintf("func recCase%d() -> string {\n  %s\n}", i, body))
		calls = append(calls, fmt.Sprintf("println(recCase%d())", i))
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "gen_records.ail")
	src := buildBatchedModule("gen_records", header, decls, calls)
	assertEngineOutputParity(t, "records", file, src, parityRecordCases)
}

// TestParityGenerated_ADTs generates 48 deterministic ADT programs exercising
// 0/1/multi-arg and recursive constructors, nested & guarded patterns,
// wildcards, structural equality, and show.
func TestParityGenerated_ADTs(t *testing.T) {
	rng := rand.New(rand.NewSource(parityGenSeed + 2))
	const header = `import std/io (println)

type Shape = Dot | Line(int) | Rect(int, int) | Pair(Shape, Shape) deriving (Eq)
type Tree = Leaf(int) | Branch(Tree, int, Tree) deriving (Eq)

func area(s: Shape) -> int = match s {
  Dot => 0,
  Line(n) if n < 0 => 0 - n,
  Line(n) => n,
  Rect(w, h) if w > h => w * h + 1,
  Rect(w, h) => w * h,
  Pair(a, b) => area(a) + area(b)
}

func treeSum(tr: Tree) -> int = match tr {
  Leaf(v) => v,
  Branch(Leaf(a), mid, Leaf(b)) => a + mid * 2 + b,
  Branch(l, mid, r) => treeSum(l) + mid + treeSum(r)
}

func mirror(tr: Tree) -> Tree = match tr {
  Leaf(v) => Leaf(v),
  Branch(l, mid, r) => Branch(mirror(r), mid, mirror(l))
}`

	genShape := func(depth int) string {
		var build func(d int) string
		build = func(d int) string {
			if d <= 0 {
				switch rng.Intn(3) {
				case 0:
					return "Dot"
				case 1:
					return fmt.Sprintf("Line(%d)", rng.Intn(21)-10)
				default:
					return fmt.Sprintf("Rect(%d, %d)", rng.Intn(12)+1, rng.Intn(12)+1)
				}
			}
			return fmt.Sprintf("Pair(%s, %s)", build(d-1), build(d-1))
		}
		return build(depth)
	}
	genTree := func(depth int) string {
		var build func(d int) string
		build = func(d int) string {
			if d <= 0 || rng.Intn(3) == 0 {
				return fmt.Sprintf("Leaf(%d)", rng.Intn(31)-15)
			}
			return fmt.Sprintf("Branch(%s, %d, %s)", build(d-1), rng.Intn(21)-10, build(d-1))
		}
		return build(depth)
	}

	decls := make([]string, 0, parityADTCases)
	calls := make([]string, 0, parityADTCases)
	for i := 0; i < parityADTCases; i++ {
		var body string
		switch i % 4 {
		case 0:
			s1, s2 := genShape(rng.Intn(3)), genShape(rng.Intn(2))
			body = fmt.Sprintf(`let s1 = %s;
  let s2 = %s;
  show((area(s1), area(s2), s1 == s1, s1 == s2, show(s1)))`, s1, s2)
		case 1:
			tr := genTree(rng.Intn(3) + 1)
			body = fmt.Sprintf(`let tr = %s;
  let m = mirror(tr);
  show((treeSum(tr), treeSum(m), mirror(m) == tr, show(m)))`, tr)
		case 2: // nested constructor + literal + guard matching
			s := genShape(2)
			k := rng.Intn(15)
			body = fmt.Sprintf(`let s = %s;
  let tag = match s {
    Pair(Dot, _) => 100,
    Pair(Line(x), Rect(w, h)) if x + w > %d => x + w + h,
    Pair(a, b) => area(a) * 3 - area(b),
    _ => -1
  };
  show((tag, area(s)))`, s, k)
		default: // list of ADTs + structural equality
			s1, s2, s3 := genShape(1), genShape(1), genShape(0)
			body = fmt.Sprintf(`let xs = [%s, %s, %s];
  let ys = match xs {
    [a, b, c] => [c, b, a],
    _ => xs
  };
  show((xs == xs, xs == ys, show(ys)))`, s1, s2, s3)
		}
		decls = append(decls, fmt.Sprintf("func adtCase%d() -> string {\n  %s\n}", i, body))
		calls = append(calls, fmt.Sprintf("println(adtCase%d())", i))
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "gen_adts.ail")
	src := buildBatchedModule("gen_adts", header, decls, calls)
	assertEngineOutputParity(t, "adts", file, src, parityADTCases)
}

// TestParityGenerated_Closures generates 48 deterministic closure programs
// exercising multi-level capture, currying/over-application, closures inside
// records/ADTs/lists, HOFs (map/foldl), and local letrec / mutual recursion.
func TestParityGenerated_Closures(t *testing.T) {
	rng := rand.New(rand.NewSource(parityGenSeed + 3))
	const header = `import std/io (println)
import std/list (map, foldl)

type Op = Fn(int -> int) | PairFn(int -> int, int -> int)

func compose(f: int -> int, g: int -> int) -> int -> int = \x. f(g(x))
func applyTwice(f: int -> int, x: int) -> int = f(f(x))
func runOp(op: Op, x: int) -> int = match op {
  Fn(f) => f(x),
  PairFn(f, g) => f(g(x))
}`

	decls := make([]string, 0, parityClosureCases)
	calls := make([]string, 0, parityClosureCases)
	for i := 0; i < parityClosureCases; i++ {
		a := rng.Intn(17) - 8
		b := rng.Intn(13) + 1
		c := rng.Intn(11) - 5
		n := rng.Intn(7) + 2

		var body string
		switch i % 6 {
		case 0: // curried closure + partial application + over-application
			body = fmt.Sprintf(`let mk = \u. \v. \w. u * %d + v * %d + w;
  let p1 = mk(%d);
  let p2 = p1(%d);
  show((p2(%d), mk(%d)(%d)(%d)))`, b, c, a, b, c, c, a, b)
		case 1: // closures stored in a record + record update replacing closure
			body = fmt.Sprintf(`let k = %d;
  let r0 = { f: \x. x + k, g: \x. x * %d };
  let r1 = { r0 | f: \x. r0.g(x) + %d };
  show((r0.f(%d), r1.f(%d), applyTwice(r1.f, %d)))`, a, b, c, n, n, c)
		case 2: // closures inside an ADT payload
			body = fmt.Sprintf(`let base = %d;
  let o1 = Fn(\x. x * %d + base);
  let o2 = PairFn(\x. x + %d, \x. x - base);
  show((runOp(o1, %d), runOp(o2, %d)))`, a, b, c, n, n+1)
		case 3: // closures in a list + compose + map + foldl
			body = fmt.Sprintf(`let k = %d;
  let fns = [\x. x + k, \x. x * %d, \x. x - %d];
  let vals = map(\f. f(%d), fns);
  let piped = foldl(\acc. \f. f(acc), %d, fns);
  let c2 = compose(\x. x + %d, \x. x * %d);
  show((vals, piped, c2(%d)))`, a, b, c, n, n, a, b, c)
		case 4: // local letrec closure capturing outer bindings
			body = fmt.Sprintf(`let step = %d;
  let bias = %d;
  letrec acc = \k. \s. if k <= 0 then s else acc(k - 1, s + k * step + bias);
  show((acc(%d, %d), acc(0, %d)))`, b, c, n, a, a)
		default: // escaping closure factory capturing outer record + local letrec
			body = fmt.Sprintf(`let cfg = { off: %d, scale: %d };
  let mkAdder = \base. \x. base + x * cfg.scale + cfg.off;
  letrec loop = \k. \f. if k <= 0 then f(0) else loop(k - 1, \z. f(z) + k);
  let f0 = mkAdder(%d);
  show((loop(%d, f0), f0(%d)))`, a, b, c, n, n+1)
		}
		decls = append(decls, fmt.Sprintf("func clsCase%d() -> string {\n  %s\n}", i, body))
		calls = append(calls, fmt.Sprintf("println(clsCase%d())", i))
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "gen_closures.ail")
	src := buildBatchedModule("gen_closures", header, decls, calls)
	assertEngineOutputParity(t, "closures", file, src, parityClosureCases)
}

func parityNormalizeLines(errOut string) []string {
	cleaned := parityStoppedAt.ReplaceAllString(errOut, "")
	var out []string
	for _, line := range strings.Split(cleaned, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "→ ") || strings.HasPrefix(line, "✓ Running ") || strings.HasPrefix(line, "CACHE_INVALID ") {
			continue
		}
		out = append(out, line)
	}
	return out
}

func sameParityErrorLine(onEval, onVM string) bool {
	if onEval == onVM {
		return true
	}
	if onEval != "" && strings.HasPrefix(onVM, onEval) && parityVMPosition.MatchString(onVM[len(onEval):]) {
		return true
	}
	return false
}

func compareEngineRuns(label string, onEval, onVM engineRun, wantRefusal string) string {
	if onEval.code != onVM.code {
		return fmt.Sprintf("%s: exit code eval=%d vm=%d\n  eval err: %s\n  vm err:   %s", label, onEval.code, onVM.code, onEval.errOut, onVM.errOut)
	}
	if wantRefusal != "" {
		if onEval.code == 0 {
			return fmt.Sprintf("%s: expected refusal %q, but both engines exited 0", label, wantRefusal)
		}
		combinedEval := onEval.out + "\n" + onEval.errOut
		combinedVM := onVM.out + "\n" + onVM.errOut
		if !strings.Contains(combinedEval, wantRefusal) || !strings.Contains(combinedVM, wantRefusal) {
			return fmt.Sprintf("%s: missing refusal %q\n  eval: %s\n  vm:   %s", label, wantRefusal, combinedEval, combinedVM)
		}
	}
	normEvalOut := traceNoise.ReplaceAllString(onEval.out, "")
	normVMOut := traceNoise.ReplaceAllString(onVM.out, "")
	if normEvalOut != normVMOut {
		return fmt.Sprintf("%s: stdout/trace differ\n  eval:\n%s\n  vm:\n%s", label, normEvalOut, normVMOut)
	}
	eLines, vLines := parityNormalizeLines(onEval.errOut), parityNormalizeLines(onVM.errOut)
	if len(eLines) != len(vLines) {
		return fmt.Sprintf("%s: stderr line count eval=%d vm=%d\n  eval: %v\n  vm:   %v", label, len(eLines), len(vLines), eLines, vLines)
	}
	for i := range eLines {
		if !sameParityErrorLine(eLines[i], vLines[i]) {
			return fmt.Sprintf("%s: stderr line %d differs\n  eval: %q\n  vm:   %q", label, i+1, eLines[i], vLines[i])
		}
	}
	return ""
}

func assertRunParity(t *testing.T, label string, onEval, onVM engineRun, wantRefusal string) {
	t.Helper()
	if diff := compareEngineRuns(label, onEval, onVM, wantRefusal); diff != "" {
		t.Fatal(diff)
	}
}

// TestParityGenerated_Effects generates deterministic effectful programs with
// randomized IO/FS counts and recursion depths, checking exact runs, standard &
// deep traces, missing-capability refusals, budget-exhaustion refusals (with
// redacted trace values), and recursion-limit refusals on both engines.
func TestParityGenerated_Effects(t *testing.T) {
	rng := rand.New(rand.NewSource(parityGenSeed + 4))

	for i := 0; i < parityEffectCases; i++ {
		ioCount := rng.Intn(3) + 2 // 2..4 println calls
		useFS := i%2 == 0
		depth := rng.Intn(4) + 3 // 3..6 recursive frames
		seedVal := rng.Intn(50) + 1

		t.Run(fmt.Sprintf("case%d_io%d_fs%t_d%d", i, ioCount, useFS, depth), func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			fsPath := "state.txt"

			var prints []string
			for k := 0; k < ioCount; k++ {
				prints = append(prints, fmt.Sprintf("  println(\"step-%d-${show(walk(%d, %d))}\")", k, depth, seedVal+k))
			}

			caps := "IO"
			imports := "import std/io (println)"
			effectRow := "IO"
			fsBody := ""
			if useFS {
				caps = "IO,FS"
				imports += "\nimport std/fs (writeFile, readFile)"
				effectRow = "IO, FS"
				fsBody = fmt.Sprintf("  writeFile(%q, \"v=%d\");\n  let _ = readFile(%q);\n", fsPath, seedVal, fsPath)
			}

			makeSrc := func(modName, row string) string {
				return fmt.Sprintf(`module %s
%s

func walk(n: int, acc: int) -> int ! {} =
  if n <= 0 then acc else 1 + walk(n - 1, acc + n)

export func main() -> () ! {%s} {
%s%s
}
`, modName, imports, row, fsBody, strings.Join(prints, ";\n"))
			}

			file := "eff.ail"
			if err := os.WriteFile(file, []byte(makeSrc("eff", effectRow)), 0o600); err != nil {
				t.Fatal(err)
			}

			runBoth := func(label string, base Options, wantRefusal string) {
				t.Helper()
				evalOpts := base
				evalOpts.Evaluator = true
				evalOpts.BytecodeMode = false
				evalOpts.StrictBytecode = false

				vmOpts := base
				vmOpts.Evaluator = false
				vmOpts.BytecodeMode = true
				vmOpts.StrictBytecode = true

				onEval := runWithDefault(t, true, evalOpts)
				onVM := runWithDefault(t, true, vmOpts)
				assertRunParity(t, label, onEval, onVM, wantRefusal)
			}

			// 1. Standard trace with exact capability grant & sufficient depth.
			runBoth("standard_trace", Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: caps, RelaxModules: true,
				EmitTrace: "jsonl", TraceTier: "standard", Quiet: true, MaxRecursionDepth: depth + 4,
			}, "")

			// 2. Deep trace must agree and include function_enter events.
			deepOpts := Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: caps, RelaxModules: true,
				EmitTrace: "jsonl", TraceTier: "deep", Quiet: true, MaxRecursionDepth: depth + 4,
			}
			evalDeep := deepOpts
			evalDeep.Evaluator = true
			vmDeep := deepOpts
			vmDeep.BytecodeMode, vmDeep.StrictBytecode = true, true
			onEvalDeep := runWithDefault(t, true, evalDeep)
			onVMDeep := runWithDefault(t, true, vmDeep)
			assertRunParity(t, "deep_trace", onEvalDeep, onVMDeep, "")
			if !strings.Contains(onVMDeep.out, `"function_enter"`) {
				t.Fatalf("deep_trace: expected function_enter events in VM trace:\n%s", onVMDeep.out)
			}

			// 3. Missing capability refusal.
			reducedCaps := ""
			if useFS {
				reducedCaps = "IO" // omit FS
			}
			runBoth("missing_cap", Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: reducedCaps, RelaxModules: true,
				EmitTrace: "jsonl", TraceTier: "standard", Quiet: true, MaxRecursionDepth: depth + 4,
			}, "requires capability")

			// 4. Budget one-below refusal with redacted trace values.
			budgetRow := fmt.Sprintf("IO @limit=%d", ioCount-1)
			if useFS {
				budgetRow = fmt.Sprintf("IO @limit=%d, FS", ioCount-1)
			}
			budgetFile := "eff_budget.ail"
			if err := os.WriteFile(budgetFile, []byte(makeSrc("eff_budget", budgetRow)), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("AILANG_TRACE_VALUES", "off")
			runBoth("budget_refusal", Options{
				Filename: budgetFile, Entry: "main", ArgsJSON: "null", Caps: caps, RelaxModules: true,
				EmitTrace: "jsonl", TraceTier: "standard", Quiet: true, MaxRecursionDepth: depth + 4,
			}, "budget exhausted")
			t.Setenv("AILANG_TRACE_VALUES", "")

			// 5. Recursion limit refusal (depth too small for non-tail walk).
			runBoth("recursion_limit", Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: caps, RelaxModules: true,
				EmitTrace: "jsonl", TraceTier: "standard", Quiet: true, MaxRecursionDepth: depth - 1,
			}, "RT_REC_003")
		})
	}
}

// TestParityGenerated_FailingOps generates 32 deterministic failing programs
// covering division/modulo by zero (direct, in closures, in ADT/record paths,
// and in HOFs), non-zero std/io.exit codes, unsupported map-key failures,
// runtime contract violations (requires and ensures under --verify-contracts),
// asserting matching non-zero exit codes, partial stdout, and error messages on
// both the evaluator and strict bytecode VM.
func TestParityGenerated_FailingOps(t *testing.T) {
	rng := rand.New(rand.NewSource(parityGenSeed + 5))

	for i := 0; i < parityFailingCases; i++ {
		a := rng.Intn(100) + 1
		b := rng.Intn(50) + 1
		exitCode := rng.Intn(5) + 2 // 2..6
		kind := i % 8

		var (
			src             string
			wantRefusal     string
			verifyContracts bool
		)
		switch kind {
		case 0: // direct integer division by zero after partial output
			wantRefusal = "RT001"
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
func boom(x: int, y: int) -> int = x / (y - y)
export func main() -> () ! {IO} {
  println("before-%d");
  println(show(boom(%d, %d)))
}
`, i, a, a, b)
		case 1: // integer modulo by zero inside closure invoked through record
			wantRefusal = "RT001"
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
export func main() -> () ! {IO} {
  let r = { f: \x. x %% (%d - %d) };
  println("pre-mod-%d");
  println(show(r.f(%d)))
}
`, i, b, b, a, a)
		case 2: // division by zero inside ADT match arm
			wantRefusal = "RT001"
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
type Box = Val(int, int)
func evalBox(bx: Box) -> int = match bx {
  Val(n, d) => n / d
}
export func main() -> () ! {IO} {
  println("adt-fail-%d");
  println(show(evalBox(Val(%d, 0))))
}
`, i, a, a)
		case 3: // division by zero inside list map callback
			wantRefusal = "RT001"
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
import std/list (map)
export func main() -> () ! {IO} {
  println("map-fail-%d");
  let xs = map(\x. %d / x, [2, 1, 0]);
  println(show(xs))
}
`, i, a, a)
		case 4: // std/io.exit with deterministic non-zero code after partial output
			wantRefusal = ""
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println, exit)
export func main() -> () ! {IO} {
  println("exiting-%d");
  exit(%d)
}
`, i, a, exitCode)
		case 5: // runtime failure from unsupported Map key (function value)
			wantRefusal = "unsupported map key"
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
import std/map (empty, insert)
export func main() -> () ! {IO} {
  println("mapkey-%d");
  let m = insert(empty(), \x. x + %d, "bad");
  println(show(m))
}
`, i, a, b)
		case 6: // runtime ensures contract violation under --verify-contracts
			wantRefusal = "contract violation"
			verifyContracts = true
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
func badPost(x: int) -> int
  ensures { result > x }
{ x - %d }
export func main() -> () ! {IO} {
  println("ensures-%d");
  println(show(badPost(%d)))
}
`, i, b, a, a)
		default: // runtime requires contract violation under --verify-contracts
			wantRefusal = "contract violation"
			verifyContracts = true
			src = fmt.Sprintf(`module fail_gen_%d
import std/io (println)
func needPos(x: int) -> int
  requires { x > 0 }
{ x + %d }
export func main() -> () ! {IO} {
  println("requires-%d");
  println(show(needPos(0 - %d)))
}
`, i, b, a, a)
		}

		t.Run(fmt.Sprintf("case%d_kind%d", i, kind), func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			file := fmt.Sprintf("fail_gen_%d.ail", i)
			if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			evalOpts := Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: "IO",
				Quiet: true, RelaxModules: true, VerifyContracts: verifyContracts, Evaluator: true,
			}
			vmOpts := Options{
				Filename: file, Entry: "main", ArgsJSON: "null", Caps: "IO",
				Quiet: true, RelaxModules: true, VerifyContracts: verifyContracts, BytecodeMode: true, StrictBytecode: true,
			}
			onEval := runWithDefault(t, true, evalOpts)
			onVM := runWithDefault(t, true, vmOpts)
			if onEval.code == 0 || onVM.code == 0 {
				t.Fatalf("expected non-zero exit on both engines, got eval=%d vm=%d", onEval.code, onVM.code)
			}
			assertRunParity(t, fmt.Sprintf("fail_kind%d", kind), onEval, onVM, wantRefusal)
		})
	}
}

// TestParityGenerated_ComparatorDetectsDivergences is the negative control for
// compareEngineRuns: every kind of single-engine divergence must be flagged.
func TestParityGenerated_ComparatorDetectsDivergences(t *testing.T) {
	base := engineRun{code: 1, out: "a\n", errOut: "Error: RT001: integer division by zero\n"}
	vmWithPos := engineRun{code: 1, out: "a\n", errOut: "Error: RT001: integer division by zero (in m.f at f.ail:3)\n"}

	if diff := compareEngineRuns("pos_suffix_allowed", base, vmWithPos, "RT001"); diff != "" {
		t.Fatalf("expected VM position suffix to match, got: %s", diff)
	}

	cases := []struct {
		name        string
		onEval      engineRun
		onVM        engineRun
		wantRefusal string
		wantSubstr  string
	}{
		{
			name:       "exit_code_mismatch",
			onEval:     base,
			onVM:       engineRun{code: 0, out: "a\n"},
			wantSubstr: "exit code",
		},
		{
			name:        "refusal_not_triggered",
			onEval:      engineRun{code: 0, out: "ok\n"},
			onVM:        engineRun{code: 0, out: "ok\n"},
			wantRefusal: "budget exhausted",
			wantSubstr:  "both engines exited 0",
		},
		{
			name:        "refusal_text_missing",
			onEval:      base,
			onVM:        base,
			wantRefusal: "requires capability",
			wantSubstr:  "missing refusal",
		},
		{
			name:       "stdout_differs",
			onEval:     engineRun{code: 0, out: "line1\n"},
			onVM:       engineRun{code: 0, out: "line2\n"},
			wantSubstr: "stdout/trace differ",
		},
		{
			name:       "stderr_text_differs",
			onEval:     base,
			onVM:       engineRun{code: 1, out: "a\n", errOut: "Error: different error\n"},
			wantSubstr: "stderr line 1 differs",
		},
		{
			name:       "stderr_line_count_differs",
			onEval:     base,
			onVM:       engineRun{code: 1, out: "a\n", errOut: base.errOut + "extra line\n"},
			wantSubstr: "stderr line count",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diff := compareEngineRuns(tc.name, tc.onEval, tc.onVM, tc.wantRefusal)
			if diff == "" || !strings.Contains(diff, tc.wantSubstr) {
				t.Fatalf("negative control %s: got %q, want substring %q", tc.name, diff, tc.wantSubstr)
			}
		})
	}
}

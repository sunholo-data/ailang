package smt_test

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/smt"
)

// M-VERIFY-RUNTIME-AGREEMENT M4 (TST-VRA-08): generated-program agreement gate.
//
// M2 (ground_values_test.go) checks one operation at a time. Past false proofs
// (guarded match arms, same-name imports, dropped record fields, shadowing)
// arose from how constructs combine. This file generates small, deterministic
// AILANG programs that combine:
//   - match with guards (int, ADT, record, nested fallthroughs)
//   - records (literals, field access, record update, mixed/nested fields)
//   - ADTs (nullary, unary, binary constructors)
//   - local helper functions (chained calls, record/ADT helpers)
//   - cross-module imports (including same-name exports across two modules)
//   - shadowed names (block let, match pattern var, if-arm let, helper shadow)
//
// For each generated function and concrete input, the bytecode VM (strict mode)
// computes the ground-truth answer, checked against the evaluator, and Z3 must
// neither refute `result == vmAnswer` nor prove `result == vmAnswer + 1`.

var (
	vraGenSeed  = flag.Int64("vra-gen-seed", 20261228, "fixed seed for M4 generated-program agreement test (0 = current time)")
	vraGenCases = flag.Int("vra-gen-cases", 24, "number of generated functions for M4 agreement test")
)

type genProgramCase struct {
	index      int
	name       string
	constructs []string
	body       string
	inputs     [][2]int
}

type vraGen struct {
	r *rand.Rand
}

func (g *vraGen) intLit() string {
	vals := []string{"-5", "-2", "-1", "0", "1", "2", "3", "7"}
	return vals[g.r.Intn(len(vals))]
}

func (g *vraGen) genCase(idx int) genProgramCase {
	// Ensure every construct family is exercised systematically across the
	// fixed-seed corpus while randomising details, nesting, and combinations.
	pattern := idx % 8
	var constructs []string
	var body string

	switch pattern {
	case 0:
		// Guarded match on int + block let shadowing parameter x.
		constructs = []string{"match-guard", "shadow-let"}
		k1, k2 := g.intLit(), g.intLit()
		add1, add2 := g.intLit(), g.intLit()
		body = fmt.Sprintf(`{
  let outer = x + %s;
  let x = y + %s;
  let res = match x {
    n if n > %s && outer >= 0 => n + outer + %s,
    n if n == %s => outer - y,
    n if n < %s => n * 2 - outer,
    _ => x + y
  };
  res + x + outer
}`, add1, add2, k1, g.intLit(), k2, k1)

	case 1:
		// ADT construction + guarded ADT match with fallthrough + pattern var shadowing x.
		constructs = []string{"adt", "match-guard", "shadow-pattern"}
		k1, k2 := g.intLit(), g.intLit()
		body = fmt.Sprintf(`{
  let box = if x < %s then Empty else if y > %s then Pair(x, y) else One(x + y);
  let matched = match box {
    Pair(x, b) if x > b => x - b + %s,
    Pair(x, b) if x == b => x * 2,
    Pair(x, b) => b - x + %s,
    One(x) if x < %s => 0 - x,
    One(x) => x + %s,
    Empty => x + y + 1
  };
  matched + x
}`, k1, k2, g.intLit(), g.intLit(), k1, g.intLit())

	case 2:
		// Record literal + record update + guarded match on record fields + local helper.
		constructs = []string{"record", "record-update", "match-guard", "helper"}
		k1, k2 := g.intLit(), g.intLit()
		body = fmt.Sprintf(`{
  let r0 = {a: x + %s, b: y + %s, ok: x >= y};
  let r1 = if r0.ok then {r0 | a: r0.a + r0.b} else {r0 | b: r0.b - r0.a, ok: true};
  let h = helperRec(r1);
  match r1.a {
    v if v > %s && r1.ok => h + v,
    v if v == %s => h - r1.b,
    _ => h + r0.a
  }
}`, g.intLit(), g.intLit(), k1, k2)

	case 3:
		// Nested record + record pattern match with guard + if-arm let shadow.
		constructs = []string{"nested-record", "record-pattern", "match-guard", "shadow-if"}
		k1 := g.intLit()
		body = fmt.Sprintf(`{
  let pt = {x: x + %s, y: y + %s};
  let box = {inner: pt, bias: x - y};
  let branch = if x > %s then {
    let x = box.inner.x + box.bias;
    x + box.inner.y
  } else {
    let x = box.inner.y - box.bias;
    x - box.inner.x
  };
  let pat = match pt {
    {x: a, y: b} if a + b > %s => a * 2 + b,
    {x: a, y: b} => a - b
  };
  branch + pat + x
}`, g.intLit(), g.intLit(), k1, g.intLit())

	case 4:
		// Cross-module imports: unambiguous imported helper + same-name import
		// (gen_m1.mix vs gen_m2.mix) on alternate cases + guarded match.
		if idx%16 < 8 {
			constructs = []string{"import-unambiguous", "match-guard", "helper"}
			k1 := g.intLit()
			body = fmt.Sprintf(`{
  let m1 = scaleA(x, y);
  let m2 = scaleB(y, x);
  let base = helperPair(m1, m2);
  match base {
    v if v > %s => v + m1,
    v if v < 0 => v - m2,
    _ => m1 + m2
  }
}`, k1)
		} else {
			constructs = []string{"import-same-name", "match-guard", "helper"}
			k1 := g.intLit()
			body = fmt.Sprintf(`{
  let m1 = mix1(x, y);
  let m2 = mix(x, y);
  let base = helperPair(m1, m2);
  match base {
    v if v > %s => v + m1,
    v if v < 0 => v - m2,
    _ => m1 + m2
  }
}`, k1)
		}

	case 5:
		// Imported record helper + local ADT helper + record update + shadow.
		constructs = []string{"import-record", "adt", "record", "helper", "shadow-let"}
		k1 := g.intLit()
		scoreCall := "scoreRec(r)"
		if idx%16 >= 8 {
			constructs = []string{"import-same-name-record", "adt", "record", "helper", "shadow-let"}
			scoreCall = "score(r)"
		}
		body = fmt.Sprintf(`{
  let r = {a: x, b: y + %s};
  let s1 = %s;
  let s2 = scoreRec({r | a: r.a + 1});
  let tag = helperClassify(s1, s2);
  let y = s1 - s2;
  match tag {
    Pair(p, q) if p + q > %s => p + q + y,
    Pair(p, q) => p - q,
    One(v) if v >= 0 => v + y,
    One(v) => 0 - v,
    Empty => y + x
  }
}`, g.intLit(), scoreCall, k1)

	case 6:
		// Nested guarded matches (match inside guard / arm) + string record field.
		constructs = []string{"nested-match-guard", "record-string", "adt"}
		k1, k2 := g.intLit(), g.intLit()
		body = fmt.Sprintf(`{
  let rec = {val: x + y, label: if x >= 0 then "pos" else "neg"};
  let b = if rec.label == "pos" then One(rec.val) else Pair(x, y);
  match b {
    One(n) if (match n { k if k > %s => true, _ => false }) => n + %s,
    One(n) => n - 1,
    Pair(a, c) if a < %s => match c {
      m if m > a => m - a,
      _ => a + c
    },
    Pair(a, c) => a + c + rec.val,
    Empty => 0
  }
}`, k1, g.intLit(), k2)

	default:
		// Local shadow of an imported function name (tagVal) + ADT + record update.
		constructs = []string{"import-local-shadow", "adt", "record-update", "match-guard"}
		k1 := g.intLit()
		body = fmt.Sprintf(`{
  let loc = tagVal(x);
  let imp = tagVal1(y);
  let r = {a: loc, b: imp, ok: loc > imp};
  let r2 = {r | a: r.a + %s};
  let item = if r2.ok then Pair(r2.a, r2.b) else One(r2.a - r2.b);
  match item {
    Pair(u, v) if u > %s => u + v,
    Pair(u, v) => u - v,
    One(w) if w != 0 => w * 2,
    _ => loc + imp
  }
}`, g.intLit(), k1)
	}

	// Diverse concrete inputs covering negative, zero, equal, and positive pairs.
	inputs := [][2]int{
		{g.r.Intn(9) - 4, g.r.Intn(9) - 4},
		{0, 0},
		{g.r.Intn(11) - 5, g.r.Intn(11) - 5},
	}
	if inputs[2] == inputs[0] {
		inputs[2][0] += 3
		inputs[2][1] -= 2
	}

	return genProgramCase{
		index:      idx,
		name:       fmt.Sprintf("gen_%d", idx),
		constructs: constructs,
		body:       body,
		inputs:     inputs,
	}
}

const (
	genMod1Source = `module gen_m1

export pure func mix(x: int, y: int) -> int = x * 2 + y + 3
export pure func scaleA(x: int, y: int) -> int = x * 2 + y + 3
export pure func score(r: {a: int, b: int}) -> int = r.a * 3 - r.b
export pure func scoreRec(r: {a: int, b: int}) -> int = r.a * 3 - r.b
export pure func tagVal(x: int) -> int = if x >= 0 then x + 10 else x - 10
`
	genMod2Source = `module gen_m2

export pure func mix(x: int, y: int) -> int = x - y * 3 - 5
export pure func scaleB(x: int, y: int) -> int = x - y * 3 - 5
export pure func score(r: {a: int, b: int}) -> int = r.a + r.b * 2 + 1
`
	genEntryImports = `module gen_entry

import gen_m1 (mix as mix1, scaleA, score as score1, scoreRec, tagVal as tagVal1)
import gen_m2 (mix, scaleB, score)
`
	genEntryDecls = `
type Box = Empty | One(int) | Pair(int, int)

pure func tagVal(x: int) -> int = x * 2 + 1

pure func helperRec(r: {a: int, b: int, ok: bool}) -> int =
  if r.ok then r.a + r.b else r.a - r.b

pure func helperPair(a: int, b: int) -> int =
  if a >= b then a - b + 2 else b - a - 2

pure func helperClassify(a: int, b: int) -> Box =
  if a == b then Empty
  else if a > b then Pair(a, b)
  else One(a + b)

`
)

func writeGenModules(t *testing.T) {
	t.Helper()
	if err := os.WriteFile("gen_m1.ail", []byte(genMod1Source), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("gen_m2.ail", []byte(genMod2Source), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runGenOnEngine(t *testing.T, src string, bytecode bool) (int, string, string) {
	t.Helper()
	if err := os.WriteFile("gen_entry.ail", []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	outFile, errFile := createTemp(t, "stdout"), createTemp(t, "stderr")
	origOut, origErr := os.Stdout, os.Stderr
	var code int
	func() {
		os.Stdout, os.Stderr = outFile, errFile
		defer func() { os.Stdout, os.Stderr = origOut, origErr }()
		code = runner.Run(t.Context(), runner.Options{
			Filename:          "gen_entry.ail",
			Entry:             "main",
			Caps:              "IO",
			ArgsJSON:          "null",
			Quiet:             true,
			MaxRecursionDepth: 1000,
			BytecodeMode:      bytecode,
			StrictBytecode:    bytecode,
		})
	}()
	read := func(f *os.File) string {
		defer f.Close()
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	return code, read(outFile), read(errFile)
}

type genAgreementStats struct {
	totalChecks      int
	positiveVerified int
	positiveSkipped  int
	negativeRefuted  int
	skipReasons      map[string]string
	problems         []string
}

// checkGeneratedPrograms runs the M4 agreement check over cases:
//  1. Run every case on the strict bytecode VM and evaluator; require parity.
//  2. Verify `result == vmAns` (must never be refuted or error) and
//     `result == vmAns + 1` (must never be verified or error) with Z3.
//
// perturbAnswer, if non-nil, mutates the recorded VM answer for a case/input
// (used only by the negative-control self-test to prove the gate catches
// disagreements).
func checkGeneratedPrograms(t *testing.T, seed int64, cases []genProgramCase, perturbAnswer func(caseIdx, inputIdx int, ans string) string) genAgreementStats {
	t.Helper()
	writeGenModules(t)

	// Build runnable module to gather ground-truth VM answers for all cases.
	var runSrc strings.Builder
	runSrc.WriteString(genEntryImports)
	runSrc.WriteString("import std/io (println)\n")
	runSrc.WriteString(genEntryDecls)
	for _, c := range cases {
		fmt.Fprintf(&runSrc, "pure func %s(x: int, y: int) -> int %s\n\n", c.name, c.body)
	}
	var prints []string
	for _, c := range cases {
		for _, in := range c.inputs {
			prints = append(prints, fmt.Sprintf("  println(show(%s(%d, %d)))", c.name, in[0], in[1]))
		}
	}
	fmt.Fprintf(&runSrc, "export func main() -> () ! {IO} {\n%s\n}\n", strings.Join(prints, ";\n"))

	vmCode, vmOut, vmErr := runGenOnEngine(t, runSrc.String(), true)
	if vmCode != 0 {
		t.Fatalf("seed %d: strict VM run failed (exit %d): %s", seed, vmCode, vmErr)
	}
	evalCode, evalOut, evalErr := runGenOnEngine(t, runSrc.String(), false)
	if evalCode != 0 {
		t.Fatalf("seed %d: evaluator run failed (exit %d): %s", seed, evalCode, evalErr)
	}
	if vmOut != evalOut {
		t.Fatalf("seed %d: strict VM and evaluator disagree!\nVM:\n%s\nEval:\n%s", seed, vmOut, evalOut)
	}

	lines := strings.Split(strings.TrimSuffix(vmOut, "\n"), "\n")
	wantLines := 0
	for _, c := range cases {
		wantLines += len(c.inputs)
	}
	if len(lines) != wantLines {
		t.Fatalf("seed %d: got %d VM output lines, want %d", seed, len(lines), wantLines)
	}

	// Build verification module with positive (`result == vmAns`) and negative
	// (`result == vmAns + 1`) obligations for every case and input. Placing the
	// generated body directly inside each verified function exercises the
	// encoder directly on every construct combination (rather than hiding the
	// body behind an un-inlined callee stub).
	var verSrc strings.Builder
	verSrc.WriteString(genEntryImports)
	verSrc.WriteString(genEntryDecls)
	lineIdx := 0
	answers := make([][]string, len(cases))
	for ci, c := range cases {
		answers[ci] = make([]string, len(c.inputs))
		for ii, in := range c.inputs {
			ans := lines[lineIdx]
			lineIdx++
			if perturbAnswer != nil {
				ans = perturbAnswer(ci, ii, ans)
			}
			answers[ci][ii] = ans
			fmt.Fprintf(&verSrc, "export pure func pos_%d_%d(x: int, y: int) -> int\n  requires { x == %d && y == %d }\n  ensures { result == %s }\n%s\n\n",
				ci, ii, in[0], in[1], ans, c.body)
			if ii == 0 {
				fmt.Fprintf(&verSrc, "export pure func neg_%d_%d(x: int, y: int) -> int\n  requires { x == %d && y == %d }\n  ensures { result == %s + 1 }\n%s\n\n",
					ci, ii, in[0], in[1], ans, c.body)
			}
		}
	}

	verFile := filepath.Join(".", "gen_entry.ail")
	if err := os.WriteFile(verFile, []byte(verSrc.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	compiled := compileForVerify(t, verFile, verSrc.String())
	report := verifyCompiled(t, compiled, smt.VerifyOptions{RecursiveDepth: 2})
	byName := make(map[string]smt.VerifyResult, len(report.Results))
	for _, r := range report.Results {
		byName[r.Function] = r
	}

	stats := genAgreementStats{skipReasons: make(map[string]string)}
	for ci, c := range cases {
		tags := strings.Join(c.constructs, "+")
		for ii, in := range c.inputs {
			stats.totalChecks++
			ans := answers[ci][ii]
			posName := fmt.Sprintf("pos_%d_%d", ci, ii)
			res, ok := byName[posName]
			if !ok {
				stats.problems = append(stats.problems, fmt.Sprintf("seed=%d case=%d (%s) input=(%d,%d): missing verify result for %s", seed, c.index, tags, in[0], in[1], posName))
				continue
			}
			switch res.Status {
			case "verified":
				stats.positiveVerified++
			case "skipped", "inconclusive":
				stats.positiveSkipped++
				if _, seen := stats.skipReasons[tags]; !seen {
					stats.skipReasons[tags] = res.Reason
				}
			case "counterexample":
				stats.problems = append(stats.problems, fmt.Sprintf("seed=%d case=%d (%s) input=(%d,%d): VM gives %s, verifier refuted it (counterexample: %s)", seed, c.index, tags, in[0], in[1], ans, res.Reason))
			default:
				stats.problems = append(stats.problems, fmt.Sprintf("seed=%d case=%d (%s) input=(%d,%d): VM gives %s, verifier reported %q (%s)", seed, c.index, tags, in[0], in[1], ans, res.Status, res.Reason))
			}

			if ii == 0 {
				negName := fmt.Sprintf("neg_%d_%d", ci, ii)
				nres, ok := byName[negName]
				if !ok {
					stats.problems = append(stats.problems, fmt.Sprintf("seed=%d case=%d (%s) input=(%d,%d): missing verify result for %s", seed, c.index, tags, in[0], in[1], negName))
					continue
				}
				switch nres.Status {
				case "counterexample":
					stats.negativeRefuted++
				case "skipped", "inconclusive":
				case "verified":
					stats.problems = append(stats.problems, fmt.Sprintf("seed=%d case=%d (%s) input=(%d,%d): FALSE VERIFIED — VM gives %s, verifier proved result == %s + 1", seed, c.index, tags, in[0], in[1], ans, ans))
				default:
					stats.problems = append(stats.problems, fmt.Sprintf("seed=%d case=%d (%s) input=(%d,%d): negative check reported %q (%s)", seed, c.index, tags, in[0], in[1], nres.Status, nres.Reason))
				}
			}
		}
	}
	return stats
}

// TestGeneratedProgramsAgreeWithVM (M-VERIFY-RUNTIME-AGREEMENT M4, TST-VRA-08):
// Given a fixed seed, generated programs combining guarded match, records,
// ADTs, local helpers, cross-module same-name imports, and shadowed names must
// never produce a verifier verdict that contradicts the bytecode VM.
func TestGeneratedProgramsAgreeWithVM(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())

	seed := *vraGenSeed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	n := *vraGenCases
	if n < 8 {
		n = 8
	}

	g := &vraGen{r: rand.New(rand.NewSource(seed))}
	cases := make([]genProgramCase, n)
	for i := range cases {
		cases[i] = g.genCase(i)
	}

	stats := checkGeneratedPrograms(t, seed, cases, nil)
	for _, p := range stats.problems {
		t.Error(p)
	}

	// Non-vacuity guard: at least half of all positive checks must actually be
	// proved by Z3 (same-name aliased imports may legitimately skip, while
	// guarded match / records / ADTs / helpers / shadowing must verify), and at
	// least half of negative checks must be refuted.
	minVerified := stats.totalChecks / 2
	if stats.positiveVerified < minVerified {
		t.Errorf("seed=%d: only %d of %d positive checks verified (want >= %d; %d skipped)",
			seed, stats.positiveVerified, stats.totalChecks, minVerified, stats.positiveSkipped)
	}
	minRefuted := len(cases) / 2
	if stats.negativeRefuted < minRefuted {
		t.Errorf("seed=%d: only %d of %d negative checks refuted (want >= %d)",
			seed, stats.negativeRefuted, len(cases), minRefuted)
	}
	for tags, reason := range stats.skipReasons {
		t.Logf("skipped [%s]: %s", tags, reason)
	}
	t.Logf("seed=%d cases=%d checks=%d verified=%d skipped=%d negRefuted=%d",
		seed, len(cases), stats.totalChecks, stats.positiveVerified, stats.positiveSkipped, stats.negativeRefuted)
}

// TestGeneratedProgramsGateCatchesContradiction is the negative control for
// TST-VRA-08: a planted disagreement between VM and verifier must fail loudly,
// naming the seed, case, constructs, and input.
func TestGeneratedProgramsGateCatchesContradiction(t *testing.T) {
	if !smt.Z3Available() {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())

	const seed = 42
	g := &vraGen{r: rand.New(rand.NewSource(seed))}
	cases := []genProgramCase{g.genCase(0), g.genCase(1), g.genCase(2)}

	// 1. Planted wrong VM answer on case 0 input 0: Z3 must catch the
	//    positive disagreement (refuting the wrong answer) and report the case.
	stats := checkGeneratedPrograms(t, seed, cases, func(ci, ii int, ans string) string {
		if ci == 0 && ii == 0 {
			return fmt.Sprintf("(%s + 7)", ans)
		}
		return ans
	})
	joined := strings.Join(stats.problems, "\n")
	if !strings.Contains(joined, "seed=42 case=0 (match-guard+shadow-let)") || !strings.Contains(joined, "verifier refuted it") {
		t.Errorf("planted VM/verifier disagreement was not caught cleanly:\n%s", joined)
	}

	// 2. Planted encoder bug (`<=` encoded as `<`) on generated guarded-match /
	//    record programs must fail the gate without touching the VM answer.
	origLE := smt.BuiltinToSMTOp["le_Int"]
	defer func() { smt.BuiltinToSMTOp["le_Int"] = origLE }()
	smt.BuiltinToSMTOp["le_Int"] = "<"
	cases[2].inputs = [][2]int{{2, 2}}
	bugStats := checkGeneratedPrograms(t, seed, cases[2:3], nil)
	bugJoined := strings.Join(bugStats.problems, "\n")
	if !strings.Contains(bugJoined, "case=2 (record+record-update+match-guard+helper)") || !strings.Contains(bugJoined, "verifier refuted it") {
		t.Errorf("planted SMT encoder bug was not caught by generated-program gate:\n%s", bugJoined)
	}
}

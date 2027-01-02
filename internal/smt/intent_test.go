package smt_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/smt"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/verification"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

const maxOfLooseSrc = `module before

export pure func maxOf(a: int, b: int) -> int ! {}
  ensures { result >= a && result >= b }
{
  if a > b then a else b
}
`

func analyzeSourceIntent(t *testing.T, filename, source string, funcNames []string, opts smt.IntentOptions) *smt.IntentReport {
	t.Helper()
	if !smt.Z3Available() && opts.Solver == nil {
		t.Skip("Z3 unavailable")
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile(filename, []byte(source), 0o600); err != nil {
		t.Fatalf("write %s: %v", filename, err)
	}
	compiled := compileForVerify(t, filename, source)
	modules := make(map[string]smt.VerifyModule)
	for name, mod := range compiled.Modules {
		coreTI, _ := mod.CoreTI.(types.CoreTypeInfo)
		modules[name] = smt.VerifyModule{File: mod.File, Core: mod.Core, CoreTI: coreTI}
	}
	if opts.Verify.Timeout == 0 {
		opts.Verify.Timeout = 5 * time.Second
	}
	opts.Verify.CoreTI = compiled.Artifacts.CoreTI
	return smt.AnalyzeIntent(compiled.Artifacts.Core, compiled.Artifacts.AST, modules, funcNames, opts)
}

func evalMaxOf(_ string, args []smt.WitnessArg) smt.EvalOutcome {
	a, errA := json.Number(args[0].Text).Int64()
	b, errB := json.Number(args[1].Text).Int64()
	if errA != nil || errB != nil {
		return smt.EvalOutcome{Err: "bad int witness"}
	}
	ans := max(a, b)
	return smt.EvalOutcome{ValueText: formatInt64(ans), ValueSMT: smtIntLit(ans)}
}

func formatInt64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func smtIntLit(v int64) string {
	if v < 0 {
		return "(- " + formatInt64(-v) + ")"
	}
	return formatInt64(v)
}

func formatFloat(v float64) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// TST-INTENT-03: Given ensures { result >= a && result >= b }, the input shown
// has two different non-zero values.
func TestIntent_MaxOf_TwoDistinctNonZeroInputs(t *testing.T) {
	rep := analyzeSourceIntent(t, "before.ail", maxOfLooseSrc, []string{"maxOf"}, smt.IntentOptions{})
	res := rep.Results["maxOf"]
	if res == nil || res.Gap != smt.GapOpen || res.Vacuous || len(res.Questions) == 0 {
		t.Fatalf("maxOf intent = %+v, want open non-vacuous with question", res)
	}
	q := res.Questions[0]
	if q.Kind != smt.QuestionKindTwoAnswers {
		t.Fatalf("top question kind = %q, want %q", q.Kind, smt.QuestionKindTwoAnswers)
	}
	aStr, okA := q.Inputs["a"]
	bStr, okB := q.Inputs["b"]
	if !okA || !okB || aStr == "0" || bStr == "0" || aStr == bStr {
		t.Fatalf("expected distinct non-zero inputs a and b, got %v", q.Inputs)
	}
	if q.AlsoAllowed == "" || !strings.HasPrefix(q.ID, "q_") {
		t.Fatalf("invalid question fields: id=%q also_allowed=%q", q.ID, q.AlsoAllowed)
	}
}

// TST-INTENT-04: code_returns matches evaluating the question's InputArgs and
// differs from also_allowed.
func TestIntent_TwoAnswers_MatchesCodeReturns(t *testing.T) {
	rep := analyzeSourceIntent(t, "before.ail", maxOfLooseSrc, []string{"maxOf"}, smt.IntentOptions{Eval: evalMaxOf})
	res := rep.Results["maxOf"]
	if res == nil || len(res.Questions) == 0 {
		t.Fatalf("expected question for maxOf, got %+v", res)
	}
	q := res.Questions[0]
	rerun := evalMaxOf("maxOf", q.InputArgs)
	if q.CodeReturns == "" || q.CodeReturns != rerun.ValueText {
		t.Fatalf("code_returns = %q, runtime rerun = %q", q.CodeReturns, rerun.ValueText)
	}
	if q.AlsoAllowed == q.CodeReturns {
		t.Fatalf("also_allowed (%q) must differ from code_returns (%q)", q.AlsoAllowed, q.CodeReturns)
	}
}

// Fixed value satisfies the whole contract -> detected and ranked Priority 1,
// plus outside_rules for requires { x > 0 }.
func TestIntent_FixedValueDetectedAndRankedFirst(t *testing.T) {
	src := `module fixed

export pure func nonNeg(x: int) -> int ! {}
  requires { x > 0 }
  ensures { result >= 0 }
{
  x + 1
}
`
	evalFn := func(_ string, args []smt.WitnessArg) smt.EvalOutcome {
		x, err := json.Number(args[0].Text).Int64()
		if err != nil {
			return smt.EvalOutcome{Err: err.Error()}
		}
		return smt.EvalOutcome{ValueText: formatInt64(x + 1), ValueSMT: smtIntLit(x + 1)}
	}
	rep := analyzeSourceIntent(t, "fixed.ail", src, []string{"nonNeg"}, smt.IntentOptions{Eval: evalFn})
	res := rep.Results["nonNeg"]
	if res == nil || res.Gap != smt.GapOpen || len(res.Questions) == 0 {
		t.Fatalf("nonNeg intent = %+v, want open with questions", res)
	}
	if res.Questions[0].Kind != smt.QuestionKindFixedValue || res.Questions[0].FixedValue != "0" {
		t.Fatalf("top question = %+v, want fixed_value=0", res.Questions[0])
	}
	hasOutside := false
	for _, q := range res.Questions {
		if q.Kind == smt.QuestionKindOutsideRules {
			hasOutside = true
		}
	}
	if !hasOutside {
		t.Fatalf("expected an outside_rules question for requires { x > 0 }, got %+v", res.Questions)
	}
}

// Tight contract (after.ail): no gap found, produces read-back question(s).
func TestIntent_TightContract_NoGapAndReadBack(t *testing.T) {
	src := `module after

export pure func maxOf(a: int, b: int) -> int ! {}
  ensures { result >= a && result >= b && (result == a || result == b) }
{
  if a > b then a else b
}
`
	rep := analyzeSourceIntent(t, "after.ail", src, []string{"maxOf"}, smt.IntentOptions{Eval: evalMaxOf})
	res := rep.Results["maxOf"]
	if res == nil || res.Gap != smt.GapNoneFound || len(res.Questions) == 0 {
		t.Fatalf("tight maxOf intent = %+v, want none_found with read_back", res)
	}
	for _, q := range res.Questions {
		if q.Kind != smt.QuestionKindReadBack || q.CodeReturns == "" {
			t.Errorf("unexpected read_back question: %+v", q)
		}
	}
}

// Vacuous contract (vac.ail): marks vacuous=true and never reports none_found.
func TestIntent_VacuousRequires(t *testing.T) {
	src := `module vac

export pure func pay(amount: int) -> int ! {}
  requires { amount > 100, amount < 50 }
  ensures { result == 7 }
{
  0
}
`
	rep := analyzeSourceIntent(t, "vac.ail", src, []string{"pay"}, smt.IntentOptions{})
	res := rep.Results["pay"]
	if res == nil || !res.Vacuous || res.Gap != smt.GapNotChecked {
		t.Fatalf("vacuous intent = %+v, want vacuous=true gap=not_checked", res)
	}
}

// TST-INTENT-05: Solver timeout / rlimit exhaustion produces undecided, never none_found.
func TestIntent_SolverTimeoutAndRLimitAreUndecided(t *testing.T) {
	t.Run("wall_clock_timeout", func(t *testing.T) {
		fakeTimeout := func(script string, _ smt.SolverConfig) (*smt.SolverResult, error) {
			return &smt.SolverResult{Status: smt.StatusUnknown, ReasonCode: verification.SolverTimeout, Error: "solver timeout", SMTLib: script}, nil
		}
		rep := analyzeSourceIntent(t, "before.ail", maxOfLooseSrc, []string{"maxOf"}, smt.IntentOptions{Solver: fakeTimeout})
		res := rep.Results["maxOf"]
		if res.Gap != smt.GapUndecided || res.Reason != "wall_clock" || !strings.Contains(res.Warning, "differ on another run") {
			t.Fatalf("wall_clock intent = %+v, want undecided/wall_clock with warning", res)
		}
	})

	t.Run("rlimit_exhausted_real_z3", func(t *testing.T) {
		if !smt.Z3Available() {
			t.Skip("Z3 unavailable")
		}
		nlSrc := `module nl

export pure func nlCheck(a: int, b: int) -> int ! {}
  requires { a * b > 100, a * a < b * b }
  ensures { result >= a * b }
{
  a * b
}
`
		t.Setenv(statedir.EnvVar, t.TempDir())
		t.Setenv(config.EnvVerifyCache, "off")
		rep := analyzeSourceIntent(t, "nl.ail", nlSrc, []string{"nlCheck"}, smt.IntentOptions{RLimit: 1})
		res := rep.Results["nlCheck"]
		if res.Gap != smt.GapUndecided || res.Reason != "rlimit" {
			t.Fatalf("rlimit=1 intent = %+v, want undecided/rlimit", res)
		}
	})
}

// TST-INTENT-06: 20 repeated runs produce identical intent JSON.
func TestIntent_Determinism20Runs(t *testing.T) {
	src := `module det

export pure func maxOf(a: int, b: int) -> int ! {}
  ensures { result >= a && result >= b }
{
  if a > b then a else b
}

export pure func nonNeg(x: int) -> int ! {}
  requires { x > 0 }
  ensures { result >= 0 }
{
  x + 1
}
`
	t.Setenv(statedir.EnvVar, t.TempDir())
	t.Setenv(config.EnvVerifyCache, "off")
	var baseline string
	for i := range 20 {
		rep := analyzeSourceIntent(t, "det.ail", src, []string{"maxOf", "nonNeg"}, smt.IntentOptions{})
		rep.SolverDuration = 0
		for _, r := range rep.Results {
			r.SolverDuration = 0
		}
		raw, err := json.Marshal(rep)
		if err != nil {
			t.Fatalf("marshal run %d: %v", i, err)
		}
		if i == 0 {
			baseline = string(raw)
		} else if string(raw) != baseline {
			t.Fatalf("run %d differed from run 0:\nrun 0: %s\nrun %d: %s", i, baseline, i, string(raw))
		}
	}
}

// TST-INTENT-08: Given only agent answers, confirmed count is 0.
func TestIntent_AgentAnswersNeverConfirmed(t *testing.T) {
	onlyAgent := smt.SummarizeAnswers([]smt.RecordedAnswer{
		{Channel: smt.AnswerChannelAgent},
		{Channel: smt.AnswerChannelAgent},
	})
	if onlyAgent.Agent != 2 || onlyAgent.Confirmed() != 0 {
		t.Fatalf("onlyAgent = %+v, want agent=2 confirmed=0", onlyAgent)
	}
	mixed := smt.SummarizeAnswers([]smt.RecordedAnswer{
		{Channel: smt.AnswerChannelDirect},
		{Channel: smt.AnswerChannelRelayed},
		{Channel: smt.AnswerChannelAgent},
	})
	if mixed.Confirmed() != 2 {
		t.Fatalf("mixed.Confirmed() = %d, want 2", mixed.Confirmed())
	}
}

// TST-INTENT-15: A function triggering every step sends at most 12 solver queries
// and embeds :rlimit in every script.
func TestIntent_QueryCapNeverExceeds12(t *testing.T) {
	src := `module captest

export pure func constrainedGap(a: int, b: int) -> int ! {}
  requires { a > 1000, b > 1000, a == b }
  ensures { result >= a + b }
{
  a + b
}
`
	var observed int
	var scripts []string
	rep := analyzeSourceIntent(t, "captest.ail", src, []string{"constrainedGap"}, smt.IntentOptions{
		OnQuery: func(_, script string) {
			observed++
			scripts = append(scripts, script)
		},
	})
	res := rep.Results["constrainedGap"]
	if res == nil || observed == 0 || observed > smt.IntentMaxQueries || res.QueriesUsed != observed {
		t.Fatalf("observed=%d QueriesUsed=%d cap=%d", observed, res.QueriesUsed, smt.IntentMaxQueries)
	}
	for i, s := range scripts {
		if !strings.Contains(s, "(set-option :rlimit ") {
			t.Errorf("query %d missing (set-option :rlimit ...) in SMT script", i)
		}
	}
}

// TST-INTENT-16: Pure function hitting runtime timeout ends with undecided and
// shows no question for that input.
func TestIntent_RuntimeTimeoutIsUndecided(t *testing.T) {
	rep := analyzeSourceIntent(t, "before.ail", maxOfLooseSrc, []string{"maxOf"}, smt.IntentOptions{
		Eval: func(string, []smt.WitnessArg) smt.EvalOutcome {
			return smt.EvalOutcome{TimedOut: true, Err: "evaluation timed out"}
		},
	})
	res := rep.Results["maxOf"]
	if res == nil || res.Gap != smt.GapUndecided || res.Reason != "runtime_timeout" || len(res.Questions) != 0 {
		t.Fatalf("runtime timeout intent = %+v, want undecided/runtime_timeout with 0 questions", res)
	}
}

// Runtime contradiction marks Contradicted=true.
func TestIntent_RuntimeContradiction(t *testing.T) {
	rep := analyzeSourceIntent(t, "before.ail", maxOfLooseSrc, []string{"maxOf"}, smt.IntentOptions{
		Eval: func(string, []smt.WitnessArg) smt.EvalOutcome {
			return smt.EvalOutcome{Violated: true, Err: "ensures clause 1 failed"}
		},
	})
	if !rep.Results["maxOf"].Contradicted {
		t.Fatalf("expected Contradicted=true, got %+v", rep.Results["maxOf"])
	}
}

// Module-wide cap: at most 7 questions per check, excess accounted in held_back.
func TestIntent_ModuleCapAndHeldBack(t *testing.T) {
	src := `module many

export pure func f1(a: int, b: int) -> int ! {} requires { a > 0 } ensures { result >= 0 } { a + b }
export pure func f2(a: int, b: int) -> int ! {} requires { a > 0 } ensures { result >= 0 } { a + b }
export pure func f3(a: int, b: int) -> int ! {} requires { a > 0 } ensures { result >= 0 } { a + b }
export pure func f4(a: int, b: int) -> int ! {} requires { a > 0 } ensures { result >= 0 } { a + b }
export pure func f5(a: int, b: int) -> int ! {} requires { a > 0 } ensures { result >= 0 } { a + b }
`
	rep := analyzeSourceIntent(t, "many.ail", src, []string{"f1", "f2", "f3", "f4", "f5"}, smt.IntentOptions{})
	if rep.TotalQuestions > smt.IntentMaxPerCheck || rep.TotalHeldBack == 0 {
		t.Fatalf("caps mismatch: total=%d held_back=%d", rep.TotalQuestions, rep.TotalHeldBack)
	}
	sumShown, sumHeld := 0, 0
	for _, r := range rep.Results {
		if len(r.Questions) > smt.IntentMaxPerFunction {
			t.Errorf("function questions = %d, exceeds %d", len(r.Questions), smt.IntentMaxPerFunction)
		}
		sumShown += len(r.Questions)
		sumHeld += r.HeldBack
	}
	if sumShown != rep.TotalQuestions || sumHeld != rep.TotalHeldBack {
		t.Fatalf("totals mismatch: shown %d/%d, held %d/%d", sumShown, rep.TotalQuestions, sumHeld, rep.TotalHeldBack)
	}
}

// Verify evidence fixtures before.ail and after.ail from the design doc.
func TestIntent_EvidenceFixtures(t *testing.T) {
	dir := filepath.Join("..", "..", "design_docs", "planned", "v1_11_0", "evidence", "m-intent-assurance")
	beforeBytes, err := os.ReadFile(filepath.Join(dir, "before.ail"))
	if err != nil {
		t.Skipf("evidence fixture not found: %v", err)
	}
	afterBytes, err := os.ReadFile(filepath.Join(dir, "after.ail"))
	if err != nil {
		t.Skipf("evidence fixture not found: %v", err)
	}
	if got := analyzeSourceIntent(t, "before.ail", string(beforeBytes), []string{"maxOf"}, smt.IntentOptions{}).Results["maxOf"].Gap; got != smt.GapOpen {
		t.Errorf("before.ail maxOf gap = %q, want open", got)
	}
	if got := analyzeSourceIntent(t, "after.ail", string(afterBytes), []string{"maxOf"}, smt.IntentOptions{}).Results["maxOf"].Gap; got != smt.GapNoneFound {
		t.Errorf("after.ail maxOf gap = %q, want none_found", got)
	}
}

// GapLabel must strictly use the claims table wording.
func TestIntent_ClaimsTableWording(t *testing.T) {
	cases := map[smt.GapStatus]string{
		smt.GapOpen:       "open gap",
		smt.GapNoneFound:  "no gap found",
		smt.GapUndecided:  "undecided",
		smt.GapNotChecked: "not checked",
	}
	for status, want := range cases {
		if got := smt.GapLabel(status); got != want {
			t.Errorf("GapLabel(%q) = %q, want %q", status, got, want)
		}
	}
}

// Real-sort gap (maxFloat from the design doc Problem Statement).
func TestIntent_MaxFloat_RealGap(t *testing.T) {
	src := `module maxf

export pure func maxFloat(a: float, b: float) -> float ! {}
  ensures { result >= a && result >= b }
{
  if a >= b then a else b
}
`
	evalFn := func(_ string, args []smt.WitnessArg) smt.EvalOutcome {
		a, errA := json.Number(args[0].Text).Float64()
		b, errB := json.Number(args[1].Text).Float64()
		if errA != nil || errB != nil {
			return smt.EvalOutcome{Err: "bad float witness"}
		}
		return smt.EvalOutcome{ValueText: formatFloat(max(a, b))}
	}
	rep := analyzeSourceIntent(t, "maxf.ail", src, []string{"maxFloat"}, smt.IntentOptions{Eval: evalFn})
	res := rep.Results["maxFloat"]
	if res == nil || res.Gap != smt.GapOpen || len(res.Questions) == 0 {
		t.Fatalf("maxFloat intent = %+v, want open with question", res)
	}
	q := res.Questions[0]
	if q.Inputs["a"] == q.Inputs["b"] || q.CodeReturns == "" || q.AlsoAllowed == "" || q.CodeReturns == q.AlsoAllowed {
		t.Fatalf("invalid float question: %+v", q)
	}
}

// Simple enum variant return sort gets primary gap priority (20).
func TestIntent_SimpleVariantADT(t *testing.T) {
	src := `module tiers

export type Tier = Low | Mid | High deriving (Eq)

export pure func pickTier(x: int) -> Tier ! {}
  requires { x >= 0 }
  ensures { result != Low }
{
  if x > 10 then High else Mid
}
`
	evalFn := func(_ string, args []smt.WitnessArg) smt.EvalOutcome {
		x, _ := json.Number(args[0].Text).Int64()
		if x > 10 {
			return smt.EvalOutcome{ValueText: "High"}
		}
		return smt.EvalOutcome{ValueText: "Mid"}
	}
	rep := analyzeSourceIntent(t, "tiers.ail", src, []string{"pickTier"}, smt.IntentOptions{Eval: evalFn})
	res := rep.Results["pickTier"]
	if res == nil || res.Gap != smt.GapOpen || len(res.Questions) == 0 {
		t.Fatalf("pickTier intent = %+v, want open with question", res)
	}
	q := res.Questions[0]
	if q.Kind != smt.QuestionKindTwoAnswers || q.Priority != 20 || q.CodeReturns == q.AlsoAllowed || (q.AlsoAllowed != "Mid" && q.AlsoAllowed != "High") {
		t.Fatalf("unexpected variant question: %+v", q)
	}
}

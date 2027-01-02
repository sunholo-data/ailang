package smt

// intent.go — contract intent-assurance analysis (M-INTENT-ASSURANCE, S3):
// finds what a verified contract leaves open using bounded, work-limited Z3
// queries, ranks concrete questions by importance, and enforces hard per-function
// and per-check caps without changing any verification status or exit code.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/verification"
)

// Limits from M-INTENT-ASSURANCE ("Limits" section).
const (
	IntentMaxQueries     = 12
	IntentDefaultRLimit  = 500000
	IntentMaxPerFunction = 3
	IntentMaxPerCheck    = 7
)

// GapStatus classifies what the solver found about contract ambiguity.
type GapStatus string

const (
	GapOpen       GapStatus = "open"
	GapNoneFound  GapStatus = "none_found"
	GapUndecided  GapStatus = "undecided"
	GapNotChecked GapStatus = "not_checked"
)

// GapLabel returns the claims-table wording for a GapStatus.
func GapLabel(s GapStatus) string {
	switch s {
	case GapOpen:
		return "open gap"
	case GapNoneFound:
		return "no gap found"
	case GapUndecided:
		return "undecided"
	default:
		return "not checked"
	}
}

// QuestionKind identifies why a concrete case is being asked about.
type QuestionKind string

const (
	QuestionKindFixedValue   QuestionKind = "fixed_value"
	QuestionKindTwoAnswers   QuestionKind = "two_answers"
	QuestionKindOutsideRules QuestionKind = "outside_rules"
	QuestionKindReadBack     QuestionKind = "read_back"
)

// AnswerChannel records who answered a concrete intent question.
type AnswerChannel string

const (
	AnswerChannelDirect  AnswerChannel = "direct"
	AnswerChannelRelayed AnswerChannel = "relayed"
	AnswerChannelAgent   AnswerChannel = "agent"
)

// RecordedAnswer represents one stored answer's provenance channel.
type RecordedAnswer struct {
	Channel AnswerChannel `json:"channel"`
}

// AnswerCounts summarizes recorded answers by provenance channel.
// Agent answers are tracked separately and never counted as confirmed.
type AnswerCounts struct {
	Direct  int `json:"direct"`
	Relayed int `json:"relayed"`
	Agent   int `json:"agent"`
}

// Confirmed returns human-confirmed answers (direct + relayed); agent answers
// never count as confirmed (TST-INTENT-08).
func (c AnswerCounts) Confirmed() int { return c.Direct + c.Relayed }

// SummarizeAnswers counts recorded answers by channel.
func SummarizeAnswers(answers []RecordedAnswer) AnswerCounts {
	var counts AnswerCounts
	for _, a := range answers {
		switch a.Channel {
		case AnswerChannelDirect:
			counts.Direct++
		case AnswerChannelRelayed:
			counts.Relayed++
		case AnswerChannelAgent:
			counts.Agent++
		}
	}
	return counts
}

// IntentQuestion is one concrete case surfaced from a contract for human review.
type IntentQuestion struct {
	ID          string            `json:"id"`
	Kind        QuestionKind      `json:"kind"`
	Inputs      map[string]string `json:"inputs,omitempty"`
	InputArgs   []WitnessArg      `json:"-"`
	CodeReturns string            `json:"code_returns,omitempty"`
	AlsoAllowed string            `json:"also_allowed,omitempty"`
	FixedValue  string            `json:"fixed_value,omitempty"`
	Options     []string          `json:"options,omitempty"`
	Priority    int               `json:"-"`
}

// IntentResult is the intent-assurance block attached to one function.
type IntentResult struct {
	Gap                 GapStatus               `json:"gap"`
	Vacuous             bool                    `json:"vacuous"`
	Reason              string                  `json:"reason,omitempty"`
	ReasonCode          verification.ReasonCode `json:"reason_code,omitempty"`
	Warning             string                  `json:"warning,omitempty"`
	Questions           []IntentQuestion        `json:"questions,omitempty"`
	HeldBack            int                     `json:"held_back"`
	Answers             AnswerCounts            `json:"answers"`
	QueriesUsed         int                     `json:"queries_used,omitempty"`
	SolverDuration      time.Duration           `json:"solver_duration,omitempty"`
	Contradicted        bool                    `json:"contradicted,omitempty"`
	ContradictionDetail string                  `json:"contradiction_detail,omitempty"`
}

// IntentReport aggregates intent-assurance results across a module check.
type IntentReport struct {
	Results        map[string]*IntentResult `json:"results"`
	TotalQuestions int                      `json:"total_questions"`
	TotalHeldBack  int                      `json:"total_held_back"`
	TotalQueries   int                      `json:"total_queries"`
	SolverDuration time.Duration            `json:"solver_duration,omitempty"`
}

// EvalOutcome is the result of evaluating a function on one concrete input
// to populate code_returns for intent questions.
type EvalOutcome struct {
	ValueText string
	ValueSMT  string
	Violated  bool
	TimedOut  bool
	Err       string
}

// FunctionEvaluator runs funcName on concrete args and returns its runtime value.
// Supplied by the caller (e.g. cmd/ailang), keeping internal/smt decoupled from
// internal/eval and internal/vm.
type FunctionEvaluator func(funcName string, args []WitnessArg) EvalOutcome

// IntentOptions configures intent-assurance analysis.
type IntentOptions struct {
	Verify          VerifyOptions
	RLimit          uint64                                                       // Z3 :rlimit embedded in every SMT script (default IntentDefaultRLimit)
	MaxQueries      int                                                          // Hard cap per function (default and max: 12)
	MaxPerFunction  int                                                          // Max questions per function (default: 3)
	MaxPerCheck     int                                                          // Max questions per check (default: 7)
	IncludeLowValue bool                                                         // Disable default suppression of layout/data-table/<1% float gaps
	Eval            FunctionEvaluator                                            // Optional runtime evaluator for code_returns
	Solver          func(script string, cfg SolverConfig) (*SolverResult, error) // Test hook; nil uses solveChecked
	OnQuery         func(step string, script string)                             // Optional observer called before each solver query
}

func (o IntentOptions) effectiveRLimit() uint64 {
	if o.RLimit == 0 {
		return IntentDefaultRLimit
	}
	return o.RLimit
}

func (o IntentOptions) effectiveMaxQueries() int {
	if o.MaxQueries <= 0 || o.MaxQueries > IntentMaxQueries {
		return IntentMaxQueries
	}
	return o.MaxQueries
}

func (o IntentOptions) effectiveMaxPerFunction() int {
	if o.MaxPerFunction <= 0 {
		return IntentMaxPerFunction
	}
	return o.MaxPerFunction
}

func (o IntentOptions) effectiveMaxPerCheck() int {
	if o.MaxPerCheck <= 0 {
		return IntentMaxPerCheck
	}
	return o.MaxPerCheck
}

// AnalyzeFunctionIntent analyzes a single function's contracts for ambiguity,
// vacuity, fixed-value satisfaction, outside-the-rules inputs, and read-back cases.
func AnalyzeFunctionIntent(coreProg *core.Program, surfaceAST *ast.File, modules map[string]VerifyModule, funcName string, opts IntentOptions) *IntentResult {
	if coreProg == nil || surfaceAST == nil {
		return &IntentResult{Gap: GapNotChecked, Reason: "missing compiled program or surface AST", ReasonCode: verification.VerifierError}
	}
	defer func() { activeRecordNameConflicts = nil }()
	return analyzeFunctionWithEnv(newVerifyEnv(coreProg, surfaceAST, modules, opts.Verify), funcName, opts)
}

// AnalyzeIntent analyzes the requested functions (or all contracted functions in
// sorted order if funcNames is empty), enforces per-function and per-check
// question caps in priority order, and returns a deterministic IntentReport.
func AnalyzeIntent(coreProg *core.Program, surfaceAST *ast.File, modules map[string]VerifyModule, funcNames []string, opts IntentOptions) *IntentReport {
	report := &IntentReport{Results: make(map[string]*IntentResult)}
	if coreProg == nil || surfaceAST == nil {
		return report
	}
	defer func() { activeRecordNameConflicts = nil }()
	env := newVerifyEnv(coreProg, surfaceAST, modules, opts.Verify)

	names := append([]string(nil), funcNames...)
	if len(names) == 0 {
		for name, meta := range coreProg.Meta {
			if meta != nil && len(meta.Contracts) > 0 && meta.VariantOf == "" {
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)

	for _, name := range names {
		res := analyzeFunctionWithEnv(env, name, opts)
		report.Results[name] = res
		report.TotalQueries += res.QueriesUsed
		report.SolverDuration += res.SolverDuration
	}
	applyModuleQuestionCap(report, names, opts.effectiveMaxPerCheck())
	return report
}

func applyModuleQuestionCap(report *IntentReport, sortedNames []string, maxPerCheck int) {
	type indexedQ struct {
		fn, id        string
		idx, priority int
	}
	var all []indexedQ
	for _, fn := range sortedNames {
		if res := report.Results[fn]; res != nil {
			for i, q := range res.Questions {
				all = append(all, indexedQ{fn: fn, idx: i, priority: q.Priority, id: q.ID})
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].priority != all[j].priority {
			return all[i].priority < all[j].priority
		}
		if all[i].fn != all[j].fn {
			return all[i].fn < all[j].fn
		}
		if all[i].id != all[j].id {
			return all[i].id < all[j].id
		}
		return all[i].idx < all[j].idx
	})

	keep := make(map[string]map[int]bool)
	for rank, item := range all {
		if rank < maxPerCheck {
			if keep[item.fn] == nil {
				keep[item.fn] = make(map[int]bool)
			}
			keep[item.fn][item.idx] = true
		}
	}

	for _, fn := range sortedNames {
		res := report.Results[fn]
		if res == nil {
			continue
		}
		if len(res.Questions) > 0 {
			var kept []IntentQuestion
			for i, q := range res.Questions {
				if keep[fn][i] {
					kept = append(kept, q)
				} else {
					res.HeldBack++
				}
			}
			res.Questions = kept
		}
		report.TotalQuestions += len(res.Questions)
		report.TotalHeldBack += res.HeldBack
	}
}

func intentQuestionID(funcName string, kind QuestionKind, inputs map[string]string, fixedValue string) string {
	keys := make([]string, 0, len(inputs))
	for k := range inputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(funcName)
	b.WriteByte(0)
	b.WriteString(string(kind))
	b.WriteByte(0)
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(inputs[k])
		b.WriteByte(0)
	}
	b.WriteString(fixedValue)
	sum := sha256.Sum256([]byte(b.String()))
	return "q_" + hex.EncodeToString(sum[:])[:4]
}

func questionOptions(kind QuestionKind, codeReturns, alsoAllowed string) []string {
	switch kind {
	case QuestionKindFixedValue, QuestionKindTwoAnswers:
		var opts []string
		if codeReturns != "" {
			opts = append(opts, codeReturns)
		}
		if alsoAllowed != "" && alsoAllowed != codeReturns {
			opts = append(opts, alsoAllowed)
		}
		return append(opts, "something else", "either is fine", "don't know")
	case QuestionKindReadBack:
		if codeReturns != "" {
			return []string{codeReturns, "something else", "don't know"}
		}
		return []string{"looks right", "something else", "don't know"}
	case QuestionKindOutsideRules:
		return []string{"reject input (keep precondition)", "allow input (widen precondition)", "don't know"}
	default:
		return nil
	}
}

func questionPriority(kind QuestionKind, resultSort string, isSimpleVariant bool) int {
	switch kind {
	case QuestionKindFixedValue:
		return 10
	case QuestionKindTwoAnswers:
		if resultSort == "Int" || resultSort == "Real" || resultSort == "Bool" || resultSort == bv64Sort || isSimpleVariant {
			return 20
		}
		return 25
	case QuestionKindOutsideRules:
		return 30
	case QuestionKindReadBack:
		return 40
	default:
		return 50
	}
}

func isLowValueQuestion(q IntentQuestion, resultSort string, paramCount int) bool {
	if q.Kind != QuestionKindTwoAnswers {
		return false
	}
	if paramCount == 0 && (resultSort == "String" || strings.HasPrefix(resultSort, "(Seq ")) {
		return true
	}
	if q.CodeReturns == "" || q.AlsoAllowed == "" {
		return false
	}
	if resultSort == "Real" && decimalsCloseWithin1Pct(q.CodeReturns, q.AlsoAllowed) {
		return true
	}
	return resultSort == "String" && isTextLayoutOnly(q.CodeReturns, q.AlsoAllowed)
}

func decimalsCloseWithin1Pct(a, b string) bool {
	fa, errA := strconv.ParseFloat(strings.TrimSpace(a), 64)
	fb, errB := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if errA != nil || errB != nil || math.IsNaN(fa) || math.IsNaN(fb) || math.IsInf(fa, 0) || math.IsInf(fb, 0) {
		return false
	}
	denom := math.Max(math.Abs(fa), math.Abs(fb))
	if denom < 1e-12 {
		return math.Abs(fa-fb) < 1e-12
	}
	return math.Abs(fa-fb)/denom < 0.01
}

func isTextLayoutOnly(a, b string) bool {
	ua, errA := strconv.Unquote(a)
	if errA != nil {
		ua = a
	}
	ub, errB := strconv.Unquote(b)
	if errB != nil {
		ub = b
	}
	return ua == ub || strings.Join(strings.Fields(ua), " ") == strings.Join(strings.Fields(ub), " ")
}

func rankAndCapFunctionQuestions(res *IntentResult, candidates []IntentQuestion, resultSort string, paramCount int, opts IntentOptions) {
	var filtered []IntentQuestion
	for _, q := range candidates {
		if !opts.IncludeLowValue && isLowValueQuestion(q, resultSort, paramCount) {
			res.HeldBack++
			continue
		}
		filtered = append(filtered, q)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Priority != filtered[j].Priority {
			return filtered[i].Priority < filtered[j].Priority
		}
		return filtered[i].ID < filtered[j].ID
	})
	limit := opts.effectiveMaxPerFunction()
	if len(filtered) > limit {
		res.HeldBack += len(filtered) - limit
		filtered = filtered[:limit]
	}
	res.Questions = filtered
}

const wallClockWarning = "wall-clock limit reached; result may differ on another run"

func formatUndecidedReason(sr *SolverResult, rlimit uint64) (reason, warning string) {
	if sr != nil && sr.ReasonCode == verification.SolverTimeout {
		return "wall_clock", wallClockWarning
	}
	if rlimit > 0 {
		return "rlimit", ""
	}
	if sr != nil && sr.Error != "" {
		return fmt.Sprintf("solver_unknown: %s", sr.Error), ""
	}
	return "solver_unknown", ""
}

package smt

// intent_queries.go — bounded SMT-LIB query construction and execution for
// M-INTENT-ASSURANCE (S3). Builds contract-only queries (no body), embeds
// deterministic :rlimit in every script, and enforces a hard cap of at most 12
// solver queries per function.

import (
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/verification"
)

const (
	intentR1Sym = "$intent_r1"
	intentR2Sym = "$intent_r2"
)

type contractSpec struct {
	funcName        string
	params          []FunctionParam
	paramSorts      map[string]string
	intEncoding     intEncodingMode
	resultSort      string
	isSimpleVariant bool
	declPreamble    []string
	requiresExprs   []*SExpr
	ensuresExpr     *SExpr
	rawDeclScript   string
}

type queryBudget struct {
	limit    int
	used     int
	rlimit   uint64
	cfg      SolverConfig
	solverFn func(string, SolverConfig) (*SolverResult, error)
	onQuery  func(step, script string)
	duration time.Duration
}

func newQueryBudget(opts IntentOptions) *queryBudget {
	timeout := opts.Verify.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	perQuery := min(timeout, 2*time.Second)
	fn := opts.Solver
	if fn == nil {
		fn = solveChecked
	}
	return &queryBudget{
		limit:    opts.effectiveMaxQueries(),
		rlimit:   opts.effectiveRLimit(),
		cfg:      SolverConfig{Timeout: perQuery},
		solverFn: fn,
		onQuery:  opts.OnQuery,
	}
}

func (b *queryBudget) remaining() int {
	if b.used >= b.limit {
		return 0
	}
	return b.limit - b.used
}

func (b *queryBudget) run(step string, lines []string) (*SolverResult, error) {
	if b.used >= b.limit {
		return nil, fmt.Errorf("intent query budget exhausted (%d)", b.limit)
	}
	var out []string
	if b.rlimit > 0 {
		out = append(out, fmt.Sprintf("(set-option :rlimit %d)", b.rlimit), "(set-option :print-success false)")
	}
	script := strings.Join(append(out, lines...), "\n") + "\n"
	b.used++
	if b.onQuery != nil {
		b.onQuery(step, script)
	}
	sr, err := b.solverFn(script, b.cfg)
	if sr != nil {
		b.duration += sr.Duration
	}
	return sr, err
}

func analyzeFunctionWithEnv(env *verifyEnv, funcName string, opts IntentOptions) *IntentResult {
	meta := env.prog.Meta[funcName]
	if meta == nil {
		return &IntentResult{Gap: GapNotChecked, Reason: fmt.Sprintf("function %s metadata not found", funcName), ReasonCode: verification.MissingBody}
	}
	if !hasObligation(meta) {
		return &IntentResult{Gap: GapNotChecked, Reason: "no ensures clause (nothing to check)", ReasonCode: verification.MissingPostcondition}
	}
	ef, skip := env.encode(funcName, meta, false)
	if skip != nil {
		return &IntentResult{Gap: GapNotChecked, Reason: skip.Reason, ReasonCode: skip.ReasonCode}
	}
	numRequires := 0
	for _, c := range meta.Contracts {
		if c != nil && c.Kind == core.RequiresKind && c.Expr != nil {
			numRequires++
		}
	}
	spec, err := extractContractSpec(funcName, ef.enc, ef.params, numRequires)
	if err != nil {
		return &IntentResult{Gap: GapNotChecked, Reason: fmt.Sprintf("could not extract contract-only specification: %v", err), ReasonCode: verification.UnsupportedEncoding}
	}

	budget := newQueryBudget(opts)
	res := &IntentResult{Gap: GapNotChecked}
	defer func() {
		res.QueriesUsed = budget.used
		res.SolverDuration = budget.duration
	}()

	// Step 1: Covers nothing (requires alone) — at most 1 query.
	if len(spec.requiresExprs) > 0 {
		vacSR, vacErr := runVacuousCheck(spec, budget)
		if vacErr != nil || vacSR == nil {
			res.Gap = GapUndecided
			res.Reason = fmt.Sprintf("solver error checking requires: %v", vacErr)
			return res
		}
		switch vacSR.Status {
		case StatusVerified:
			res.Vacuous = true
			res.Gap = GapNotChecked
			res.Reason = "proof covers no inputs under the solver's model (vacuous)"
			return res
		case StatusCounterexample:
		default:
			res.Gap = GapUndecided
			res.Reason, res.Warning = formatUndecidedReason(vacSR, budget.rlimit)
			return res
		}
	}

	// Step 2: Gap check — R ∧ E(r1) ∧ E(r2) ∧ (distinct r1 r2), at most 1 query.
	gapSR, gapErr := runGapCheck(spec, budget, nil)
	if gapErr != nil || gapSR == nil {
		res.Gap = GapUndecided
		res.Reason = fmt.Sprintf("solver error checking contract gap: %v", gapErr)
		return res
	}

	var candidates []IntentQuestion
	switch gapSR.Status {
	case StatusVerified:
		res.Gap = GapNoneFound
		if oq, ok := runOutsideRulesCheck(spec, budget); ok {
			candidates = append(candidates, oq)
		}
		rb, timedOut, contradicted, detail := runReadBackChecks(spec, budget, opts.Eval)
		if contradicted {
			res.Contradicted, res.ContradictionDetail = true, detail
			return res
		}
		if timedOut {
			res.Gap, res.Reason = GapUndecided, "runtime_timeout"
			return res
		}
		candidates = append(candidates, rb...)

	case StatusCounterexample:
		res.Gap = GapOpen
		fixedVal := runFixedValueChecks(spec, budget)          // Step 3: <= 3 queries
		bestModel := refineGapModel(spec, budget, gapSR.Model) // Step 4: <= 4 queries
		q, timedOut, contradicted, detail, ok := buildGapQuestion(spec, bestModel, fixedVal, opts.Eval)
		if contradicted {
			res.Contradicted, res.ContradictionDetail = true, detail
			return res
		}
		if timedOut {
			res.Gap, res.Reason = GapUndecided, "runtime_timeout"
			return res
		}
		if ok {
			candidates = append(candidates, q)
		}
		if oq, ok := runOutsideRulesCheck(spec, budget); ok { // Step 5: <= 1 query
			candidates = append(candidates, oq)
		}

	default:
		res.Gap = GapUndecided
		res.Reason, res.Warning = formatUndecidedReason(gapSR, budget.rlimit)
		return res
	}

	rankAndCapFunctionQuestions(res, candidates, spec.resultSort, len(spec.params), opts)
	return res
}

// extractContractSpec parses EncodeResult.SMTLib into body-free contract pieces.
// EncodeFunction emits all declarations (including define-const result) first,
// then exactly numRequires requires assertions, then one negated ensures
// assertion `(assert (not E))`, then optional callFacts assertions.
func extractContractSpec(funcName string, enc *EncodeResult, params []FunctionParam, numRequires int) (*contractSpec, error) {
	if enc == nil || enc.SMTLib == "" {
		return nil, fmt.Errorf("empty SMT-LIB encoding")
	}
	exprs, err := ParseSExprs(enc.SMTLib)
	if err != nil {
		return nil, fmt.Errorf("parsing SMT-LIB: %w", err)
	}
	spec := &contractSpec{
		funcName:    funcName,
		params:      params,
		paramSorts:  make(map[string]string, len(params)),
		intEncoding: enc.intEncoding,
	}
	for _, e := range exprs {
		head := e.Head()
		if head == "check-sat" {
			break
		}
		if head == "get-model" || head == "get-value" || head == "push" || head == "pop" {
			continue
		}
		if head == "define-const" && len(e.List) == 4 && e.List[1].Atom == "result" {
			spec.resultSort = e.List[2].String()
			continue
		}
		if head == "declare-const" && len(e.List) == 3 {
			if strings.HasPrefix(e.List[1].Atom, ParamRenamePrefix) {
				spec.paramSorts[strings.TrimPrefix(e.List[1].Atom, ParamRenamePrefix)] = e.List[2].String()
			}
			spec.declPreamble = append(spec.declPreamble, e.String())
			continue
		}
		if head == "assert" && len(e.List) == 2 {
			if len(spec.requiresExprs) < numRequires {
				spec.requiresExprs = append(spec.requiresExprs, e.List[1])
				continue
			}
			if spec.ensuresExpr == nil && e.List[1].Head() == "not" && len(e.List[1].List) == 2 {
				spec.ensuresExpr = e.List[1].List[1]
				continue
			}
			if sexpContainsSymbol(e.List[1], "result") || sexpContainsPrefix(e.List[1], "$req_ok_") {
				continue
			}
			spec.declPreamble = append(spec.declPreamble, e.String())
			continue
		}
		if sexpContainsSymbol(e, "result") {
			return nil, fmt.Errorf("unexpected result reference in declaration")
		}
		spec.declPreamble = append(spec.declPreamble, e.String())
	}
	if spec.resultSort == "" {
		return nil, fmt.Errorf("missing result sort declaration")
	}
	if spec.ensuresExpr == nil {
		return nil, fmt.Errorf("missing negated ensures assertion")
	}
	spec.rawDeclScript = strings.Join(spec.declPreamble, "\n")
	spec.isSimpleVariant = isSimpleVariantSort(spec.resultSort, spec.rawDeclScript)
	return spec, nil
}

func (s *contractSpec) int64Bounds() []string {
	if s.intEncoding == encodeBV64 {
		return nil
	}
	var bounds []string
	for _, p := range s.params {
		if s.paramSorts[p.Name] == "Int" {
			bounds = append(bounds, Assert(in64(ParamRenamePrefix+p.Name)))
		}
	}
	return bounds
}

func (s *contractSpec) requiresAssertions() []string {
	out := make([]string, len(s.requiresExprs))
	for i, req := range s.requiresExprs {
		out[i] = Assert(req.String())
	}
	return out
}

func runVacuousCheck(s *contractSpec, b *queryBudget) (*SolverResult, error) {
	lines := append([]string(nil), s.declPreamble...)
	lines = append(lines, s.int64Bounds()...)
	lines = append(lines, s.requiresAssertions()...)
	lines = append(lines, CheckSat())
	return b.run("vacuous", lines)
}

func runGapCheck(s *contractSpec, b *queryBudget, extraAsserts []string) (*SolverResult, error) {
	e1 := substSExpr(s.ensuresExpr, "result", intentR1Sym).String()
	e2 := substSExpr(s.ensuresExpr, "result", intentR2Sym).String()
	lines := append([]string(nil), s.declPreamble...)
	lines = append(lines, DeclareConst(intentR1Sym, s.resultSort), DeclareConst(intentR2Sym, s.resultSort))
	lines = append(lines, s.int64Bounds()...)
	lines = append(lines, s.requiresAssertions()...)
	lines = append(lines, Assert(e1), Assert(e2), Assert(fmt.Sprintf("(distinct %s %s)", intentR1Sym, intentR2Sym)))
	lines = append(lines, extraAsserts...)
	lines = append(lines, CheckSat(), GetModel())
	return b.run("gap", lines)
}

type fixedCandidate struct{ smtLit, display string }

func fixedCandidatesForSort(sortName string) []fixedCandidate {
	switch sortName {
	case "Int":
		return []fixedCandidate{{"0", "0"}, {"1", "1"}, {"(- 1)", "-1"}}
	case bv64Sort:
		return []fixedCandidate{{"#x0000000000000000", "0"}, {"#x0000000000000001", "1"}, {"#xffffffffffffffff", "-1"}}
	case "Real":
		return []fixedCandidate{{"0.0", "0.0"}, {"1.0", "1.0"}}
	case "Bool":
		return []fixedCandidate{{"true", "true"}, {"false", "false"}}
	case "String":
		return []fixedCandidate{{`""`, `""`}}
	default:
		return nil
	}
}

func runFixedValueChecks(s *contractSpec, b *queryBudget) string {
	cands := fixedCandidatesForSort(s.resultSort)
	if len(cands) > 3 {
		cands = cands[:3]
	}
	for _, c := range cands {
		if b.remaining() == 0 {
			break
		}
		lines := append([]string(nil), s.declPreamble...)
		lines = append(lines, s.int64Bounds()...)
		lines = append(lines, s.requiresAssertions()...)
		lines = append(lines, AssertNot(substSExpr(s.ensuresExpr, "result", c.smtLit).String()), CheckSat())
		if sr, err := b.run("fixed_value", lines); err == nil && sr != nil && sr.Status == StatusVerified {
			return c.display
		}
	}
	return ""
}

func runOutsideRulesCheck(s *contractSpec, b *queryBudget) (IntentQuestion, bool) {
	if len(s.requiresExprs) == 0 || b.remaining() == 0 {
		return IntentQuestion{}, false
	}
	reqParts := make([]string, len(s.requiresExprs))
	for i, r := range s.requiresExprs {
		reqParts[i] = r.String()
	}
	negReq := AssertNot(reqParts[0])
	if len(reqParts) > 1 {
		negReq = AssertNot(fmt.Sprintf("(and %s)", strings.Join(reqParts, " ")))
	}
	lines := append([]string(nil), s.declPreamble...)
	lines = append(lines, s.int64Bounds()...)
	lines = append(lines, negReq, CheckSat(), GetModel())
	sr, err := b.run("outside_rules", lines)
	if err != nil || sr == nil || sr.Status != StatusCounterexample {
		return IntentQuestion{}, false
	}
	inputs, args := extractModelInputs(s, sr.Model)
	if len(s.params) > 0 && len(inputs) == 0 {
		return IntentQuestion{}, false
	}
	return IntentQuestion{
		ID:        intentQuestionID(s.funcName, QuestionKindOutsideRules, inputs, ""),
		Kind:      QuestionKindOutsideRules,
		Inputs:    inputs,
		InputArgs: args,
		Options:   questionOptions(QuestionKindOutsideRules, "", ""),
		Priority:  questionPriority(QuestionKindOutsideRules, s.resultSort, s.isSimpleVariant),
	}, true
}

func runReadBackChecks(s *contractSpec, b *queryBudget, evalFn FunctionEvaluator) (questions []IntentQuestion, timedOut, contradicted bool, detail string) {
	var blocking []string
	for i := 0; i < 2 && b.remaining() > 0; i++ {
		lines := append([]string(nil), s.declPreamble...)
		lines = append(lines, s.int64Bounds()...)
		lines = append(lines, s.requiresAssertions()...)
		if i == 0 || len(questions) > 0 {
			lines = append(lines, smallParamAsserts(s, false)...)
		}
		lines = append(lines, blocking...)
		lines = append(lines, CheckSat(), GetModel())
		sr, err := b.run("read_back", lines)
		if err != nil || sr == nil {
			break
		}
		if sr.Status == StatusVerified && i == 0 && len(s.params) > 0 {
			continue
		}
		if sr.Status != StatusCounterexample {
			break
		}
		inputs, args := extractModelInputs(s, sr.Model)
		if len(s.params) > 0 && len(inputs) == 0 {
			break
		}
		codeReturns := ""
		if evalFn != nil {
			if len(args) != len(s.params) {
				break
			}
			out := evalFn(s.funcName, args)
			if out.Violated {
				return nil, false, true, out.Err
			}
			if out.TimedOut {
				return nil, true, false, ""
			}
			if out.Err != "" {
				continue
			}
			codeReturns = out.ValueText
		}
		questions = append(questions, IntentQuestion{
			ID:          intentQuestionID(s.funcName, QuestionKindReadBack, inputs, ""),
			Kind:        QuestionKindReadBack,
			Inputs:      inputs,
			InputArgs:   args,
			CodeReturns: codeReturns,
			Options:     questionOptions(QuestionKindReadBack, codeReturns, ""),
			Priority:    questionPriority(QuestionKindReadBack, s.resultSort, s.isSimpleVariant),
		})
		if len(s.params) == 0 {
			break
		}
		if blk := modelBlockingClause(s.params, sr.Model); blk != "" {
			blocking = append(blocking, blk)
		} else {
			break
		}
	}
	return questions, false, false, ""
}

func buildGapQuestion(s *contractSpec, model []ModelBinding, fixedVal string, evalFn FunctionEvaluator) (q IntentQuestion, timedOut, contradicted bool, detail string, ok bool) {
	inputs, args := extractModelInputs(s, model)
	if len(s.params) > 0 && len(inputs) == 0 {
		return IntentQuestion{}, false, false, "", false
	}
	r1Text := formatNamedBinding(model, intentR1Sym, s.resultSort, s.rawDeclScript)
	r2Text := formatNamedBinding(model, intentR2Sym, s.resultSort, s.rawDeclScript)
	codeReturns := ""
	alsoAllowed := r2Text
	if alsoAllowed == "" {
		alsoAllowed = r1Text
	}
	if evalFn != nil {
		if len(args) != len(s.params) {
			return IntentQuestion{}, false, false, "", false
		}
		out := evalFn(s.funcName, args)
		if out.Violated {
			return IntentQuestion{}, false, true, out.Err, false
		}
		if out.TimedOut {
			return IntentQuestion{}, true, false, "", false
		}
		if out.Err != "" {
			return IntentQuestion{}, false, false, "", false
		}
		codeReturns = out.ValueText
		alsoAllowed = chooseDistinctAlternative(codeReturns, fixedVal, r1Text, r2Text, s.resultSort)
	} else if fixedVal != "" {
		alsoAllowed = fixedVal
	}
	kind := QuestionKindTwoAnswers
	if fixedVal != "" {
		kind = QuestionKindFixedValue
	}
	return IntentQuestion{
		ID:          intentQuestionID(s.funcName, kind, inputs, fixedVal),
		Kind:        kind,
		Inputs:      inputs,
		InputArgs:   args,
		CodeReturns: codeReturns,
		AlsoAllowed: alsoAllowed,
		FixedValue:  fixedVal,
		Options:     questionOptions(kind, codeReturns, alsoAllowed),
		Priority:    questionPriority(kind, s.resultSort, s.isSimpleVariant),
	}, false, false, "", true
}

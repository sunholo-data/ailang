package smt

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// Root clauses are evaluated in order. A check for one clause can use only
// earlier clauses and, for an ensures, the path through the function body.
type contractShiftChecks struct {
	prior   []string
	queries [][]string
}

var rootShiftObligationsOn bool

func (checks *contractShiftChecks) encode(pred core.CoreExpr) (string, error) {
	encode := func() (string, error) { return EncodeExpr(pred) }
	if currentIntEncoding() != encodeBV64 {
		return withoutObligations(encode)
	}

	value, ordinaryFacts, err := captureCallFacts(func() (string, error) {
		return withoutObligations(encode)
	})
	if err != nil {
		return "", err
	}
	addCallFact(ordinaryFacts)

	// Reuse the path-scoped fact encoder with only direct shift obligations
	// enabled. The ordinary facts above retain no obligation markers.
	_, facts, err := captureCallFacts(func() (string, error) {
		return withoutObligations(func() (string, error) {
			rootShiftObligationsOn = true
			return encode()
		})
	})
	if err != nil {
		return "", err
	}
	callees := obligationCallees([]string{facts})
	if slices.Contains(callees, obligationShift) {
		query := append(slices.Clone(checks.prior), obligationAssertions([]string{facts}, callees, obligationShift)...)
		checks.queries = append(checks.queries, query)
	}
	checks.prior = append(checks.prior, Assert(value))
	if ordinaryFacts != "true" {
		checks.prior = append(checks.prior, Assert(ordinaryFacts))
	}
	return value, nil
}

func (checks *contractShiftChecks) afterBody(facts []string) {
	if currentIntEncoding() != encodeBV64 {
		return
	}
	callees := obligationCallees(facts)
	for _, f := range facts {
		checks.prior = append(checks.prior, Assert(bindPostconditionAssumptions(f, callees)))
	}
}

func (checks *contractShiftChecks) build(preamble []string, result *EncodeResult) []CallObligation {
	var obligations []CallObligation
	for _, query := range checks.queries {
		script := append(slices.Clone(preamble), query...)
		script = append(script, "", CheckSat(), GetModel(), GetResultValue())
		obligations = append(obligations, CallObligation{
			Callee: obligationShift,
			SMTLib: strings.Join(script, "\n"),
			// Earlier predicates and the result declaration can depend on
			// uninterpreted functions too. Keep such models conservative.
			DependsOnUninterpreted: len(result.Uninterpreted) > 0,
		})
	}
	return obligations
}

func addBV64ShiftObligation(amount string) {
	condition := fmt.Sprintf("(bvsge %s %s)", amount, bv64Literal(0))
	if rootShiftObligationsOn {
		addCallFact(fmt.Sprintf("(=> %s %s)", reqOkSymbol(obligationShift), condition))
		return
	}
	addObligation(obligationShift, condition)
}

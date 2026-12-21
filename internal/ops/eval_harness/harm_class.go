package eval_harness

import (
	"fmt"
	"os"
	"sync"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// Harm class on banked rows (M-COUNTING-HOUSE-DISCIPLINE W4). The policy
// module decides the class; this file only reads the facts a row shows.
//
// What a single row shows today is whether it passed. The other classes need
// facts a row does not carry when it is banked: a spend outside the row's
// lane, project or cap (H1) is a billing fact; a revert or red dev (H2) and a
// wrong external effect (H3) happen after the run. So an eval row banks none
// or H0. The classifier already takes all four facts, so a row field that
// carries one (say a billed-project mismatch) needs one line here.

// HarmFactsOf returns the harm facts a banked row shows.
func HarmFactsOf(m *RunMetrics) policy.HarmFacts {
	return policy.HarmFacts{Success: m.Passed()}
}

// ClassifyHarm returns the row's harm class from the policy module.
func ClassifyHarm(m *RunMetrics) (string, error) {
	p, err := policy.Shared()
	if err != nil {
		return "", err
	}
	return p.ClassifyHarm(HarmFactsOf(m))
}

var harmWarnOnce sync.Once

// applyHarmClass sets HarmClass when the caller did not. A policy that cannot
// load leaves the field ABSENT (unclassified), which every reader already
// treats as unmeasured, and says so once: banking the measurement matters more
// than its harm label, and absent is the honest value.
func (m *RunMetrics) applyHarmClass() {
	if m.HarmClass != "" {
		return
	}
	h, err := ClassifyHarm(m)
	if err != nil {
		harmWarnOnce.Do(func() {
			fmt.Fprintf(os.Stderr, "WARNING: harm_class not banked (rows stay unclassified): %v\n", err)
		})
		return
	}
	m.HarmClass = h
}

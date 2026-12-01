package smt_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/smt"
)

// TestInductionVerdicts: structural induction proves the ok* contracts for
// every input, never verifies a false contract (bad*) or a shape that does
// not decrease (near*), and the countdown experiment changes only cd* rows.
// Replay is off, so every false contract reaches the inductive query as an
// inconclusive bounded result: the soundness control is the induction itself.
func TestInductionVerdicts(t *testing.T) {
	path := filepath.Join("testdata", "recursion", "induction.ail")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	proved := map[string]map[string]string{ // function -> Induction label, per mode
		smt.InductionOff: {},
		smt.InductionModeStructural: {
			"okLen": "structural on xs", "okSumPos": "structural on xs", "okTake": "structural on hs",
			"okReq": "structural on xs", "okPairs": "structural on xs",
		},
		smt.InductionModeStructCountdown: {
			"okLen": "structural on xs", "okSumPos": "structural on xs", "okTake": "structural on hs",
			"okReq": "structural on xs", "okPairs": "structural on xs", "cdSumTo": "countdown on n",
			"cdBits": "countdown on n",
		},
	}
	for mode, want := range proved {
		t.Run(mode, func(t *testing.T) {
			report, _ := verifySourceWith(t, path, string(src), smt.VerifyOptions{RecursiveDepth: 2, Induction: mode})
			seen := 0
			for _, r := range report.Results {
				label, ok := want[r.Function]
				switch {
				case ok && (r.Status != "verified" || r.Induction != label):
					t.Errorf("%s: %s %q (%s), want verified %q", r.Function, r.Status, r.Induction, r.Reason, label)
				case !ok && r.Status == "verified":
					t.Errorf("%s: verified (induction %q), want not verified", r.Function, r.Induction)
				case !ok && r.Induction != "":
					t.Errorf("%s: induction %q on a %s result", r.Function, r.Induction, r.Status)
				}
				if ok {
					seen++
				}
			}
			if seen != len(want) {
				t.Errorf("saw %d of %d expected proofs", seen, len(want))
			}
		})
	}
}

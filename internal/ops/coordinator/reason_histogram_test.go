package coordinator

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

var updateHistogramGolden = flag.Bool("update-histogram-golden", false, "rewrite testdata/weekly_histogram.golden.md")

var histT0 = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) // a Monday

// histTask makes a task created daysAgo before histT0 whose ledger carries the
// given intent reason codes.
func histTask(id string, daysAgo int, cost float64, reasons ...string) taskLedger {
	t := &TaskRecord{ID: id, Status: TaskStatusCompleted, Cost: cost, CreatedAt: histT0.Add(-time.Duration(daysAgo)*24*time.Hour - time.Hour)}
	l := FinalizationLedger{}
	for i, r := range reasons {
		l[fmt.Sprintf("%swi:%s-%d", intentLedgerPrefix, id, i)] = FinalizationEntry{State: FinalizationDone, Kind: KindMergePR, Reason: r}
	}
	return taskLedger{Task: t, Ledger: l}
}

func histFixture() []taskLedger {
	var tls []taskLedger
	// Three weeks running: outcome_unknown (tracked by nothing) and cap_reached (tracked by W6).
	for w := 0; w < 3; w++ {
		tls = append(tls, histTask(fmt.Sprintf("unk-%d", w), 1+7*w, 0.5, "outcome_unknown", "outcome_unknown"))
		esc := histTask(fmt.Sprintf("cap-%d", w), 2+7*w, 1.0)
		esc.Ledger[escalationLedgerKey] = FinalizationEntry{State: FinalizationDone, Reason: ReasonCapReached, Rule: "step_exhausted"}
		tls = append(tls, esc)
	}
	// This week only: a landed-branch refusal, an H2 that misspent, a transport failure.
	landed := histTask("landed", 3, 2.0, "ineligible_already_landed")
	landed.Ledger[harmLedgerKey] = FinalizationEntry{Outcome: policy.HarmH2, MisspentUSD: 0.25}
	tls = append(tls, landed)
	failed := histTask("failed", 4, 0.1)
	failed.Task.Status, failed.Task.Error = TaskStatusFailed, "executor failed: provider returned status 503"
	tls = append(tls, failed)
	// Ten more distinct single-occurrence codes, so the top 10 cuts.
	for i, code := range []string{"tier_off", "intent_malformed", "ineligible_head_moved", "ineligible_not_ahead", "ineligible_artifact_patterns",
		"ineligible_inbox_unknown", "ineligible_child_credential", "cap_exceeded", "await_missing_deadline", "await_deadline_exceeded"} {
		tls = append(tls, histTask(fmt.Sprintf("one-%d", i), 5, 0, code))
	}
	return tls
}

// TST-CHD-11: a fixtured week builds the top 10 with owner lanes, and a code in
// the top 10 three weeks running with nothing tracking it is flagged.
func TestReasonHistogramTopTenLanesAndStuck(t *testing.T) {
	h, err := reasonHistogramFrom(ladderPolicy(t), histFixture(), histT0)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Top) != histogramTop {
		t.Fatalf("top has %d rows, want %d", len(h.Top), histogramTop)
	}
	by := map[string]ReasonCount{}
	for _, r := range h.Top {
		by[r.Code] = r
	}
	if h.Top[0].Code != "outcome_unknown" || h.Top[0].Count != 2 || h.Top[0].Tasks != 1 {
		t.Fatalf("first row %+v, want outcome_unknown ×2 on one task", h.Top[0])
	}
	if r := by["outcome_unknown"]; !r.Stuck || r.Lane != "fleet" || r.Queue != policy.QueueSystem {
		t.Fatalf("outcome_unknown: %+v, want stuck, fleet, system", r)
	}
	if r := by["cap_reached"]; r.Stuck || r.Lane != "motoko_extension" || r.TrackedBy == "" {
		t.Fatalf("cap_reached: %+v, want tracked (not stuck), motoko_extension", r)
	}
	if r := by["ineligible_already_landed"]; r.Stuck || r.Queue != policy.QueueHardNo || r.H2 != 1 || r.CostUSD+r.MisspentUSD != 2.25 {
		t.Fatalf("ineligible_already_landed: %+v", r)
	}
	if r := by["error:transport"]; r.Lane != "fleet" || r.Queue != "" {
		t.Fatalf("error:transport: %+v", r)
	}
	// One week of codes is not stuck however high it ranks.
	if h2, _ := reasonHistogramFrom(ladderPolicy(t), histFixture()[:2], histT0); len(h2.Top) == 0 || h2.Top[0].Stuck {
		t.Fatalf("a code present one week was flagged: %+v", h2.Top)
	}

	got := WeeklyReportMessage(nil, false, h, histT0).Payload
	path := filepath.Join("testdata", "weekly_histogram.golden.md")
	if *updateHistogramGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-histogram-golden)", err)
	}
	if got != string(want) {
		t.Fatalf("weekly post differs from %s:\n%s", path, got)
	}
}

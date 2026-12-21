package coordinator

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// The weekly histogram (M-COUNTING-HOUSE-DISCIPLINE W7, M11): the ten reason
// codes the fleet hit most in the week, each with the queue it routes to, its
// owner lane, what it cost (harm-weighted), and the doc or issue working it
// down. A code in the top 10 three weeks running with nothing tracking it is
// flagged: that is the "real feedback sat unread for weeks" loop, closed.
//
// Where the codes come from, per task in the window:
//   - every write-intent record with a reason code (refusals, outcome_unknown,
//     await_deadline_exceeded): the exception queue, as the ledger holds it;
//   - an escalation: cap_reached;
//   - a failed task: error:<transport|model> (ClassifyFailure), the
//     coordinator's side of error_category. Eval rows' error_category lives
//     with the eval results, not in the coordinator's store.
//
// The three weeks are recomputed from the tasks each time, so the flag needs
// no state of its own.

const (
	histogramTop   = 10
	histogramWeeks = 3
	histogramWeek  = 7 * 24 * time.Hour
)

// ReasonCount is one code's row.
type ReasonCount struct {
	Code        string  `json:"code"`
	Count       int     `json:"count"`
	Tasks       int     `json:"tasks"`
	Queue       string  `json:"queue,omitempty"` // "" for error:* (not a routed reason code)
	Lane        string  `json:"lane,omitempty"`  // "" = unrouted
	TrackedBy   string  `json:"tracked_by,omitempty"`
	CostUSD     float64 `json:"cost_usd"`
	MisspentUSD float64 `json:"misspent_usd,omitempty"`
	H2          int     `json:"h2,omitempty"`
	H3          int     `json:"h3,omitempty"`
	// Stuck: in the top 10 for each of the last three weeks, tracked by nothing.
	Stuck bool `json:"stuck,omitempty"`
}

// ReasonHistogram is the week's top codes.
type ReasonHistogram struct {
	Since           time.Time     `json:"since"`
	Until           time.Time     `json:"until"`
	Top             []ReasonCount `json:"top"`
	H2AttendedHours int           `json:"h2_attended_hours"`
}

// taskLedger is one task with its ledger, the unit the histogram reads.
type taskLedger struct {
	Task   *TaskRecord
	Ledger FinalizationLedger
}

// taskReasonCodes are the codes one task contributes, one per occurrence.
func taskReasonCodes(t *TaskRecord, l FinalizationLedger) []string {
	var codes []string
	for key, e := range l {
		if strings.HasPrefix(key, intentLedgerPrefix) && e.Reason != "" {
			codes = append(codes, e.Reason)
		}
	}
	if l.Escalation() != nil {
		codes = append(codes, ReasonCapReached)
	}
	if t.Status == TaskStatusFailed {
		codes = append(codes, "error:"+string(ClassifyFailure(t.Error)))
	}
	sort.Strings(codes)
	return codes
}

func inWeek(t *TaskRecord, end time.Time) bool {
	return !t.CreatedAt.Before(end.Add(-histogramWeek)) && t.CreatedAt.Before(end)
}

// weekCounts tallies codes for the week ending at end.
func weekCounts(tasks []taskLedger, end time.Time) map[string]*ReasonCount {
	rows := map[string]*ReasonCount{}
	for _, tl := range tasks {
		if !inWeek(tl.Task, end) {
			continue
		}
		seen := map[string]bool{}
		class, misspent := tl.Ledger.HarmClass()
		for _, code := range taskReasonCodes(tl.Task, tl.Ledger) {
			r := rows[code]
			if r == nil {
				r = &ReasonCount{Code: code}
				rows[code] = r
			}
			r.Count++
			if seen[code] {
				continue
			}
			seen[code] = true // a task's cost and harm count once per code
			r.Tasks++
			r.CostUSD += tl.Task.Cost
			r.MisspentUSD += misspent
			switch class {
			case policy.HarmH2:
				r.H2++
			case policy.HarmH3:
				r.H3++
			}
		}
	}
	return rows
}

func topCodes(rows map[string]*ReasonCount) []*ReasonCount {
	out := make([]*ReasonCount, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	if len(out) > histogramTop {
		out = out[:histogramTop]
	}
	return out
}

// reasonHistogramFrom builds the histogram for the week ending at now.
func reasonHistogramFrom(p *policy.Policy, tasks []taskLedger, now time.Time) (*ReasonHistogram, error) {
	h := &ReasonHistogram{Since: now.Add(-histogramWeek), Until: now}
	hours, err := p.H2AttendedHours()
	if err != nil {
		return nil, err
	}
	h.H2AttendedHours = hours
	// The earlier weeks' top 10, for the stuck flag.
	inTop := map[string]int{}
	for w := 0; w < histogramWeeks; w++ {
		for _, r := range topCodes(weekCounts(tasks, now.Add(-time.Duration(w)*histogramWeek))) {
			inTop[r.Code]++
		}
	}
	for _, r := range topCodes(weekCounts(tasks, now)) {
		if r.Lane, err = p.OwnerLane(r.Code); err != nil {
			return nil, err
		}
		if r.TrackedBy, err = p.TrackedBy(r.Code); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(r.Code, "error:") {
			if r.Queue, err = p.Route(r.Code); err != nil {
				return nil, err
			}
		}
		r.Stuck = inTop[r.Code] == histogramWeeks && r.TrackedBy == ""
		h.Top = append(h.Top, *r)
	}
	return h, nil
}

// BuildReasonHistogram reads the last three weeks of tasks and their ledgers.
func BuildReasonHistogram(ctx context.Context, store Store, now time.Time) (*ReasonHistogram, error) {
	p, err := intentPolicy()
	if err != nil {
		return nil, err
	}
	since := now.Add(-histogramWeeks * histogramWeek)
	tasks, err := store.ListTasks(ctx, &TaskFilter{Since: &since})
	if err != nil {
		return nil, err
	}
	tls := make([]taskLedger, 0, len(tasks))
	for _, t := range tasks {
		l, err := store.GetTaskFinalization(ctx, t.ID)
		if err != nil {
			return nil, fmt.Errorf("ledger of %s: %w", t.ID, err)
		}
		tls = append(tls, taskLedger{Task: t, Ledger: l})
	}
	return reasonHistogramFrom(p, tls, now)
}

// Markdown renders the histogram section of the weekly post.
func (h *ReasonHistogram) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Top reason codes %s – %s\n\n", h.Since.Format("2006-01-02"), h.Until.Format("2006-01-02"))
	if len(h.Top) == 0 {
		b.WriteString("No reason codes this week.\n")
		return b.String()
	}
	b.WriteString("| Code | Count | Tasks | Queue | Owner lane | Harm-weighted cost | Tracked by |\n|---|---|---|---|---|---|---|\n")
	var stuck []string
	for _, r := range h.Top {
		cost := fmt.Sprintf("$%.2f", r.CostUSD+r.MisspentUSD)
		if r.H2 > 0 {
			cost += fmt.Sprintf(" + %dh attended", r.H2*h.H2AttendedHours)
		}
		if r.H3 > 0 {
			cost += fmt.Sprintf(" · H3 ×%d (blocking)", r.H3)
		}
		code := r.Code
		if r.Stuck {
			code += " ⚑"
			stuck = append(stuck, r.Code)
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %s | %s | %s | %s |\n", code, r.Count, r.Tasks, orDash(r.Queue), orUnrouted(r.Lane), cost, orDash(r.TrackedBy))
	}
	if len(stuck) > 0 {
		fmt.Fprintf(&b, "\n⚑ In the top 10 for three weeks running with no design doc or issue on it: %s. Link one (policy `trackedBy`) or open one.\n", strings.Join(stuck, ", "))
	}
	return b.String()
}

func orUnrouted(s string) string {
	if s == "" {
		return "unrouted"
	}
	return s
}

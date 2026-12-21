package coordinator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// The weekly shadow report (M-AILANG-LANE-EXECUTOR-SHADOW M7) goes to the
// `user` inbox from the cloud coordinator itself: Mondays from 09:00 UTC, once
// per ISO week. "Once" is enforced by the message ID, not by memory — the
// coordinator scales to zero, and PutMessageIfAbsent is atomic.

// shadowReportCheckEvery throttles the check; the post itself is idempotent.
const shadowReportCheckEvery = time.Hour

// ShadowReportMessageID is the inbox message ID for the week containing t.
func ShadowReportMessageID(t time.Time) string {
	y, w := t.UTC().ISOWeek()
	return fmt.Sprintf("shadow-report-%d-W%02d", y, w)
}

// ShadowReportMessage builds the weekly inbox message for the 7 days to now.
func ShadowReportMessage(cs []*ShadowComparison, now time.Time) *messaging.InboxMessage {
	r := BuildShadowReport(cs, now.Add(-7*24*time.Hour), now)
	y, w := now.UTC().ISOWeek()
	return &messaging.InboxMessage{
		ID:          ShadowReportMessageID(now),
		FromAgent:   "coordinator",
		ToInbox:     "user",
		MessageType: "notification", // the store's closed set (SQLite CHECK); Firestore would take anything
		Title:       fmt.Sprintf("Shadow report %d-W%02d: %d comparisons, %d disagreements", y, w, r.Comparisons, len(r.Disagreements)),
		Payload:     r.Markdown(),
	}
}

// WeeklyReportMessage is the Monday post: the shadow report when some agent is
// shadowed, and the week's top reason codes (M-COUNTING-HOUSE-DISCIPLINE W7).
// Same ID as the shadow report, so the week still gets one post.
func WeeklyReportMessage(cs []*ShadowComparison, shadowed bool, h *ReasonHistogram, now time.Time) *messaging.InboxMessage {
	y, w := now.UTC().ISOWeek()
	var parts, title []string
	if shadowed {
		r := BuildShadowReport(cs, now.Add(-7*24*time.Hour), now)
		parts = append(parts, r.Markdown())
		title = append(title, fmt.Sprintf("%d comparisons, %d disagreements", r.Comparisons, len(r.Disagreements)))
	}
	if h != nil {
		parts = append(parts, h.Markdown())
		stuck := 0
		for _, c := range h.Top {
			if c.Stuck {
				stuck++
			}
		}
		title = append(title, fmt.Sprintf("%d top reason codes, %d stuck", len(h.Top), stuck))
	}
	return &messaging.InboxMessage{
		ID:          ShadowReportMessageID(now),
		FromAgent:   "coordinator",
		ToInbox:     "user",
		MessageType: "notification",
		Title:       fmt.Sprintf("Weekly report %d-W%02d: %s", y, w, strings.Join(title, "; ")),
		Payload:     strings.Join(parts, "\n"),
	}
}

// postWeeklyShadowReport posts the week's report when it is due: the shadow
// report when some agent is shadowed (a shadowed fleet that produced nothing
// is itself news), and the reason-code histogram when the week had codes.
func (d *Daemon) postWeeklyShadowReport(store ShadowComparisonStore, now time.Time) {
	if d.msgStore == nil {
		return
	}
	now = now.UTC()
	if now.Weekday() != time.Monday || now.Hour() < 9 || now.Sub(d.lastShadowReportCheck) < shadowReportCheckEvery {
		return
	}
	d.lastShadowReportCheck = now
	shadowed := d.anyAgentShadowed()
	var cs []*ShadowComparison
	if shadowed {
		var err error
		if cs, err = store.ListShadowComparisonsSince(d.ctx, now.Add(-7*24*time.Hour)); err != nil {
			d.logger.Printf("Shadow report: list: %v", err)
			return
		}
	}
	h, err := BuildReasonHistogram(d.ctx, d.taskStore, now)
	if err != nil {
		// Loud: a missing histogram is not an empty week.
		d.logger.Printf("Weekly report: reason histogram not built: %v", err)
		h = nil
	} else if len(h.Top) == 0 {
		h = nil
	}
	if !shadowed && h == nil {
		return
	}
	ctx, cancel := context.WithTimeout(d.ctx, 30*time.Second)
	defer cancel()
	msg := WeeklyReportMessage(cs, shadowed, h, now)
	posted, err := d.msgStore.PutMessageIfAbsent(ctx, msg)
	switch {
	case err != nil:
		d.logger.Printf("Shadow report: post %s: %v", msg.ID, err)
	case posted:
		d.logger.Printf("Shadow report: posted %s to the user inbox", msg.ID)
	}
}

func (d *Daemon) anyAgentShadowed() bool {
	if d.agentRegistry == nil {
		return false
	}
	for _, a := range d.agentRegistry.ListAgents() {
		if a.Shadow != nil && a.Shadow.Enabled {
			return true
		}
	}
	return false
}

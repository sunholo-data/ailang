package policy

import (
	"fmt"
	"time"
)

// Bounded waits (M-COUNTING-HOUSE-DISCIPLINE W6, M10). The rules are the
// module's (awaitDefaultMinutes, awaitIntake, awaitSettle); this converts.

// AwaitCIGreen is the one wait condition today: an auto-merge armed on a PR
// waits for its checks, and GitHub merges when they pass.
const AwaitCIGreen = "ci_green"

// AwaitDeadline is the default deadline for a wait on cond starting at now.
func (p *Policy) AwaitDeadline(cond string, now time.Time) (time.Time, error) {
	m, err := p.callRecord("awaitDefaultMinutes", cond)
	if err != nil {
		return time.Time{}, err
	}
	known, ok1 := m["known"].(bool)
	minutes, ok2 := asInt(m["minutes"])
	if !ok1 || !ok2 {
		return time.Time{}, fmt.Errorf("policy: malformed await default %v", m)
	}
	if !known {
		return time.Time{}, fmt.Errorf("policy: unknown wait condition %q", cond)
	}
	return now.Add(time.Duration(minutes) * time.Minute), nil
}

// AwaitIntake returns the reason code that refuses a waiting intent, or "".
// until is zero when the intent carries no deadline.
func (p *Policy) AwaitIntake(await string, until, now time.Time) (string, error) {
	ahead := 0
	if !until.IsZero() {
		ahead = int(until.Sub(now).Round(time.Minute) / time.Minute)
	}
	return p.callString("awaitIntake", map[string]interface{}{
		"await": await, "hasUntil": !until.IsZero(), "minutesAhead": ahead,
	})
}

// AwaitSettle says whether a wait is over. prState is "merged", "closed" or
// "" (open or unread). reason is a reason code when it ended unmet.
func (p *Policy) AwaitSettle(prState string, pastDeadline bool) (settled bool, outcome, reason string, err error) {
	m, err := p.callRecord("awaitSettle", map[string]interface{}{"prState": prState, "pastDeadline": pastDeadline})
	if err != nil {
		return false, "", "", err
	}
	settled, ok1 := m["settled"].(bool)
	outcome, ok2 := m["outcome"].(string)
	reason, ok3 := m["reason"].(string)
	if !ok1 || !ok2 || !ok3 {
		return false, "", "", fmt.Errorf("policy: malformed await settlement %v", m)
	}
	return settled, outcome, reason, nil
}

// ReasonAwaitDeadlineExceeded is the reason code for a wait that ran out.
const ReasonAwaitDeadlineExceeded = "await_deadline_exceeded"

package coordinator

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/mission/policy"
)

// Write intents (M-COUNTING-HOUSE-DISCIPLINE W1).
//
// An outward effect (a handoff message, an approval card, later a push, a PR,
// a merge) is a WriteIntent: a typed record of what is asked for, with an
// idempotency key. The policy module decides what the row's tier lets happen;
// the coordinator claims the key in the task's finalisation ledger before it
// executes, and records the decision and outcome under the same key. A replay
// finds the key done and gets the stored outcome back without executing
// anything (TST-CHD-01).
//
// The ledger entry IS the intent's record: it lives on the task, it is keyed by
// the idempotency key, and nothing ever deletes it. "Who said yes, under which
// rule" is its Verdict and Rule.

// WriteIntent is one requested outward effect.
type WriteIntent struct {
	Kind        string // a policy write-intent kind (handoff, approval_card, ...)
	TaskID      string
	Intent      string // the intent row it is filed under; "" = the agent's default
	Target      string // repo/branch, PR, inbox, target agent
	PayloadHash string // hex sha256 of the payload, or "" when there is none
	Key         string
	// Await names what the effect waits on after it runs (policy.AwaitCIGreen),
	// and AwaitUntil its deadline. Every wait has one: intake refuses a waiting
	// intent without it (M10, TST-CHD-12). Not part of the key.
	Await      string
	AwaitUntil time.Time
}

// intentLedgerPrefix namespaces write-intent keys in the finalisation ledger,
// beside the effect names, so neither can collide with the other.
const intentLedgerPrefix = "intent:"

// NewWriteIntent builds an intent and its key:
// sha256(task_id ‖ kind ‖ target ‖ payload_hash), the Counting House's
// (case, action, target, amount) tuple.
func NewWriteIntent(kind, taskID, intent, target string, payload []byte) WriteIntent {
	ph := ""
	if len(payload) > 0 {
		sum := sha256.Sum256(payload)
		ph = hex.EncodeToString(sum[:])
	}
	w := WriteIntent{Kind: kind, TaskID: taskID, Intent: intent, Target: target, PayloadHash: ph}
	sum := sha256.Sum256([]byte(taskID + "\x00" + kind + "\x00" + target + "\x00" + ph))
	w.Key = "wi:" + hex.EncodeToString(sum[:16])
	return w
}

// HandoffIntent is the intent for one handoff edge. Its key IS the handoff
// message id (HandoffMessageIDForWork), so the intent's idempotency and the
// message store's PutMessageIfAbsent are one identity, not two that could
// disagree (M-TASK-STATUS-TRUTH D3).
func HandoffIntent(taskID, target, workID string) WriteIntent {
	return WriteIntent{Kind: KindHandoff, TaskID: taskID, Target: target, Key: HandoffMessageIDForWork(taskID, target, workID)}
}

// Validate is intake's schema check. A malformed intent is refused with
// intent_malformed and never reaches the policy.
func (w WriteIntent) Validate(kinds []string) error {
	if w.TaskID == "" || w.Key == "" {
		return &IntentRefusal{Code: "intent_malformed", Detail: "task id and key are required"}
	}
	for _, k := range kinds {
		if k == w.Kind {
			return nil
		}
	}
	return &IntentRefusal{Code: "intent_malformed", Detail: fmt.Sprintf("unknown write-intent kind %q", w.Kind)}
}

// IntentRefusal is a non-success carrying a reason code from the closed set.
type IntentRefusal struct {
	Code   string
	Detail string
}

func (r *IntentRefusal) Error() string { return r.Code + ": " + r.Detail }

// IntentResult is what happened to one intent.
type IntentResult struct {
	Verdict  string // the policy's verdict
	Reason   string
	Outcome  string // what the executor reported, or the stored outcome on replay
	Executed bool   // true only when this call ran the effect
	Replayed bool   // true when the key was already done
}

// intentPolicy is the process's loaded policy module (policy.Shared): loaded
// once, on first use; a load failure is returned to every caller, never
// replaced by a Go rule.
func intentPolicy() (*policy.Policy, error) { return policy.Shared() }

// GateIntent runs one write intent under the ledger: replay check, intake,
// policy decision, claim, execute (only on approve), record.
//
// exec is called only when the policy approves. A hold, record_only or refuse
// is recorded under the key with its verdict and is not executed: holding is
// the caller's business (an approval card), and the record says why nothing
// ran.
func GateIntent(ledger FinalizationLedger, w WriteIntent, tier string, withinCaps bool, owner string, exec func() (string, error)) (FinalizationLedger, IntentResult, error) {
	return gateIntent(ledger, w, tier, withinCaps, owner, nil, exec)
}

// eligibilityCheck reads live state for an approved intent and returns the
// policy's answer: eligible, or the reason code it is not.
type eligibilityCheck func(p *policy.Policy) (eligible bool, reason string, err error)

// gateIntent is GateIntent with an optional live eligibility check, read after
// approval and immediately before exec (as GateJobIntent does), so a held
// intent costs no read. An ineligible intent is recorded done with its reason
// and never executed: replaying it returns the refusal.
func gateIntent(ledger FinalizationLedger, w WriteIntent, tier string, withinCaps bool, owner string, eligible eligibilityCheck, exec func() (string, error)) (FinalizationLedger, IntentResult, error) {
	slot := intentLedgerPrefix + w.Key
	if prev, ok := ledger[slot]; ok && ledger.IsDone(slot) {
		return ledger, IntentResult{Verdict: prev.Verdict, Reason: prev.Reason, Outcome: prev.Outcome, Replayed: true}, nil
	}
	p, err := intentPolicy()
	if err != nil {
		return ledger, IntentResult{}, fmt.Errorf("write intent %s: no policy: %w", w.Key, err)
	}
	kinds, err := p.Kinds()
	if err != nil {
		return ledger, IntentResult{}, err
	}
	if code, err := intakeIntent(p, w, kinds, time.Now()); err != nil {
		return ledger, IntentResult{Verdict: policy.VerdictRefuse, Reason: code}, err
	}
	d, err := p.Decide(tier, withinCaps)
	if err != nil {
		return ledger, IntentResult{}, err
	}

	ledger = ledger.Claim(slot, owner, time.Now())
	res := IntentResult{Verdict: d.Verdict, Reason: d.Reason}
	if d.Verdict == policy.VerdictApprove && eligible != nil {
		ok, reason, err := eligible(p)
		if err != nil {
			return ledger.Resolve(slot, FinalizationPending, time.Now(), err.Error()), res, err
		}
		if !ok {
			d = policy.Decision{Verdict: policy.VerdictRefuse, Reason: reason}
			res = IntentResult{Verdict: d.Verdict, Reason: reason}
		}
	}
	if d.Verdict == policy.VerdictApprove {
		out, execErr := exec()
		if execErr != nil {
			ledger = ledger.Resolve(slot, FinalizationPending, time.Now(), execErr.Error())
			ledger = ledger.recordIntent(slot, w, d, tier, "")
			return ledger, res, execErr
		}
		res.Outcome, res.Executed = out, true
	} else {
		res.Outcome = d.Verdict
	}
	ledger = ledger.Resolve(slot, FinalizationDone, time.Now(), "")
	ledger = ledger.recordIntent(slot, w, d, tier, res.Outcome)
	return ledger, res, nil
}

// recordIntent stamps the decision onto the intent's ledger entry.
func (l FinalizationLedger) recordIntent(slot string, w WriteIntent, d policy.Decision, tier, outcome string) FinalizationLedger {
	e := l[slot]
	e.Kind, e.Target, e.Verdict, e.Reason, e.Outcome = w.Kind, w.Target, d.Verdict, d.Reason, outcome
	e.Rule = "tier " + tier
	if waitsAfter(w, outcome) {
		e.Await, e.AwaitUntil = w.Await, w.AwaitUntil
	}
	l[slot] = e
	return l
}

// handoffTier is the row tier for a handoff from agent to target: the row for
// that target when there is one, else the agent's every-target handoff row,
// else propose. The ladder can put a row at shadow or off (a demotion, the
// quota PAUSE), and that tier is what the policy then decides on.
func handoffTier(agent *AgentConfig, target string) string {
	return agent.slotTier(agent.effectiveRows(), agent.decidingKey(KindHandoff, target))
}

// Handoff intent outcomes.
const (
	handoffOutcomeDispatched     = "dispatched"
	handoffOutcomeAlreadyPresent = "already_present"
)

// intakeIntent is intake for every gate: the schema (Validate), then the wait
// (policy awaitIntake). It returns the reason code with the error, so the
// caller records why.
func intakeIntent(p *policy.Policy, w WriteIntent, kinds []string, now time.Time) (string, error) {
	if err := w.Validate(kinds); err != nil {
		return "intent_malformed", err
	}
	code, err := p.AwaitIntake(w.Await, w.AwaitUntil, now)
	if err != nil {
		return "", err
	}
	if code != "" {
		return code, &IntentRefusal{Code: code, Detail: fmt.Sprintf("%s %s waits on %q with deadline %v", w.Kind, w.Target, w.Await, w.AwaitUntil)}
	}
	return "", nil
}

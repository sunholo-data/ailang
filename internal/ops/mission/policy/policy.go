// Package policy is the Go shell around the fleet's intent policy
// (M-COUNTING-HOUSE-DISCIPLINE, design doc D6).
//
// The rules live in intents.ail: tiers, write-intent kinds, the closed set of
// reason codes and the queue each one goes to, the approval decision, and the
// promotion and demotion ladder. This package gathers nothing and decides
// nothing; it carries the module, loads it, and converts answers to Go.
//
// The module travels INSIDE the binary. The coordinator images copy
// /usr/local/bin/ailang and no source tree (internal/feedbackgate/shadow_program.go,
// docker/Dockerfile.agent-base), so embed.NewForModule would find nothing in the
// prod coordinator. Load writes the embedded copy to a fresh directory and
// compiles it from there.
//
// There is no Go copy of any rule. If the module cannot be loaded or called, the
// caller gets an error and must fail loudly: an intent that cannot be decided is
// not executed (CLAUDE.md principle 2; the riggate precedent).
package policy

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	ailembed "github.com/sunholo-data/ailang/internal/embed"
)

// ModulePath is the AILANG module path of the policy, relative to its root.
const ModulePath = "internal/mission/policy/intents"

//go:embed intents.ail
var intentsSource []byte

// Verdicts returned by Decide.
const (
	VerdictApprove    = "approve"
	VerdictHold       = "hold"
	VerdictRecordOnly = "record_only"
	VerdictRefuse     = "refuse"
)

// Queues a reason code routes to.
const (
	QueueHardNo = "hard_no"
	QueueMaybe  = "maybe"
	QueueSystem = "system"
)

// Policy is the loaded intent policy. Safe for concurrent use.
type Policy struct {
	mu  sync.Mutex
	eng *ailembed.Engine
	dir string
	// ownsDir is true when Load created dir, so Close removes it.
	ownsDir bool
}

// Decision is the approval answer for one write intent.
type Decision struct {
	Verdict string // approve | hold | record_only | refuse
	Reason  string // a reason code when Verdict is refuse; "" otherwise
}

// Evidence is one intent row's record for the promotion rule. Rates are per mille.
type Evidence struct {
	Tier                string
	ShadowRuns          int
	ShadowPassPerMille  int
	PrimaryPassPerMille int
	Decided             int
	ApprovedUnchanged   int
	HarmH2H3            int
	H3Possible          bool
}

// Load materialises the embedded module into a new temporary directory and
// compiles it. Call once at startup: a broken module stops the caller from
// starting instead of failing every intent.
func Load() (*Policy, error) {
	dir, err := os.MkdirTemp("", "ailang-intent-policy-")
	if err != nil {
		return nil, fmt.Errorf("policy: temp dir: %w", err)
	}
	p, err := LoadFrom(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	p.ownsDir = true
	return p, nil
}

// LoadFrom writes the embedded module under root and compiles it. Existing
// files are overwritten with the embedded bytes, so a binary upgrade never runs
// a stale policy.
func LoadFrom(root string) (*Policy, error) {
	return loadSource(root, intentsSource)
}

// loadSource is LoadFrom with the module text supplied, so tests can prove a
// broken policy is refused rather than worked around.
func loadSource(root string, src []byte) (*Policy, error) {
	path := filepath.Join(root, filepath.FromSlash(ModulePath)+".ail")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("policy: module dir: %w", err)
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return nil, fmt.Errorf("policy: write module: %w", err)
	}
	eng := ailembed.New(root)
	if err := eng.Load(ModulePath); err != nil {
		_ = eng.Close()
		return nil, fmt.Errorf("policy: loading %s: %w", ModulePath, err)
	}
	return &Policy{eng: eng, dir: root}, nil
}

// Close releases the engine. The materialised directory is removed only when
// Load created it.
func (p *Policy) Close() error {
	err := p.eng.Close()
	if p.ownsDir {
		if rmErr := os.RemoveAll(p.dir); rmErr != nil && err == nil {
			err = rmErr
		}
	}
	return err
}

// Decide answers what the row's tier lets a write intent do.
func (p *Policy) Decide(tier string, withinCaps bool) (Decision, error) {
	m, err := p.callRecord("decide", map[string]interface{}{"tier": tier, "withinCaps": withinCaps})
	if err != nil {
		return Decision{}, err
	}
	verdict, ok1 := m["verdict"].(string)
	reason, ok2 := m["reason"].(string)
	if !ok1 || !ok2 {
		return Decision{}, fmt.Errorf("policy: malformed decision %v", m)
	}
	return Decision{Verdict: verdict, Reason: reason}, nil
}

// PRFacts are the live facts about a PR write intent, gathered by the caller.
// ReadOK=false means a read failed: the module answers outcome_unknown.
type PRFacts struct {
	Kind            string
	ReadOK          bool
	Landed          bool
	HeadMoved       bool
	Ahead           bool
	OutsidePatterns int
}

// EligiblePR decides whether a PR intent may still execute. reason is "" when
// it may, else a reason code from the closed set.
func (p *Policy) EligiblePR(f PRFacts) (eligible bool, reason string, err error) {
	m, err := p.callRecord("eligiblePR", map[string]interface{}{
		"kind": f.Kind, "readOk": f.ReadOK, "landed": f.Landed,
		"headMoved": f.HeadMoved, "ahead": f.Ahead, "outsidePatterns": f.OutsidePatterns,
	})
	if err != nil {
		return false, "", err
	}
	ok, ok1 := m["eligible"].(bool)
	reason, ok2 := m["reason"].(string)
	if !ok1 || !ok2 {
		return false, "", fmt.Errorf("policy: malformed eligibility %v", m)
	}
	return ok, reason, nil
}

// MessageFacts are the live facts about a send_message or post_comment intent.
// TargetKnown: the inbox is served or declared (send_message), or the repo and
// issue are named (post_comment). ReadOK=false means the check itself failed.
type MessageFacts struct {
	Kind        string
	ReadOK      bool
	TargetKnown bool
}

// EligibleMessage decides whether a message or comment intent may execute.
func (p *Policy) EligibleMessage(f MessageFacts) (eligible bool, reason string, err error) {
	m, err := p.callRecord("eligibleMessage", map[string]interface{}{
		"kind": f.Kind, "readOk": f.ReadOK, "targetKnown": f.TargetKnown,
	})
	if err != nil {
		return false, "", err
	}
	ok, ok1 := m["eligible"].(bool)
	reason, ok2 := m["reason"].(string)
	if !ok1 || !ok2 {
		return false, "", fmt.Errorf("policy: malformed eligibility %v", m)
	}
	return ok, reason, nil
}

// Route returns the queue a reason code goes to. An unknown code is an error,
// never a default queue: a code outside the closed set is a bug in the caller.
func (p *Policy) Route(code string) (string, error) {
	m, err := p.callRecord("routeName", code)
	if err != nil {
		return "", err
	}
	known, ok1 := m["known"].(bool)
	queue, ok2 := m["queue"].(string)
	if !ok1 || !ok2 {
		return "", fmt.Errorf("policy: malformed route %v", m)
	}
	if !known {
		return "", fmt.Errorf("policy: reason code %q is not in the closed set", code)
	}
	return queue, nil
}

// PromotionDue reports whether the rule files a promotion proposal for the row,
// and to which tier (always exactly one up). It never moves the row: only
// ApplyApproval does, and only with an approval (D1).
func (p *Policy) PromotionDue(ev Evidence) (to string, due bool, err error) {
	m, err := p.callRecord("promotionDue", map[string]interface{}{
		"tier":                ev.Tier,
		"shadowRuns":          ev.ShadowRuns,
		"shadowPassPerMille":  ev.ShadowPassPerMille,
		"primaryPassPerMille": ev.PrimaryPassPerMille,
		"decided":             ev.Decided,
		"approvedUnchanged":   ev.ApprovedUnchanged,
		"harmH2H3":            ev.HarmH2H3,
		"h3Possible":          ev.H3Possible,
	})
	if err != nil {
		return "", false, err
	}
	d, ok1 := m["due"].(bool)
	t, ok2 := m["to"].(string)
	if !ok1 || !ok2 {
		return "", false, fmt.Errorf("policy: malformed promotion answer %v", m)
	}
	return t, d, nil
}

// ApplyApproval returns the tier a row moves to after a proposal is answered:
// one step up when approved and the proposal was exactly one step, else the
// current tier.
func (p *Policy) ApplyApproval(current, proposed string, approved bool) (string, error) {
	return p.callString("applyApproval", current, proposed, approved)
}

// Demote returns the row's tier after an event: harm_h2 | harm_h3 |
// outcome_unknown (with the streak including this one) | pause | other.
func (p *Policy) Demote(tier, event string, unknownStreak int) (string, error) {
	return p.callString("demote", tier, event, unknownStreak)
}

// ReasonCodes lists every reason code's wire name (declined_* as one sample).
func (p *Policy) ReasonCodes() ([]string, error) { return p.callStrings("allReasonNames") }

// Kinds lists every write-intent kind's wire name.
func (p *Policy) Kinds() ([]string, error) { return p.callStrings("allKindNames") }

func (p *Policy) call(fn string, args ...interface{}) (interface{}, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.eng.Call(ModulePath, fn, args...)
	if err != nil {
		return nil, fmt.Errorf("policy: calling %s.%s: %w", ModulePath, fn, err)
	}
	g, err := ailembed.ToGo(v)
	if err != nil {
		return nil, fmt.Errorf("policy: converting %s result: %w", fn, err)
	}
	return g, nil
}

func (p *Policy) callRecord(fn string, args ...interface{}) (map[string]interface{}, error) {
	g, err := p.call(fn, args...)
	if err != nil {
		return nil, err
	}
	m, ok := g.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("policy: %s returned %T, want a record", fn, g)
	}
	return m, nil
}

func (p *Policy) callString(fn string, args ...interface{}) (string, error) {
	g, err := p.call(fn, args...)
	if err != nil {
		return "", err
	}
	s, ok := g.(string)
	if !ok {
		return "", fmt.Errorf("policy: %s returned %T, want a string", fn, g)
	}
	return s, nil
}

func (p *Policy) callStrings(fn string) ([]string, error) {
	g, err := p.call(fn)
	if err != nil {
		return nil, err
	}
	xs, ok := g.([]interface{})
	if !ok {
		return nil, fmt.Errorf("policy: %s returned %T, want a list", fn, g)
	}
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("policy: %s element %T, want a string", fn, x)
		}
		out = append(out, s)
	}
	return out, nil
}

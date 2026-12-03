package coordinator

import (
	"fmt"
	"reflect"
	"slices"
)

// Intent rows (M-COUNTING-HOUSE-DISCIPLINE W2).
//
// An agent's autonomy is a set of rows, one per (intent, write-intent kind,
// optional target), each carrying a tier: off | shadow | propose | act. A kind
// with no row is `propose`: every write waits for a human or a policy decision.
//
// For one release the five autonomy flags (auto_approve_handoffs,
// auto_approve_handoff_to, auto_merge, auto_merge_code, skip_approval) stay on
// AgentConfig, but they are DERIVED: an agent that declares `intents:` gets
// its flags computed from them, and an agent that declares only flags gets its
// rows computed from those. The mapping is lossless for every flag shape (the
// live config's six combinations, V20, and the shapes no agent uses yet), so
// every reader of the flags sees exactly what it saw before. The flags are
// deleted the release after. work_tier is tool permission, a different axis,
// and is not touched.
//
// The tier vocabulary is the policy module's (internal/mission/policy). The
// constants below are wire names, checked against the module by
// TestIntentWireNamesMatchPolicy; the RULES live only in the module.

// Tier wire names.
const (
	TierOff     = "off"
	TierShadow  = "shadow"
	TierPropose = "propose"
	TierAct     = "act"
)

// Write-intent kind wire names used by the flag mapping.
//
// skip_approval maps to (approval_card, act): "this agent's own work needs no
// approval card". It does NOT auto-approve handoffs or merges: autoHandoffTargets
// has only ever read the two handoff flags, and auto_merge is its own flag. The
// design doc's first mapping table said "every kind act"; that was wrong, and a
// row meaning "every kind" would have been a grant nobody holds today.
const (
	KindApprovalCard = "approval_card"
	KindHandoff      = "handoff"
	KindMergePR      = "merge_pr"
)

// TargetCodePaths scopes a merge_pr row to code PRs (auto_merge_code).
const TargetCodePaths = "code_paths"

// IntentAny is a row that applies to every intent the agent serves.
const IntentAny = ""

// Change-class intents: a package message's class is its intent
// (AdjustAutonomyForChangeClass).
const (
	IntentPkgBumpA = "pkg.bump.A"
	IntentPkgBumpB = "pkg.bump.B"
	IntentPkgBumpC = "pkg.bump.C"
)

// IntentRow is one autonomy row.
type IntentRow struct {
	Intent string `yaml:"intent,omitempty" json:"intent,omitempty"`
	Kind   string `yaml:"kind" json:"kind"`
	Target string `yaml:"target,omitempty" json:"target,omitempty"`
	Tier   string `yaml:"tier" json:"tier"`
}

// RowsFromFlags maps an agent's autonomy flags to rows. Lossless: FlagsFromRows
// inverts it exactly.
func RowsFromFlags(a *AgentConfig) []IntentRow {
	var rows []IntentRow
	if a.SkipApproval {
		rows = append(rows, IntentRow{Kind: KindApprovalCard, Tier: TierAct})
	}
	if a.AutoMerge {
		rows = append(rows, IntentRow{Kind: KindMergePR, Tier: TierAct})
	}
	if a.AutoMergeCode {
		rows = append(rows, IntentRow{Kind: KindMergePR, Target: TargetCodePaths, Tier: TierAct})
	}
	if a.AutoApproveHandoffs {
		rows = append(rows, IntentRow{Kind: KindHandoff, Tier: TierAct})
	}
	for _, to := range a.AutoApproveHandoffTo {
		rows = append(rows, IntentRow{Kind: KindHandoff, Target: to, Tier: TierAct})
	}
	return rows
}

// derivedFlags is the five flags as FlagsFromRows computes them.
type derivedFlags struct {
	SkipApproval         bool
	AutoMerge            bool
	AutoMergeCode        bool
	AutoApproveHandoffs  bool
	AutoApproveHandoffTo []string
}

// FlagsFromRows computes the five flags from rows that apply to every intent.
// Rows scoped to a specific intent (pkg.bump.*) do not set agent-wide flags;
// AdjustAutonomyForChangeClass reads those.
func FlagsFromRows(rows []IntentRow) derivedFlags {
	var f derivedFlags
	for _, r := range rows {
		if r.Intent != IntentAny || r.Tier != TierAct {
			continue
		}
		switch {
		case r.Kind == KindApprovalCard:
			f.SkipApproval = true
		case r.Kind == KindMergePR && r.Target == "":
			f.AutoMerge = true
		case r.Kind == KindMergePR && r.Target == TargetCodePaths:
			f.AutoMergeCode = true
		case r.Kind == KindHandoff && r.Target == "":
			f.AutoApproveHandoffs = true
		case r.Kind == KindHandoff:
			f.AutoApproveHandoffTo = append(f.AutoApproveHandoffTo, r.Target)
		}
	}
	return f
}

func flagsOfAgent(a *AgentConfig) derivedFlags {
	return derivedFlags{
		SkipApproval:         a.SkipApproval,
		AutoMerge:            a.AutoMerge,
		AutoMergeCode:        a.AutoMergeCode,
		AutoApproveHandoffs:  a.AutoApproveHandoffs,
		AutoApproveHandoffTo: a.AutoApproveHandoffTo,
	}
}

func (f derivedFlags) any() bool {
	return f.SkipApproval || f.AutoMerge || f.AutoMergeCode || f.AutoApproveHandoffs || len(f.AutoApproveHandoffTo) > 0
}

func (f derivedFlags) equal(g derivedFlags) bool {
	norm := func(xs []string) []string {
		if len(xs) == 0 {
			return nil
		}
		return xs
	}
	return f.SkipApproval == g.SkipApproval && f.AutoMerge == g.AutoMerge &&
		f.AutoMergeCode == g.AutoMergeCode && f.AutoApproveHandoffs == g.AutoApproveHandoffs &&
		reflect.DeepEqual(norm(f.AutoApproveHandoffTo), norm(g.AutoApproveHandoffTo))
}

func (a *AgentConfig) setFlags(f derivedFlags) {
	a.SkipApproval = f.SkipApproval
	a.AutoMerge = f.AutoMerge
	a.AutoMergeCode = f.AutoMergeCode
	a.AutoApproveHandoffs = f.AutoApproveHandoffs
	a.AutoApproveHandoffTo = f.AutoApproveHandoffTo
}

// validateRow checks a row's wire names. A row the registry cannot read is a
// load error, never a silent `propose`.
func validateRow(r IntentRow) error {
	switch r.Tier {
	case TierOff, TierShadow, TierPropose, TierAct:
	default:
		return fmt.Errorf("intent row %+v: unknown tier %q (want off|shadow|propose|act)", r, r.Tier)
	}
	if r.Kind == "" {
		return fmt.Errorf("intent row %+v: kind is required", r)
	}
	return nil
}

// ResolveIntentRows makes an agent's rows and flags agree, at registration.
//
//   - intents: declared, no flags  -> flags are derived from the rows.
//   - flags only (today's config)  -> rows are derived from the flags.
//   - both                         -> they must agree; disagreement is a load
//     error naming the agent, because which one wins would otherwise be a guess.
func ResolveIntentRows(a *AgentConfig) error {
	declared := flagsOfAgent(a)
	defer func() { a.configIntents = slices.Clone(a.Intents) }()
	if len(a.Intents) == 0 {
		a.Intents = RowsFromFlags(a)
		return nil
	}
	for _, r := range a.Intents {
		if err := validateRow(r); err != nil {
			return fmt.Errorf("agent %q: %w", a.ID, err)
		}
	}
	fromRows := FlagsFromRows(a.Intents)
	if declared.any() && !declared.equal(fromRows) {
		return fmt.Errorf("agent %q declares both intents: and autonomy flags, and they disagree (flags %+v, rows imply %+v); declare one", a.ID, declared, fromRows)
	}
	a.setFlags(fromRows)
	return nil
}

// effectiveRows returns the agent's rows, deriving them from the flags for an
// AgentConfig built in code without going through Register.
func (a *AgentConfig) effectiveRows() []IntentRow {
	if len(a.Intents) > 0 {
		return a.Intents
	}
	return RowsFromFlags(a)
}

// changeClassRows is the default row set per package change class: the table
// AdjustAutonomyForChangeClass used to hard-code as three flag writes.
//
//	A (patch): no approval card, merge act, handoff act — fully autonomous.
//	B (minor): handoff act; merge and the no-card grant revoked.
//	C (breaking/unknown): all three revoked.
//
// Rows the class does not mention (auto_approve_handoff_to, auto_merge_code)
// keep the agent's own setting, as the flag writes did.
func changeClassRows(intent string) (grant []IntentRow, revoke []IntentRow) {
	all := IntentRow{Kind: KindApprovalCard, Tier: TierAct}
	merge := IntentRow{Kind: KindMergePR, Tier: TierAct}
	handoff := IntentRow{Kind: KindHandoff, Tier: TierAct}
	switch intent {
	case IntentPkgBumpA:
		return []IntentRow{all, merge, handoff}, nil
	case IntentPkgBumpB:
		return []IntentRow{handoff}, []IntentRow{all, merge}
	default: // IntentPkgBumpC
		return nil, []IntentRow{all, merge, handoff}
	}
}

// rowsForIntent applies an intent's rows on top of the agent-wide rows. An
// agent's own rows for that intent replace the default table entirely.
func rowsForIntent(base []IntentRow, intent string) []IntentRow {
	var own []IntentRow
	for _, r := range base {
		if r.Intent == intent {
			own = append(own, IntentRow{Kind: r.Kind, Target: r.Target, Tier: r.Tier})
		}
	}
	grant, revoke := changeClassRows(intent)
	if len(own) > 0 {
		grant, revoke = own, changeClassRevokeAll()
	}
	var out []IntentRow
	for _, r := range base {
		if r.Intent != IntentAny {
			continue
		}
		if slices.ContainsFunc(revoke, sameSlot(r)) || slices.ContainsFunc(grant, sameSlot(r)) {
			continue
		}
		out = append(out, r)
	}
	return append(out, grant...)
}

// changeClassRevokeAll is every slot a change class decides, for an agent that
// declares its own rows for the class intent.
func changeClassRevokeAll() []IntentRow {
	return []IntentRow{{Kind: KindApprovalCard}, {Kind: KindMergePR}, {Kind: KindHandoff}}
}

func sameSlot(r IntentRow) func(IntentRow) bool {
	return func(o IntentRow) bool { return o.Kind == r.Kind && o.Target == r.Target }
}

package coordinator

import (
	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// ChangeClass represents the severity level of a package update.
type ChangeClass int

const (
	// ChangeClassA is a patch/internal change — fully autonomous.
	ChangeClassA ChangeClass = iota
	// ChangeClassB is an additive/minor change — semi-autonomous.
	ChangeClassB
	// ChangeClassC is a breaking/major change — requires human approval.
	ChangeClassC
)

// AdjustAutonomyForChangeClass modifies an agent's approval settings based on
// the incoming package message's change class. Returns a copy of the config
// with adjusted autonomy levels. Non-package messages pass through unchanged.
func AdjustAutonomyForChangeClass(agent *AgentConfig, msg *messaging.InboxMessage) *AgentConfig {
	if agent == nil || msg == nil {
		return agent
	}

	env, err := messaging.ExtractPackageEnvelope(msg)
	if err != nil || env == nil {
		return agent // Not a package message, use defaults
	}

	effective := *agent // Copy
	// The class is the message's intent; its rows decide the flags
	// (M-COUNTING-HOUSE-DISCIPLINE W2). The default table reproduces the three
	// flag writes this switch used to make (testdata/autonomy_router_golden.json).
	rows := rowsForIntent(agent.effectiveRows(), ChangeClassIntent(ClassifyChange(env)))
	effective.Intents = rows
	effective.setFlags(FlagsFromRows(rows))
	return &effective
}

// ChangeClassIntent names a change class as an intent (pkg.bump.A/B/C).
func ChangeClassIntent(c ChangeClass) string {
	switch c {
	case ChangeClassA:
		return IntentPkgBumpA
	case ChangeClassB:
		return IntentPkgBumpB
	default:
		return IntentPkgBumpC
	}
}

// ClassifyChange determines the change class from a package message envelope.
func ClassifyChange(env *messaging.PackageMessageEnvelope) ChangeClass {
	if env.Package.Breaking != nil && *env.Package.Breaking {
		return ChangeClassC
	}

	// "U" (unknown) is checked here, BEFORE the kind switch, deliberately.
	//
	// M5's classifier returns "U" whenever exactly one side of a comparison
	// carries v2 signature metadata — the unavoidable shape of every package's
	// first post-migration publish. BOTH EmitUpgradeAvailable and
	// EmitInterfaceChangeNotice can stamp it, and `breaking` is false for "U"
	// (it is not a known-breaking change, it is an unmeasurable one), so the
	// override above does not catch it. A per-kind arm would have to be
	// repeated in every case that can carry a class, and the first one anybody
	// forgot would silently AUTO-APPLY an admittedly-unknown change — which is
	// exactly what happened when only the interface-change arm had it.
	// Unknown never auto-applies, whatever the kind.
	if env.Package.ChangeClass == "U" {
		return ChangeClassC
	}

	switch env.Kind {
	case messaging.PkgMsgEffectWidening:
		return ChangeClassC // Effect ceiling changes always need review
	case messaging.PkgMsgContractRegression:
		return ChangeClassC // Broken contracts always need review
	case messaging.PkgMsgInterfaceChange:
		if env.Package.ChangeClass == "major" {
			return ChangeClassC
		}
		return ChangeClassB
	case messaging.PkgMsgUpgradeAvailable:
		if env.Package.ChangeClass == "minor" {
			return ChangeClassB
		}
		return ChangeClassA
	case messaging.PkgMsgDeprecationNotice:
		return ChangeClassB
	case messaging.PkgMsgMigrationRequest:
		return ChangeClassB
	case messaging.PkgMsgCompatibilityReq:
		return ChangeClassA
	case messaging.PkgMsgCompatibilityReport:
		return ChangeClassA
	case messaging.PkgMsgUpgradeComplete:
		return ChangeClassA
	case messaging.PkgMsgBlocked:
		return ChangeClassB
	case messaging.PkgMsgSuperseded:
		return ChangeClassA
	default:
		return ChangeClassB // Conservative default
	}
}

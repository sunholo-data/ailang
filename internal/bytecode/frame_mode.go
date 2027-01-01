package bytecode

import (
	"fmt"
	"sort"
	"strings"
)

// FrameMode is a dynamic frame a function's signature declares (#2797):
// per-call @limit / @min effect budgets, a non-os Rand mode, a Net scope.
// The VM pushes it onto the shared effect context when the function is
// entered and pops it on every exit, exactly as the evaluator's
// applyFunctionValue does, so every effect in the function's dynamic extent —
// native or bridged — runs under it.
//
// Keep the set in step with eval.FunctionValue's EffectBudgets /
// EffectMinBudgets / EffectRandMode / EffectNetScope.
type FrameMode struct {
	Limits    map[string]int // @limit budgets, by effect
	Mins      map[string]int // @min budgets, by effect
	RandMode  string         // "seeded" or "crypto"; "" = no push
	ClockMode string         // "pinned"; "" = no push
	FSMode    string         // "fixture"; "" = no push
	NetMode   string         // "recorded"; "" = no push
	NetScope  string         // "public"; "" = no push

	// Requires and Ensures are the contract to check (contracts.go). They are
	// empty unless the program was compiled to check contracts.
	Requires, Ensures []ContractClause
}

// HasBudgets reports whether the frame carries a budget to push.
func (m *FrameMode) HasBudgets() bool {
	return m != nil && (len(m.Limits) > 0 || len(m.Mins) > 0)
}

// String renders the modes in a stable order, e.g.
// "Net[scope=public], IO @limit=2", for disassembly and diagnostics.
func (m *FrameMode) String() string {
	if m == nil {
		return ""
	}
	var parts []string
	if m.ClockMode != "" {
		parts = append(parts, "Clock[mode="+m.ClockMode+"]")
	}
	if m.FSMode != "" {
		parts = append(parts, "FS[mode="+m.FSMode+"]")
	}
	if m.NetMode != "" {
		parts = append(parts, "Net[mode="+m.NetMode+"]")
	}
	if m.NetScope != "" {
		parts = append(parts, "Net[scope="+m.NetScope+"]")
	}
	if m.RandMode != "" {
		parts = append(parts, "Rand[mode="+m.RandMode+"]")
	}
	parts = append(parts, budgetStrings(m.Limits, "@limit")...)
	parts = append(parts, budgetStrings(m.Mins, "@min")...)
	for _, c := range m.Requires {
		parts = append(parts, "requires "+c.Message)
	}
	for _, c := range m.Ensures {
		parts = append(parts, "ensures "+c.Message)
	}
	return strings.Join(parts, ", ")
}

func budgetStrings(budgets map[string]int, kind string) []string {
	out := make([]string, 0, len(budgets))
	for eff, n := range budgets {
		out = append(out, fmt.Sprintf("%s %s=%d", eff, kind, n))
	}
	sort.Strings(out)
	return out
}

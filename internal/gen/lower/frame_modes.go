package lower

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/types"
)

// Dynamic frame modes and the bytecode VM (#1522, #1545, #2797).
//
// Some effect annotations are not just types: the evaluator enforces them by
// pushing a frame onto the effect context when it applies the function and
// popping it on return, so everything in the function's dynamic extent runs
// under the frame. Today those are:
//
//   - Net[scope=public]       → PushNetScope   (public-only network policy)
//   - Rand[mode=seeded|crypto] → PushRandMode   (deterministic / crypto/rand draws)
//   - @limit / @min budgets    → PushBudgetFrame (per-call effect budgets)
//
// (eval.FunctionValue's EffectNetScope / EffectRandMode / EffectBudgets /
// EffectMinBudgets, pushed in applyFunctionValue — keep this list in step.)
//
// A top-level function carries its modes in FuncDecl.FrameMode; the compiler
// copies them onto the prototype and the VM pushes them on the same effect
// context the evaluator uses (internal/vm/frame_mode.go). The function and
// its callers stay on the VM (#2797: before, the function was an EvalOnly
// stub, and passing it an ADT dragged every caller to the evaluator too).
//
// A NESTED lambda with a mode still cannot run on the VM: lowerLambda panics
// and the enclosing top-level function becomes an EvalOnly stub, so the
// evaluator pushes the frame. Under --strict-bytecode that fails loudly.

// frameModeOf returns the frame modes the function type t declares, or nil
// when it declares none. Mirrors the evaluator's extractNetScope /
// extractRandMode / extractEffectBudgets / extractEffectMinBudgets.
func frameModeOf(t types.Type) *stmt.FrameMode {
	fn, ok := t.(*types.TFunc2)
	if !ok || fn.EffectRow == nil {
		return nil
	}
	row := fn.EffectRow
	m := &stmt.FrameMode{
		Limits: setBudgets(row.Budgets),
		Mins:   setBudgets(row.MinBudgets),
	}
	if _, has := row.Labels["Net"]; has {
		m.NetScope = row.Params["Net"]["scope"]
	}
	if mode, ok := types.EffectModeFor(row, "Rand"); ok && mode != "os" {
		m.RandMode = mode
	}
	if mode, ok := types.EffectModeFor(row, "Clock"); ok && mode != "wall" {
		m.ClockMode = mode
	}
	if mode, ok := types.EffectModeFor(row, "FS"); ok && mode != "real" {
		m.FSMode = mode
	}
	if mode, ok := types.EffectModeFor(row, "Net"); ok && mode != "live" {
		m.NetMode = mode
	}
	if len(m.Limits) == 0 && len(m.Mins) == 0 &&
		m.RandMode == "" && m.ClockMode == "" && m.FSMode == "" && m.NetMode == "" &&
		m.NetScope == "" {
		return nil
	}
	return m
}

// setBudgets keeps the budgets that carry a value; nil when none do.
func setBudgets(budgets map[string]*int) map[string]int {
	var out map[string]int
	for eff, n := range budgets {
		if n == nil {
			continue
		}
		if out == nil {
			out = make(map[string]int, len(budgets))
		}
		out[eff] = *n
	}
	return out
}

// frameModeString renders m in a stable order, e.g. "Net[scope=public],
// IO @limit=2" (the same rendering as bytecode.FrameMode.String).
func frameModeString(m *stmt.FrameMode) string {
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
	parts = append(parts, budgetModes(m.Limits, "@limit")...)
	parts = append(parts, budgetModes(m.Mins, "@min")...)
	return strings.Join(parts, ", ")
}

// budgetModes renders the budgets of one kind ("@limit" / "@min") in a
// stable order, e.g. ["IO @limit=2"].
func budgetModes(budgets map[string]int, kind string) []string {
	out := make([]string, 0, len(budgets))
	for eff, n := range budgets {
		out = append(out, fmt.Sprintf("%s %s=%d", eff, kind, n))
	}
	sort.Strings(out)
	return out
}

// lambdaFrameMode is frameModeOf for a Core lambda's inferred type.
func lambdaFrameMode(lam *core.Lambda, cti types.CoreTypeInfo) *stmt.FrameMode {
	return frameModeOf(cti[lam.NodeID])
}

// frameModePanic is raised by lowerLambda when a NESTED lambda declares a
// frame mode. A VM closure cannot cross the bridge, so the only sound place
// for it is the evaluator: lowerTopLevelDeclSafe recovers the panic and turns
// the enclosing top-level function into an EvalOnly stub with this reason.
type frameModePanic struct{ reason string }

func (p frameModePanic) String() string { return "nested lambda: " + p.reason }

// nestedFrameModeReason is the EvalOnly reason for a nested lambda with
// frame modes m.
func nestedFrameModeReason(m *stmt.FrameMode) string {
	return frameModeString(m) + " frame needs the evaluator (the bytecode VM pushes frames only for top-level functions)"
}

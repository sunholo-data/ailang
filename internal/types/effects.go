package types

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/strutil"
)

// isEffectRowVar returns true if name is a lowercase identifier (effect row variable)
func isEffectRowVar(name string) bool {
	return len(name) > 0 && name[0] >= 'a' && name[0] <= 'z'
}

// effectSchema is the frozen per-effect parameter schema (M-EFFECT-MODE-VALIDATION,
// v1.0.0). It maps effect name → param key → the closed set of allowed values.
//
// This is the single source of truth for which parameterised-effect forms are
// LEGAL. The mode set is CLOSED: any key or value outside this table is a hard
// error at effect-row elaboration (see validateEffectParams). An effect with no
// entry here accepts NO explicit params at all (bare form only).
//
// v0.15.0 shipped surfaces (verified against M-AI-EFFECT-MODES §"AI mode table"
// and examples/modal_rand.ail):
//   - Rand: { mode ∈ {os, seeded, crypto} }
//   - AI:   { mode ∈ {fixed, routeable, replay-only}, scope ∈ {byok} }
//   - Net:  { scope ∈ {public} }  (M-NET-SCOPE-PUBLIC, v0.52.0)
//
// Other effects (Clock, FS, IO, Env, DB, …) intentionally have NO entry —
// their bare forms type-check unchanged (back-compat), and any explicit param
// is rejected with EFF_PARAMS_NOT_SUPPORTED naming the tracking doc
// m-effect-clock-net-fs-modes. Their port sprints (Phase 5 of M-EFFECT-REFINEMENT
// v1.0.0) add rows here, which UNLOCKS the syntax.
//
// This is intentional, not a fallback (per CLAUDE.md no-silent-fallbacks).
// Declassify.label is the sole open-vocabulary exception: a single label name.
var effectSchema = map[string]map[string]map[string]struct{}{
	"Declassify": {"label": {}},
	"Rand": {
		"mode": {"os": {}, "seeded": {}, "crypto": {}},
	},
	"AI": {
		"mode":  {"fixed": {}, "routeable": {}, "replay-only": {}},
		"scope": {"byok": {}},
	},
	// M-NET-SCOPE-PUBLIC (#1522): Net[scope=public] forces loopback and the
	// metadata server off for every Net call in the frame's dynamic extent.
	// M-EFFECT-CLOCK-NET-FS-MODES (Phase 5): Clock, FS, and Net modes unlock
	// deterministic/replayable effect annotations alongside Rand and AI.
	"Net": {
		"mode":  {"live": {}, "recorded": {}},
		"scope": {"public": {}},
	},
	"Clock": {
		"mode": {"wall": {}, "pinned": {}},
	},
	"FS": {
		"mode": {"real": {}, "fixture": {}},
	},
}

// defaultEffectModes is the per-effect default-mode lookup table.
// When a bare effect (no params) is elaborated, if its name has an entry
// here, the elaborator desugars to the parameterised form.
//
// Registered defaults:
//   - Rand:  mode=os    (M-EFFECT-REFINEMENT-PHASE1)
//   - AI:    mode=fixed (M-AI-EFFECT-MODES)
//   - Clock: mode=wall  (M-EFFECT-CLOCK-NET-FS-MODES)
//   - FS:    mode=real  (M-EFFECT-CLOCK-NET-FS-MODES)
//   - Net:   mode=live  (M-EFFECT-CLOCK-NET-FS-MODES)
//
// Other effects (IO, Env, DB, Process, ...) intentionally have no entry — their
// bare forms continue to type-check unchanged (back-compat).
//
// This is intentional, not a fallback (per CLAUDE.md no-silent-fallbacks).
// Effects without entries stay bare; they don't silently get a default.
//
// INVARIANT (enforced by TestEffectSchemaDefaultsConsistent): every (Key, Value)
// here is a member of effectSchema[effect][Key] — a default must itself be legal.
var defaultEffectModes = map[string]struct{ Key, Value string }{
	"Rand":  {Key: "mode", Value: "os"},
	"AI":    {Key: "mode", Value: "fixed"},
	"Clock": {Key: "mode", Value: "wall"},
	"FS":    {Key: "mode", Value: "real"},
	"Net":   {Key: "mode", Value: "live"},
}

// validateEffectParams enforces the closed effectSchema for an effect's
// explicit parameters. It returns one of three structured, fix-carrying errors
// (or nil if params are legal / empty):
//
//   - EFF_PARAMS_NOT_SUPPORTED — the effect has no schema entry (Clock/Net/FS/…)
//     but was given an explicit param. Names the tracking doc
//     m-effect-clock-net-fs-modes so the fix is "wait for the port / drop the param".
//   - EFF_UNKNOWN_PARAM_KEY — the key (e.g. "flavor") is not a schema key for
//     this effect. Lists the legal keys.
//   - EFF_UNKNOWN_MODE — the key is legal but the value (e.g. mode=banana) is
//     outside the closed value set. Lists the legal values for that key.
//
// The error code string is embedded VERBATIM in the message so `ailang check`
// output and the footgun harness (strings.Contains) both see it. params is the
// explicit user-supplied param map for this effect (nil/empty → nil, no-op).
func validateEffectParams(effectName string, params map[string]string) error {
	if len(params) == 0 {
		return nil
	}

	schema, hasSchema := effectSchema[effectName]
	if !hasSchema {
		// Deterministic listing of the offending keys for the message.
		keys := strutil.SortedKeys(params)
		return fmt.Errorf(
			"EFF_PARAMS_NOT_SUPPORTED: effect '%s' does not support parameters (found: %s). "+
				"Only Rand, AI, Clock, FS, Net and Declassify[label] accept parameters.\n"+
				"  Fix: drop the parameter and use the bare effect '%s'.",
			effectName, strings.Join(keys, ", "), effectName)
	}

	// Validate each supplied key/value against the closed schema. Iterate in
	// sorted key order so the FIRST reported error is deterministic.
	for _, key := range strutil.SortedKeys(params) {
		value := params[key]
		allowed, keyOK := schema[key]
		if !keyOK {
			return fmt.Errorf(
				"EFF_UNKNOWN_PARAM_KEY: effect '%s' has no parameter '%s'. Allowed keys: %s.\n"+
					"  Fix: use one of the allowed keys, or drop the parameter for the default.",
				effectName, key, strings.Join(sortedSetKeys(schema), ", "))
		}
		if effectName == "Declassify" && key == "label" {
			if !validAuthorityLabel(value) {
				return fmt.Errorf("EFF_INVALID_LABEL: Declassify requires a single non-reserved label identifier, got %q", value)
			}
			continue
		}
		if _, valueOK := allowed[value]; !valueOK {
			return fmt.Errorf(
				"EFF_UNKNOWN_MODE: effect '%s' has no %s '%s'. Allowed values: %s.\n"+
					"  Fix: use one of the allowed values, or drop the parameter for the default.",
				effectName, key, value, strings.Join(sortedValues(allowed), ", "))
		}
	}
	return nil
}

// sortedSetKeys returns the outer keys of a schema (the legal param keys) sorted.
func sortedSetKeys(m map[string]map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sortedValues returns the members of a value set sorted.
func sortedValues(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// DefaultModeFor returns the default mode key=value for an effect, if one is registered.
// Returns ("", "", false) for effects without a registered default.
//
// Used during effect-row elaboration: bare !{Rand} desugars to !{Rand[mode=os]}
// because Rand has a registered default. Bare !{IO} stays bare because IO has none.
func DefaultModeFor(effectName string) (key, value string, ok bool) {
	if e, found := defaultEffectModes[effectName]; found {
		return e.Key, e.Value, true
	}
	return "", "", false
}

// IsLegalEffectMode reports whether (effectName, mode) is a legal
// mode-parameter value under the closed effectSchema — i.e. whether
// !{effectName[mode=mode]} would pass validateEffectParams.
//
// effectSchema is the SINGLE SOURCE OF TRUTH for which (effect, mode) pairs
// exist (M-EFFECT-MODE-VALIDATION). This exported query lets downstream
// packages (e.g. internal/replay's contract taxonomy) assert their keys stay
// a subset of the legal modes WITHOUT copying the schema — preventing drift
// between the validation table (which modes are legal) and any classification
// table (what a legal mode means). Returns false for effects with no schema
// entry (Clock/Net/FS/…), for unknown "mode" keys, and for values outside the
// closed set.
func IsLegalEffectMode(effectName, mode string) bool {
	schema, hasSchema := effectSchema[effectName]
	if !hasSchema {
		return false
	}
	allowed, keyOK := schema["mode"]
	if !keyOK {
		return false
	}
	_, valueOK := allowed[mode]
	return valueOK
}

// paramsOf returns the param map for an effect in a row, or nil if none.
// Helper for invariant unification of parameterised effects.
func paramsOf(r *Row, effectName string) map[string]string {
	if r == nil || r.Params == nil {
		return nil
	}
	return r.Params[effectName]
}

// effectiveParamsOf returns the effective param map for an effect: explicitly
// stored params if present, otherwise the registered default for that effect
// (via DefaultModeFor), otherwise nil.
//
// This is the comparison-time normalisation used by paramsEqualForEffect and
// effectParamsCompatible. Two rows that only differ by "explicit Rand[mode=os]
// vs nil Rand" are considered identical because both desugar to the same
// effective params.
//
// Without this, rows built outside the elaborator (e.g. via
// stringSliceToEffectRow in pipeline/validate_effects.go) would be incompatible
// with rows built inside the elaborator (which applies defaults). Phase 1 ships
// only the Rand default; effects without entries return nil unchanged.
func effectiveParamsOf(r *Row, effectName string) map[string]string {
	p := paramsOf(r, effectName)
	k, v, hasDefault := DefaultModeFor(effectName)
	if len(p) == 0 {
		if hasDefault {
			return map[string]string{k: v}
		}
		return nil
	}
	if !hasDefault {
		return p
	}
	if _, hasKey := p[k]; hasKey {
		return p
	}
	// Preserve explicit non-default params (e.g. Net[scope=public]) while
	// still supplying the effect's registered default mode (mode=live).
	merged := make(map[string]string, len(p)+1)
	for pk, pv := range p {
		merged[pk] = pv
	}
	merged[k] = v
	return merged
}

// paramMapsEqual compares two effect-parameter maps for invariant unification.
// nil and empty maps are treated as equivalent.
//
// This is a low-level comparison used by tests and directly when you have two
// raw param maps. For comparing effect rows during unification or subsumption,
// use effectParamsCompatible (which applies the default-mode normalisation).
func paramMapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || v != bv {
			return false
		}
	}
	return true
}

// effectParamsCompatible compares per-effect params between two rows, normalising
// each side via effectiveParamsOf so that "explicit default" and "implicit
// default (nil)" are treated as equal. Two non-default values still fail
// (invariant), as does default vs explicit non-default.
func effectParamsCompatible(a, b *Row, effectName string) bool {
	return paramMapsEqual(effectiveParamsOf(a, effectName), effectiveParamsOf(b, effectName))
}

// EffectModeFor returns the "mode" parameter value for a given effect in a row.
// Returns ("", false) if the row is nil, doesn't contain the effect, or has no
// mode parameter for it.
//
// Uses effectiveParamsOf so bare !{AI} returns "fixed" (its registered default
// under M-AI-EFFECT-MODES) and bare !{Rand} returns "os". This is the read
// path used by the CLI safety-gate (cmd/ailang/routing_flags.go) to decide
// whether a program's declared AI mode permits the runtime --allow-routing
// gate to be skipped.
func EffectModeFor(row *Row, effectName string) (mode string, ok bool) {
	if row == nil {
		return "", false
	}
	// Only consult params if the effect is actually present in the row.
	if _, hasLabel := row.Labels[effectName]; !hasLabel {
		return "", false
	}
	p := effectiveParamsOf(row, effectName)
	if p == nil {
		return "", false
	}
	v, has := p["mode"]
	if !has {
		return "", false
	}
	return v, true
}

// applyDefaultParam populates params[effectName] from DefaultModeFor if no
// explicit params were supplied for that effect. No-op for effects without
// a registered default. Mutates the params map in place.
func applyDefaultParam(params map[string]map[string]string, effectName string) {
	if params == nil {
		return
	}
	if _, alreadySet := params[effectName]; alreadySet {
		return
	}
	if k, v, ok := DefaultModeFor(effectName); ok {
		params[effectName] = map[string]string{k: v}
	}
}

// ElaborateEffectRow converts AST effect names to a normalized effect row
// Returns nil for empty effect sets (purity sentinel)
// Labels are sorted alphabetically for determinism
// Supports effect row variables (lowercase identifiers like 'e') for polymorphism
func ElaborateEffectRow(effectNames []string) (*Row, error) {
	if len(effectNames) == 0 {
		return nil, nil // Purity sentinel
	}

	// Validate and collect effects, separating row variables from concrete effects
	validatedEffects := make(map[string]bool)
	var rowVarName string
	for _, name := range effectNames {
		if isEffectRowVar(name) {
			if rowVarName != "" && rowVarName != name {
				return nil, fmt.Errorf("multiple effect row variables: %s, %s", rowVarName, name)
			}
			rowVarName = name
			continue
		}
		// Validate against known effects
		if !IsKnownEffect(name) {
			return nil, fmt.Errorf("unknown effect: %s", name)
		}
		validatedEffects[name] = true
	}

	// Convert to sorted slice for determinism
	sortedNames := make([]string, 0, len(validatedEffects))
	for name := range validatedEffects {
		sortedNames = append(sortedNames, name)
	}
	sort.Strings(sortedNames)

	// Build effect row with sorted labels
	labels := make(map[string]Type)
	for _, name := range sortedNames {
		// Each effect maps to Unit type (effects are just labels)
		labels[name] = Unit()
	}

	// Apply default-mode desugar for bare effects with registered defaults
	// (M-EFFECT-REFINEMENT Phase 1: Rand→{mode=os}). Effects without an
	// entry in defaultEffectModes get no entry here (back-compat).
	params := make(map[string]map[string]string)
	for _, name := range sortedNames {
		applyDefaultParam(params, name)
	}
	if len(params) == 0 {
		params = nil
	}

	// Set row tail for effect polymorphism
	var tail *RowVar
	if rowVarName != "" {
		tail = &RowVar{Name: rowVarName, Kind: EffectRow}
	}

	return &Row{
		Kind:   EffectRow,
		Labels: labels,
		Tail:   tail,
		Params: params,
	}, nil
}

// ElaborateEffectRowWithBudgets converts AST effect annotations (with optional budgets)
// to a normalized effect row. Returns nil for empty effect sets (purity sentinel).
// Labels are sorted alphabetically for determinism.
// Supports @limit=N (max) and @min=N (minimum) annotations (M-DX25 M4).
// Supports effect row variables (lowercase identifiers like 'e') for polymorphism.
func ElaborateEffectRowWithBudgets(effects []ast.EffectAnnotation) (*Row, error) {
	if len(effects) == 0 {
		return nil, nil // Purity sentinel
	}

	// Validate and collect effects with budgets, separating row variables
	validatedEffects := make(map[string]bool)
	budgets := make(map[string]*int)
	minBudgets := make(map[string]*int)
	// Per-effect parameter map (M-EFFECT-REFINEMENT Phase 1).
	// Populated explicitly from eff.Params; defaults applied below for
	// bare effects with registered DefaultModeFor entries.
	params := make(map[string]map[string]string)
	var rowVarName string

	for _, eff := range effects {
		if eff.IsRowVar || isEffectRowVar(eff.Name) {
			if rowVarName != "" && rowVarName != eff.Name {
				return nil, fmt.Errorf("multiple effect row variables: %s, %s", rowVarName, eff.Name)
			}
			rowVarName = eff.Name
			continue
		}
		// Validate against known effects
		if !IsKnownEffect(eff.Name) {
			return nil, fmt.Errorf("unknown effect: %s", eff.Name)
		}
		validatedEffects[eff.Name] = true
		if eff.Budget != nil {
			// Copy budget value to avoid pointer aliasing
			val := *eff.Budget
			budgets[eff.Name] = &val
		}
		if eff.Min != nil {
			// Copy min value to avoid pointer aliasing
			val := *eff.Min
			minBudgets[eff.Name] = &val
		}
		// Capture explicit user-supplied params; user wins over default.
		if len(eff.Params) > 0 {
			pmap := make(map[string]string, len(eff.Params))
			for _, p := range eff.Params {
				pmap[p.Key] = p.Value
			}
			// Enforce the closed effectSchema (M-EFFECT-MODE-VALIDATION).
			// Rejects unknown keys/values and params on schema-less effects
			// with a structured, fix-carrying EFF_* diagnostic. Validate the
			// explicit params BEFORE defaults are applied below.
			if err := validateEffectParams(eff.Name, pmap); err != nil {
				return nil, err
			}
			params[eff.Name] = pmap
		}
	}

	// Convert to sorted slice for determinism
	sortedNames := make([]string, 0, len(validatedEffects))
	for name := range validatedEffects {
		sortedNames = append(sortedNames, name)
	}
	sort.Strings(sortedNames)

	// Build effect row with sorted labels
	labels := make(map[string]Type)
	for _, name := range sortedNames {
		// Each effect maps to Unit type (effects are just labels)
		labels[name] = Unit()
	}

	// Only include budgets/minBudgets maps if there are any values
	var budgetsMap map[string]*int
	if len(budgets) > 0 {
		budgetsMap = budgets
	}
	var minBudgetsMap map[string]*int
	if len(minBudgets) > 0 {
		minBudgetsMap = minBudgets
	}

	// Apply default-mode desugar for bare effects with registered defaults.
	// User-supplied params (already in params map) win over defaults.
	for _, name := range sortedNames {
		applyDefaultParam(params, name)
	}
	var paramsMap map[string]map[string]string
	if len(params) > 0 {
		paramsMap = params
	}

	// Set row tail for effect polymorphism
	var tail *RowVar
	if rowVarName != "" {
		tail = &RowVar{Name: rowVarName, Kind: EffectRow}
	}

	return &Row{
		Kind:       EffectRow,
		Labels:     labels,
		Tail:       tail,
		Budgets:    budgetsMap,
		MinBudgets: minBudgetsMap,
		Params:     paramsMap,
	}, nil
}

// knownEffects is the canonical effect set: the labels a program's effect row
// may carry. Some have no runtime ops (Declassify gates information flow at
// compile time), so the op registry in internal/effects is not this list.
var knownEffects = map[string]bool{
	"IO":          true,
	"FS":          true,
	"Net":         true,
	"Clock":       true,
	"Rand":        true,
	"DB":          true,
	"Trace":       true,
	"Async":       true,
	"Env":         true, // v0.4.0: Environment variable access
	"Debug":       true, // v0.4.10: Structured tracing/assertions (ghost effect)
	"AI":          true, // v0.5.1: General-purpose AI oracle
	"SharedMem":   true, // v0.5.11: Shared memory cache effect (M-DX15)
	"SharedIndex": true, // v0.5.11: Similarity index for semantic retrieval (M-DX16)
	"Stream":      true, // v0.8.1: Bidirectional WebSocket streaming (M-STREAM-BIDI)
	"Process":     true, // v0.8.0: External command execution (M-PROCESS)
	"Declassify":  true, // v0.16.0: IFC declassification capability (M-TAINT-TYPES)
	"DOM":         true, // v0.21.x: Cognitive OS — structured DOM patches (M-COG-RUNTIME)
	"Msg":         true, // v0.21.x: Cognitive OS — runtime messaging fabric (M-COG-RUNTIME)
	"Cog":         true, // v0.21.x: Cognitive OS — drain pump for Subscribe callbacks (M-COG-RUNTIME-BROWSER)
	"Secret":      true, // v0.26.0: Gated secret resolution (op:// refs) with remote approval (M-SECRET-EFFECT)
}

// IsKnownEffect checks if an effect name is one of the canonical effects
func IsKnownEffect(name string) bool {
	return knownEffects[name]
}

// KnownEffectNames returns the canonical effect names, sorted.
func KnownEffectNames() []string {
	names := make([]string, 0, len(knownEffects))
	for k := range knownEffects {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Unit returns the Unit type
func Unit() Type {
	return &TCon{Name: "()"}
}

// UnionEffectRows creates the union of two effect rows
// nil is treated as the identity (pure)
// Result is always sorted for determinism
// For budgets: when both rows have a budget for the same effect, budgets are summed
// (nested scopes compose by addition for total allowed invocations)
func UnionEffectRows(a, b *Row) *Row {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}

	// Merge labels
	merged := make(map[string]struct{})
	for k := range a.Labels {
		merged[k] = struct{}{}
	}
	for k := range b.Labels {
		merged[k] = struct{}{}
	}

	// Convert to sorted slice
	labels := make([]string, 0, len(merged))
	for k := range merged {
		labels = append(labels, k)
	}
	sort.Strings(labels)

	// Build effect row
	effectLabels := make(map[string]Type)
	for _, name := range labels {
		effectLabels[name] = Unit()
	}

	// Merge budgets - sum budgets when both have them
	var budgets map[string]*int
	if a.Budgets != nil || b.Budgets != nil {
		budgets = make(map[string]*int)
		for _, name := range labels {
			var aBudget, bBudget *int
			if a.Budgets != nil {
				aBudget = a.Budgets[name]
			}
			if b.Budgets != nil {
				bBudget = b.Budgets[name]
			}

			// Compose budgets: sum if both present, take available otherwise
			if aBudget != nil && bBudget != nil {
				sum := *aBudget + *bBudget
				budgets[name] = &sum
			} else if aBudget != nil {
				val := *aBudget
				budgets[name] = &val
			} else if bBudget != nil {
				val := *bBudget
				budgets[name] = &val
			}
			// If neither has budget, the effect is unlimited (no entry in budgets map)
		}
		// Clean up empty budgets map
		if len(budgets) == 0 {
			budgets = nil
		}
	}

	// Merge per-effect params (M-EFFECT-REFINEMENT Phase 1).
	// When both rows specify params for the same effect, they should already
	// be equal (the unifier enforces invariance upstream). If they disagree
	// here we conservatively prefer 'a' and continue; this matches the
	// pragmatic union semantics used by the rest of the row algebra and
	// keeps the function total. A mismatch should have been caught by
	// unifyRows before reaching union.
	var params map[string]map[string]string
	if a.Params != nil || b.Params != nil {
		params = make(map[string]map[string]string)
		for _, name := range labels {
			ap := paramsOf(a, name)
			bp := paramsOf(b, name)
			switch {
			case len(ap) > 0:
				cp := make(map[string]string, len(ap))
				for k, v := range ap {
					cp[k] = v
				}
				params[name] = cp
			case len(bp) > 0:
				cp := make(map[string]string, len(bp))
				for k, v := range bp {
					cp[k] = v
				}
				params[name] = cp
			}
		}
		if len(params) == 0 {
			params = nil
		}
	}

	tail := a.Tail
	if tail == nil {
		tail = b.Tail
	}
	if a.Tail != nil && b.Tail != nil && !a.Tail.Equals(b.Tail) {
		panic(fmt.Sprintf("distinct unresolved effect tails %q and %q", a.Tail.Name, b.Tail.Name))
	}
	// A label-free open row is not pure.
	if len(effectLabels) == 0 && tail == nil {
		return nil
	}

	return &Row{
		Kind:    EffectRow,
		Labels:  effectLabels,
		Tail:    tail,
		Budgets: budgets,
		Params:  params,
	}
}

// SubsumeEffectRows checks validation subsumption: every effect required by a
// body (a) must be covered by its declaration (b). This asymmetric relation is
// only for validation; it is NOT function-type compatibility. Function-value
// effect rows remain invariant in Unifier.unifyRows.
func SubsumeEffectRows(a, b *Row) bool {
	if a == nil || (len(a.Labels) == 0 && a.Tail == nil) {
		return true // Pure is subsumed by anything
	}
	if b == nil {
		return a == nil // Only pure is subsumed by pure
	}

	diff := DiffEffectRows(a, b)
	return len(diff.Missing) == 0 && len(diff.ParamMismatches) == 0 && diff.UnresolvedTail == ""
}

// EffectRowDifference returns the effects in 'a' that are not in 'b'
// Result is sorted alphabetically
func EffectRowDifference(a, b *Row) []string {
	if a == nil {
		return nil
	}

	var diff []string
	for k := range a.Labels {
		if b == nil || b.Labels[k] == nil {
			diff = append(diff, k)
		}
	}

	sort.Strings(diff)
	return diff
}

// FormatEffectRow formats an effect row for display
// Returns "! {IO, FS}" for non-empty rows, "" for pure (nil)
// Includes budget annotations when present: "! {IO @limit=5, FS}"
func FormatEffectRow(row *Row) string {
	if row == nil || (len(row.Labels) == 0 && row.Tail == nil) {
		return "" // Pure function, omit effect annotation
	}

	// Sort labels for deterministic output
	labels := make([]string, 0, len(row.Labels))
	for k := range row.Labels {
		labels = append(labels, k)
	}
	sort.Strings(labels)

	// Format as ! {Effect1, Effect2, ...} with optional params and budgets
	result := "! {"
	for i, label := range labels {
		if i > 0 {
			result += ", "
		}
		head := label
		// Include params block if present (alphabetical by key)
		if row.Params != nil {
			if pmap, ok := row.Params[label]; ok && len(pmap) > 0 {
				pkeys := make([]string, 0, len(pmap))
				for pk := range pmap {
					pkeys = append(pkeys, pk)
				}
				sort.Strings(pkeys)
				paramParts := make([]string, len(pkeys))
				for j, pk := range pkeys {
					paramParts[j] = fmt.Sprintf("%s=%s", pk, pmap[pk])
				}
				head = fmt.Sprintf("%s[%s]", label, strings.Join(paramParts, ", "))
			}
		}
		// Include budget annotation if present
		if row.Budgets != nil {
			if budget, ok := row.Budgets[label]; ok && budget != nil {
				result += fmt.Sprintf("%s @limit=%d", head, *budget)
			} else {
				result += head
			}
		} else {
			result += head
		}
	}
	if row.Tail != nil {
		if len(labels) > 0 {
			result += ", "
		}
		result += row.Tail.Name
	}
	result += "}"

	return result
}

// validAuthorityLabel excludes the internal wildcard and requirement-set encoding.
func validAuthorityLabel(value string) bool {
	if value == "" {
		return false
	}
	for i, r := range value {
		if !(unicode.IsLetter(r) || r == '_' || (i > 0 && unicode.IsDigit(r))) {
			return false
		}
	}
	return true
}

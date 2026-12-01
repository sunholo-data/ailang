package ast

import "sort"

// ghostEffects is the canonical set of ghost effects: effects transparent to
// callers. A caller never declares them (they do not propagate through a
// call), so a pure function — a named test body included — may call a
// function that has one. The effect is still enforced at runtime and can be
// erased in release mode. It lives here, at the bottom of the import graph,
// so the effect validator (internal/pipeline) and the test-body lowering
// (test_body_nested.go) read one list.
var ghostEffects = map[string]bool{
	"Debug": true,
}

// IsGhostEffect reports whether name is a ghost effect.
func IsGhostEffect(name string) bool { return ghostEffects[name] }

// GhostEffectNames returns the ghost effects, sorted.
func GhostEffectNames() []string {
	names := make([]string, 0, len(ghostEffects))
	for n := range ghostEffects {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// HasCallerVisibleEffect reports whether an effect annotation list names an
// effect a pure caller could not perform: a concrete, non-ghost effect. A
// ghost effect (Debug) or an effect row variable does not stop a pure test
// body from calling the function.
func HasCallerVisibleEffect(effs []EffectAnnotation) bool {
	for _, e := range effs {
		if !e.IsRowVar && !IsGhostEffect(e.Name) {
			return true
		}
	}
	return false
}

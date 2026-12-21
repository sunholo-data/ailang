//go:build !ailang_lang

package main

import (
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/pkg"
)

// Filling in a todo body with a list literal moves an export's measured type
// from list[int] to [int] (two representations of one list type in the type
// checker). The refresh report must read that as no change, class A, with no
// added or removed lines: the swarm pilot refused it as a breaking change in
// three runs (2026-12-06).
//
// Red mutation (measured): drop the CanonicalSignatures calls in
// classifyCheckpointChange's diffLines; added/removed are non-empty.
func TestCheckpointChangeListSpellingIsNoChange(t *testing.T) {
	meta := func(sigs ...string) *pkg.CheckpointMeta {
		m := map[string]string{messaging.SignatureContractsMarker: ""}
		for _, s := range sigs {
			m[s] = ""
		}
		return &pkg.CheckpointMeta{Package: "cp/core", Signatures: m}
	}
	class, added, removed, _ := classifyCheckpointChange(
		meta("chess/attacks/attacks:func:attacksFrom:(Position\\,int)->list[int]:"),
		meta("chess/attacks/attacks:func:attacksFrom:(Position\\,int)->[int]:"),
	)
	if class != "A" || len(added) != 0 || len(removed) != 0 {
		t.Fatalf("class %q, added %v, removed %v; want A with no diff", class, added, removed)
	}
}

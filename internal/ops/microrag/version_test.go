package microrag

import "testing"

// A chunk cut from a retired prompt is never injected; untagged hits and an
// unresolved active version pass through.
func TestCurrentHitsDropsRetiredPromptChunks(t *testing.T) {
	hits := []SearchHit{
		{Key: "old", Content: "[ns:ailang-syntax] [version:v0.16.20] [section:Open limitations]\nstale"},
		{Key: "new", Content: "[ns:ailang-syntax] [version:v0.16.21] [section:Contracts]\ncurrent"},
		{Key: "untagged", Content: "builtin: _str_len"},
	}
	e := &Engine{ActiveVersion: "v0.16.21"}
	got := e.currentHits(hits)
	if len(got) != 2 || got[0].Key != "new" || got[1].Key != "untagged" {
		t.Fatalf("currentHits = %+v, want [new untagged]", got)
	}
	if got := (&Engine{}).currentHits(hits); len(got) != 3 {
		t.Fatalf("no active version must not filter, got %d hits", len(got))
	}
}

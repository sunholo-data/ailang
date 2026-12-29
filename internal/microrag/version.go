package microrag

import (
	"github.com/sunholo-data/ailang/internal/strutil"
)

// versionTag matches the `[version:vX.Y.Z]` marker tools/index_ailang_syntax.sh
// writes into every ailang-syntax chunk (the prompt version it was cut from).
var versionTag = strutil.NewLazyRegexp(`\[version:([^\]\s]+)\]`)

// currentHits drops hits cut from a teaching prompt that is no longer the
// active one. The index is rebuilt by hand (tools/index_ailang_syntax.sh
// --reset), so it outlives prompt bumps: on 2026-11-30 it was still injecting
// the retired v0.16.20 "Open limitations" table, closed issues and all, into
// every session. A stale chunk is worse than none, so it is never injected.
// Hits with no version tag (builtins, examples, brain notes) are kept, and an
// empty ActiveVersion (it could not be resolved) disables the filter.
func (e *Engine) currentHits(hits []SearchHit) []SearchHit {
	if e.ActiveVersion == "" {
		return hits
	}
	kept := make([]SearchHit, 0, len(hits))
	for _, h := range hits {
		if m := versionTag.Get().FindStringSubmatch(h.Content); m != nil && m[1] != e.ActiveVersion {
			continue
		}
		kept = append(kept, h)
	}
	return kept
}

# `substring(s, 1, n)` "take the rest" loops are quadratic again after #3070 — the checkpoint cache cannot see chained slices

- **Date**: 2026-12-29
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `substring`, `sliceDirect`, `StringData`, `quadratic`, `design_docs/planned/ailang-core-triage/substring-quadratic-scan.md`, `design_docs/planned/ailang-core-backlog.md`
- **Prior row**: `design_docs/planned/ailang-core-triage/substring-quadratic-scan.md` (covers the per-call full-string *scan*; #3070 landed that fix, this is a distinct residual)

PR #3070 (dev `cb8332b9`, `internal/strutil/slice.go`) caches a rune-checkpoint index keyed by string
value, but `substring(s, 1, n)` produces a **fresh string every call**, so `sliceCache.lookup` always
misses and `markOrCheckSeen` marks the new string without an existing index — every call falls
through to `sliceDirect`, which rescans from byte 0. Total work stays O(n²); measured by the
reporter as ~1.8× *slower* than v1.8.0 at 160,000 chars (6.23 s vs 3.39 s), since the old `[]rune`
path was quadratic too but cheaper per call. Reproduced here on the installed v1.8.0 binary
(`62b6b16`): the reported `walk(substring(s, 1, n), n-1, ...)` repro takes 5.5 s at 160,000 chars on
this machine (order agrees with the report; absolute numbers differ by box). The reporter offers the
#3079 remedy: if a string lies inside the memory of a remembered ASCII string it is ASCII too, so
rune index == byte offset and no scan is needed — at the cost of one `unsafe.StringData` use.

Why design-doc, not direct-fix: there are at least three acceptable remedies — (a) the #3079
containment check via `unsafe.StringData` against remembered ASCII parents, (b) recording parent
lineage (`parent, startByte, endByte`) in the cache so a slice-of-a-slice resolves without scanning,
(c) caching derived substrings themselves so a second slice of the same result is a hit — and the
prior row's fix deliberately chose "zero `unsafe`", so remedy (a) reverses a recorded design
decision a reviewer could reasonably contest. It also touches `internal/strutil/slice.go`, which is
the shared `_str_slice` path for both the evaluator and the bytecode VM (semantics-sensitive:
clamping and invalid-UTF-8 U+FFFD parity must hold for the containment fast path too).

Not urgent per the reporter ("not urgent for the PLE harness"); the time-sensitive half of the
report — **a release containing #3070** — is a release-manager lane item, not a design doc, and
should be routed there separately. Note: PR #3070 overtakes our #3079, which now conflicts.

Estimate: n/a (design-doc).

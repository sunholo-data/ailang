# PR #3079 (substring linear scan) is a duplicate of the already-merged #3070 — do not merge

- **Date**: 2026-12-29
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/planned/ailang-core-triage/substring-quadratic-scan.md
- **Searched**: `RuneSlice`, `SliceRunes`, `isASCII`, `substring quadratic`, PR #3070 / #3079 state via `gh pr`, changelog grep in `changelogs/unreleased/`

PR #3079 ("perf(strings): substring by index no longer reads the whole string each time") raced with
PR #3070, which was **merged into `dev` at 2026-12-29 (merge commit `cb8332b9`) before this task
started**. Both fix the same report (`inbox_1798536349463_a8ce6fe1`, triaged in
`substring-quadratic-scan.md`) with competing implementations: #3070 ships `strutil.SliceRunes`
(8-slot, string-equality-keyed checkpoint cache in `internal/strutil/slice.go`, no `unsafe`), while
#3079 ships `strutil.RuneSlice` (4-slot, `unsafe.StringData` address-keyed cache in a new
`internal/strutil/runeslice.go`). The #3070 version is already wired into both live engines —
`internal/builtins/string.go:335` (`strSliceImpl`) and `internal/vm/builtins_string.go:95`
(`builtinStrSlice`) — and its changelog entry `changelogs/unreleased/2026-12-29-substring-linear-scan.md`
is already on `dev`, so the fix rides the next release with no further action.

**Why #3079 must not be merged:** GitHub reports it `mergeable: CONFLICTING / DIRTY` against `dev` —
it rewrites the same two engine files #3070 already fixed and re-adds a changelog file that now exists
with different content. Merging it would regress a CI-green, reviewed fix with a second, parallel
cache (4 slots vs 8, `unsafe` address comparison vs plain string equality) for zero user-visible gain.

**Residual delta (the only thing #3079 does that #3070 does not):** `internal/eval/builtins_string.go`
(`registerStringPrimitiveBuiltins`, `_str_slice`) still has the old `[]rune(s.Value)` per-call copy on
`dev`. It is a third copy of the same logic, reachable only via `eval.CallBuiltin` / VM
`OpBuiltinTrap`; both engines' real paths go through the fixed spec registry or the native VM table.
If anyone ever judges that copy worth touching, the fix is a 1-line, 1-file direct-fix — swap the
`Impl` body for `strutil.SliceRunes(s.Value, start.Value, end.Value)` — inside DIRECT_FIX thresholds
(≤2 lines, 1 file). Not urgent: no measured hot path reaches it.

**Recommendation:** close PR #3079 as a duplicate of #3070 without merging; the PLE-harness need is
already satisfied on `dev`. The lint idea in #3069 remains open as a separate report.

# List pattern on `string` produces no "strings are not lists" hint

- **Date**: 2026-09-15
- **Class**: feature (DX — the error is correct, the message is unhelpful)
- **Recommend**: design-doc
- **Searched**: `list pattern`, `strings are not lists`, `cannot unify string with`, `DX-17` across `design_docs/` — none found. The DX-17 docs (`implemented/v0_6_2/m-dx17-list-normalization-bug.md` and the v0_6_0 pair) cover TList↔TApp("list",…) unification, not this message gap; `m-prompt-footguns-to-diagnostics.md` (v0_30_0) covers the dot-notation-on-string footgun, a different diagnostic.
- **Estimate**: ~15 lines in 1 file (exceeds DIRECT_FIX_MAX_LINES=2 → row 6)

**Repro verified on this checkout** (v1.0.0-rc.5-31-g8d1b21319+): `match s { "" => 0, c :: rest => 1 }` on a
`string` param fails with `type unification failed at [list pattern]: cannot unify string with [α2]`, rc=1 —
exactly as reported. This is the #1 recurring type error in the 57-benchmark fine-tune harvest under 2k
compact prompts, where Haskell/OCaml `string = [char]` priors fire; without a hint, 12B models retry list
patterns or invent nonexistent std/string destructuring helpers. The proposed hint's API references check
out: `chars`, `charAt`, `substring` all exist in `std/string.ail`.

**Mechanism**: the constraint is created in the `*core.ListPattern` case of `checkPattern`
(`internal/types/typechecker_patterns.go` — the `Path: []string{"list pattern"}` constraint the report cites
is at :372), but the message is actually formatted in `unifyFailure` (`internal/types/ambiguous_ctor_cause.go:75`,
the single choke point for failed `TypeEq`s, alongside the existing `explainCtorFailure` special-case). The
fix must detect: path contains "list pattern", and after substitution one side is `TCon("string")` while the
other is `TList` — a predicate helper plus error wrapping, ~15 lines including a test. **Why design-doc, not
direct-fix**: (a) the estimate exceeds the 2-line threshold; (b) the report's named site
(`typechecker_patterns.go`) is where the constraint is *born*, but the natural formatting site is
`unifyFailure` — placement is a real decision (pre-empting at the pattern site skips the fresh-tyvar round
trip and fires earlier; hooking `unifyFailure` catches substituted types but only at solve time); and (c) the
hint text is agent-facing diagnostic surface that feeds the fine-tune harvest, so wording deserves the same
review the `importHint` clauses got (M-AGENT-ERGONOMICS went through a design doc).

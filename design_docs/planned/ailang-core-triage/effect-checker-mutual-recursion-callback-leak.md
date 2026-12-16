# Effectful callback to std/list `map` silently accepted when the callee is in a mutually recursive group

- **Date**: 2026-11-15
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: "mutual recursion", "letrec" + "effect", "SCC" across design_docs/; read `design_docs/implemented/v1_0_0/m-effect-row-var-unification.md` (+ validation doc, the closest prior art — it exercises "recursive multi-effect functions" but does not rule on this shape); read the sibling triage rows `effectful-callback-misread-as-name-collision.md` (diagnostics-only, different defect), `effect-checker-let-shadowing.md` and `stored-lambda-effects-charge-enclosing-fn.md` (both in `collectRequiredEffects`, a different pass); grep'd `ailang-core-backlog.md` for effect rows — none cover SCC pre-binding. none found for this exact gap.
- **Estimate**: omitted (design-doc route)

**Why (mechanism verified in code, repro + differential confirmed on v1.0.0, commit 32083c8):**
The report is accurate and reproducible. With `a`/`b` mutually recursive, `ailang check`
passes and the program runs; with `b` moved out of the group (non-recursive), check rejects
with exactly the quoted error (`argument 1 of 'map' performs {FS}, but 'map' takes a pure
function there — use mapE`, surfaced as `failed to unify parameter 0: failed to unify effect
rows: row {FS, ...εN} carries labels [FS] which the closed row {} does not permit`).

**Mechanism:** `inferLetRec` (`internal/types/typechecker_functions.go:273`) pre-binds every
member of the recursive group to a **fresh `TVar`** (`bindingTypes[binding.Name] =
ctx.freshTypeVar()`) and only adds the `TypeEq` constraint pinning it to the real (annotated)
`TFunc2` after all bodies in the SCC are inferred. So while `a`'s body is being inferred, the
callee `b` inside the callback `\p. b(p, depth)` is an unresolved variable: the callback's
latent effect row stays open, and at the `map` application it unifies with `map`'s closed
pure callback row — closing that row variable to `{}` before `b`'s declared `! {FS}` ever
flows into it. Nothing re-checks the application after the SCC's substitution is solved, so
the FS effect vanishes from the callback row. This confirms the reporter's hypothesis
("effect row of b still an unresolved variable while its SCC is being checked") almost
literally. Outside recursion, `b` resolves through the module env to its generalized
declared scheme, and `applicationEffectRow`/row unification see the concrete `{FS}` row and
report it. Note the fix cannot simply route same-module callees through declared signatures
at inference time without care: V25 of `m-effect-row-var-unification.md` documents that the
effect-validation pass deliberately prefers declared rows over CoreTypeInfo because of
recursive-call "contamination" (commit 71b610d68) — the same recursion that causes this bug
motivated a prior ordering decision in the sibling pass.

**Why design-doc, not direct-fix:** (a) the change is a semantics-bearing fix in the shared
row algebra / constraint ordering — where the callback row is pinned relative to SCC solving
(pre-bind declared rows for annotated group members, vs. a post-SCC re-check pass, vs.
deferring the app-constraint publication) has at least three defensible shapes with
different soundness and inference-order tradeoffs (rubric row 3); (b) it must not regress
the #616/#1091 fixes and the contamination ordering in `validate_effects.go` (rubric row 4
— effect-gate contract); (c) the blast radius spans `inferLetRec`, the application-row
publication/solve path in `internal/types/typechecker_app_effects.go`, and tests
(v0.61.1 and v1.0.0 both affected — this is a long-standing hole, so corpus re-validation
of examples/std is warranted, as the row-var-unification sprint did).

**Severity:** genuine static soundness hole in the effect gate (same family as #616, P0):
a function can launder FS through a HOF callback that its signature doesn't declare, and
`ailang check` says "No errors found". Runtime caps backstop only when the host withholds
grants. Reporter found it in real code (`docparse` `docx_embedded.ail`) and worked around it
with `mapE` — the practical mitigation until fixed.

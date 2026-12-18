# Type-check step cost: fully-annotated recursive cycles are checked as a group (~40k steps), and string interpolation is expensive per use

- **Date**: 2026-12-10
- **Class**: bug (performance contract of the WASM step gate)
- **Recommend**: design-doc
- **Searched**: `recursive`, `interpolation`, `typecheck step budget`, `SCC`, `strongly connected`, `generalize` across design_docs/ (planned/implemented/deferred); `#2361` in ROADMAP.md and triage-mission-log.md; `cycles.go` in internal/types. No existing doc rules on either finding — `wasm-typecheck-step-ceiling-662.md` covers the budget mechanism (step ceiling vs wall-clock), not where the steps go; `internal/types/cycles.go` is ADT declaration cycles only. `#2361` ("check polynomial in expression depth and `let` count") is an open GitHub issue, not a design doc, and the reporter explicitly separates both findings from its "free variables recomputed at each let" profile.
- **Estimate**: omitted (design-doc)

## The report (ailang-parse, measured on WASM v0.64.1 via `typeCheckSteps`)

Two distinct checker-cost findings that make idiomatic code the expensive path under the
100k-step module gate (wall-clock rationale, #662):

1. **A recursive cycle of fully-annotated functions costs ~40k steps as a group.**
   `docparse/services/eml_parser.ail` (89,374 steps) contains the cycle
   parseEml → emlParseBody → emlParseMimePart → emlParsedAttachmentBlocks →
   emlParseAttachmentContent → parseEml. Stubbing *any one* member saves ~40k (45%),
   while the next-largest function outside the cycle saves 4.6k — so the cost is checking
   the SCC jointly, not any single body. Every member has a full signature, so each could
   in principle be checked against the others' declared schemes independently. The only
   user-level workaround is threading a parser function through five signatures to break
   the cycle.
2. **String interpolation costs thousands of steps per use.** An 11-line `fmtNum` with 4
   interpolations costs 4,918 steps; rewritten as `join("", [...])` with `show(whole)`
   bound once it drops to ~1,900. A 9-entry replaceMany list costs 7,949. `++` on strings
   is rejected (lists only), so interpolation *is* the documented idiom
   (`internal/types/instances.go:131`, `internal/types/typechecker_operators.go:106`
   both tell users to use `"${a}${b}"`), yet its checker cost makes it the slow path.

## Why design-doc, not direct-fix

- **Finding 1 changes checker semantics for recursive groups.** Today each member of the
  group is inferred together and generalized at the end (`internal/types/typechecker.go`,
  `generalize(fnType, EmptyEffectRow())` before extending the env). Checking annotated
  members independently against declared schemes — or memoizing per-SCC generalization —
  is a semantics decision with failure-ordering and error-message consequences, and there
  is more than one acceptable design (per-member scheme check; SCC generalization cache;
  request that reporters break cycles). Row 3/4 of the rubric.
- **Finding 2's desugaring is fixed at parse time.** `internal/parser/parser_literals.go`
  (`parseInterpolatedString`) desugars `"${expr}"` into chained `concat_String` calls with
  each expression wrapped in `show()`. Any fix (hoisting shared show calls, a cheaper
  concat-const shape, or counting desugared nodes differently in the step budget) touches
  the AST shape users type-check against and interacts with the step-count contract that
  `wasm-typecheck-step-ceiling-662.md` says must be versioned. More than 2 lines, more
  than one file. Row 5/6.
- **A step ceiling turns this from a nicety into a correctness issue.** Once ailang-parse
  gates modules at 100k steps, checker-internal accounting choices decide which programs
  load at all — exactly the "what is a step" question the #662 triage row already flagged
  as needing a decision.

## What the doc should decide

1. Whether annotated `let rec` groups are checked member-by-member against declared
   schemes (and with what guarantee the annotation is consistent with the group), or a
   per-SCC generalization/substitution cache is added.
2. Where the interpolation cost actually comes from (per-`show` re-check? per-free-variable
   recompute à la #2361?) — the report's probe harness and the stubbing method can seed
   that measurement; native `ailang check` step counts would make it CI-visible (ask 3 of
   the #662 triage row).
3. Whether the step budget counts the desugared interpolation AST or a pre-desugar node
   count, so idiomatic code is not structurally penalized.
4. Cross-reference: which sub-parts of finding 3's let-recompute profile belong to #2361
   and should be folded there rather than here.

TRIAGE_FILE: design_docs/planned/ailang-core-triage/typecheck-annotated-rec-cycle-and-interpolation-cost.md
RECOMMEND: design-doc

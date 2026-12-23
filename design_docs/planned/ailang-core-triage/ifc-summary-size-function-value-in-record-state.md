# IFC summary-size limit still trips on function values held in record state (ohmyailang ui.ail)

- **Date**: 2026-12-23
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `information-flow analysis limit`, `summary size`, `callable requirements`, `function value`, `ifc`, `record field` across design_docs/; read the two closest docs in full (below). Also read `internal/types/ifc_analysis_limits.go` and `internal/types/ifc_summary_local.go`.
- **Estimate**: omitted (design-doc)

**The report.** Building `sunholo-data/ohmyailang` `ui.ail`, the checker fails with
`information-flow analysis limit exceeded (summary size) while analysing function sessions; callable requirements could not be verified`
on both v1.5.0 (7e86a51) and a source build of dev d53e0d05c. The trigger: a `Launch`
record field `fresh: () -> Result[string, string] ! {FS, Clock}` that `submit()` calls
(`let start = u.launch.fresh; match start() …`). Replacing the field with plain data made
the module check. The reporter could not minimize: a 20-line file with the same shape
checks fine, so file scale matters. The message names the function but not the value or
the limit, which made it hard to act on.

**Why design-doc, not duplicate or direct-fix.** Two implemented docs already ruled on
this pass's blowups: [M-IFC-RECURSIVE-LAMBDA-FOLD](../v0_57_1/m-ifc-recursive-lambda-fold.md)
(v0.57.1) folds lambdas that reach themselves through recursion and added the 64 KiB
`ifcSummaryBytes` size limit as defence in depth, and
[M-IFC-DATA-CALLABLE-PRUNE](../v0_57_2/m-ifc-data-callable-prune.md) (v0.57.2) prunes
callables from values of function-free declared types — but its conflict surface
deliberately **keeps** "record fields and list elements of *function type*"
(`TestIFCPrune_FunctionListKeepsDemands`), and the fold doc leaves "lambdas returned or
stored in records and lists" unchanged unless they reach themselves. The report
reproduces on v1.5.0 / dev d53e0d05c, both post-dating both fixes, so this is a
**residual shape neither doc covers**: a function-typed record field held in program
state and called from another function pushes one function's canonical summary past the
cap — only at file scale, so the growth mechanism (likely nested instances of the
stored lambda accumulating per fixed-point round or per call site) is not yet
characterized, and there is no small repro to test a remedy against. Code anchors:
the limit is raised at `internal/types/ifc_summary_local.go` (`summariseModule`,
`ifcSummaryBytes` check) and rendered at `internal/types/ifc_analysis_limits.go`
(`ifcAnalysisLimit.diagnostic`).

**What the design doc must decide** (more than one acceptable way, soundness-sensitive
area — `internal/types` is explicitly guarded):
1. Remedy for the stored-function shape: extend `foldSelf` to instances reached through
   record fields, extend the prune (hard: a function-typed field must keep its demands),
   or accept the limit and make the failure actionable. Each trades precision against
   termination/size in the callable domain.
2. Diagnostic surface: name the binding/value and the measured summary size against the
   64 KiB cap (the v0.57.2 doc's DX note 1 only got as far as naming the function; the
   suggestion text still points at "closures passed to list functions", which does not
   match this shape).
3. Include a minimization step: the reporter could not shrink it, so the doc should
   charter reproducing the growth deterministically (per-round fingerprint dump, as
   M-IFC-RECURSIVE-LAMBDA-FOLD's V5 did) before choosing the remedy.

The reporter's own workaround (plain data instead of the callable field) is already
applied and unblocks them; the fix is wanted because storing a callback in program state
is ordinary app code, and the current failure names neither the value nor the limit.

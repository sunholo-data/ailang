# IFC summary-size limit trips on ordinary mutual recursion (eval/callFn), not just runaway chains

- **Date**: 2026-12-24
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `information-flow` over `design_docs/`; `summary` + `ifc`; `ls design_docs/planned/ | grep -iE "ifc|effect|analysis"`; read `design_docs/planned/v0_57_1/m-ifc-recursive-lambda-fold.md`, `design_docs/planned/v0_57_2/m-ifc-data-callable-prune.md`, `internal/types/ifc_analysis_limits.go`, `internal/types/ifc_summary_local.go` (`summariseModule`)
- **Related**: `design_docs/planned/v0_57_1/m-ifc-recursive-lambda-fold.md` (implemented — introduced both the fold and this 64 KiB bound), `design_docs/planned/v0_57_2/m-ifc-data-callable-prune.md` (implemented — added the function name to the limit message)

The 64 KiB bound (`ifcSummaryBytes`, `internal/types/ifc_analysis_limits.go:14`) was added by
M-IFC-RECURSIVE-LAMBDA-FOLD as defence-in-depth behind its fix, and that fix is explicitly partial: its
conflict surface states "the fold only cuts instances of the *same* literal". The reported shapes are
growth the fold does not cover — `eval`/`callFn` **mutual** recursion where `callFn` passes lambdas to a
helper with a function parameter (a cross-lambda cycle λ1 ⊃ λ2 ⊃ λ1 never folds, because no literal is
nested inside *itself*), and a self-recursive call passing a record rebuilt with `++` from the
accumulator, which can merge more callable material into the summary every fixed-point round
(`summariseModule`, `internal/types/ifc_summary_local.go:393`, panics at :412 when the fingerprint passes
64 KiB). Both shipped versions (v1.5.0 `7e86a51`, v1.6.0 `b46eb52`) postdate the fold, so this is a
residual of an implemented design, not a duplicate of it. There is more than one acceptable remedy —
extend the fold to mutually-recursive lambda cycles (SCC-style), canonicalise/abstract nested instances,
or restructure how record rebuilds contribute callables — and each changes which programs `check`
accepts in security-sensitive `internal/types/` (rows 3 and 4; far beyond 2 lines / 1 file). The DX ask
(name the parameter or callable that grows, not just the function) extends the diagnostic contract added
by M-IFC-DATA-CALLABLE-PRUNE and belongs in the same design.

**Caveat for the designer:** the cited repro `bench/ailang_gaps/ifc_summary_size.ail` (commit `bd1baaf`)
is **not in this checkout** (shallow clone, single commit `6797681c`); it must be re-obtained first. Three
small repros I wrote from the report's description (mutual recursion + lambda-to-function-param helper;
`++` record rebuild; a two-lambda cross-cycle through a helper) all **pass** on the installed binary
(`8ae0ccf`), matching the reporter's own finding that standalone copies pass — the trigger appears to need
full-module context, so step 1 of any design is pinning a repro in-tree. The reporter's stated
workarounds (evaluate arguments before dispatch, precedence numbers instead of function parameters, move
the record build into a helper) are useful acceptance tests for whatever fix is chosen.

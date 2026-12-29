# `ailang run` prints the STRICT_FALLBACK_001 lint to the person running the program, even with `--quiet` and for dependency code

- **Date**: 2026-12-24
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `grep -ril "strict.?fallback" design_docs/`, `grep -in "strict-fallback" design_docs/planned/ailang-core-backlog.md`, `grep -rln "STRICT_FALLBACK" design_docs/`, backlog and triage dir listing — none found ruling on run-time lint visibility
- **Estimate**: omitted (design-doc route)

The mechanism is located: the compile pipeline attaches `STRICT_FALLBACK_001` diagnostics to the shared `result.Warnings` channel for **every compiled module, including path-dependency modules** (`internal/pipeline/pipeline_module_phases.go` loops all `sortedModules`; `internal/pipeline/pipeline_single.go` covers the single-file route), and `ailang run` unconditionally dumps that whole channel to stderr — `internal/runner/run.go` (`for _, warning := range result.Warnings { fmt.Fprintf(os.Stderr, ...) }`, the loop just before entrypoint resolution, ~line 279). `--quiet` is not consulted there; it only gates the caps auto-grant disclosure (`opts.ExplicitQuiet`) and progress lines. So an author's lint, written for `check`/`test`/`publish` consumers, reaches a downstream program's stderr on every start — nine lines for a two-`Ok`-branch dependency is plausible (detector fires per Ok-branch per call site class, across dep modules).

This is **not** a two-line direct fix, for two reasons the skill's traps flag:

1. **More than one acceptable remedy (row 3).** Options include: gate all `result.Warnings` behind `--verbose`; tag warnings with an audience/channel (author-lint vs runtime note) and filter at the runner; suppress warnings originating in dependency (non-entry) modules; move lint-class detectors out of the run pipeline entirely. These are visibly different CLI contracts and someone could reasonably pick differently.
2. **STRICT_FALLBACK_001 is not alone on that channel (row 4/5 in spirit).** `DetectArgOrderWarnings`, `DetectTakeAfterFlatMap`, `DetectJSONIntArm`, `DetectMapKeyWarnings`, `DetectDeprecatedUses`, `DetectMovedImports`, `DetectTypeNameWarnings` and bridge warnings all ride the same `result.Warnings` print loop. Fixing only STRICT_FALLBACK_001 leaves the same bug for every other author-facing lint, and fixing the channel instead is a public-surface (CLI output contract) decision spanning runner + pipeline + docs — well past 2 lines / 1 file.

The existing `design_docs/implemented/v1_0_0/m-check-strict-fallbacks.md` governs the detector's semantics (`@allow_empty_ok`, publish-boundary promotion in `internal/check`) but is silent on which CLI commands display the warning, so this is a genuine gap, not a duplicate. The doc's own KPI framing treats the diagnostic as author-facing, which supports the reporter's expectation rather than contradicting it.

Suggested design-doc scope: define a lint-vs-runtime-diagnostic policy for the `Warnings` channel (which detectors are author-facing), where each class is shown (`check`/`test`/`publish` always; `run` only under `--verbose` or never), and whether dependency-module warnings are suppressed for entry runs; include `batch`/`bytecode` runners (they already dedupe warnings — `internal/runner/batch_bytecode_warn_test.go`) and the `--json` shape.

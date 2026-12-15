# `ailang fmt` scales superlinearly (~cubic) with module size — unusable on 1,000+ line modules

- **Date**: 2026-12-15
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `fmt`/`formatter`/`format` in design_docs/, `quadratic`/`cubic`/`superlinear`/`performance regression`, and the full `design_docs/planned/ailang-core-triage/` listing. Closest hit is `design_docs/planned/ailang-core-triage/fmt-roundtrip-interpolation-defect.md` — a round-trip *correctness* defect, unrelated to scaling. `design_docs/implemented/v0_32_0/m-fmt-dialect-alignment.md` introduced the formatter and its fail-closed guards but rules nothing on complexity. **None found for performance scaling.**
- **Estimate**: omit (design-doc)

## The report (verified at HEAD 5e6ece482 and v1.0.0-134-g06a47fd44)

N copies of a trivial 6-line function, then `ailang fmt --check`:
25 fns/153 lines → 0.09 s; 50/303 → 0.40 s; 100/603 → 2.94 s; 200/1,202 → 23.3 s. ~8x per
doubling ≈ cubic; expected linear. Impact: `ailang-parse`'s `dxf_writer.ail`, `dxf_parser.ail`,
`xlsx_generator.ail` (1,000–1,600 lines each) don't finish in minutes, so that repo dropped `fmt`
entirely. Found during ple-harness DXF/IFC writer work.

## Triage-time verification note (matters for whoever picks this up)

This triage could **not** reproduce: the environment has no Go toolchain (shallow clone, build
impossible), and the locally installed binary predates the regression — v1.0.0 / 32083c8
(2026-12-09) runs the same repro **near-linearly** (N=50→0.04 s, 100→0.08 s, 200→0.13 s,
400→0.35 s on this machine). The report is still credible (two independent verification points,
clean builds, consistent 8x-per-doubling), and the stale-binary result is useful: it brackets the
introducing change to the commits between `v1.0.0` and `v1.0.0-134-g06a47fd44`. A `git bisect` over
that range with the repro script is the fastest path to the culprit commit and should be step 1 of
any sprint.

## Why design-doc, not direct-fix

- **Mechanism not yet pinned.** Static reading of the current pipeline (`cmd/ailang/fmt.go`
  `formatOne`: parse → `AttachComments` → print → re-parse → `cmp.Diff`) surfaces plausible
  suspects but no confirmed one: (a) `inlineWidth` (`internal/format/width.go`) constructs a fresh
  measurement printer and re-renders the whole subexpression at every `exceedsWidth` call site
  (`expr.go` `letIn`, `decl.go` equation-body / top-level-let-value paths) — repeated re-rendering
  of growing subexpressions is the obvious superlinear candidate; (b) `hasAnyAttachment`
  (`internal/format/format.go`) linear-scans all attachment maps per owner, O(attachments × nodes)
  — but the zero-comment repro rules this out as the *primary* cause; (c) the two parses and the
  `cmp.Diff` round-trip gate are linear for equal ASTs. Only a profile (or bisect) distinguishes.
- **Multiple acceptable remedies** (row 3): memoize/budget width measurements vs restructure the
  measurement printer; fix at the print layer vs parser layer depending on where the profile lands;
  plus the policy question of whether `fmt` gains a module-size guard or CI perf gate. Someone
  could reasonably disagree between these.
- **Spans more than one file** (row 5): `internal/format/width.go` plus its call sites in
  `expr.go`/`decl.go`, possibly `internal/parser/`, plus tests — far beyond 2 lines in any case.
- The repro numbers imply per-function work grows O(N²) even for N *independent* decls, so the
  fix likely involves a per-file accumulation (shared index, growing buffer scan, or repeated
  whole-file work per decl) — worth stating as a design constraint rather than discovering it
  mid-sprint.

## Notes for whoever picks it up

- Step 1: bisect `v1.0.0..v1.0.0-134-g06a47fd44` with the repro (the report's 6-line function
  generator). A culprit commit likely names the mechanism immediately.
- Step 2: `go test -bench` or `pprof` on `formatOne` for one 200-function file to split cost
  across parse / attach / print / re-parse / diff — the fix's home depends on this split.
- The invariant to preserve: fail-closed round-trip verification and comment attachment are
  load-bearing (see `fmt-roundtrip-interpolation-defect.md` for how subtle the gate is); a perf fix
  must not weaken the `ResolveAsBuiltin`/round-trip contracts, and the roundtrip corpus sweeps in
  `internal/format/` should stay green.
- Acceptance: 1,600-line module formats in well under a second; add a scaling regression test
  (e.g. time-bounded benchmark or growth-ratio assertion) so this class can't silently return.

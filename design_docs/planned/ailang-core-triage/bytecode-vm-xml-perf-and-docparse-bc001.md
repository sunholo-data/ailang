# Bytecode VM 2.1x slower than evaluator on XML traversal + docparse BC001 blockers (perf report from sunholo/docparse profiling)

- **Date**: 2026-09-15 (report is dated to the v0.73.0 + AILANG v1.3.0 profiling run)
- **Class**: feature (performance investigation with three bundled observations)
- **Recommend**: design-doc
- **Searched**: `bytecode`, `docparse`, `zip.listEntries` / `__zip_`, `__xml_nodeKind`, `makeXmlAttr`, `Environment.Set` / `NewChildEnvironment`, `BC001`, `Phase 2E` (grep over `design_docs/`, `internal/`, `std/`)
- **Existing coverage found**: `design_docs/planned/v0_55_0/m-vm-coverage-letrec-prelude-bridge.md`, `design_docs/planned/v0_55_0/m-vm-quick-wins.md`, `design_docs/implemented/v0_11_0/m-bytecode-xml-builtins.md`, `design_docs/implemented/v0_12_0/m-perf6-runtime-hotspots.md`, `design_docs/planned/ailang-core-triage/docparse-dockerfile-bump-pin-max-memory.md`

The report bundles three findings of different weights, and they do not all deserve the same
route. **Finding 1 (BC001 builtins) is already covered**: `_zip_listEntries` / `_zip_readEntry` /
`_zip_createArchive` are FS-effectful **Phase-2E** builtins that
`m-vm-coverage-letrec-prelude-bridge.md` (V40, and its line-402 note "already scoped elsewhere")
explicitly leaves as documented fallbacks, and `__xml_nodeKind` is unported because XmlNode is
opaque to the converter — recorded verbatim in `internal/bytecode/compiler/pure_unported_test.go`
and mapped to `bytecode.ReasonOpaque` in `internal/vm/builtin_coverage_test.go:35`. Nothing new to
decide there beyond the report confirming a real workload (full docparse) is blocked by the
long-known residue. **Findings 2 and 3 are the real content and are not ruled on anywhere**:
live profiling shows the bytecode VM running pure XML/ADT traversal (extractBodyBlocks,
word/document.xml, 100× --batch, zero fallbacks) at **1.19 s vs 0.57 s on the evaluator** — a
2.1× regression that contradicts m-vm-quick-wins' premise that the VM is the fast path — with
alloc_space split ~50% in `parseXmlChildren` (`makeXmlAttr` 22.5%, `encoding/xml.rawToken` 10.9%,
`makeXmlElement` 9.0%) and ~27% in evaluator env churn (`Environment.Set` 17.1%,
`NewChildEnvironment` 5.3%, `matchPattern` 2.7%). Fixing either side has **more than one
acceptable way in** (VM dispatch/allocation profiling vs evaluator-side env/record-churn
reduction vs declaring evaluator-first for this workload class), so this is row 3:
design-doc. The doc should extend or supersede the still-open Phase 2 of
`m-vm-quick-wins.md` rather than fork it — that doc's dispatch-loop claim ("nothing here
touches the VM dispatch loop") is exactly the surface the new data points at.

Routing notes for the design-doc author:

1. **Split finding 1's DX item out as a candidate direct-fix.** The `--batch --bytecode`
   evaluator-bridge warning re-emitted per file is a warning-dedup bug in the runner
   (`internal/runner/entrypoint.go` emits the fallback warning per run; scope warnings already
   dedupe per process via `internal/pipeline/import_scope_warnings.go:22`). It should not wait on
   the perf doc.
2. **Anchor the perf work to the workload, not the microbenchmark.** m-vm-quick-wins' 40×-faster
   claim was measured on its own corpus; the new data is recursive ADT/record-heavy traversal.
   The doc should say which workloads --bytecode is *for* (the report's own ask: "before
   recommending --bytecode for docparse") and treat `xml_walk_perf.ail` — already a known
   DIVERGE/fallback fixture in m-vm-coverage V28/V40 — as the natural repro.
3. **The env-churn half is evaluator-side, not VM-side.** `Environment.Set` at 17.1% of
   alloc_space in a pure-functional workload is a real allocation-reduction design question
   (child-env sharing, record interning, `makeXmlAttr`/`makeXmlElement` churn in
   `internal/builtins/xml_serialize.go`) — historically adjacent to
   `m-perf6-runtime-hotspots.md` (v0.12.0) and `m-foldl-cons-cost-model.md` (v0.52.0); cite
   them rather than re-derive.
4. **The shipped workaround is already triaged.** `--max-memory 384MB` in docparse --batch is the
   downstream execution of `m-v1-memory-footprint.md` rulings, tracked separately in
   `design_docs/planned/ailang-core-triage/docparse-dockerfile-bump-pin-max-memory.md` — do not
   fold it into this doc beyond citing it as the stopgap this perf work would retire.

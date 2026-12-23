# Bytecode VM: port `__xml_getAttrMap` (docparse is evaluator-only) and stop recompiling the image per batch item

- **Date**: 2026-12-23
- **Class**: feature (gap 1: unwired builtin) + bug (gap 2: per-item recompile) in one report
- **Recommend**: design-doc
- **Searched**: `getAttrMap`, `CompileBytecodeFromResult`, `unportedPure`, `M-BYTECODE-BATCH`, `shared-image`, `evaluator-only` — none found; backlog row exists only for the analogous `ailang test` double-compile (`ailang-core-triage/inline-test-per-case-recompile-1328.md`, already implemented v0.52.2)
- **Estimate**: gap 1 ≈ 60–90 lines across 3 files (`internal/vm/builtins_xml_query.go`, `internal/bytecode/builtin_names.go`, `internal/vm/builtin_coverage_test.go`); gap 2 ≈ 40–60 lines across ≥2 files (`internal/runner/vm.go`, `internal/runner/batch.go`)

**Gap 1 — `__xml_getAttrMap` unported.** Verified: it sits on the `unportedPure` ratchet
(`internal/vm/builtin_coverage_test.go:33`) with reason `opaque-type`. `AdaptReason`
(`internal/bytecode/builtin_adapt.go`) returns on the first non-convertible *parameter*, so the
`XmlNode` param (a named `TCon` the generic adapter doesn't know) masks the second blocker: the
`Map[string,string]` result, which is `ReasonMap` ("map signatures require a native port") — so
the adapter tier can never cover it either way. The fix is a native VM port following the existing
`__xml_getAttr` pattern in `internal/vm/builtins_xml_query.go` (bytecode ADT in → walk
`Element` attr list → `bytecode.NewMap` out), plus a `BuiltinNames` registration and a
`unportedPure` deletion. Note `internal/vm/convert_map.go` already has eval↔VM map conversion, so
the pieces exist. This was an explicit, deliberate leftover of M-VM-PURE-BUILTIN-COVERAGE
(`design_docs/implemented/v0_51_0/m-vm-pure-builtin-coverage.md`), not an oversight — the ratchet
keeps the gap measured, and M-BUILTIN-VALUE-CLOSURES (v0.60.3, §"out of scope") reaffirmed that
wiring unported builtins belongs to that lineage, not to a drive-by. Three files and a
parity-test matrix is past the direct-fix gate: **design-doc**.

**Gap 2 — batch recompiles the image per item.** Verified: `tryRunEntryViaVM`
(`internal/runner/vm.go:191`) calls `CompileBytecodeFromResult` on every invocation, and
`ExecuteBatchItem` (`internal/runner/batch.go:155`) threads the same pipeline result into every
item — its own comment claims the compile is "cheap relative to per-item runtime setup". The
reporter's measurement (37 files: 1.4 s vs 23.6 s, ≈0.6 s compile per item) refutes that premise;
the comment is stale and should be corrected by whichever change lands. The fix needs a decision:
hoist one compile into the batch loop and thread the shared `*bytecode.BytecodeImage` through
`ModuleExecParams` (the image is read-only per `vm.NewVM(img)` run — each item builds a fresh
machine — so sharing looks mechanically safe), or memoize by pipeline-result identity. It also
interacts with the strict-mode guard (`img.Validate` + `EvalOnlyReachable` run after compile and
are per-item today; hoisting must not weaken BC001). More than one acceptable shape and ≥2 files:
**design-doc**.

**Scope note for the eventual doc:** the report's second unwired builtin,
`__ai_call_media_result`, is an *effectful* Phase-2E builtin deferred by design (its own error
message says so) — out of scope for the pure-builtin port; the doc should state that
deliberately rather than absorb it. The reporter also correctly flags that strict mode reports
only the first blocker per chain (`EvalOnlyReachable`), so the doc should plan for the
xml-query family (`__xml_mapChildren`, `__xml_foldChildren*`, `__html_parse*` — all
`ReasonOpaque` on the same ratchet) to be triaged together rather than one port per report.

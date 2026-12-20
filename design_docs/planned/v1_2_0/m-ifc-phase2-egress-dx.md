# IFC Phase 2: Opt-In Egress Policy & DX Follow-Ups

**Status**: Planned
**Target**: v1.2.0
**Priority**: P1 (High — closes opt-in stdlib egress gap #2591 and aligns #2131 implicit-flow/DX ergonomics)
**Estimated**: ~5 days across 3 independent phases (egress policy ~2d; implicit-flow parity ~2d + corpus triage; DX/JSON/label-join ~1d for `check --package --json` + separate parser design note if label-join grammar expands)
**Dependencies**: M-IFC-CROSS-MODULE (#2185, landed), #2187 (inferred parameter demands via `applied`, landed), #2196 (composite shapes, landed), #2627 (`IFCTypesDigest`, landed), #2628 (`IFCTypes` refinements, landed). All verified at HEAD `7de37dd72` (`cacheKeyVersion = "v21"`).
**Change class**: **Type-system / IFC semantics change — security-sensitive** (`internal/types/` is treated as security- and semantics-sensitive per AGENTS.md; quorum review recommended before sprint planning)

**Source**: GitHub issues #2591 (`docparse`) and #2131 (`specstore` DX follow-ups).

> **Scope note (no duplication)**: This doc **does not** re-design cross-module label/refinement propagation — that is owned by [`m-ifc-cross-module-labels.md`](../m-ifc-cross-module-labels.md), whose M1–M4 (`#2185`), `#2187`, `#2627`, and `#2628` items are already implemented in this checkout. It also **refines and updates** [`m-ifc-applied-egress-implicit-flow.md`](../v1_1_0/m-ifc-applied-egress-implicit-flow.md) (dated 2026-12-15) for v1.2.0 reality: Phase 1 (`#2187`) has already landed (see Verification Log V1), and the stdlib egress table below includes newly added Wave 7–8 exports (`std/ai.callSpeechWithUsage`, `std/ai.stepWithOptions`, `std/ai.embedBatch`, `std/net.httpRequestWith`, `std/net.httpRequestBytesWith`, `std/stream.httpStreamPost`, `std/stream.sseConnect`, `std/stream.withStream`, `std/stream.withSSE`, `std/stream.asyncExecProcessLines`, `std/stream.asyncExecProcessStream`, `std/process.execWith`).

## Problem Statement

Static IFC labels are enforced within modules and across module boundaries (declared and inferred demands, labelled types, and refinements in `IFCTypes`), yet two practical gaps block production use by `docparse` and `specstore`:

1. **#2591 (`docparse`) — No opt-in egress policy for stdlib sinks.** None of the stdlib egress functions (`std/fs.writeFile`, `std/net.httpRequest`, `std/ai.*`, `std/io.println`, `std/debug.log`, `std/stream.*`, `std/process.*`) carry `{not ℓ}` parameter refinements. A package wanting "values labelled `<pii>` or `<doc_content>` cannot leave through stdlib sinks unless declassified" must wrap every sink by hand and lint against direct imports. Verification: `grep` for `EgressForbid` / `egress_forbid` across `internal/` and `cmd/` returns zero policy code (V2), and `internal/pkg/manifest.go:18-35` has no `[ifc]` table.

2. **#2131 (`specstore` DX follow-ups) — Three ergonomics/consistency rough edges.**
   - **Label-join / multi-label syntax ergonomics**: the internal label lattice (`internal/types/labels.go:9-56`) already models joins `L₁ ⊔ L₂`, yet `parseLabelOrRefinementSuffix` (`internal/parser/parser_type.go:481-575`) accepts only a single `T<label>` or single `T{not IDENT}`. Multi-label joins (`string<a, b>`) and multi-forbid refinements (`string{not a, not b}`) are rejected by the parser (`PAR_LABEL_GT_EXPECTED` / `PAR_REFINE_MVP`).
   - **`if` vs. `filterE` implicit-flow asymmetry**: in `internal/types/ifc_check.go`, `*ast.If` drops `Condition`'s label in both `flowValOf` (lines 281–283) and `handOffVal` (lines 481–483), and `*ast.Match` drops `cs.Guard`'s label (lines 295–297). Meanwhile, `filterE` conservatively joins predicate labels into its result through `importedIFCResult` (`internal/types/ifc_summary.go:345-359`) because stdlib `filterE` has no declared return label. That asymmetry violates D-TRIAGE-60 = A (one conservative rule for `if` and `filterE`) and is currently documented as "Explicit-flow only" in `docs/docs/guides/ifc-labels.mdx:115`.
   - **Per-module reporting & cross-module ergonomics**: `cmd/ailang/check_package.go:120-164` prints per-file `✓`/`✗` in human output and exits `1` on any failure (matching D-TRIAGE-61 = A: atomic publish), but `outputCheckJSON` (lines 150–159) omits any per-file status list. Separately, `examples/runnable/contracts/inbox_injection_v2.ail` still describes only Z3 enforcement without clarifying that declared sink refinements now fail as compile-time IFC errors.

## Goals

1. **Opt-in egress policy (`#2591`)**: packages can declare `[ifc] egress_forbid = [...]` in `ailang.toml`, enforced statically on the package's own modules across all stdlib egress sinks (including `std/fs`, `std/net`, `std/ai`, `std/io`, `std/debug`, `std/stream`, `std/process`, and bare prelude `println`), with zero behavior change when absent.
2. **Unified implicit-flow rule (`#2131`)**: `if` conditions, `match` guards, and `filterE` all follow the same conservative selection rule (condition/guard/predicate label joins into the selected value), with a pinning test protecting `filterE` against future declared-label drift.
3. **Clear DX path for `#2131` label-join syntax & per-module JSON**: add machine-readable per-file `files` array to `check --package --json` (keeping atomic publish per D-TRIAGE-61 = A), and specify the minimal parser/AST design and Conflict Surface for multi-label/multi-refinement syntax (deferred to an explicit approval gate because it modifies `internal/parser/`).

## Non-Goals

- Re-implementing `#2185`, `#2187`, `#2196`, `#2627`, or `#2628` (already landed — see V1).
- Changing `cacheKeyVersion` (no iface schema change is required for `[ifc] egress_forbid` or `if`/`match` implicit flow).
- Runtime IFC tag tracking or runtime sink interception — all enforcement remains static at compile time over the surface AST (consistent with `internal/types/ifc_check.go:16-20`). *Wait: note on `internal/effects/` sink hooks below — we explicitly evaluate and reject runtime sink hooks for v1.2.0 in favor of static enforcement, documenting where runtime hooks would sit if ever desired.*
- Per-module package publishing (explicitly ruled against by D-TRIAGE-61 = A; publish stays atomic).
- Adding label-polymorphic stdlib sink variants (`#2591` option b, ruled out in favor of option a).

## Current State & Already-Landed Foundations (Verified at `7de37dd72`)

| Component | Status | Verified Location |
|---|---|---|
| Label lattice (`⊥`, `<ℓ>`, `α`, `L₁ ⊔ L₂`) | Landed | `internal/types/labels.go:9-80` |
| Static surface-AST IFC pass | Landed | `internal/types/ifc_check.go` |
| Cross-module declared summaries (`#2185`) | Landed | `internal/types/ifc_imports.go`, `internal/pipeline/pipeline_module_compile.go:286` |
| Cross-module inferred demands + `applied` (`#2187`) | **Landed** | `internal/types/ifc_summary.go:49,186-188,219-329`, `internal/types/ifc_summary_local.go:231,272-282` |
| `IFCTypesDigest` (`#2627`) | **Landed** | `internal/iface/digest.go:71-86`, `internal/iface/ifc_types_json.go:114-147` |
| `{not ℓ}` refinements in `IFCTypes` (`#2628`) | **Landed** | `internal/iface/ifc_types_json.go:18,25`, `internal/iface/builder_ifc.go:25,33` |
| Compile cache epoch | **`v21`** | `internal/pipeline/cache_key.go:105` |
| Existing diagnostic kinds | Landed | `SinkRefinementError`, `ParamLabelCoverError`, `DeclassifyRequiredError` (`internal/types/errors.go:53-67`) |
| `[ifc]` manifest policy (`#2591`) | **Not started** | Absent from `internal/pkg/manifest.go:18-35` |
| `if` / `match`-guard implicit flow (`#2131`) | **Not started** | `internal/types/ifc_check.go:281-283,295-297,481-483` drop condition/guard labels |
| Multi-label / multi-refinement parser syntax (`#2131`) | **Not started** | `internal/parser/parser_type.go:481-575` (`PAR_REFINE_MVP`) |
| `check --package --json` per-file statuses (`#2131`) | **Not started** | `cmd/ailang/check_package.go:150-159` omits `files` |

## Solution Design

### Part 1 — Opt-In Egress Policy (`#2591`)

#### Why Static Enforcement Over Runtime `internal/effects/` Sink Hooks

Runtime effect handlers (`internal/effects/fs_write.go`, `internal/effects/net.go`, `internal/effects/ai.go`, `internal/effects/io.go`) only receive erased `eval.Value` arguments — `TLabelled` never reaches CoreTI, the evaluator, the bytecode VM, or `internal/effects/` (`internal/types/ifc_check.go:17-20`). Adding runtime IFC enforcement would require tagging every runtime value and propagating labels through every builtin, closure, and VM instruction. That breaks zero-overhead label erasure and contradicts the ruling on `#2591` (option a). Enforcement therefore lives in `internal/types/` alongside `CheckModuleIFCWithImports`.

*(Reference note: if a future milestone ever adds runtime taint auditing, the exact effect-layer sink choke points are `RegisterOp("FS", ...)` write ops in `internal/effects/fs_write.go`, `RegisterOp("Net", ...)` in `internal/effects/net.go:19-26`, `RegisterOp("AI", ...)` in `internal/effects/ai.go:426-428` / `ai_step.go:49-56` / `ai_image.go:28-31` / `ai_speech.go:150-151` / `ai_media.go:60`, and `RegisterOp("IO", ...)` in `internal/effects/io.go:14-22`.)*

#### Policy Schema (`ailang.toml`)

```toml
# ailang.toml
[ifc]
# Labels forbidden from reaching any parameter of a registered stdlib egress sink
# (or bare prelude `println`) in this package's own modules, unless declassified first.
egress_forbid = ["doc_content", "pii"]
```

Go struct in `internal/pkg/manifest.go`:

```go
type IFCConfig struct {
    EgressForbid []string `toml:"egress_forbid"`
}
```

Validation rules (fail loud at manifest load — reuse canonical rules from `validateIFCNames` in `internal/types/ifc_summary.go:137-144`):
- Every entry must be non-empty, not `"*"`, and a valid label identifier.
- Reject duplicate entries or non-canonical forms at load time (or normalize & validate deterministically — prefer rejecting invalid/empty/`"*"` loudly and sorting internally for lookup).
- Absent `[ifc]` section or empty `egress_forbid` = no policy = byte-identical behavior to today.

#### Trust Boundary & Plumbing (Mirrors `[effects].max`)

Reuse the exact precedent of `packageContext` (`internal/pipeline/package_resolver.go:20-55`) and `validateEffectCeiling` (`internal/pipeline/effect_ceiling.go:100-138`):
1. Add `func (p *packageContext) ifcEgressForbid() []string` in `internal/pipeline/package_resolver.go`.
2. Add `EgressForbid []string` to `types.IFCImports` (`internal/types/ifc_imports.go:27-34`), validated in `IFCImports.validate()` (`:48-64`).
3. At `internal/pipeline/pipeline_module_compile.go:286`, populate `imports.IFC.EgressForbid` **only when `isOwnPackageModule(modID, pc.name())` is true**. Dependencies compiled without their own `[ifc]` policy are not retroactively bound; dependencies compiled *with* their own policy publish inferred forbid demands via the already-landed `#2187` `applied`/forbid summary mechanism!
4. Automatically covers `ailang check`, `ailang check --package`, `ailang run`, `ailang test --package`, and the publish quality gate (all compile through `pipeline_module_compile.go`). REPL registry loading is explicitly out of scope (same boundary as `[effects].max`).

#### Sink Enforcement Registry (Verified Against Current `std/*.ail`)

Create `internal/types/ifc_sinks_egress.go` mapping canonical `"module.symbol"` names (plus bare prelude `"println"`). **Uniform rule**: every parameter position of a listed symbol is a `{not ℓ}` sink for every `ℓ` in `EgressForbid` (a labelled path, URL, header, or prompt is itself an exfiltration channel, and avoids a fragile per-parameter position table).

| Module | Registered Egress Symbols (all verified in `std/*.ail`) |
|---|---|
| `std/fs` | `writeFile`, `writeFileBytes`, `appendFile`, `appendFileBytes`, `writeFileResult`, `appendFileResult`, `writeFileBytesResult`, `writeLines`, `writeLinesResult` *(plus `mkdir`, `mkdirAll`, `mkdirResult`, `mkdirAllResult`, `removeFile`, `removeFileResult`, `removeDirResult`, `renameFile`, `renameFileResult` if path-name exfiltration is included — see Open Question #1)* |
| `std/net` | `httpGet`, `httpPost`, `httpRequest`, `httpRequestBytes`, `httpRequestWith`, `httpRequestBytesWith` |
| `std/ai` | `call`, `callJson`, `callJsonSimple`, `callResult`, `callJsonResult`, `callJsonSimpleResult`, `callMediaResult`, `callSpeech`, `callSpeechWithUsage`, `callImage`, `callImageBase64`, `callImageWithRefs`, `callImageBase64WithRefs`, `embed`, `embedBatch`, `step`, `stepWithCache`, `stepWithOptions`, `stepWithStream`, `stepWithStreamRecorded`, `runTools` |
| `std/io` | `print`, `println`, `writeBytes`, `eprint`, `eprintln` |
| `std/debug` | `log`, `check` |
| `std/stream` | `connect`, `transmit`, `transmitBinary`, `sseConnect`, `ssePost`, `ndjsonPost`, `httpStreamPost`, `withStream`, `withSSE`, `asyncExecProcess`, `asyncExecProcessLines`, `asyncExecProcessStream` |
| `std/process` | `exec`, `execWith`, `spawnProcess`, `spawnProcessResult`, `writeProcessStdin` |
| prelude bare name | `println` *(applied at unknown-callee fallback in `ifc_check.go:556-565`, matching runtime builtin resolution)* |

**Maintenance guard test**: add a test parsing every `std/*.ail` module (or using stdlib export inspection) asserting every entry in `ifcEgressSinks` still exists in `std/`. This prevents silent table rot as new stdlib exports land (like `callSpeechWithUsage` and `httpRequestWith` did between 2026-12-15 and HEAD).

#### Enforcement Point & Diagnostic Shape

In `internal/types/ifc_imports.go` (`importedFn`, lines 112–126) and `internal/types/ifc_callable.go` (`ifcDemand` / `demandErrors`, lines 86–91, 329–369):
- Track policy-added labels in a separate `policyForbid []string` field on `ifcDemand` so diagnostics stay distinguishable from declared `{not ℓ}` refinements.
- When `len(c.egressForbid) > 0` and canonical name `c.importNames[local]` is in `ifcEgressSinks`, union `c.egressForbid` into `d.policyForbid` for every parameter of the imported callable.
- Keep `Kind: SinkRefinementError` (`internal/types/errors.go:58`) — no new error-code namespace.
- Diagnostic message shape:

```text
information-flow violation: value labelled <doc_content> reaches parameter "content" of
std/fs.writeFile, which the package's [ifc] egress_forbid policy forbids at egress
  Suggestion: declassify or redact the value through a function declaring ! {Declassify}
  before egress, or remove "doc_content" from [ifc] egress_forbid in ailang.toml
```

### Part 2 — Implicit-Flow Parity (`#2131`, D-TRIAGE-60 = A)

Current state (verified):
- `internal/types/ifc_check.go:281-283` (`flowValOf`, `*ast.If`): evaluates `c.labelOf(e.Condition, env)` and discards it, returning `joinVals(c.valueOf(e.Then, env), c.valueOf(e.Else, env))`.
- `internal/types/ifc_check.go:481-483` (`handOffVal`, `*ast.If`): identical drop of `x.Condition`.
- `internal/types/ifc_check.go:295-297` (`flowValOf`, `*ast.Match`): evaluates `c.labelOf(cs.Guard, armEnv)` and discards it.

Proposed change:
- **Both `*ast.If` sites**: capture `condLabel := c.labelOf(cond, env)` and join it into the returned `ifcVal.label`: `res.label = LabelJoin(condLabel, res.label)`.
- **`*ast.Match` guards**: capture `guardLabel := c.labelOf(cs.Guard, armEnv)` (when `cs.Guard != nil`) and join `guardLabel` into that arm's value label before `joinVals(result, armVal)`.
- **`filterE` pinning test**: `std/list.filterE` currently preserves predicate taint through `importedIFCResult` (`internal/types/ifc_summary.go:358`). Add a regression test asserting that `viaIf` and `viaFilterE` both fail with the joined label `<client> ⊔ <structure>`, so a future declared return label on `filterE` cannot silently weaken implicit-flow tracking.
- **Docs sync**: update `docs/docs/guides/ifc-labels.mdx:115` to replace "Explicit-flow only (no implicit-flow tracking)" with the conservative selection rule for `if`, `match` guards, and selection combinators.

### Part 3 — `#2131` DX Follow-Ups (Per-Module JSON, Label-Join Syntax Proposal, Errata)

#### 3a. Machine-Readable Per-Module Statuses (D-TRIAGE-61 = A)

Keep atomic package publish and non-zero exit code on any failure (verified current behavior: `cmd/ailang/check_package.go:160-162`). Extend `checkJSONOutput` in `cmd/ailang/check_package.go:150-159` with an additive `files` array collected from `OnFile(fr check.FileResult)`:

```json
{
  "file": "/abs/path/to/pkg",
  "passed": false,
  "error_count": 1,
  "files": [
    { "file": "src/clean.ail", "status": "passed", "error_count": 0 },
    { "file": "src/leak.ail", "status": "compile_error", "error_count": 1 }
  ],
  "errors": [...],
  "warnings": [...]
}
```

#### 3b. Label-Join & Multi-Refinement Syntax Proposal (Requires Separate Parser Approval Gate)

Because `internal/types/labels.go` already supports `labelJoin`, the ergonomic gap in `#2131` is purely syntactic in `internal/parser/parser_type.go:481-575` and `internal/ast/ast_type.go:158-182`:
- **Option J1 — Multi-label comma syntax**: `string<a, b>` and `string{not a, not b}` (desugaring to `LabelJoin` / multi-entry `forbid` list). Easy for LLMs and humans to write; ASCII-only; zero unicode input friction.
- **Option J2 — Lattice operator syntax**: `string<a ⊔ b>` or `string<a | b>` and `string{not a && not b}`. Closer to math notation (`⊔` matches diagnostic output), but `|` collides conceptually with row tails and `&&` is verbose.
- **Recommended**: **Option J1** (`string<a, b>` and `string{not a, not b}`) in a focused follow-up PR behind its own parser Conflict Surface review — because `parseLabelOrRefinementSuffix` is the exact site of the historical `M-PARSER-REFINEMENT-LOOKAHEAD` regression (`internal/parser/parser_type.go:513-523`), it must preserve the 4-token lookahead disambiguation against `func f(...) -> bool { not g(x) }`.
- *(Until Option J1 lands, users may combine labels by introducing a shared label such as `<untrusted>` or listing multiple labels in `[ifc] egress_forbid`.)*

#### 3c. Stale Comment Errata

Update comments in `examples/runnable/contracts/inbox_injection_v2.ail` to distinguish: declared sink refinements (`string{not email}`) are now enforced as compile-time IFC errors (including across module boundaries), while Z3 `ensures` contracts remain the catcher when a record field is declared plain `string`.

## Security Invariants

1. **Opt-in isolation**: packages without `[ifc] egress_forbid` experience zero behavior change.
2. **Own-package binding**: a package's `[ifc]` policy binds its own modules (`isOwnPackageModule`); exported wrappers that call egress sinks propagate inferred forbid demands to importers via the existing `#2187` summary path.
3. **No silent widening on malformed policy**: invalid/empty/`"*"` entries in `egress_forbid` fail manifest load and `IFCImports.validate()` loudly.
4. **Declassification still explicit**: satisfying an egress policy requires either removing the label at its source or passing the value through a function declaring `! {Declassify}` (or scoped `! {Declassify[label=...]}`).
5. **Monotonic implicit flow**: `if` condition and `match` guard labels can only *raise* the result label (join with `⊥` is identity).
6. **Cache soundness**: because `egress_forbid` is evaluated at the caller's compile time (not cached inside another package's interface) and `if`/`match`-guard changes affect only IFC analysis, no iface schema change is required. *(Open Question #3: decide whether to bump `cacheKeyVersion` from `v21` → `v22` after Part 2 so cached `intrinsic`/`applied` summaries of libraries with labelled `if` conditions are recomputed.)*

## Conflict Surface

Touches `internal/types/`, `internal/pkg/manifest.go`, `internal/pipeline/`, `cmd/ailang/check_package.go`, and (in follow-up J1 only) `internal/parser/` & `internal/ast/`.

1. **Positions extended**:
   - `internal/pkg/manifest.go`: new `[ifc]` TOML table beside `[effects]`.
   - `internal/types/ifc_imports.go`: new `EgressForbid []string` field on `IFCImports`.
   - `internal/types/ifc_callable.go`: new `policyForbid []string` field on `ifcDemand`.
   - `internal/types/ifc_check.go`: `*ast.If` (lines 281–283, 481–483), `*ast.Match` guard (lines 295–297), and unknown-callee fallback for bare `println` (lines 556–565).
   - `cmd/ailang/check_package.go`: additive `files` field on `checkJSONOutput`.
2. **Existing constructs in those positions**:
   - Declared parameter refinements (`{not ℓ}`) and inferred demands (`#2187`) on `ifcDemand` — unchanged wording and semantics.
   - `if` expressions with unlabelled conditions (joining `⊥` is identity — unchanged).
   - Local shadowing of `println` (conservative: runtime still resolves `println` to the builtin, matching `#2538`).
   - Existing `check --package --json` fields (`file`, `passed`, `error_count`, `errors`, `warnings`).
3. **Disambiguation**:
   - Provenance separation (`forbid` vs `policyForbid`) keeps declared/inferred error text byte-identical.
   - Canonical `"module.symbol"` matching reuses `c.importNames` (`internal/types/ifc_imports.go:29`).
4. **Regression fixtures that MUST still work (verified — V7)**:
   - `examples/runnable/contracts/inbox_injection_v2.ail`
   - `internal/types/ifc_*_test.go` (existing declared, inferred `#2187`, composite `#2196`, function-value `#1719` suites)
   - `internal/iface/hash_projection_ifc_test.go`
5. **Deliberate changes (intentional incompatibilities)**:
   - Packages opting into `[ifc] egress_forbid` reject labelled egress calls at compile time.
   - Part 2 rejects programs that branch on a labelled `if` condition or `match` guard and pass the selected value into a sink forbidding that label.
   - `check --package --json` gains additive `files`.

## Implementation Plan

### Phase A — Opt-In Egress Policy (`#2591`, ~2 days)
- [ ] Add `IFCConfig` (`[ifc] egress_forbid`) and strict validation in `internal/pkg/manifest.go`.
- [ ] Add `ifcEgressForbid()` on `packageContext` (`internal/pipeline/package_resolver.go`) and pass it into `imports.IFC.EgressForbid` for own-package modules (`internal/pipeline/pipeline_module_compile.go:286`).
- [ ] Create `internal/types/ifc_sinks_egress.go` with the verified stdlib table above + maintenance test verifying every listed symbol exists in `std/*.ail`.
- [ ] Wire `policyForbid` into `ifcDemand`, `importedFn`, `demandErrors`, and the bare-`println` fallback.
- [ ] Tests: policy enabled vs absent, all-params rule (labelled path/URL/body/prompt), own-package-only trust boundary, wrapper propagation via `#2187`, `ailang check` / `run` / `test --package` coverage.

### Phase B — Implicit-Flow Parity (`#2131`, ~2 days + corpus triage)
- [ ] Join `Condition` label in `flowValOf` (`ifc_check.go:281-283`) and `handOffVal` (`ifc_check.go:481-483`).
- [ ] Join `cs.Guard` label in `flowValOf` (`ifc_check.go:295-297`).
- [ ] Add pinning test ensuring `viaIf` and `viaFilterE` fail identically with joined labels.
- [ ] Run corpus differential across `examples/` and `std/`; triage any new rejections.
- [ ] Update `docs/docs/guides/ifc-labels.mdx:115` and `ailang prompt` wording.

### Phase C — DX Follow-Ups (`#2131`, ~1 day + optional parser follow-up)
- [ ] Add `files` array to `check --package --json` (`cmd/ailang/check_package.go`) + test.
- [ ] Update stale Z3-only comments in `examples/runnable/contracts/inbox_injection_v2.ail`.
- [ ] *(Separate PR after parser Conflict Surface approval)* Implement Option J1 multi-label / multi-refinement syntax (`string<a, b>`, `string{not a, not b}`) in `internal/parser/parser_type.go` and `internal/ast/ast_type.go`.

## Acceptance Criteria / Success Criteria

- [ ] With `[ifc] egress_forbid = ["apikey"]`, passing `string<apikey>` to any listed `std/fs`, `std/net`, `std/ai`, `std/io`, `std/debug`, `std/stream`, `std/process` symbol or bare `println` fails at `ailang check`, `check --package`, `run`, and `test --package` with `SinkRefinementError` naming `[ifc] egress_forbid`.
- [ ] Without `[ifc] egress_forbid`, behavior is byte-identical across all existing programs and `examples/`.
- [ ] Maintenance test fails if any symbol in `ifcEgressSinks` is removed or renamed in `std/*.ail`.
- [ ] Malformed `egress_forbid` entries (`""`, `"*"`, duplicates/invalid chars) fail manifest load loudly.
- [ ] `#2131` implicit-flow repro fails identically on `viaIf`, `match` guard, and `viaFilterE` with joined label; `viaFilterE` stays pinned by a test.
- [ ] `check --package --json` emits `files: [{file, status, error_count}, ...]` while still exiting `1` on any failure (atomic publish preserved).
- [ ] No duplication of `m-ifc-cross-module-labels.md`; existing `#2185`/`#2187`/`#2627`/`#2628` test suites stay green.
- [ ] `make test`, `make lint`, `make check-boundaries`, and `make check-file-sizes` pass.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Static, order-independent lattice analysis |
| A2: Replayability | 0 | No runtime changes; labels remain compile-time erased |
| A3: Effect Legibility | +1 | Egress sinks ride existing effect-declaring stdlib surface |
| A4: Explicit Authority | +1 | Opt-in per-package egress policy; explicit `! {Declassify}` required to cross |
| A5: Bounded Verification | +1 | Reuses existing finite-lattice IFC pass and work budget |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | Machine-checkable egress policy + per-file JSON output for agents/CI |
| A8: Minimal Syntax | +1 | Zero syntax change in Phases A–C (J1 multi-label syntax is optional, gated separately) |
| A9: Cost Visibility | 0 | Bounded by existing `ifcAnalysisWork` |
| A10: Composability | +1 | Composes with `#2187` inferred demands across package boundaries |
| A11: Structured Failure | +1 | Reuses `SinkRefinementError` kind with provenance-specific messages |
| A12: System Boundary | +1 | Egress and control-flow boundaries become explicit static contracts |

**Net Score: +9** ✅ Proceed to quorum/planning.

### Hard Violation Check

- [x] A1 (Determinism): static lattice check; sorted canonical lists
- [x] A3 (Effects): zero hidden effects; reuses stdlib effect surface
- [x] A4 (Authority): opt-in, fail-loud validation, no silent widening
- [x] A7 (Machines First): structured JSON `files` list and explicit egress diagnostics

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `#2187`, `#2196`, `#2627`, and `#2628` have already landed (`cacheKeyVersion = "v21"`) | Read `internal/pipeline/cache_key.go:88-105`, `internal/types/ifc_summary.go:49,186-188,219-329`, `internal/iface/digest.go:71-86`, `internal/iface/ifc_types_json.go:18-147` | **Confirmed** — `m-ifc-applied-egress-implicit-flow.md` (2026-12-15) predates these commits |
| V2 | No `[ifc]` manifest table or `egress_forbid` policy exists anywhere in code | Read `internal/pkg/manifest.go:18-35` + `grep -rn "egress\|EgressForbid\|egress_forbid" internal/ cmd/` | **Confirmed** — zero policy code |
| V3 | `if` conditions and `match` guards drop their labels in `CheckModuleIFC` | Read `internal/types/ifc_check.go:281-300` and `:481-489` | **Confirmed** — `c.labelOf(...)` return values discarded |
| V4 | `parseLabelOrRefinementSuffix` accepts only single `T<label>` or `T{not IDENT}`, while `internal/types/labels.go` already supports `labelJoin` | Read `internal/parser/parser_type.go:481-575` and `internal/types/labels.go:9-80` | **Confirmed** |
| V5 | All listed stdlib egress symbols exist in `std/*.ail` | `grep -rn "^export func "` across `std/fs.ail`, `std/net.ail`, `std/ai.ail`, `std/io.ail`, `std/debug.ail`, `std/stream.ail`, `std/process.ail` | **Confirmed** — includes Wave 7–8 additions (`callSpeechWithUsage`, `stepWithOptions`, `embedBatch`, `httpRequestWith`, `httpRequestBytesWith`, `httpStreamPost`, `sseConnect`, `withStream`, `withSSE`, `asyncExecProcessLines`, `asyncExecProcessStream`, `execWith`) |
| V6 | `check --package --json` omits per-file status list while exiting `1` on failure | Read `cmd/ailang/check_package.go:120-164` | **Confirmed** |
| V7 | `examples/runnable/contracts/inbox_injection_v2.ail` and `internal/iface/hash_projection_ifc_test.go` exist | `ls` / `grep` in worktree | **Confirmed** |
| V8 | Negative-existence check: `TLabelled` never reaches `internal/effects/` | Read `internal/types/ifc_check.go:16-20` (and `io.go`, `fs_write.go`, `net.go` accept plain `eval.Value`) | **Confirmed** |
| V9 | Runtime effect registrations for `Net`, `AI`, `IO` verified | `grep -rn 'RegisterOp("' internal/effects/` | **Confirmed** — `net.go:20-25`, `ai.go:426-428`, `ai_step.go:49-56`, `ai_image.go:28-31`, `ai_speech.go:150-151`, `ai_media.go:60`, `io.go:14-22` |

## Open Questions (for quorum / sprint planning)

1. **`std/fs` metadata-mutation ops in `ifcEgressSinks`**: Should `mkdir`, `mkdirAll`, `removeFile`, `renameFile` (and `*Result` variants) also be included in the default `std/fs` egress set, since a labelled filename creates observable directory entries?
2. **Scoped `egress_forbid` vs. global `[ifc] egress_forbid`**: Is a single flat `egress_forbid` list sufficient for v1.2.0, or does `docparse` need per-sink overrides (e.g., allowing `<pii>` to `std/fs.writeFile` while forbidding it from `std/net.*` / `std/ai.*`)? Flat list is simpler and matches the 2026-12-15 ruling; per-sink overrides can layer additively later as `[ifc.egress_overrides]`.
3. **Cache epoch bump in Phase B**: Confirm whether changing `if`/`match`-guard label joins warrants `cacheKeyVersion` `v21` → `v22` so warm `intrinsic`/`applied` summaries of libraries with labelled conditions are invalidated cleanly.
4. **Option J1 grammar priority**: Confirm whether `string<a, b>` / `string{not a, not b}` should be scheduled in v1.2.0 (separate parser Conflict Surface PR) or deferred until after Phases A–B ship.

## Related Documents

- [`m-ifc-cross-module-labels.md`](../m-ifc-cross-module-labels.md) — parent cross-module IFC design (`#1134`, `#2185`, `#2627`, `#2628`; not duplicated here)
- [`m-ifc-applied-egress-implicit-flow.md`](../v1_1_0/m-ifc-applied-egress-implicit-flow.md) — prior 2026-12-15 ruling memo (its Phase 1 `#2187` has already landed at HEAD `7de37dd72`)
- [`m-ifc-function-value-sinks.md`](../../implemented/v0_56_0/m-ifc-function-value-sinks.md) — callable demand / summary machinery (`#1719`)
- [`ifc-labels.mdx`](../../../docs/docs/guides/ifc-labels.mdx) — user guide updated in Phase B
- `internal/types/ifc_check.go`, `internal/types/ifc_imports.go`, `internal/types/ifc_summary.go`, `internal/types/ifc_callable.go` — IFC checker implementation

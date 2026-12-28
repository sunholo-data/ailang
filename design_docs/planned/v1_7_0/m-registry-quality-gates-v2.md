# M-REGISTRY-QUALITY-GATES-V2: `PUB029`–`PUB032` and `[metadata] inspired_by`

**Status**: Planned / Implemented (shadow/warn rollout)
**Target**: v1.7.0
**Scope**: `internal/pkg/quality.go`, `internal/pkg/quality_vacuous.go`, `cmd/ailang/pkg_quality.go`, `cmd/ailang/pkg_docs.go`, `cmd/registry-validator/`

## Motivation

Waves 0–3 of the numeric ecosystem roadmap produced 64 verified pure-AILANG packages under `ailang-packages`. Four empirical quality gaps showed up repeatedly across package reviews and benchmarks:

1. **Vacuous postconditions**: exported functions carried tautological `ensures` clauses (e.g. `length(result) >= 0`, `listLen(result) >= 0`, `strLen(result) >= 0`, `len(result) >= 0`, bare `true`, `result == result`, or `match result { Ok(_) => true, Err(_) => true }`) that pass Z3 without constraining behavior.
2. **Evaluator-only drift under `--strict-bytecode`**: packages passed `ailang check --package .` while still shipping functions tagged `EvalOnly` (`BC001`), breaking callers running on the strict bytecode VM.
3. **Contract hygiene in pure packages**: `PUB016` grouped legitimate `unsupported_encoding` (`Array`/`Map`) skips together with fixable `missing_postcondition` and `verifier_error` outcomes, and `ContractsSection` lacked a single glanceable proof-tier summary.
4. **Numeric kernel visibility & attribution**: package authors lacked a non-blocking slot for WASM numeric kernel eligibility counts and a standard manifest field (`[metadata] inspired_by`) surfacing clean-room algorithmic/library inspiration in `ailang pkg quality` and `ailang pkg docs`.

## New Checks & Metadata

All four checks are **server-sourced** (static, deterministic, no execution of package code) and share a single assembly path in `pkg.BuildQualityReport` across `ailang pkg quality`, `ailang publish --dry-run`, and `cmd/registry-validator`.

| Code | Level | Provenance | Description |
|------|-------|------------|-------------|
| `PUB029` | `warn` | `server` | Vacuous `ensures` contract on an exported function (`file:line funcName`). |
| `PUB030` | `warn` | `server` | Module/function fails `--strict-bytecode` (`BC001` evaluator-only reachability). |
| `PUB031` | `warn` | `server` | Pure package (`[effects] max = []`) has `missing_postcondition > 0` or `verifier_error > 0`. Legitimate `unsupported_encoding` / `Array`/`Map` skips remain `PUB016` (`info`). |
| `PUB032` | `info` | `server` | Optional WASM numeric kernel eligibility summary (`eligible/total`) when kernel eligibility data is supplied. Zero overhead when skipped. |

### `PUB029` — Vacuous Contract Detector

`internal/pkg/quality_vacuous.go` parses package source files (excluding tests and `_smoke.ail`) and inspects `ensures` clauses on exported functions (`IsExport == true`). It flags:

- Bare `true` literal (and `!false` / `not(false)`).
- Reflexive equality on identical pure expressions (`result == result`, `x == x`, identical pure calls/field accesses).
- Non-negative length tautologies (`length(x) >= 0`, `listLen(x) >= 0`, `strLen(x) >= 0`, `len(x) >= 0`, `byteLen(x) >= 0`, `bytesLen(x) >= 0`, `arrayLen(x) >= 0`, `stringLength(x) >= 0`, reversed `0 <= ...`, and `> -1` / `-1 < ...`).
- Disjunctions where either side is vacuous (`true || P`), conjunctions where **both** sides are vacuous, conditionals where both branches are vacuous, and `match` expressions where **every** arm is vacuous (including `Ok(_) => true, Err(_) => true` and `Ok(_) => true, Err(e) => strLen(e) >= 0`).

Meaningful constraints — such as `length(result) <= length(p)`, `length(result) >= 0 && length(result) <= length(p)`, `match result { Ok(v) => v >= 0, Err(_) => true }`, and `match result { Ok(_) => true, Err(_) => false }` — pass cleanly.

Unparseable files are skipped so `PUB000` remains the single compile error.

### `PUB030` — Strict-Bytecode Check

`QualityInputs.StrictBytecode` (`*StrictBytecodeResult`) records `{Checked, OK, Issues, Error}` and surfaces `QualityReport.StrictBytecode` (`omitempty`) when checked. `ailang pkg quality` checks package sources in-process via `runner.StrictBytecodeReport`; `cmd/registry-validator` runs `ailang check --strict-bytecode --relax-modules --json` on package sources so both sides report identical `PUB030` findings.

### `PUB031` — Contract Proof Tier & Pure-Package Hygiene

`ContractsSection.ProofTier` (`json:"proof_tier,omitempty"`) summarizes Z3 coverage when verification ran:

- `"proved"`: `verified == total && total > 0`
- `"partial"`: `verified > 0`
- `"runtime-only"`: `verified == 0`

When `[effects] max = []` (explicitly declared pure package, not omitted/unlimited), `missing_postcondition > 0` or `verifier_error > 0` emits a `PUB031` `warn` badge. `unsupported_encoding` and other encoding skips stay `PUB016` (`info`).

### `PUB032` & `[metadata] inspired_by`

- `DocsSection.InspiredBy` (`[]string`, `json:"inspired_by,omitempty"`) extracts optional `[metadata] inspired_by` from `ailang.toml` and renders it in `ailang pkg quality` (human + JSON) and `ailang pkg docs` (`## Inspired By`).
- `QualityInputs.KernelEligibility` (`*KernelEligibility`) populates `QualityReport.Kernels` (`*KernelsSection`, `omitempty`) and emits a `PUB032` `info` badge reporting `eligible/total` functions when provided. When nil, nothing is emitted and no compilation runs.

## Rollout Ladder

Existing valid registry packages are never broken overnight:

1. **Phase 1 (shipped here)**: `PUB029`, `PUB030`, `PUB031` emit as `warn` badges; `PUB032` emits as `info`. `ailang pkg quality --strict` promotes `PUB029`–`PUB031` to hard gates (exit 2), while `PUB032` stays informational.
2. **Phase 2 (burn-down)**: remediate flagged packages across `sunholo/*` and measure registry-wide clean rate via `ailang pkg quality --json`.
3. **Phase 3 (hard gate)**: promote `PUB029`–`PUB031` to default gates (following the `ReleaseGateHardFrom` grace-window pattern) once the registry baseline is clean and stable.

## Non-Goals

- No change to `PUB000`–`PUB028` semantics.
- No arbitrary code execution in `cmd/registry-validator`.
- No mandatory WASM kernel compilation overhead during `ailang pkg quality`.
- No breaking change to `ailang.package-quality/v1` JSON consumers (all new report fields use `omitempty`).

# Route AILANG_FORCE_AB_MICRORAG reads through internal/config (dev CI lint fix)

**Status**: Planned
**Target**: v1.0.3
**Priority**: P0 (High) — dev CI lint is red at the current HEAD; red lint blocks every PR merge until fixed
**Estimated**: 0.5–1 day (implementation ~2h, tests ~2h, docs regen + verification ~1h, buffer)
**Dependencies**: None

## Problem Statement

At commit `898853dc94477a657b6712d80dd0add049f5ac16` (verified: this is exactly the
HEAD of the working snapshot), the dev CI lint job
(github.com/sunholo-data/ailang/actions/runs/50142731652/job/154619118063) fails with
two forbidigo hits — direct environment reads that bypass `internal/config`:

```
internal/eval_harness/agent_runner_multi_helpers.go:81
internal/eval_harness/agent_task.go:123
```

Both sites call `os.Getenv("AILANG_FORCE_AB_MICRORAG")` directly. Per the task
report, both were introduced at `c7141d2cf`, the first red test run was `6a0f1dbec`,
and lint passed at `110ca8211`. (Local verification limit: this working clone is a
single-commit snapshot at `898853dc`, so the three intermediate commits cannot be
inspected locally; they are cited from the CI report as given. The two flagged code
lines ARE verified present at HEAD — see Verification Log V1.)

**Current State:**

- `internal/config` is the ONLY package allowed to read the environment
  (`internal/config/doc.go`, "The rule"): every other package reads through a typed
  getter (or `config.Raw` for runtime-chosen names). Since the M-V1-SIMPLIFY-S4
  close-out, the forbidigo rule in `.golangci.yml` enforces this in `make lint`.
- `internal/eval_harness` is NOT exempt: `.golangci.yml` exempts only
  `internal/config/`, `internal/statedir/`, `internal/testutil/`, `_test.go` and the
  `DEBUG_*` compiler knobs. The only `eval_harness` exclusion in that file is for a
  package-name underscore warning, not for `os.Getenv`.
- The two sites gate the per-model `default_microrag` override on whether an A/B
  arm is being force-run. The variable itself is operator-facing: it is set in the
  operator's environment and consumed by `tools/launchd/nightly-eval.sh:261-267`
  (`AILANG_FORCE_AB_MICRORAG=1` opts a night into the microRAG A/B). No Go code sets
  it (Verification Log V6); Go only reads it, at these two sites.
- Because the variable was never routed through `internal/config`, it is missing
  from the Registry and therefore from the generated operator reference
  `docs/docs/reference/env-vars.md` (0 occurrences — Verification Log V7). An
  operator reading the reference today cannot discover the knob.

**Impact:**

- Every PR against the repo runs `make lint` in dev CI; red lint blocks merges.
- The variable is invisible in the generated env-var reference — an operator
  running a deliberate A/B re-run by hand (the documented use for
  `AILANG_FORCE_AB_MICRORAG=1` in `nightly-eval.sh`) has no documented knob.
- Two leaks added back to a metric the S4 program drove to zero
  (`tools/simplicity_metrics.sh` counts these as `getenv_outside_config`).

This is separate from the earlier pi argument builder lint fix: different variable,
different call sites, no shared state. That work is not touched here.

## Goals

**Primary Goal:** Make dev CI lint green at HEAD by routing the two
`AILANG_FORCE_AB_MICRORAG` reads through a typed `internal/config` getter, with
byte-identical observable behaviour.

**Success Metrics:**

- `make lint` reports zero forbidigo hits in `internal/eval_harness` (CI dev job
  green on the fix branch).
- Zero direct `os.Getenv("AILANG_FORCE_AB_MICRORAG")` reads outside
  `internal/config` and `_test.go` (grep-count 0).
- `AILANG_FORCE_AB_MICRORAG` appears in the Registry and in the regenerated
  `docs/docs/reference/env-vars.md` (Eval harness section; header count 283 → 284).
- Both call paths carry tests for the forced (`=1`) and unforced arms
  (`BuildEvalExecutorTask` ExtraEnv application; `EffectiveMicroragStateForModel`).
- `getenv_outside_config` in `tools/simplicity_metrics.sh` decreases by 2.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Getter is byte-exact: force is on iff the raw env value is `"1"` (no trim, no case-fold, no `true`/`on` synonyms) | The A/B arm override semantics and the "preserve the existing override" requirement hang on this; a "helpful" normalization silently changes which nights run two arms | human (this doc freezes it) | design | low |
| Variable registers in `internal/config/eval.go` with `AreaEval` (not `microrag.go`/`AreaMicroRAG`) | Decides which generated reference section documents it; the only readers are in `internal/eval_harness` and it is an eval-run control, not an engine knob | agent (recommendation given; may flip to microrag.go at implementation with the same shape) | design | low |
| Getter name `ForceABMicroRAG()` / constant `EnvForceABMicroRAG` | Naming is the public Go surface future callers use; `MicroRAG` capitalization matches the existing `EnvMicroRAG*` constants | agent | compile | low |
| Remove the now-unused `os` import from `agent_task.go` | Forgetting it is a compile error that stops the sprint | agent | compile | low |
| Regenerate `docs/docs/reference/env-vars.md` via `make docs-env` in the same change | The generated reference must not drift from the Registry the same commit adds to | agent | compile | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Byte-exact `"1"` comparison frozen (see Solution Design; a test pins it —
      any normalization attempt fails the byte-exactness test).
- [x] Preserve both the A/B override behaviour AND the per-model
      `default_microrag` defaults exactly: when the force flag is off, the
      per-model default applies to the child env and to `RunMetrics`; when it is
      on, the forced arm env survives untouched.
- [x] File placement decision resolved to `eval.go`/`AreaEval` (agent may move it
      to `microrag.go`/`AreaMicroRAG` only if it also moves the Registry entry and
      regenerates docs; both render the variable correctly).

## Solution Design

### Overview

Add one typed getter to `internal/config` — `ForceABMicroRAG() bool`, reading the
new registered constant `EnvForceABMicroRAG = "AILANG_FORCE_AB_MICRORAG"` — and
replace the two direct `os.Getenv` reads in `internal/eval_harness` with calls to
it. The getter is byte-exact: it returns `get(EnvForceABMicroRAG) == "1"`, where
`config.get` is defined as exactly `os.Getenv` (registry.go:118, "get is the one
raw read for a registered name: exactly os.Getenv"). No trimming, no case folding:
the original sites compare the raw value to the string `"1"`, and per
`internal/config/doc.go` a getter "returns exactly what os.Getenv returned at the
site it replaced, with the same default and the same trimming" — here, none.
(Deliberate contrast with `EvalPersistPrompt()`, which trims and accepts
1/true/on/yes: that getter replaced sites with those looser semantics. This one
did not.)

The variable is registered in the `evalVars` list so
`TestEveryGetenvNameIsRegistered` (the drift gate between `Env*` constants and the
Registry) passes, and `make docs-env` renders it into
`docs/docs/reference/env-vars.md` under "Eval harness".

### Architecture

**Components:**

1. **`internal/config/eval.go`** — new constant + Registry entry + getter
   (the single environment reader, per "The rule").
2. **`internal/eval_harness/agent_task.go`** — `BuildEvalExecutorTask` call site:
   the per-model `default_microrag` → `task.ExtraEnv["AILANG_MICRORAG_ENABLED"]`
   application is skipped when an A/B arm is forced.
3. **`internal/eval_harness/agent_runner_multi_helpers.go`** —
   `EffectiveMicroragStateForModel` call site: the reported µRAG state falls back to
   the ambient-resolved state instead of the per-model default when an A/B arm is
   forced.

**Exact edits (current bytes verified at HEAD):**

`internal/config/eval.go` — in the `const` block (after `EnvEvalRun`):

```go
EnvForceABMicroRAG = "AILANG_FORCE_AB_MICRORAG"
```

In `evalVars` (Registry entry — one line of documentation):

```go
{EnvForceABMicroRAG, "", AreaEval, "1 keeps a forced microRAG A/B arm untouched: the per-model default_microrag override is suppressed so both arms run with the arm's own value."},
```

Getter (placed near `EvalPersistPrompt`, matching file style):

```go
// ForceABMicroRAG reports whether an A/B microRAG arm is being force-run
// (AILANG_FORCE_AB_MICRORAG exactly "1": byte-exact, like the os.Getenv
// reads it replaces — no trimming, no true/on synonyms). When on, the
// per-model default_microrag override must not stomp the arm.
func ForceABMicroRAG() bool { return get(EnvForceABMicroRAG) == "1" }
```

`internal/eval_harness/agent_runner_multi_helpers.go:81`:

```go
// before
if os.Getenv("AILANG_FORCE_AB_MICRORAG") != "1" && modelreg.GlobalModelsConfig != nil {
// after
if !config.ForceABMicroRAG() && modelreg.GlobalModelsConfig != nil {
```

`internal/eval_harness/agent_task.go:123`:

```go
// before
if os.Getenv("AILANG_FORCE_AB_MICRORAG") != "1" {
// after
if !config.ForceABMicroRAG() {
```

and remove `"os"` from `agent_task.go`'s imports — line 123 is that file's only
`os.` use (Verification Log V3), so it becomes an unused import (compile error if
left). `agent_runner_multi_helpers.go` keeps its `os` import (used for ReadFile,
Stderr, MkdirAll, WriteFile) and already imports `internal/config`
(`config.EvalPersistPrompt` at line 104).

### Implementation Plan

**Phase 1: Config getter + registry** (~1 hour)
- [ ] Add `EnvForceABMicroRAG` constant, `evalVars` Registry entry and
      `ForceABMicroRAG()` getter in `internal/config/eval.go`.
- [ ] `go test ./internal/config/` — `TestEveryGetenvNameIsRegistered` green.

**Phase 2: Call sites** (~1 hour)
- [ ] Replace the two `os.Getenv` reads; drop `agent_task.go`'s unused `os` import.
- [ ] `go build ./...` and `go vet ./internal/eval_harness/`.

**Phase 3: Tests** (~2 hours)
- [ ] Config getter byte-exactness test (Phase-3 spec below).
- [ ] Eval-harness tests for both call paths, forced and unforced arms.
- [ ] Full `make test` (or at minimum `go test ./internal/config/ ./internal/eval_harness/`).

**Phase 4: Docs + lint** (~1 hour)
- [ ] `make docs-env`; commit the regenerated `docs/docs/reference/env-vars.md`
      (variable count 283 → 284 in the header, new row in "Eval harness").
- [ ] `make lint` (golangci-lint v2) locally if available; otherwise confirm on CI.

### Files to Modify/Create

**New files:**
- `internal/config/eval_test.go` (~40 LOC) — getter byte-exactness test (or append
  to an existing nearby config test file; implementer's choice).

**Modified files:**
- `internal/config/eval.go` (+~12 LOC) — constant, Registry entry, getter.
- `internal/eval_harness/agent_task.go` (+2/−3 LOC) — call site + import removal.
- `internal/eval_harness/agent_runner_multi_helpers.go` (+1/−1 LOC) — call site.
- `internal/eval_harness/model_defaults_test.go` (~+45 LOC) — A/B-force coverage for
  both paths (or a sibling test file; implementer's choice).
- `docs/docs/reference/env-vars.md` (generated; +1 row, header count +1) — via
  `make docs-env`, never by hand.

## Examples

### Example 1: Forced A/B night (operator sets the knob, model default suppressed)

Model `pi-ailang-12b` declares `default_microrag: "off"`. Operator runs a deliberate
A/B re-run: `AILANG_FORCE_AB_MICRORAG=1` in the nightly environment.

**Before (and after — behaviour is unchanged, this is the pinned contract):**
`BuildEvalExecutorTask` does NOT write `task.ExtraEnv["AILANG_MICRORAG_ENABLED"]`,
so the forced arm's own value survives into the child process; and
`EffectiveMicroragStateForModel("pi-ailang-12b")` returns the ambient-resolved
state (e.g. `"on"` when the suite-wide env says on), not `"off"` — both arms are
recorded comparable in `RunMetrics.MicroragState`.

### Example 2: Ordinary night (knob unset, per-model default governs)

Same model, no force flag. `BuildEvalExecutorTask` sets
`task.ExtraEnv["AILANG_MICRORAG_ENABLED"] = "0"` and
`EffectiveMicroragStateForModel` returns `"off"`. This is the behaviour the
existing `TestBuildEvalExecutorTask_FineTuneEnvelope` already pins
(model_defaults_test.go:50-100) — it must still pass unchanged.

## Success Criteria

- [ ] `make lint` green on CI dev job for this branch (the two forbidigo hits gone).
- [ ] `grep -rn 'os.Getenv("AILANG_FORCE_AB_MICRORAG")' --include='*.go' internal/ cmd/`
      returns only `_test.go` hits (the `t.Setenv` in model_defaults_test.go stays —
      `_test.go` is exempt by rule and `t.Setenv` is the test-idiomatic form).
- [ ] `go test ./internal/config/` green, including the new byte-exactness test.
- [ ] `go test ./internal/eval_harness/` green, including new forced-arm tests for
      BOTH `BuildEvalExecutorTask` (ExtraEnv untouched) and
      `EffectiveMicroragStateForModel` (ambient state, not model default).
- [ ] `TestBuildEvalExecutorTask_FineTuneEnvelope` passes UNCHANGED (unforced path
      regression pin).
- [ ] `docs/docs/reference/env-vars.md` regenerated via `make docs-env` and
      committed; `AILANG_FORCE_AB_MICRORAG` documented under "Eval harness".
- [ ] All tests passing (`make test`).
- [ ] `tools/simplicity_metrics.sh` `getenv_outside_config` drops by 2 (no new leaks).

## Testing Strategy

**Unit tests (`internal/config/eval_test.go`, new):**

`TestForceABMicroRAG` using `t.Setenv` (tests are exempt from forbidigo by path):

| env value | want | proves |
|---|---|---|
| `""` (set empty via t.Setenv) | false | unset/empty does not force |
| `"1"` | true | the exact force value |
| `"true"`, `"on"`, `" 1"`, `"0"`, `"ON"` | false | byte-exactness: no trimming, no case folding, no synonyms |

The `" 1"`/`"ON"` rows are the guard: they pin the frozen decision against a future
"helpful" normalization, which would silently change which nights run two arms.

**Unit tests (`internal/eval_harness`, extend `model_defaults_test.go` or sibling):**

Path A — `BuildEvalExecutorTask` (agent_task.go call site), forced arm:
- Set up the same fine-tuned model as `TestBuildEvalExecutorTask_FineTuneEnvelope`
  (`DefaultMicrorag: "off"`), `t.Setenv("AILANG_MICRORAG_ENABLED", "1")`,
  `t.Setenv("AILANG_FORCE_AB_MICRORAG", "1")`.
- Assert `task.ExtraEnv` does NOT contain the `AILANG_MICRORAG_ENABLED` key —
  the forced arm's env survives into the child.
- Contrast row in the same test (or keep the existing envelope test as the
  unforced pin): with force unset, `task.ExtraEnv["AILANG_MICRORAG_ENABLED"] == "0"`.

Path B — `EffectiveMicroragStateForModel` (agent_runner_multi_helpers.go call
site), forced arm:
- Same setup with force `"1"`: assert the result is `"on"` (the ambient state from
  the suite-wide env), NOT `"off"` — the per-model default is suppressed.
- Unforced (`""`): result is `"off"` (already pinned by the envelope test; keep or
  restate).

Note: `t.Setenv` forbids `t.Parallel` in the same test — the existing suite does
not parallelize these, keep that.

**Integration/manual:**
- CI dev lint job is the actual reproducer (golangci-lint is not installed in this
  workspace; the fix branch's PR run is the authoritative green check).
- Optionally reproduce the semantics check by hand:
  `AILANG_FORCE_AB_MICRORAG=1 ailang eval-agent --microrag on ...` on a rig with a
  `default_microrag: "off"` model and confirm `RunMetrics.MicroragState` records
  the forced arm's value.

## Verification Log

Every load-bearing claim, checked against the explicitly named files at HEAD
(`898853dc94477a657b6712d80dd0add049f5ac16`):

| # | Claim | Check | Result |
|---|---|---|---|
| V1 | The two flagged direct reads exist at HEAD and are the only non-test ones | `grep -rn 'os.Getenv' internal/ cmd/ \| grep FORCE_AB` | Exactly 2: `agent_runner_multi_helpers.go:81`, `agent_task.go:123` (+1 `_test.go` `t.Setenv`) |
| V2 | The lint rule forbids these reads and eval_harness is not exempt | Read `.golangci.yml` (forbidigo patterns lines 30–32; exclusions lines 58–70) | Confirmed: exemptions are `internal/config/`, `internal/statedir/`, `internal/testutil/`, `_test.go`, `DEBUG_*` source pattern; the only `eval_harness` exclusion is an underscore-package-name text match |
| V3 | `agent_task.go` line 123 is the file's only `os.` use | `grep -n 'os\.' internal/eval_harness/agent_task.go` | Only line 123 → the `os` import must be dropped with the edit |
| V4 | `config.get` is byte-identical to `os.Getenv` | `sed -n '118p' internal/config/registry.go` → `func get(name string) string { return os.Getenv(name) }` | Confirmed: the getter `get(...) == "1"` is observably identical to the old `os.Getenv(...) != "1"` negated |
| V5 | An `Env*` constant MUST be in the Registry (so the new constant needs an entry) | Read `internal/config/registry_test.go` — `TestEveryGetenvNameIsRegistered` ("every Env* constant in the package appears in Registry exactly once") | Confirmed: mandatory `evalVars` entry |
| V6 | No Go code sets `AILANG_FORCE_AB_MICRORAG` (read-only knob; the setter is the operator/shell) | `grep -rn 'Setenv.*FORCE_AB' --include='*.go' .` | Only hit: `model_defaults_test.go:73` (`t.Setenv`, test lane). Setter lives in `tools/launchd/nightly-eval.sh:261-267` |
| V7 | The variable is absent from the generated operator reference today (negative-existence) | `grep -c 'AILANG_FORCE_AB_MICRORAG' docs/docs/reference/env-vars.md` | 0 — registering + `make docs-env` adds it (header count 283 → 284) |
| V8 | Existing coverage pins only the UNFORCED arm; nothing tests force=1 for either path | Read `model_defaults_test.go` (`TestBuildEvalExecutorTask_FineTuneEnvelope`, lines 50–100, sets `t.Setenv("AILANG_FORCE_AB_MICRORAG", "")` at line 73) | Confirmed: both forced-arm behaviours are untested today — this doc adds both |
| V9 | Current read semantics are exact `!= "1"` (no trim/case-fold) at both sites | Read `agent_runner_multi_helpers.go:81` and `agent_task.go:123` | Confirmed: raw `os.Getenv(...) != "1"` |
| V10 | `internal/eval_harness` already imports `internal/config` in the helpers file | Read `agent_runner_multi_helpers.go` imports (uses `config.EvalPersistPrompt()` at line 104) | Confirmed: no new import needed there; `agent_task.go` gains the `config` import (currently imports executor/modelreg/etc. but not config — its `config` identifier is a `*MultiExecutorConfig` parameter, so the import is free) |
| V11 | The generated docs are produced from the Registry, not hand-edited | Read `make/docs.mk:25` (`docs-env: ... go run ./tools/gen-env-docs docs/docs/reference/env-vars.md`) and the file header ("Generated ... do not edit") | Confirmed: regen via `make docs-env` is the only sanctioned doc update |
| V12 | Commits `c7141d2cf` (introduction), `6a0f1dbec` (first red), `110ca8211` (last green) | `git log --all --oneline \| grep -E 'c7141d2\|6a0f1db\|110ca82'` | NOT locally verifiable: this clone is a single-commit snapshot at `898853dc`. Cited from the CI task report; the failing lines themselves are V1-verified at HEAD |
| V13 | `make lint` reproduction | `which golangci-lint` | Not installed in this workspace — the CI dev job is the authoritative lint check; the fix PR's green run is the acceptance evidence |

Conflict Surface: not applicable — no parser/lexer/typechecker/codegen surface is
touched (Go tooling/config plumbing only; no `.ail` language semantics, no effect
rows, no engine parity surface — the Go emitter is gone since #2389 and nothing
here touches the evaluator or VM).

## Deferred Decisions

The following are intentionally left open for the implementer:

- Test file placement for the config getter test (new `eval_test.go` vs appending to
  an existing config test file) — agent may choose.
- Test placement in eval_harness (extend `model_defaults_test.go` vs a new sibling
  file, e.g. `microrag_force_ab_test.go`) — agent may choose.
- Exact wording of the Registry documentation line — agent may choose (one line,
  must say what setting it to 1 does and that it suppresses the per-model default).
- Whether to also state the unforced assertions inside the new forced-arm tests or
  rely on the existing envelope test — agent may choose.
- Placement flip `eval.go`/`AreaEval` → `microrag.go`/`AreaMicroRAG` — agent may
  flip ONLY if the Registry entry and regenerated docs move with it; both are
  correct renderings. Default per Design Freeze: `eval.go`.

## Non-Goals

**Not attempted in this feature:**

- Routing the shell-only A/B knobs `AILANG_FORCE_AB` and `AILANG_AB_MICRORAG`
  (nightly-eval.sh back-compat opt-in/opt-out) through `internal/config` — they are
  read only by the shell script; nothing in Go reads them.
- Adding a CLI flag for the A/B force (the env knob is the documented interface;
  precedence "flag beats env" would need a flag owner — none is requested).
- Changing microrag A/B arm semantics, `MicroragMode` handling, or the
  `AILANG_MICRORAG_ENABLED` child-env protocol — behaviour is frozen byte-for-byte.
- The earlier pi argument builder lint failure — separate task, separate doc, no
  shared call sites.
- Re-running the stopped Monday microRAG A/B (per nightly-eval.sh:261 the machinery
  is kept "so a deliberate re-run is a flag, not a revert" — unrelated to this fix).

## Timeline

**Day 1** (~5 hours):
- Phase 1: config getter + registry entry (~1h)
- Phase 2: call sites + import cleanup (~1h)
- Phase 3: tests, both paths, both arms (~2h)
- Phase 4: `make docs-env` + lint verification (~1h)

**Total: ~5 hours (1 day with review overhead).** No second week.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Implementer "normalizes" the getter (trim/case-fold/true-synonyms) and silently changes A/B arm semantics | High | Frozen in Design Freeze + the byte-exactness test rows (`" 1"`, `"ON"`, `"true"` → false) fail any such attempt |
| `agent_task.go` keeps the unused `os` import | Low (compile error, caught immediately) | Listed as an explicit Phase-2 task; V3 proves it is the only use |
| Forgetting the Registry entry → `TestEveryGetenvNameIsRegistered` red | Low | Phase-1 acceptance includes the config package tests; V5 documents the requirement |
| Forgetting `make docs-env` → generated reference drifts from Registry | Med (docs lie until next regen) | Success criterion + Phase-4 task; the file header itself says do-not-edit-by-hand |
| Naming collision or mismatched capitalization (`MicroRAG` vs `MICRORAG`) confuses future callers | Low | Deferred-decision row names the convention (`EnvMicroRAG*` precedent); gofmt + review catch drift |
| Local lint reproduction impossible (no golangci-lint in workspace) | Low | CI dev job on the fix PR is the authoritative green check (V13) |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Observable behaviour is byte-identical — that is the design constraint, not a win claimed twice |
| A2: Replayability | 0 | No trace or replay surface touched |
| A3: Effect Legibility | 0 | No AILANG-level effects; the Go env read was already behind the config boundary rule and stays so |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | 0 | No verification surface |
| A6: Safe Concurrency | 0 | Getter is a pure env read, same as before |
| A7: Machines First | +1 | The knob becomes machine-discoverable: registered in the Registry and rendered into the generated env-var reference, so agents and operators query one source instead of grepping shell scripts |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | 0 | No resource changes |
| A10: Composability | 0 | No new composition surface |
| A11: Structured Failure | 0 | No error paths changed |
| A12: System Boundary | +1 | Restores the enforced one-boundary rule (internal/config is the only env reader); the two leaks close and the forbidigo gate holds at zero |

**Net Score: +2** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced (byte-identical read)
- [x] A3 (Effects): No hidden side effects (read-only getter)
- [x] A4 (Authority): No ambient access granted (access unchanged, route only)
- [x] A7 (Machines First): Not optimizing for human convenience over machine analysis

### Decision Thresholds

| Net Score | Decision |
|-----------|----------|
| ≥ +2 | ✅ Proceed to implementation |
| 0 to +1 | ⚠️ Needs stronger justification |
| < 0 | ❌ Reject or redesign |
| Any −1 on A1/A3/A4/A7 | ❌ Automatic rejection |

## Related Documents

**Directly related:**

- [m-eval-ailang-12b-rotation.md](../../implemented/v1_0_3/m-eval-ailang-12b-rotation.md)
  — introduced the `default_microrag` per-model override this knob guards; documents
  the precedence contract this fix must preserve (`default_microrag: "off"` beats
  suite-wide on unless `AILANG_FORCE_AB_MICRORAG=1`).
- [m-v1-simplification-s4-sprint-plan.md](../m-v1-simplification-s4-sprint-plan.md)
  — the forbidigo gate this change brings the codebase back inside of.
- [internal/config/doc.go](../../../internal/config/doc.go) — "The rule": the one
  environment-reader boundary this fix enforces at two sites.

**Search note (duplicate/coverage gate):** the create-script's related-doc search
(SimHash + neural over "microrag force ab config getter") returned only unrelated
keyword matches (all ≤ 0.90 SimHash on docs about effect-row migration, approval
watchers, debug erasure — no doc covers this fix). No duplicate ≥ 0.75 exists; no
planned or implemented doc routes `AILANG_FORCE_AB_MICRORAG` through config.

## References

- **Failing CI**: run 50142731652, job 154619118063 (dev lint), at `898853dc94477a657b6712d80dd0add049f5ac16`
- **Introduced at**: `c7141d2cf` (first red: `6a0f1dbec`; last green: `110ca8211`) — per CI report, not locally inspectable (V12)
- **The rule**: [internal/config/doc.go](../../../internal/config/doc.go)
- **The gate**: `.golangci.yml` (forbidigo), enforced by `make lint`; counted by `tools/simplicity_metrics.sh` (`getenv_outside_config`)
- **Operator interface**: `tools/launchd/nightly-eval.sh:261-267`
- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles

## Swarm Execution Contract

Not applicable — single-agent change, three small file edits plus tests and a docs
regen; no parallel workers needed.

## Future Work

- A CI check that `docs/docs/reference/env-vars.md` is never stale (regen diff
  gate), so a Registry addition cannot ship without the regenerated reference —
  this fix depends on the author remembering Phase 4; a gate would not.
- Retire `AILANG_FORCE_AB` (the shell-only back-compat alias in nightly-eval.sh)
  once the fleet's manual catch-up runs have all moved to the per-experiment knob.

---

**Document created**: 2026-12-17
**Last updated**: 2026-12-17
**Author**: design-doc-creator (agent) — proposer; nothing lands until a person approves

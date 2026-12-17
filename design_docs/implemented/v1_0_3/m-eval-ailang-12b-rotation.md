# M-EVAL-AILANG-12B-ROTATION: Onboard AILANG 12B (`v1.1.0`) into Version Eval Loops and Unified Leaderboards

**Status**: Implemented
**Target**: v1.0.3 (banking initial rows on live `v1.0.2` + `v1.0.0` unified leaderboard)
**Priority**: P1 (High — needed for AILANG 12B launch post & version-over-version tracking)
**Estimated**: 1 day (~4–6 hours engineering + background GPU banking)
**Dependencies**: Motoko `ollama_12b` profile live on rig (`MOTOKO.md` §21, `d9ca0448` / upstream PR #362)

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Encodes fine-tuned prompt/context envelope (`ft-compact-v1`, `microrag=off`, lean harness prompt) declaratively in `models.yml` instead of ad-hoc CLI flags that drift across callers |
| A2: Replayability | +1 | Banks `prompt_version: "ft-compact-v1"` and `microrag: "off"` in every `RunMetrics` JSON row for reproducible cross-version attribution |
| A3: Effect Legibility | 0 | No language effect system changes |
| A4: Explicit Authority | +1 | Uses leased `ollama-rig` provider (`X-Rig-Lease`) for Pi local eval rows, preserving GPU admission gateway enforcement |
| A5: Bounded Verification | 0 | No typechecker/verifier changes |
| A6: Safe Concurrency | 0 | Preserves `--parallel 1` single-GPU rig serialization mutex while raising `OLLAMA_MAX_LOADED_MODELS` `2 → 3` to prevent eviction races |
| A7: Machines First | +1 | Keeps 16k-context fine-tuned models inside their trained prompt budget (~2.2k tokens vs ~23k teaching prompt overflow) |
| A8: Minimal Syntax | 0 | No language syntax changes |
| A9: Cost Visibility | +1 | Zero-cost (`0.0/0.0`) local rows carry an explicit 1.0M `max_tokens_per_bench` work gate and 600s `hard_timeout_secs` wall-clock cap |
| A10: Composability | 0 | Composes cleanly with `os-rotation-filler.sh`, `os-release-snapshot.sh`, and `publish-unified-dashboard.sh` |
| A11: Structured Failure | 0 | Existing `AssertResolvedProfile` quarantines any `motoko` row whose resolved profile disagrees with `ollama_12b` |
| A12: System Boundary | 0 | Explicit registry fields govern harness/subprocess env crossings (`AILANG_MICRORAG_ENABLED=0`) |

**Net Score: +5** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced
- [x] A3 (Effects): No hidden side effects
- [x] A4 (Authority): No ambient access granted (`ollama-rig` lease enforced)
- [x] A7 (Machines First): Explicitly prevents 23k-token prompt bloat on 16k fine-tuned models

## Problem Statement

AILANG 12B (`marked/ailang-gemma-4-12b:v1.1.0`) is published on Ollama and Hugging Face, and its compact 16k Motoko profile (`ollama_12b`) is now live on the Studio rig (`~/dev/mk-20261217`, `d9ca0448`). However, AILANG 12B is still absent from both our automated per-release eval loops and the website benchmark score lists.

**Current State (verified 2026-12-17):**
- **Not on `v1.0.0` or `v1.0.2` leaderboards**: `docs/static/benchmarks/latest.json` (`v1.0.2`, merging `eval_results/baselines/v1.0.0` + `cloud-rolling` + `os-rolling/v*/`) and `docs/static/benchmarks/os/latest.json` list only the `qwen3.8:27b-mxfp8` local trio (`motoko-local-qwen3-8-27b-microrag`, `pi-qwen3-8-27b`, `opencode-qwen3-8-27b`).
- **Missing production rows in `models.yml`**: `internal/modelreg/models.yml` contains only early Pilot 1–4 scratch tags (`gemma4-12b-ailang-ft1..ft4`), not `marked/ailang-gemma-4-12b:v1.1.0`.
- **Prompt/context mismatch in `eval-suite` & `os-rotation-filler.sh`**:
  1. `eval-suite` defaults to the ~23k-token active teaching prompt (`SYSTEM_MD` in `internal/executor/motoko/motoko.go:337-348`, or full prompt in standard mode), plus `maybePrependTrapsCard` (`internal/eval_harness/agent_runner_multi.go:167`) and Pi's ~800-token default prompt unless `task.MinimalHarnessContext` is set (`internal/executor/pi/args.go:69-74`). Injecting 23k tokens into AILANG 12B immediately overflows its 16,384-token trained context window.
  2. `tools/launchd/os-rotation-filler.sh:276` passes `--microrag on` globally, whereas AILANG 12B was A/B-proven to regress with μRAG enabled (displaces fine-tuned priors + adds `+18%` prefill latency).
  3. `tools/launchd/dev.ollama.serve.plist:26-27` sets `OLLAMA_MAX_LOADED_MODELS=2` (`1` LLM + `1` embedder). Rotating both `qwen3.8:27b-mxfp8` (~28 GB) and `marked/ailang-gemma-4-12b:v1.1.0` (~12 GB) under `MAX_LOADED_MODELS=2` would evict and reload 40 GB of weights on every chunk.

**Impact:**
- Without per-model prompt/μRAG defaults in `models.yml`, any mixed-cohort `eval-suite` run (or manual run where an operator forgets `--prompt-version ft-compact-v1 --microrag off`) silently benchmarks AILANG 12B outside its trained 16k envelope.
- New AILANG releases (`v1.0.2`, `v1.0.3+`) are not automatically regression-tested against our own first-party fine-tuned model, and the launch post lacks live unified ELO / leaderboard placement rows.

## Goals

**Primary Goal:** Register `AILANG 12B v1.1.0` (`motoko-ailang-12b`, `pi-ailang-12b`, `ollama-ailang-12b`) with declarative 16k fine-tune defaults in `models.yml`, wire the agent pair into the AILANG-only continuous version rotation with co-resident VRAM (`OLLAMA_MAX_LOADED_MODELS=3`), and bank initial `v1.0.2` (+ `v1.0.0` comparative) placement rows onto the unified and OS leaderboards.

**Success Metrics:**
- Running `ailang eval-suite --agent --models motoko-ailang-12b,pi-ailang-12b --benchmarks fizzbuzz --langs ailang` **with no extra flags** automatically resolves `prompt_version="ft-compact-v1"`, `microrag="off"`, skips the dialect-traps card, and activates `LeanSystemPrompt` on Pi + `ollama_12b` on Motoko.
- `TestPiModelsConfigMatchesRegistry`, `TestLocalEvalRowsRequireLeasedProvider`, `TestModels_DefaultThinkingIsExplicit`, and `ModelsConfig.Validate()` all pass.
- `ollama ps` confirms `qwen3.8:27b-mxfp8`, `marked/ailang-gemma-4-12b:v1.1.0`, and `embeddinggemma` remain co-resident (~41 GB / 128 GB) across consecutive chunks with `0` model-eviction reloads.
- `docs/static/benchmarks/latest.json` and `docs/static/benchmarks/os/latest.json` display `motoko-ailang-12b` and `pi-ailang-12b` (agent) and `ollama-ailang-12b` (anchored standard ELO).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Per-model `default_prompt_version`, `default_microrag`, and `minimal_harness_context` in `ModelConfig` (`models.yml`) | Systemic fix: allows mixed base + fine-tuned cohorts in one `eval-suite` command and prevents silent 23k-prompt overflow on manual CLI runs | human | design | med |
| Cross-harness pair `motoko-ailang-12b` + `pi-ailang-12b` (`model_family: "ailang-gemma-4-12b"`) + `ollama-ailang-12b` standard row | Enables direct Motoko-vs-Pi harness comparison on the OS/Unified leaderboards plus anchored standard-mode ELO placement | human | design | med |
| Scope AILANG 12B in `os-rotation-filler.sh` to the **AILANG-only** pass (`OS_FILLER_AILANG_ONLY_MODELS`), excluded from Python/JS/Go | AILANG 12B is specialized for AILANG; running it on Python/JS/Go would waste rig hours on out-of-distribution tasks | human | design | low |
| Raise `OLLAMA_MAX_LOADED_MODELS` from `2` to `3` in `dev.ollama.serve.plist` | Prevents 40 GB weight eviction thrashing between `qwen3.8:27b` (~28 GB) and `ailang-12b` (~12 GB) while keeping total VRAM ~41 GB (well under 94 GB Metal ceiling) | human | design | low |
| Bank live rows under `v1.0.2` (plus anchored standard ELO) so `publish-unified-dashboard.sh` merges them alongside the `v1.0.0` cloud baseline | `publish-unified-dashboard.sh` merges `baselines/v1.0.0` + all `os-rolling/v*/` dirs; banking into `os-rolling/v1.0.2/` populates both leaderboards without mutating immutable Dec 3 `v1.0.0` archives | human | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Register `motoko-ailang-12b` + `pi-ailang-12b` (agent cross-harness pair) and `ollama-ailang-12b` (standard mode) pointing at `marked/ailang-gemma-4-12b:v1.1.0`
- [x] Encode `default_prompt_version: "ft-compact-v1"`, `default_microrag: "off"`, and `minimal_harness_context: true` in `models.yml` so mixed cohorts work without special CLI flags
- [x] Scope continuous rotation of `motoko-ailang-12b,pi-ailang-12b` to AILANG-only (`core,stretch,frontier`) with `OLLAMA_MAX_LOADED_MODELS=3`

## Solution Design

### Overview

We extend `modelreg.ModelConfig` with three small, opt-in fields for fine-tuned / compact-context models, register the three `AILANG 12B v1.1.0` rows in `models.yml` (and Pi's drift-tested `models.mission.json`), bump the rig's Ollama loaded-model slots from `2` to `3`, add `OS_FILLER_AILANG_ONLY_MODELS` to `os-rotation-filler.sh`, and run an initial placement sweep to populate the unified dashboard.

### Architecture

**Components:**

1. **Declarative Fine-Tune Envelope in `modelreg.ModelConfig` (`internal/modelreg/models.go`, `validate.go`)**:
   - `DefaultPromptVersion string` (`yaml:"default_prompt_version,omitempty"`): When CLI `--prompt-version` is empty (`""`) and `lang == "ailang"`, both standard mode (`cmd/ailang/eval_benchmark.go`) and agent mode (`internal/eval_harness/agent_runner_multi.go`) fall back to the model's `DefaultPromptVersion` (e.g. `"ft-compact-v1"`, ~1.8k tokens) instead of the ~23k-token active teaching prompt. Explicit CLI `--prompt-version` always overrides.
   - `DefaultMicrorag string` (`yaml:"default_microrag,omitempty"`): Valid values `""`, `"on"`, `"off"` (checked in `ModelsConfig.Validate()`). When `"off"` (and CLI `--microrag` was not explicitly forced for an A/B, or when `default_microrag: "off"` overrides suite-wide `--microrag on` unless `AILANG_FORCE_AB_MICRORAG=1`), `BuildEvalExecutorTask` sets `task.ExtraEnv["AILANG_MICRORAG_ENABLED"] = "0"` and `RunMetrics.MicroragState` records `"off"`.
   - `MinimalHarnessContext bool` (`yaml:"minimal_harness_context,omitempty"`): In `BuildEvalExecutorTask` (`internal/eval_harness/agent_task.go`), sets `task.MinimalHarnessContext = task.MinimalHarnessContext || cfg.MinimalHarnessContext` (activating `LeanSystemPrompt` on `pi`, `internal/executor/pi/args.go:69-74`), and in `RunAgentBenchmarkWithExecutor` (`internal/eval_harness/agent_runner_multi.go:167`), skips `maybePrependTrapsCard(taskPrompt)` so the turn-1 user prompt matches AILANG 12B's training distribution.

2. **Model Registry & Pi Config Parity (`internal/modelreg/models.yml`, `tools/pi-extensions/models.mission.json`, `tools/setup/pi-ollama-models.json`)**:
   - Add `motoko-ailang-12b` (`provider: "ollama"`, `agent_cli: "motoko"`, `motoko_profile: "ollama_12b"`, `agent_model_name: "ollama/marked/ailang-gemma-4-12b:v1.1.0"`, `max_output_tokens: 8192`, `hard_timeout_secs: 600`, `max_tokens_per_bench: 1000000`).
   - Add `pi-ailang-12b` (`provider: "ollama-rig"`, `agent_cli: "pi"`, `agent_model_name: "ollama-rig/marked/ailang-gemma-4-12b:v1.1.0"`, `max_output_tokens: 8192`, `hard_timeout_secs: 600`, `max_tokens_per_bench: 1000000`).
   - Add `ollama-ailang-12b` (`provider: "ollama"`, standard mode, `max_output_tokens: 8192`, `default_prompt_version: "ft-compact-v1"`).
   - Add `marked/ailang-gemma-4-12b:v1.1.0` (`maxTokens: 8192`, `contextWindow: 16384`, `reasoning: true`, `thinkingLevelMap` with `"off": null`) under `providers["ollama-rig"].models` in `tools/pi-extensions/models.mission.json`, `tools/setup/pi-ollama-models.json`, and `~/.pi/agent/models.json`.

3. **Continuous Rotation & VRAM Co-Residency (`tools/launchd/os-rotation-filler.sh`, `tools/os-release-snapshot.sh`, `tools/launchd/dev.ollama.serve.plist`)**:
   - Bump `OLLAMA_MAX_LOADED_MODELS` from `2` → `3` in `tools/launchd/dev.ollama.serve.plist` (and sync `~/Library/LaunchAgents/dev.ollama.serve.plist`).
   - In `tools/launchd/os-rotation-filler.sh`:
     - Introduce `AILANG_ONLY_MODELS="${OS_FILLER_AILANG_ONLY_MODELS:-motoko-ailang-12b,pi-ailang-12b}"` and combine `AILANG_PASS_MODELS="${MODELS}${AILANG_ONLY_MODELS:+,$AILANG_ONLY_MODELS}"`.
     - Use `AILANG_PASS_MODELS` in the primary **AILANG-first** `core,stretch,frontier` pass (lines 445, 458, 493, 556–557) and step-10 `rig-model-health.sh` dark-model check, while keeping `MODELS` (the `qwen3.8:27b` 4-language trio) unchanged for the secondary cross-language (`python,javascript,go`) pass.
   - In `tools/os-release-snapshot.sh:27`: update stale default `ACTIVE_PATTERN="${ACTIVE_PATTERN:-qwen3-6}"` → `ACTIVE_PATTERN="${ACTIVE_PATTERN:-qwen3-8|ailang-12b}"` (using `-E` regex or matching patterns) so root-accumulator resets cover active models while keeping `v*/` archives untouched.

### Implementation Plan

**Phase 1: Per-Model Fine-Tune Envelope & Registry Wiring** (~2 hours)
- [ ] Add `DefaultPromptVersion`, `DefaultMicrorag`, and `MinimalHarnessContext` to `modelreg.ModelConfig` and validate `DefaultMicrorag` in `ModelsConfig.Validate()`.
- [ ] Wire `DefaultPromptVersion` fallback in `cmd/ailang/eval_benchmark.go` (standard mode) and `internal/eval_harness/agent_runner_multi.go` (agent mode) when `promptVersion == ""` and `lang == "ailang"`.
- [ ] Wire `MinimalHarnessContext` (skipping `maybePrependTrapsCard` + setting `task.MinimalHarnessContext`) and `DefaultMicrorag` (`AILANG_MICRORAG_ENABLED=0` in `task.ExtraEnv` + effective `MicroragState`) in `agent_runner_multi.go` / `agent_task.go`.
- [ ] Register `motoko-ailang-12b`, `pi-ailang-12b`, and `ollama-ailang-12b` in `internal/modelreg/models.yml`, and add `marked/ailang-gemma-4-12b:v1.1.0` to `tools/pi-extensions/models.mission.json` + `tools/setup/pi-ollama-models.json` + `~/.pi/agent/models.json`.
- [ ] Add unit tests covering per-model prompt/μRAG/minimal-context resolution and run `go test ./internal/modelreg/... ./internal/eval_harness/... ./cmd/ailang/...`.

**Phase 2: Rig Co-Residency & Continuous Rotation Wiring** (~1 hour)
- [ ] Update `OLLAMA_MAX_LOADED_MODELS` `2 → 3` in `tools/launchd/dev.ollama.serve.plist` (and apply when rig lock is free).
- [ ] Add `OS_FILLER_AILANG_ONLY_MODELS` (`motoko-ailang-12b,pi-ailang-12b`) to `tools/launchd/os-rotation-filler.sh` for the AILANG-only pass and update `tools/os-release-snapshot.sh`.
- [ ] Rebuild & install `ailang` binary (`make quick-install`) so launchd jobs see the embedded `models.yml`.

**Phase 3: Initial Scoreboard Placement (`v1.0.2` + Unified `v1.0.0` Table)** (~1–2 hours mostly GPU time)
- [ ] Run standard-mode `ollama-ailang-12b` on `--tier core,frontier --langs ailang` and persist anchored ELO placement (`go run ./tools/eval-elo ... --mode standard --persist ~/.ailang/state/observatory.db`).
- [ ] Run agent-mode `motoko-ailang-12b,pi-ailang-12b` initial `core` (+ key `stretch`/`frontier`) benchmarks under the rig lock, banking into `eval_results/rotation/os-rolling/v1.0.2/agent/`.
- [ ] Refresh `docs/static/benchmarks/os/latest.json`, `os/history.json`, and `docs/static/benchmarks/latest.json` via `tools/os-release-snapshot.sh v1.0.2` and `tools/publish-unified-dashboard.sh v1.0.2`, verifying AILANG 12B appears in both leaderboards.

### Files to Modify/Create

**Modified files:**
- `internal/modelreg/models.go` — Add `DefaultPromptVersion`, `DefaultMicrorag`, `MinimalHarnessContext` fields (~12 LOC)
- `internal/modelreg/validate.go` — Validate `DefaultMicrorag` ∈ `{"", "on", "off"}` (~10 LOC)
- `internal/modelreg/models.yml` — Add `motoko-ailang-12b`, `pi-ailang-12b`, `ollama-ailang-12b` (~95 LOC)
- `internal/eval_harness/agent_runner_multi.go` — Resolve per-model `DefaultPromptVersion` and `MinimalHarnessContext` traps-card skip (~20 LOC)
- `internal/eval_harness/agent_task.go` — Apply `cfg.MinimalHarnessContext` and `cfg.DefaultMicrorag` to `executor.Task` (~18 LOC)
- `cmd/ailang/eval_benchmark.go` & `cmd/ailang/eval_benchmark_agent.go` — Apply `DefaultPromptVersion` in standard mode and record effective `MicroragState` (~20 LOC)
- `tools/pi-extensions/models.mission.json` & `tools/setup/pi-ollama-models.json` — Add `marked/ailang-gemma-4-12b:v1.1.0` under `ollama-rig` (~15 LOC)
- `tools/launchd/dev.ollama.serve.plist` — `OLLAMA_MAX_LOADED_MODELS` `2 → 3` (~2 LOC)
- `tools/launchd/os-rotation-filler.sh` & `tools/os-release-snapshot.sh` — Add `OS_FILLER_AILANG_ONLY_MODELS` to AILANG pass (~20 LOC)

**New files:**
- `internal/eval_harness/model_defaults_test.go` — Unit tests for per-model `DefaultPromptVersion`, `DefaultMicrorag`, and `MinimalHarnessContext` (~90 LOC)

## Examples

### Example 1: Mixed Cohort Evaluation (Base 27B + Fine-Tuned 12B in One Command)

**Before (broken for mixed cohorts):**
```bash
# Single global --prompt-version and --microrag cannot satisfy both models:
# --microrag on + 23k active prompt overflows AILANG 12B's 16k window;
# --prompt-version ft-compact-v1 starves base qwen3.8:27b of stdlib teaching!
ailang eval-suite --agent --models motoko-local-qwen3-8-27b-microrag,motoko-ailang-12b \
  --benchmarks fizzbuzz --langs ailang --microrag on
```

**After (works out of the box):**
```bash
# qwen3.8:27b gets active 23k teaching prompt + traps card + microrag=on;
# motoko-ailang-12b & pi-ailang-12b automatically get ft-compact-v1 + lean prompt + microrag=off!
ailang eval-suite --agent \
  --models motoko-local-qwen3-8-27b-microrag,motoko-ailang-12b,pi-ailang-12b \
  --benchmarks fizzbuzz --langs ailang --parallel 1 --output /tmp/mixed_verify
```

## Verification Log (Premises Checked Against Live Codebase, 2026-12-17)

| # | Claim / Premise | How Verified | Result |
|---|-----------------|--------------|--------|
| V1 | `marked/ailang-gemma-4-12b` is not yet registered in `internal/modelreg/models.yml` | `grep -n "ailang-gemma\|12b" internal/modelreg/models.yml` | Confirmed: only scratch `gemma4-12b-ailang-ft1..ft4` exist |
| V2 | `ft-compact-v1` exists in `prompts/versions.json` and `prompts/ft-compact-v1.md` | `grep -n -C 4 "ft-compact-v1" prompts/versions.json` + `ls prompts/ft-compact-v1.md` | Confirmed (`prompts/versions.json:1146`, `6.4KB` compact card) |
| V3 | `TestLocalEvalRowsRequireLeasedProvider` requires local `pi` rows to use `provider: "ollama-rig"` and `agent_model_name: "ollama-rig/..."` | Read `internal/eval_harness/pi_models_config_test.go:226-281` | Confirmed (`provider: "ollama"` on a local `pi` row fails CI) |
| V4 | `TestPiModelsConfigMatchesRegistry` checks `tools/pi-extensions/models.mission.json` `maxTokens` == `models.yml` `max_output_tokens`, `contextWindow > 0`, and `thinkingLevelMap["off"] == null` | Read `internal/eval_harness/pi_models_config_test.go:63-224` | Confirmed |
| V5 | `TestModels_DefaultThinkingIsExplicit` requires `default_thinking` ∈ `{on, off, always_on, none, unknown}` on every `models.yml` row, while `TestModels_CloudHeadroomEqualised` exempts `ollama` and `ollama-rig` | Read `internal/eval_harness/models_headroom_test.go:9-52, 175-177` | Confirmed |
| V6 | `pi` executor already supports `LeanSystemPrompt` (~70 tokens, trained fine-tune system prompt) via `task.MinimalHarnessContext` | Read `internal/executor/pi/lean.go:1-12` and `internal/executor/pi/args.go:69-74` | Confirmed |
| V7 | `motoko` rig checkout `/Users/voightkampff/dev/mk-20261217` carries `.motoko/config/ollama_12b` and `16,384` catalog entries for `ollama/marked/ailang-gemma-4-12b:v1.1.0` | Verified live (`~/go/bin/motoko --version` → `git_rev=d9ca0448`, `MOTOKO.md` §21) | Confirmed |
| V8 | `dev.ollama.serve.plist` currently sets `OLLAMA_MAX_LOADED_MODELS=2` | Read `tools/launchd/dev.ollama.serve.plist:26-27` | Confirmed |
| V9 | `publish-unified-dashboard.sh` merges newest `eval_results/baselines/v*` (`v1.0.0`) + `cloud-rolling` + all `eval_results/rotation/os-rolling/*/` directories into `docs/static/benchmarks/latest.json` | Read `tools/publish-unified-dashboard.sh:80-95` | Confirmed |

## Success Criteria

- [ ] `motoko-ailang-12b`, `pi-ailang-12b`, and `ollama-ailang-12b` resolve cleanly via `ailang eval-suite --dry-run`
- [ ] Unit & drift tests pass (`go test ./internal/modelreg/... ./internal/eval_harness/... ./cmd/ailang/...`)
- [ ] `os-rotation-filler.sh` rotates `motoko-ailang-12b,pi-ailang-12b` through the AILANG `core,stretch,frontier` pass while keeping the secondary 4-language pass on `qwen3.8:27b` only
- [ ] Live smoke & initial `core` placement rows banked under `eval_results/rotation/os-rolling/v1.0.2/` and published into `docs/static/benchmarks/os/latest.json` and `docs/static/benchmarks/latest.json`
- [ ] All tests passing and documentation (`models.yml` notes) updated

## Testing Strategy

**Unit tests:**
- `internal/eval_harness/model_defaults_test.go`: Verify per-model `DefaultPromptVersion` (overridden when CLI `--prompt-version` is non-empty), `DefaultMicrorag: "off"` (`AILANG_MICRORAG_ENABLED=0` in `task.ExtraEnv`, overrides suite `--microrag on`), and `MinimalHarnessContext: true` (`task.MinimalHarnessContext == true` + traps card omitted).
- Existing registry/drift suites: `TestPiModelsConfigMatchesRegistry`, `TestLocalEvalRowsRequireLeasedProvider`, `TestModels_DefaultThinkingIsExplicit`, `TestValidate`.

**Integration / Live Rig tests:**
- Under `rig_lock_acquire`, run 1-benchmark (`fizzbuzz`) smoke across `motoko-ailang-12b,pi-ailang-12b` with zero prompt flags and inspect banked JSON (`prompt_version: "ft-compact-v1"`, `resolved_profile: "ollama_12b"`, `valid: true`, `PASS`).
- Verify `ollama ps` co-residency alongside `qwen3.8:27b-mxfp8` after `OLLAMA_MAX_LOADED_MODELS=3`.

## Deferred Decisions

- Whether to add an optional 8-benchmark `motoko-ailang-12b` fast leg (~5 min) to `tools/launchd/nightly-eval.sh` in addition to `os-rotation-filler.sh` — operator/agent may add as a follow-up once 1 week of rotation baselines accumulate (`nightly_classify.py` requires ≥2 nights / 4 trials).
- Whether to also add `opencode-ailang-12b` later — deferred because `opencode` injects a ~100k-token framework prompt (`local-ollama-eval/SKILL.md:210`), which is incompatible with AILANG 12B's 16k context window.

## Non-Goals

- **Running AILANG 12B on Python/JS/Go cross-language benchmarks**: AILANG 12B is an AILANG specialist; cross-language comparison stays on general models (`qwen3.8:27b`).
- **Onboarding `opencode-ailang-12b`**: `opencode`'s ~100k-token framework prefix exceeds AILANG 12B's 16,384 context ceiling.
- **Re-running the Dec 3 `v1.0.0` cloud baseline**: `publish-unified-dashboard.sh` already merges `baselines/v1.0.0` with `os-rolling/v1.0.2/` onto one anchored leaderboard (`model-manager` §5.5 / §7).

## Timeline

- **Day 1 (~3h coding + testing)**: Phase 1 (Go registry/harness support + unit tests) & Phase 2 (`dev.ollama.serve.plist` + `os-rotation-filler.sh` + `make quick-install`).
- **Day 1 (~2h background rig time)**: Phase 3 (standard `core,frontier` anchored ELO + initial agent `core` placement + unified dashboard publish).

**Total: ~5 hours (1 day)**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| `os-rotation-filler.sh` cycle wall-time lengthens with 2 extra models | Low | AILANG 12B (`12B` @ `16k` compact prompt) runs ~3–5× faster per benchmark than dense `qwen3.8:27b` (`30–60s` vs `3–10m`), adding only ~6–10 min per 3-benchmark chunk |
| Explicit `--microrag on` in `os-rotation-filler.sh` overrides `default_microrag: "off"` if precedence is wrong | High | `default_microrag: "off"` on a fine-tuned model takes precedence over suite-level `--microrag on` unless an explicit A/B flag (`AILANG_FORCE_AB_MICRORAG=1`) is set; verified by unit test |
| Restarting `dev.ollama.serve` to pick up `OLLAMA_MAX_LOADED_MODELS=3` interrupts an active filler chunk | Med | Acquire `rig_lock_acquire wait` before reloading `dev.ollama.serve.plist` so zero in-flight chunks are interrupted |

## Related Documents

**Implemented (informs design):**
- `MOTOKO.md` (§21 — rig cutover to `mk-20261217` with `ollama_12b` profile)
- `.agents/skills/local-model-onboarding/SKILL.md` & `.agents/skills/model-manager/SKILL.md` (§5.5 anchored ELO & rolling bank)

**Planned (checked for overlap — distinct):**
- [design_docs/planned/v1_1_0/m-finetune-round9-pkg-swarm-worker-sprint-plan.md](design_docs/planned/v1_1_0/m-finetune-round9-pkg-swarm-worker-sprint-plan.md) — Round 9 multi-package training experiment (concluded, froze weights at `v1.1.0`); does not cover eval-suite rotation onboarding.
- [design_docs/planned/m-eval-data-hosting-decouple.md](design_docs/planned/m-eval-data-hosting-decouple.md) — Runtime GCS bucket sync (`gs://ailang-multivac-dev-benchmarks`) used by `os-rotation-filler.sh` and `publish-unified-dashboard.sh`.

## References

- [Design Axioms](/docs/references/axioms)
- [models.yml](file:///Users/voightkampff/dev/sunholo-data/ailang/internal/modelreg/models.yml)
- [os-rotation-filler.sh](file:///Users/voightkampff/dev/sunholo-data/ailang/tools/launchd/os-rotation-filler.sh)
- [publish-unified-dashboard.sh](file:///Users/voightkampff/dev/sunholo-data/ailang/tools/publish-unified-dashboard.sh)

---

**Document created**: 2026-12-17
**Last updated**: 2026-12-17

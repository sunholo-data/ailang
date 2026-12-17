# Sprint Plan: M-EVAL-AILANG-12B-ROTATION — Onboard AILANG 12B into Version Eval Loops & Leaderboards

## Summary
- **Sprint ID**: `M-EVAL-AILANG-12B-ROTATION`
- **Design Doc**: [m-eval-ailang-12b-rotation.md](file:///Users/voightkampff/dev/sunholo-data/ailang/design_docs/implemented/v1_0_3/m-eval-ailang-12b-rotation.md)
- **Goal**: Add declarative 16k fine-tune defaults (`default_prompt_version`, `default_microrag`, `minimal_harness_context`) to `modelreg.ModelConfig`, register `motoko-ailang-12b` + `pi-ailang-12b` + `ollama-ailang-12b` (`marked/ailang-gemma-4-12b:v1.1.0`), wire AILANG-only continuous version rotation with co-resident VRAM (`OLLAMA_MAX_LOADED_MODELS=3`), and bank initial `v1.0.2` placement onto the unified and OS leaderboards.
- **Duration**: 1 day (~5 hours, 3 sequential milestones)
- **Estimated Total LOC**: ~290 LOC (implementation + config + tests)
- **Risk Level**: Low (opt-in per-model fields, zero change to existing non-FT models, 800-line ceiling headroom >150 lines on all touched Go files)

## Registry Reuse Audit
- `M1_MODEL_DEFAULTS_AND_REGISTRY`: `none` — Internal Go `internal/modelreg` + `internal/eval_harness` + YAML/JSON configs; not an AILANG `.ail` package capability.
- `M2_RIG_ROTATION_WIRING`: `none` — Shell launchd scripts (`tools/launchd/os-rotation-filler.sh`, `tools/os-release-snapshot.sh`) and launchd plist (`tools/launchd/dev.ollama.serve.plist`).
- `M3_INITIAL_PLACEMENT_AND_PUBLISH`: `none` — Operational rig run, changelog fragment, and unified dashboard JSON refresh.

## File Size Audit (800-Line Gate)
- `internal/modelreg/models.go`: 634 lines (+12 → ~646)
- `internal/modelreg/validate.go`: 116 lines (+12 → ~128)
- `internal/eval_harness/agent_runner_multi.go`: 580 lines (+20 → ~600)
- `internal/eval_harness/agent_task.go`: 191 lines (+22 → ~213)
- `cmd/ailang/eval_benchmark.go`: 423 lines (+12 → ~435)
- `cmd/ailang/eval_benchmark_agent.go`: 552 lines (+12 → ~564)

## Milestones

### Milestone 1 (`M1_MODEL_DEFAULTS_AND_REGISTRY`): Per-Model Fine-Tune Envelope & Registry Rows (~195 LOC) ✅
- **Dependencies**: None
- **Files**:
  - `internal/modelreg/models.go`, `internal/modelreg/validate.go`, `internal/modelreg/models.yml`
  - `internal/eval_harness/agent_runner_multi.go`, `internal/eval_harness/agent_task.go`, `internal/eval_harness/model_defaults_test.go`
  - `cmd/ailang/eval_benchmark.go`, `cmd/ailang/eval_benchmark_agent.go`
  - `tools/pi-extensions/models.mission.json`, `tools/setup/pi-ollama-models.json`
- **Acceptance Criteria**:
  - [x] `TST-12B-01`: Unit test verifies `ModelConfig` parses `default_prompt_version`, `default_microrag`, and `minimal_harness_context`, and `ModelsConfig.Validate()` rejects invalid `default_microrag` values outside `{"", "on", "off"}`.
  - [x] `TST-12B-02`: Unit test verifies `ResolveModelPromptVersion` uses `cfg.DefaultPromptVersion` (`"ft-compact-v1"`) when CLI `--prompt-version` is empty and `lang == "ailang"`, while an explicit CLI `--prompt-version` overrides it and non-`ailang` languages ignore it.
  - [x] `TST-12B-03`: Unit test verifies `BuildEvalExecutorTask` sets `task.MinimalHarnessContext = true` and `task.ExtraEnv["AILANG_MICRORAG_ENABLED"] = "0"` (overriding suite `--microrag on`), and `maybePrependTrapsCardForModel` omits the dialect-traps card when `cfg.MinimalHarnessContext` is true.
  - [x] `TST-12B-04`: `motoko-ailang-12b`, `pi-ailang-12b`, and `ollama-ailang-12b` are registered in `internal/modelreg/models.yml` (`marked/ailang-gemma-4-12b:v1.1.0`), mirrored in `tools/pi-extensions/models.mission.json` (`maxTokens: 8192`, `contextWindow: 16384`), and pass `TestPiModelsConfigMatchesRegistry`, `TestLocalEvalRowsRequireLeasedProvider`, and `TestModels_DefaultThinkingIsExplicit`.

### Milestone 2 (`M2_RIG_ROTATION_WIRING`): Rig VRAM Co-Residency & Continuous Version Rotation (~65 LOC) ✅
- **Dependencies**: `M1_MODEL_DEFAULTS_AND_REGISTRY`
- **Files**:
  - `tools/launchd/dev.ollama.serve.plist`
  - `tools/launchd/os-rotation-filler.sh`
  - `tools/os-release-snapshot.sh`
  - `changelogs/unreleased/2026-12-17-eval-ailang-12b-rotation.md`
- **Acceptance Criteria**:
  - [x] `TST-12B-05`: `tools/launchd/dev.ollama.serve.plist` sets `OLLAMA_MAX_LOADED_MODELS` to `3`, `tools/launchd/os-rotation-filler.sh` includes `OS_FILLER_AILANG_ONLY_MODELS` (`motoko-ailang-12b,pi-ailang-12b`) in the primary AILANG-only pass (and dark-model health check) while excluding them from the 4-language pass, and `bash -n tools/launchd/os-rotation-filler.sh tools/os-release-snapshot.sh` passes.
  - [x] Clean binary installed via `make quick-install` and `~/.pi/agent/models.json` updated with `marked/ailang-gemma-4-12b:v1.1.0`; `ailang eval-suite --agent --models motoko-ailang-12b,pi-ailang-12b --benchmarks fizzbuzz --langs ailang --dry-run` resolves both executors cleanly.
  - [x] Changelog fragment added at `changelogs/unreleased/2026-12-17-eval-ailang-12b-rotation.md` and `make check-changelog` + `make check-file-sizes` pass.

### Milestone 3 (`M3_INITIAL_PLACEMENT_AND_PUBLISH`): Live Placement & Unified Leaderboard Refresh (~30 LOC) ✅
- **Dependencies**: `M2_RIG_ROTATION_WIRING`
- **Acceptance Criteria**:
  - [x] Under `rig_lock_acquire`, `dev.ollama.serve.plist` reloaded with `OLLAMA_MAX_LOADED_MODELS=3` and live agent smoke (`fizzbuzz` + initial `core` slice) on `motoko-ailang-12b,pi-ailang-12b` banks valid rows (`prompt_version: "ft-compact-v1"`, `microrag: "off"`, `resolved_profile: "ollama_12b"`) into `eval_results/rotation/os-rolling/v1.0.2/agent/`.
  - [x] Standard-mode `ollama-ailang-12b` `--tier core,frontier --langs ailang` placement completes and is persisted into `~/.ailang/state/observatory.db` via `go run ./tools/eval-elo ... --mode standard --persist`.
  - [x] `tools/os-release-snapshot.sh v1.0.2` and `tools/publish-unified-dashboard.sh v1.0.2` refresh `docs/static/benchmarks/os/latest.json`, `os/history.json`, and `docs/static/benchmarks/latest.json` (plus GCS bucket sync), confirming `AILANG 12B` appears on both leaderboards.

## Focused Validation Gates
- `go test ./internal/modelreg/... ./internal/eval_harness/... ./cmd/ailang/...`
- `make check-file-sizes`
- `make check-changelog`
- `bash -n tools/launchd/os-rotation-filler.sh tools/os-release-snapshot.sh`

# Sprint Plan: M-FINETUNE-ROUND9-PKG-SWARM (`AILANG 12B v1.2.0` Package Swarm Worker)

## Summary

Turn `AILANG 12B` from a `75.0%` single-file solver into a reliable `$0` Tier-0 multi-package swarm worker on existing `ailang pkg` repositories, eliminating the three verified Chess Run 9 bottlenecks (`benchmark/solution.ail` path/overwrite prior, `motoko_agent_header()` path steering, and `>4`-worker Ollama queue `stream: idle timeout`s) without regressing single-file Held-Out Core or contaminating `task-chess`.

- **Design Doc**: `design_docs/planned/v1_1_0/m-finetune-round9-pkg-swarm-worker.md`
- **Duration**: 1.5–2 days (~350 LOC + ~2.5 GPU-hours on M4 Max)
- **Target Release**: `AILANG 12B v1.2.0` (preserving `:v1.0.0` and `:v1.1.0` tags)

---

## Milestones

### M1: Contamination Guard + `0`-GPUh Harness & Concurrency Fixes (~110 LOC)
- **Files**:
  - `tools/finetune/heldout.json`, `tools/finetune/extract_lang.py`, `tools/finetune/split_long_modules.py` — quarantine `task-chess`, `task-inventory`, `examples/chess`, `~/.ailang/state/pkgpar*`, and PLE task outputs.
  - Motoko `packages/motoko-ext-ailang-tools/register.ail` + `.motoko/config/ollama_12b/ailang_tools.json` (in `~/dev/mk-12b` / PR follow-up to `motoko_agent#13`) — task-neutral `motoko_agent_header()` (`<pkg>/<mod>.ail`) + opt-in `"require_read_before_overwrite": true` guard returning existing file contents inline when `WriteFile` targets an unread existing file.
  - `tools/pkgpar_swarm/pilot.sh` — `PILOT_LOCAL_CONCURRENCY=4` worker semaphore matching `OLLAMA_NUM_PARALLEL=4`, leased `:11434` LLM unload before `:11436` runs, stream-idle timeout headroom, and `PILOT_TIER_SECS="90 300 600"`.
- **Verification**:
  - `ailang test packages/motoko-ext-ailang-tools/register.ail` (including new unit test for `require_read_before_overwrite`).
  - Python unit test verifying `task-chess` / `task-inventory` paths and hashes are rejected by `heldout.json`.

### M2: `0`-GPUh Causal Baseline on `task-chess` (`c9m3`, `AILANG 12B v1.1.0` + M1 Fixes) (~0 LOC, ~25m rig run)
- **Action**: Run `pilot.sh` Arm F (`c9m3`) with `marked/ailang-gemma-4-12b:v1.1.0` + M1's read-before-overwrite guard, task-neutral header, `PILOT_LOCAL_CONCURRENCY=4`, and `90s` Tier-0 cap.
- **Acceptance / Causal Measurement**:
  - `0` `ollama stream: idle timeout` errors across Stages 1–5 (was `8+` in `c9m2`).
  - `0` blind overwrites of existing `<pkg>/<mod>.ail` files and `0` fallback attempts to `benchmark/solution.ail`.
  - Separates exact harness/concurrency gain on `v1.1.0` before weight training.

### M3: Zero-Leak Package-Worker Trajectory Generator & `mix-pilot9-g2e` (~220 LOC)
- **Files**:
  - `tools/finetune/synth_pkg_episodes.py` & `tools/finetune/test_synth_pkg_episodes.py` — generates `350–450` verified `todo`-stub → `ReadFile` → `EditFile` → `ailang check --package .` / Z3 repair → `ailang pkg checkpoint` episodes across `ailang-packages`, `ailang-world`, `ailang-parse`, `docparse`, and `stapledons-godot`.
  - `tools/finetune/build_g2e_pkg_mix.py` — builds `~/models/finetune/mix-pilot9-g2e/{train,valid,mix_report}.json` (`40%` package-worker episodes, `35%` `g2d` single-file Motoko/`pi` episodes, `25%` `g2b` Z3/language replay; `100%` `<|channel>thought` mask check + `0` held-out leakage assertion across all 25 Core/Stretch IDs + `task-chess` + `task-inventory` + `PLE`).
- **Verification**:
  - `python3 -m unittest tools/finetune/test_synth_pkg_episodes.py` passes (`0` `benchmark/`-only monoculture, `0` held-out leakage, `100%` green `ailang pkg checkpoint` on synthesized targets).

### M4: Train `g2e` (`~2.5` GPUh from `g2b`) & Dual-Gate Evaluation (`Held-Out Core` + `task-chess` `c10m`) (~40 LOC runner)
- **Files**:
  - `tools/finetune/run_g2e_pkg_worker.sh` — resumable runner (`train_g2e` warm-started from `g2b` @ `lr=5.0e-6`, `clip=0.5` → `serve_g2e` `mxfp8` + `nvfp4` → `eval_motoko_core` `2×12` → `eval_pkgpar_chess` `c10m`).
- **Dual Promotion Gate (`D-FT-27`)**:
  1. `2 × 12` Held-Out Core in Motoko `ollama_12b`: **`≥ 18/24` (`75.0%`)** with **`< 0.5%`** dropped tool calls.
  2. `task-chess` (`c10m` Arm F, `12B → Haiku → Opus`): **`≥ 11/21` (`≥ 50%`) Tier-0 green package checkpoints by `AILANG 12B`** and total 5-stage runtime **`≤ 1,500s`**.

### M5: Versioned `v1.2.0` Publish, Docs (`Field Note 37`), & Rig Cleanup (~30 LOC)
- **Action** *(runs only if M4 passes both gates)*:
  - Publish `marked/ailang-gemma-4-12b:{v1.2.0,latest,v1.2.0-nvfp4,nvfp4}` (preserving `:v1.0.0` and `:v1.1.0`) and `Sunholo/ailang-gemma-4-12b*` tag `v1.2.0`.
  - Record `Chess Run 10` in `design_docs/planned/v0_63_0/m-pkg-swarm-escalation-experiment.md` and **Field Note 37** in `docs/docs/finetuning/field-notes.md`.

# M-FINETUNE-CORPUS-V2: Unified Reproducible Corpus Pipeline, Hard-Fail Quarantine, and Tier-2 (`Qwen4-35B-A3B`) Plumbing Gate

**Status**: Implemented
**Target**: v1.1.0
**Priority**: P0 (High — Hard prerequisite before training Tier-2 `Qwen4-35B-A3B` or `AILANG 12B v1.2`)
**Estimated**: 2 days (~12–14 hours across 4 milestones)
**Dependencies**:
- `M-EVAL-AILANG-12B-ROTATION` (shipped `6a0f1dbec` — declarative fine-tune defaults & rotation baseline)
- `M-EVAL-LONG-HORIZON-PLE` ([m-eval-long-horizon-ple.md](m-eval-long-horizon-ple.md) — PLE task quarantine source)

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Replaces 6 ad-hoc `build_mix*.py` / `build_g2*.py` scripts with one manifest-driven `build_dataset.py` emitting deterministic SHA-256 `provenance.json` |
| A2: Replayability | +1 | Every dataset build pins `ailang --version`, source repo git SHAs, `quarantine.json` SHA-256, and per-shard digests |
| A3: Effect Legibility | 0 | No language effect changes; corpus synthesis explicitly preserves `! {Effects}` signatures checked by `ailang check` |
| A4: Explicit Authority | +1 | `quarantine.json` is an explicit allowlist/denylist boundary enforced both pre-ingestion and post-assembly (`verify_quarantine.py` hard-fail exit 1) |
| A5: Bounded Verification | +1 | Wires Z3-backed `ailang check --verify` + non-vacuity body-mutation checks (`ai_contract_linter.py`) as an automated dataset oracle |
| A6: Safe Concurrency | 0 | Dataset extraction runs read-only worker pools without contending with the rig GPU lock |
| A7: Machines First | +1 | Teaches machine-native discovery (`ailang docs`, `ailang iface --compact`, `ailang check --package`) and in-place `EditFile` package maintenance instead of `benchmark/solution.ail` whole-file overwrites |
| A8: Minimal Syntax | 0 | No language syntax changes |
| A9: Cost Visibility | 0 | CPU-only corpus build ($0); Gate-4 smoke capped at 100 steps before committing cloud GPU hours |
| A10: Composability | +1 | Emits model-agnostic canonical chat/tool JSONL (`reasoning_content` + `tool_calls`), rendered at train time into either Qwen 4 (`<think>`) or Gemma 4 (`<|channel>thought`) templates |
| A11: Structured Failure | 0 | `verify_quarantine.py` emits structured JSON violation reports naming exact offending line, rule, and matched digest |
| A12: System Boundary | 0 | Strictly separates eval/benchmark workspaces (`ple-harness` runs, `pkgpar-pilot`, `frontier_refs`) from clean training repositories |

**Net Score: +6** → **Decision: Move forward**

---

## Problem Statement

AILANG `12B v1.0` (`g2c`) and `v1.1.0` (`g2d`) proved that compact-prompt (`~2.2k` tok) QLoRA fine-tuning lifts Held-Out Core agent pass rates on a `12B` local model to **`75%–80%` in Motoko** (`1,559.5` unified Agent ELO on `v1.0.2`). However, our multi-package swarm trial (`Chess run 9`, [m-pkg-swarm-escalation-experiment.md](../v0_63_0/m-pkg-swarm-escalation-experiment.md)) and our Gate 1A/1B audits exposed two systemic blockers preventing us from scaling to **Tier-2 (`Qwen4-35B-A3B`)** or **`12B v1.2`**:

**Current State (Verified Metrics):**
1. **Six Quarantine Leakage Holes on `dev`:**
   - `tools/finetune/extract_lang.py` filters repository `.ail` files only by `norm_hash` against `eval_results/` heldout outputs (`SKIP` has no benchmark path bans). Direct verification against `12,646` heldout hashes showed `extract_lang.py` fails to block **`22/22` `benchmarks/frontier_refs/*.ail`** (including 9 files covering 8 Stretch heldout benchmarks), `2/2` `benchmarks/prompt_injection/*.ail`, `7/7` `tools/pkgpar_swarm/task-chess/`, `8/8` `tools/pkgpar_swarm/task-inventory/`, and `7/7` `examples/chess/` + `examples/runnable/chess_perft.ail`.
   - `ailang-parse` contains `docparse/services/docx_parser.ail` (`2,186` LOC) and `markdown_parser.ail` (`751` LOC), which are the exact `solution_files` targets of `benchmarks/docx_reimplement.yml` and `benchmarks/markdown_reimplement.yml`.
   - `tools/finetune/heldout.json` on `dev` lists only `25` IDs (`12` core + `12` stretch + `1` retired) and lacks `ple_task_ids` (`google/physical-engineerings-last-exam`, 29 dev + 56 test tasks) and nested run-workspace exclusions (`ple-harness` holds `2,965` `.ail` files across trial workspaces vs `35` core source files).
   - `internal/eval_harness/finetune_heldout_test.go` tests only 6 Pilot 1–4 readers on `eval_results` fixtures; it never tests `extract_lang.py` repo-path scans, `split_long_modules.py`, `ai_contract_linter.py`, or `build_g2*.py`.
2. **Severe Single-File `benchmark/solution.ail` Bias & Untapped Ecosystem Corpus:**
   - In `g2d` (`958` rows), `1,202/1,202` file paths were under `benchmark/...` and only `2` rows mentioned `ailang.toml`, causing the fine-tuned model to overwrite package files from scratch (`0/4` Chess package completions before Haiku escalation).
   - Meanwhile, **`>300,000` LOC of clean post-`2026-11-06` production AILANG** sits unused on the Studio rig: `mk-20261217` (`575` files, `156,950` LOC incl. `190 >150L`), `ailang-parse` (`137` non-frontier files, `~45k` LOC), `ailang-packages` (`46` packages, `166` files, `20.5k` LOC), `daneel` (`14` packages, `80` files, `21.2k` LOC), `ailang-world` (`87` files, `19.2k` LOC), `docparse` + `email-parse` (`130` files, `28.2k` LOC), and `stapledons-godot-ailang100` (`524` files, `110.8k` LOC).
   - **`2.55 GB` (`1,879` files) of full-wire Motoko session JSONLs** (`~/dev/mk-*/.motoko/logfile/*.jsonl`, containing untruncated tool calls, tool results, and thinking) + **`1,338` completed `motoko` chains (`136,724` `session_tools` rows) in `observatory.db`** have never been extracted (`tools/finetune/extract_traj.py` is obsolete Pilot-1 code that strips thinking and reads only `opencode.db`).
   - **`1,525+` uncontracted `export pure func`s** across `std/` (`211`) and production packages have `0` emitted Z3 contract pairs (`tools/finetune/ai_contract_linter.py` is untracked on disk and audit-only), and `0` episodes in `g2d` taught `ailang docs` / `ailang iface --compact` discovery before editing.
3. **Fragmented Builders & Unverified `Qwen4-35B-A3B` Plumbing:**
   - Six separate builder scripts (`build_mix5.py`, `build_mix5d.py`, `build_mix7.py`, `build_g2c_onpolicy.py`, `build_g2d_motoko_mix.py`, plus unmerged `wip:build_g2e_pkg_mix.py`) hardcode Gemma 4 `<|channel>thought` formatting and emit no SHA-256 provenance.
   - Our primary Tier-2 candidate **`Qwen4-35B-A3B`** (`98.0%` Phase-0 ceiling, `94.0%` best-of-3 at `~7×` fewer thinking tokens and `~3×` faster decode than dense `Qwen3.8-27B`) uses a brand-new `qwen4_moe` architecture (`35B` MoE + `20.5B` Per-Layer N-gram Embedding table = `56.8B` physical params) with 3D fused expert tensors (`mlp.experts.gate_up_proj`, `mlp.experts.down_proj`) whose 100-step QLoRA → Ollama export round-trip must be smoke-verified before full cloud training.

**Impact:** Blocks all Tier-2 (`Qwen4-35B-A3B`) and `12B v1.2` fine-tuning; risks benchmark contamination if ad-hoc scripts are re-run against updated repos.

---

## Goals

**Primary Goal:** Replace fragmented fine-tune scripts with a single manifest-driven, model-agnostic `tools/finetune/build_dataset.py` guarded by a hard-fail `quarantine.json` verifier (`0` leaks across Core/Stretch/Frontier/Swarm/PLE), harvesting **~10,000–12,000 compiler-verified examples (`~25–30M` tokens)** across all 5 AILANG data buckets, and pass a 100-step Gate-4 QLoRA + Ollama round-trip smoke on **`Qwen4-35B-A3B`**.

**Success Metrics:**
- **Quarantine coverage:** `6` verified leakage holes on `dev` → **`0`** (`verify_quarantine.py` + `go test ./internal/eval_harness -run TestFinetune` enforce path, benchmark-ID/`_vN`, package-prefix, PLE-slug, prompt-fingerprint, and normalized SHA-256 code-block checks).
- **Builder consolidation:** `6` ad-hoc Gemma-only `build_*.py` builders → **`1`** manifest-driven `build_dataset.py` emitting `provenance.json` with SHA-256 digests and supporting both `qwen4-35b-a3b-32k` and `gemma4-12b-v1.2-16k` profiles.
- **Multi-package & discovery representation:** `ailang.toml` package trajectories increase from `2/958` (`0.2%`) → **`≥45%` of multi-turn rows** (`Bucket B + D`), with `0%` `benchmark/solution.ail` paths in package/discovery buckets.
- **Gate-4 Tier-2 plumbing verification:** 100-step `Qwen4-35B-A3B` QLoRA smoke verifies non-zero 3D expert + attention gradients, clean loss decrease, successful export into isolated `:11439` serving, `has_loop == false` on greedy `temp=0.0` BST generation, and 4-stream concurrency stability.

---

## Verification Log (Codebase & Host Premises Verified Before Design)

| ID | Premise / Claim | How Verified | Result |
|----|-----------------|--------------|--------|
| `V1` | `tools/finetune/heldout.json` on `dev` contains only `core` (12), `stretch` (12), and `retired_excluded` (1), with zero PLE, frontier-ref, or swarm-package bans | `read_file` on `tools/finetune/heldout.json` (lines 1–44) | Confirmed (25 IDs total; frozen `2026-11-05`, amended `2026-11-11`) |
| `V2` | `tools/finetune/extract_lang.py` `SKIP` tuple lacks `/benchmarks`, `/task-chess`, `/task-inventory`, `/examples/chess`, `/testdata`, and `/ple-` exclusions | `read_file` on `tools/finetune/extract_lang.py` line 38: `SKIP = ("node_modules", "/.ailang/cache", "/eval_results", "/.git/", "/target/", "/dist/")` | Confirmed |
| `V3` | `internal/eval_harness/finetune_heldout_test.go` tests 6 readers on `eval_results` fixtures only and does not test `extract_lang.py` repo-scan mode, `split_long_modules.py`, `ai_contract_linter.py`, or dataset builders | `read_file` on `internal/eval_harness/finetune_heldout_test.go` lines 144–248 | Confirmed |
| `V4` | There is **no** `tools/finetune/build_dataset.py`, `tools/finetune/quarantine.json`, or `tools/finetune/verify_quarantine.py` on `dev` | `ls -1 tools/finetune/` | Confirmed absent (6 fragmented `build_*.py` scripts exist instead) |
| `V5` | `ailang check` supports `--package`, `--verify`, and `--format agent`, `ailang docs` supports `--list` / `--all-functions` / `--signatures`, and `ailang iface` supports `-compact` | Live `ailang check --help`, `ailang docs --help`, `ailang iface --help` | Confirmed |
| `V6` | `tools/thirdparty-bench/ple/fetch.sh` pins HF dataset `google/physical-engineerings-last-exam` at revision `9ca4de831267dd81750f958c6c6c58df6407104b` and `SELECTION.ids` names `seismic-diaphragm-shear,heat-rejection-life-cycle-cost,frame-extension-method` | `read_file` on `tools/thirdparty-bench/ple/{SELECTION.ids,fetch.sh}` | Confirmed |
| `V7` | Host Studio rig holds `575` `.ail` files (`156,950` LOC) in `~/dev/mk-20261217`, `1,879` Motoko session JSONL files (`2.55 GB`) across `~/dev/mk-*/.motoko/logfile/`, and `1,338` completed `motoko` chains (`136,724` `session_tools` rows) in `~/.ailang/state/observatory.db` | Live read-only `host_corpus_probe.py` execution (`task-5444`) | Confirmed |
| `V8` | `tools/finetune/ai_contract_linter.py` and `tools/finetune/test_ai_contract_linter.py` exist as untracked files in the main checkout and are not yet committed to `origin/dev` | `git status --short` (`?? tools/finetune/ai_contract_linter.py`, `?? tools/finetune/test_ai_contract_linter.py`) | Confirmed |
| `V9` | `eval_results/qwen4_phase0_2026_12_08/summary.json` shows `or-qwen4-35b-a3b` achieved `80.7%` `pass@1`, `94.0%` `best_of_n_exact`, and `98.0%` `best_of_n_ceiling` across 50 benchmarks (`150` trials) with `~1.4k–8.3k` tokens/solve | Direct JSON read of `eval_results/qwen4_phase0_2026_12_08/summary.json` | Confirmed |
| `V10` | No compiler/runtime packages (`internal/parser`, `internal/types`, `internal/eval`, `internal/vm`, `internal/effects`, `cmd/ailang/exec.go`) are modified by this design | Scope audit of `tools/finetune/` + `internal/eval_harness/finetune_heldout_test.go` | Confirmed (Conflict Surface N/A for language grammar/evaluator; reader compatibility preserved below) |
| `V11` | Live untrained `Qwen4-35B-A3B` in Motoko (`motoko-or-qwen4-35b-a3b`, `cloud` profile, `microrag=off`) solves **`22/24` (`91.7%`)** Held-Out benchmarks (`12/12` Core = `100.0%`, `10/12` Stretch = `83.3%`, anchored Agent ELO **`2,173`**) at **`16.2s` median duration** and **`3,038` median output tokens** (`7.0` median turns; only failures: `cp_60149` `compile_error` after 104 turns and `log_file_analyzer` `logic_error`) | Live `ailang eval-suite --agent` probe (`chains 2b8eaf5a` + `9adcd082`, `/tmp/qwen4_motoko_heldout24`) | Confirmed (`2026-12-17`) |

---

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Quarantine ALL of `benchmarks/frontier_refs/**` (22 files) + `docparse/services/{docx_parser,markdown_parser}.ail` + all 85 PLE tasks + `task-chess`/`task-inventory` in `quarantine.json` | Any leak invalidates before/after ELO, multi-package swarm benchmarks, and long-horizon PLE evaluations permanently | human | design | high |
| Emit model-agnostic canonical chat/tool JSONL (`messages[]` with explicit `reasoning_content` and `tool_calls`) from `build_dataset.py` rather than pre-baked Gemma `<\|channel>thought` strings | Allows the exact same verified `Corpus v2` build to train `Qwen4-35B-A3B`, `Qwen3.8-27B` (fallback), and `Gemma 4 12B v1.2` via per-family Jinja renderers | agent | design | high |
| Harvest multi-turn agent trajectories from Motoko session JSONLs (`2.55 GB`) + `observatory.db` (`session_tools`/`chat_messages`), NEVER from `eval_results/*.json` `agent_transcript` | `eval_results/*.json` truncates tool args (`…(+N bytes)`) and omits tool results (`CLAUDE.md` §1); training on truncated args corrupts tool-call emission | agent | design | high |
| Primary Tier-2 target is `Qwen4-35B-A3B`, gated by a 100-step Gate-4 QLoRA + isolated `:11439` Ollama `>=0.40.21` round-trip smoke (with `Qwen3.8-27B` as zero-risk fallback if `qwen4_moe` PLE export hits an upstream blocker) | Captures `Qwen4`'s `~15–20×` faster turn latency (`3.5B` active MoE + concise thinking) without risking multi-day cloud GPU spend on unverified export plumbing, and leaves system Ollama `0.40.19` untouched during gating | human | design | med |
| Keep `tools/finetune/heldout.json` synchronized (or derived) as the 24+1 eval-suite benchmark list while `tools/finetune/quarantine.json` serves as the superset training exclusion manifest | Existing eval scripts (`summarize_pilot.py`, `TestFinetuneHeldoutMatchesBenchmarks`) expect `heldout.json` `core`+`stretch` to map 1:1 to `benchmarks/<id>.yml` | agent | implementation | low |

### Design Freeze

Before implementation begins, these must be resolved:
- [x] Primary Tier-2 model family selected: **`Qwen4-35B-A3B`** (with Gate-4 100-step QLoRA + `:11439` export gate; `Qwen3.8-27B` fallback).
- [ ] Confirm full quarantine scope in `quarantine.json` (`24+1` `heldout.json` + all `22` `benchmarks/frontier_refs/*.ail` + `docx_parser.ail` & `markdown_parser.ail` + `task-chess` / `examples/chess` / `chess_perft.ail` + `task-inventory` + all `85` PLE tasks & `ple-harness` run workspaces).
- [ ] Confirm cloud training venue for Gate-4B / full Tier-2 run (GCP / Colab `A100/H100 80GB` credits vs local MLX 4-bit smoke).

---

## Solution Design

### 1. Hard-Fail Quarantine Layer (`tools/finetune/quarantine.json` + `verify_quarantine.py`)

We keep `tools/finetune/heldout.json` intact for `eval-suite` benchmark list consumers (`TestFinetuneHeldoutMatchesBenchmarks`) and introduce **`tools/finetune/quarantine.json` (`schema_version: 2`)** as the single training-exclusion authority loaded by every extractor and enforced by `verify_quarantine.py`:

1. **`eval_benchmark_ids`**:
   - Imports `core` (12), `stretch` (12), and `retired_excluded` (1) from `heldout.json`, plus frontier/long-frontier/reimplement IDs (`docx_reimplement`, `markdown_reimplement`, `ssa_constant_fold`, `contract_rle_roundtrip`, `contract_sorted_merge`, `commonmark_emphasis`, `gauntlet_10`, `legal_obligation_engine`, `quine`).
   - Automatic `_v\d+$` stem stripping so any future `_v2` / `_v3` successor is banned automatically.
2. **`banned_path_globs`** (evaluated on normalized `/` paths prior to file read AND against `workspace` / `cwd` columns in `observatory.db` & Motoko session logs):
   - `**/benchmarks/**`, `**/eval_projects/docx_reimplement/**`, `**/eval_projects/markdown_reimplement/**`
   - `**/docparse/services/docx_parser.ail`, `**/docparse/services/markdown_parser.ail`
   - `**/tools/pkgpar_swarm/task-chess/**`, `**/tools/pkgpar_swarm/task-inventory/**`
   - `**/examples/chess/**`, `**/examples/runnable/chess_perft.ail`
   - `**/tools/thirdparty-bench/**`, `**/eval_results/**`
   - `**/pkgpar-pilot/**`, `**/pkgpar-world/**`, `**/ple-bench/**`, `**/ple_bench/**`, `**/ple-tasks/**`, `**/ple-graders/**`
   - `**/ple-harness/runs/**`, `**/ple-harness/workspaces/**`, `**/ple-harness/.worktrees/**` (only allowlisted domain-neutral `ple-harness` core packages may be scanned)
   - `**/testdata/**`, `**/archive/broken/**`, `**/.ailang/cache/**`, `**/.ailang-scratch/**`
3. **`banned_module_prefixes` & `ple_task_ids`**:
   - Module/package prefixes: `pkg/chess/`, `chess/`, `examples/chess/`, `pkg/inventory/`, `inventory/`.
   - All `29` PLE public dev task slugs (extracted from `google/physical-engineerings-last-exam` @ `9ca4de83` `tasks/*` directory names only — never downloading `tests/` or `solution/`) + `SELECTION.{ids,md}` slugs (`seismic-diaphragm-shear`, `heat-rejection-life-cycle-cost`, `frame-extension-method`, `wind-diaphragm-shear`, `roof-deck-design`, `cooling-water-flush-plan`, `lv-cable-sizing`).
4. **`quarantined_code_sha256`**:
   - At build startup, `verify_quarantine.py` computes whitespace/comment-stripped SHA-256 digests (`norm_sha256`) of every `.ail` file under `banned_path_globs` and every heldout solution in `eval_results/`, catching copied or renamed benchmark code anywhere on disk.
5. **Post-Build Hard Gate (`verify_quarantine.py --dataset DIR`)**:
   - Scans 100% of `train.jsonl` and `valid.jsonl` (every system/user/assistant/tool message, tool argument, and code fence) for any match against `eval_benchmark_ids`, `banned_path_globs`, `banned_module_prefixes`, `ple_task_ids`, truncation markers (`…(+`, `bytes)`), empty reasoning blocks, or `quarantined_code_sha256`.
   - Asserts `train_family_groups ∩ valid_family_groups == ∅` (preventing near-duplicate slice leakage between train and valid). Exits `1` on any violation.

### 2. Unified Manifest-Driven Dataset Builder (`tools/finetune/build_dataset.py` + `corpus_manifest.yaml`)

`build_dataset.py` executes 5 deterministic stages over explicit allowlisted canonical repo roots (avoiding duplicate `-worktrees` / `-iter*` sibling directories while deduplicating by `norm_sha256`):

| Stage | Inputs | Verification Oracle | Target Clean Yield |
|-------|--------|---------------------|--------------------|
| **1. `extract-repo` (Bucket A)** | Allowlisted canonical roots: `ailang` (`std/`, `examples/`), `mk-20261217`, `ailang-packages` (`46` pkgs), `ailang-parse` (excl. 2 frontier parsers), `daneel` (`14` pkgs), `ailang-world`, `docparse`, `email-parse`, `stapledons-godot-ailang100`, allowlisted `ple-harness` core modules | `quarantine.py` pre-filter → `ailang check` (or `ailang check --package` when inside an `ailang.toml` root) using pinned current `ailang` binary; `>150L` modules sliced via `split_long_modules.py` with package-context headers + structured reasoning plan (zero bare `ft-none`) | `~3,500–4,500` items (`~9–11M` tok) |
| **2. `extract-telemetry` (Bucket B — Real)** | `~/dev/mk-*/.motoko/logfile/session_*.jsonl` (`1,879` files, `2.55 GB`) joined with `~/.ailang/state/observatory.db` (`execution_chains`, `sessions`, `session_tools`, `chat_messages`) | Filter to non-quarantined workspaces whose final `.ail` / package passes `ailang check`; preserve full tool calls + tool results + thinking; mark intermediate failed edits `weight=0` and passing recovery turns `weight=1`; normalize absolute `/Users/...` host paths to workspace-relative paths | `~1,500–2,500` real multi-turn episodes (`~5–8M` tok) |
| **3. `synth-pkg-and-cli` (Buckets B + D — Synth)** | `~80+` clean `ailang.toml` packages (`ailang-packages`, `daneel`, `mk-20261217/packages`, `ailang-world`) + `51` `std/` modules | **(B)** Port & extend `synth_pkg_episodes.py`: `ReadFile(dep.ail) -> ReadFile(target.ail) -> EditFile(fill body / fix type error) -> ailang check --package . -> ailang test` (`weight=0` on injected fault → `weight=1` on fix).<br>**(D)** Deterministic CLI lookup episodes executing real `ailang docs <mod>`, `ailang iface -compact <pkg>`, `ailang builtins list` outputs before `EditFile`/`WriteFile` | `~2,000–3,000` episodes (`~5.5–8M` tok) |
| **4. `synth-contracts` (Bucket C)** | `1,525+` uncontracted `export pure func` targets across `std/`, `ailang-packages`, `ailang-parse`, `daneel`, `mk-20261217` | Commit & extend `tools/finetune/ai_contract_linter.py`: keep only `requires`/`ensures`/`tests` passing `ailang check --verify` + `ailang test` + body-mutation `non_vacuous: true`, plus multi-turn Z3 counterexample-witness repair episodes | `~1,000–1,600` items/episodes (`~2.5–3.5M` tok) |
| **5. `assemble`** | Shards from Stages 1–4 + `corpus_manifest.yaml` profile (`qwen4-35b-a3b-32k` or `gemma4-12b-v1.2-16k`) | Enforce mix weights, token ceiling (`32,768` for Tier-2; `12,288` for `12B`), family-group train/valid split (`95/5`), `verify_quarantine.py` hard gate, and emit `train.jsonl`, `valid.jsonl`, and `provenance.json` | **`~10,000–12,000` rows (`~25–30M` tok)** for Tier-2; `~3,000` rows for `12B v1.2` |

#### Profile Mix Ratios in `tools/finetune/corpus_manifest.yaml`
- **`qwen4-35b-a3b-32k` (Tier-2 Swarm Worker & Local Lead, 32k ctx)**:
  - `32%` Multi-turn package edit + cross-package dependency read (`Bucket B`)
  - `18%` Multi-turn single-file dual-harness (`Motoko` + `pi` + `weight=0` error recovery)
  - `15%` CLI discovery-before-edit episodes (`Bucket D`: `ailang docs`, `ailang iface -compact`, `pkg docs`)
  - `15%` Z3 verified contracts & counterexample repair (`Bucket C`)
  - `20%` Compiler-verified long & short production module anchors (`Bucket A`, `100%` reasoned)
- **`gemma4-12b-v1.2-16k` (Tier-1 16k Specialist Refresh)**:
  - `25%` Multi-turn package edit (`capped <=25%` per Field Note 37 to prevent single-file Core regression), `30%` single-file dual-harness, `15%` CLI discovery, `15%` Z3 contracts, `15%` module anchors.

### 3. Model-Agnostic Template Rendering & `Qwen4-35B-A3B` Gate-4 Smoke (`tools/finetune/train_qwen4_smoke.py`)

Rather than baking `<|think|>` / `<|channel>thought` strings into JSONL shards, `build_dataset.py` emits canonical assistant turns (`{"role": "assistant", "reasoning_content": "...", "content": "...", "tool_calls": [...], "weight": 0|1}`):
- **Gemma 4 renderer** (existing `train2.py`): maps `reasoning_content` → `<|channel>thought\n...\n<channel|>` with `enable_thinking=True` LCP token-mask assertions.
- **Qwen 4 / Qwen 3.8 renderer (`train_qwen_sft.py`)**: maps `reasoning_content` → `<think>\n...\n</think>` via `Qwen/Qwen4-35B-A3B`'s Jinja `chat_template` (`enable_thinking=True`), verifying 100% unmasked target token decoding (`Field Note 18` parity) and explicitly configuring:
  1. **3D Fused Expert LoRA Targeting**: Pass `target_parameters=["mlp.experts.gate_up_proj", "mlp.experts.down_proj"]` alongside `q_proj`, `k_proj`, `v_proj`, `o_proj` and Gated DeltaNet `in_proj_*`/`out_proj` (router gate frozen), asserting `grad_norm > 0` on expert, DeltaNet, and attention tensors at step 1.
  2. **`20.5B` PLE Table Handling**: Freeze the `20.5B` Per-Layer N-gram Embedding lookup table (`ple_embed` / `engram` frozen, offloaded via `Unsloth` `gguf_packed=True` / 4-bit QLoRA on `1×80GB` GPU or isolated `mlx-lm` QLoRA venv) so trainable LoRA rank-32 adapter memory fits comfortably inside `1×80GB` cloud VRAM.
  3. **Isolated `:11439` Export & Loop/Parallelism Gate**: Export the 100-step smoke checkpoint into an isolated standalone server on `:11439` (keeping system Ollama `0.40.19` on `:11434/:11435` untouched), verify `temp=0.0` greedy BST generation (`has_loop == false`, `has_module == true`), valid tool-call JSON on 3 Core tasks, and `4`-stream parallel request stability (`#20402` regression check).

---

## Testing Strategy & Traceability Matrix

| Test ID | Scope | What It Verifies | Enforcing File |
|---------|-------|------------------|----------------|
| `TST-CORPUS-01` | Quarantine Path & `_vN` Bans | `quarantine.py` rejects all `22` `benchmarks/frontier_refs/*.ail`, `benchmarks/prompt_injection/*.ail`, `task-chess`, `task-inventory`, `examples/chess`, `chess_perft.ail`, `docx_parser.ail`, `markdown_parser.ail`, `ple-harness/runs/*`, and synthetic `<heldout>_v3` variants | `tools/finetune/test_quarantine.py` + `internal/eval_harness/finetune_heldout_test.go` |
| `TST-CORPUS-02` | Quarantine Code-Hash & PLE Leak Gate | `verify_quarantine.py` exits `1` when a renamed/comment-stripped copy of a heldout benchmark or a PLE task slug/prompt fingerprint is injected into `train.jsonl` or `valid.jsonl` | `tools/finetune/test_quarantine.py` |
| `TST-CORPUS-03` | Telemetry Wire Extractor | Motoko `.jsonl` + `observatory.db` extractor preserves `reasoning_content`, `tool_calls`, and `tool_results`, assigns `weight=0` to intermediate failed edits and `weight=1` to verified final turns, and normalizes `/Users/...` paths | `tools/finetune/test_extract_telemetry.py` |
| `TST-CORPUS-04` | Multi-Package & CLI Discovery Synth | Synthesized package-edit and `ailang docs`/`ailang iface -compact` episodes contain `0` `benchmark/solution.ail` paths and pass `ailang check --package` | `tools/finetune/test_synth_pkg_cli.py` |
| `TST-CORPUS-05` | Z3 Contract Pair Non-Vacuity | `ai_contract_linter.py` SFT emitter outputs only functions passing `ailang check --verify` + body-mutation non-vacuity | `tools/finetune/test_ai_contract_linter.py` |
| `TST-CORPUS-06` | Deterministic Assembly & Provenance | `build_dataset.py` produces deterministic `train.jsonl`/`valid.jsonl` (`train_groups ∩ valid_groups == ∅`) and complete SHA-256 `provenance.json` with `quarantine_gate: "PASS"` | `tools/finetune/test_build_dataset.py` |
| `TST-CORPUS-07` | Qwen4 Template & Token-Mask Parity | Qwen4 Jinja rendering + token masking masks 100% of system/user/tool/`weight=0` turns and preserves `<think>\n...\n</think>` + native `tool_calls` on `weight=1` turns | `tools/finetune/test_qwen4_template_mask.py` |

---

## Implementation Plan (4 Milestones, ~2 Days)

1. **Milestone 1 (`M1_QUARANTINE_HARD_GATE`, ~0.5 day)**:
   - Author `tools/finetune/quarantine.json`, `tools/finetune/quarantine.py`, and `tools/finetune/verify_quarantine.py`.
   - Wire `extract_lang.py` and `split_long_modules.py` to `quarantine.py` and expand `internal/eval_harness/finetune_heldout_test.go` (`TST-CORPUS-01`, `TST-CORPUS-02`).
2. **Milestone 2 (`M2_TELEMETRY_PKG_CONTRACT_EXTRACTORS`, ~0.75 day)**:
   - Implement `tools/finetune/extract_telemetry.py` (`Motoko` wire JSONLs + `observatory.db`, `TST-CORPUS-03`).
   - Port/extend `tools/finetune/synth_pkg_episodes.py` + `synth_cli_discovery.py` (`TST-CORPUS-04`) and commit + wire `tools/finetune/ai_contract_linter.py` SFT emission (`TST-CORPUS-05`).
3. **Milestone 3 (`M3_UNIFIED_DATASET_BUILD`, ~0.5 day)**:
   - Implement `tools/finetune/build_dataset.py` + `tools/finetune/corpus_manifest.yaml`, run the full Studio corpus extraction + `verify_quarantine.py` audit, and bank `provenance.json` (`TST-CORPUS-06`).
4. **Milestone 4 (`M4_QWEN4_GATE4_SMOKE`, ~0.5 day)**:
   - Implement Qwen4 template/mask verifier (`TST-CORPUS-07`) + 100-step QLoRA smoke script (`3D` expert `target_parameters` + frozen `20.5B` PLE) and verify isolated `:11439` export + `temp=0.0` greedy BST loop gate + 4-stream parallel check.

---

## Related Documents

- [m-eval-finetuning-data-pipeline.md](m-eval-finetuning-data-pipeline.md) — Phase-0 & Pilot 1–5 history (superseded on dataset construction & quarantine enforcement by this doc)
- [m-eval-long-horizon-ple.md](m-eval-long-horizon-ple.md) — PLE benchmark tasks (`29` dev + `56` test) quarantined by `quarantine.json`
- [m-ple-agent-advantage.md](m-ple-agent-advantage.md) — Domain-neutral AILANG packages (`sunholo/mcp_client`, parsers/emitters) eligible for training
- [m-pkg-swarm-escalation-experiment.md](../v0_63_0/m-pkg-swarm-escalation-experiment.md) — Chess run 9 diagnosis of `benchmark/solution.ail` path overfitting
- [m-eval-ailang-12b-rotation.md](../../implemented/v1_0_3/m-eval-ailang-12b-rotation.md) — Declarative fine-tune envelope & live rotation baseline (`6a0f1dbec`)

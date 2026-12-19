# Sprint Plan: M-FINETUNE-CORPUS-V2 — Unified Reproducible Corpus Pipeline, Hard-Fail Quarantine, and Qwen4-35B-A3B Plumbing Harness

## Summary
- **Sprint ID**: `M-FINETUNE-CORPUS-V2`
- **Design Doc**: [m-finetune-corpus-v2.md](m-finetune-corpus-v2.md)
- **Goal**: Close all 6 `dev` fine-tune quarantine gaps via `tools/finetune/quarantine.json` + `verify_quarantine.py` + `finetune_heldout_test.go`, harvest `2.55 GB` of untruncated Motoko wire transcripts + `observatory.db` chains + multi-package `EditFile` & CLI discovery episodes + Z3 non-vacuous contract pairs, consolidate dataset assembly into a single manifest-driven `tools/finetune/build_dataset.py` with SHA-256 `provenance.json`, run the live Studio Corpus v2 build (`qwen4-35b-a3b-32k`), and deliver the verified `Qwen4-35B-A3B` template-masking + 3D-expert cloud QLoRA training & Gate-4 smoke harness.
- **Duration**: 2 days (~12 hours engineering + dataset assembly, accelerated via parallel Neon subagents on M1 & M2)
- **Estimated Total LOC**: ~1,450 LOC (Python pipeline + tests + Go quarantine CI test + YAML manifests)
- **Risk Level**: Low-Medium (no compiler/runtime edits; strict `800`-line file cap and Windows-safe `filepath.ToSlash` in Go tests)

## Registry Reuse Audit
- `M1_QUARANTINE_HARD_GATE`: `none` — Python offline training-data quarantine enforcement and Go `internal/eval_harness` test expansion; not an AILANG `.ail` package capability.
- `M2_TELEMETRY_PKG_CONTRACT_EXTRACTORS`: `none` — Python offline extractors/synthesizers over host SQLite/JSONL & `.ail` repositories.
- `M3_UNIFIED_DATASET_BUILD`: `none` — Python manifest-driven SFT JSONL assembler & SHA-256 provenance generator.
- `M4_QWEN4_GATE4_SMOKE`: `none` — Python HuggingFace/Unsloth/PEFT Qwen4 Jinja token-masking & cloud `1×80GB` QLoRA training/smoke harness.

## File Size Audit (800-Line Gate)
- `internal/eval_harness/finetune_heldout_test.go`: 257 lines (+75 → ~332)
- `tools/finetune/extract_lang.py`: 222 lines (+25 → ~247)
- `tools/finetune/split_long_modules.py`: <300 lines (+15 → <315)
- `tools/finetune/ai_contract_linter.py`: 411 lines (+110 → ~521)
- Every new file (`quarantine.py`, `verify_quarantine.py`, `extract_telemetry.py`, `synth_pkg_cli.py`, `build_dataset.py`, `qwen4_sft.py`, and their `test_*.py` suites) budgeted at `180–450` lines (hard ceiling `<750` lines).

## Milestones

### Milestone 1 (`M1_QUARANTINE_HARD_GATE`): Hard-Fail Quarantine Manifest, Verifier & Go CI Gate (~340 LOC) ✅
- **Dependencies**: None
- **Files**:
  - `tools/finetune/quarantine.json`
  - `tools/finetune/quarantine.py`
  - `tools/finetune/verify_quarantine.py`
  - `tools/finetune/extract_lang.py`, `tools/finetune/split_long_modules.py`
  - `tools/finetune/test_quarantine.py`
  - `internal/eval_harness/finetune_heldout_test.go`
- **Acceptance Criteria**:
  - [x] `TST-CORPUS-01`: `quarantine.py` and `TestFinetuneQuarantineBlocksRepoLeaks` reject all `22` `benchmarks/frontier_refs/*.ail`, `benchmarks/prompt_injection/*.ail`, `tools/pkgpar_swarm/task-chess/**`, `tools/pkgpar_swarm/task-inventory/**`, `examples/chess/**`, `examples/runnable/chess_perft.ail`, `docparse/services/{docx_parser,markdown_parser}.ail`, `ple-harness/runs/**`, and `<heldout>_v3` successor stems (Windows-safe `/` normalization).
  - [x] `TST-CORPUS-02`: `verify_quarantine.py` exits `1` on any JSONL containing a renamed/comment-stripped copy of a quarantined `.ail` file (`norm_sha256`), a PLE task slug (`SELECTION.ids` + 29 dev slugs), a truncation marker (`…(+`, `bytes)`), or train/valid group overlap, and exits `0` on clean records.

### Milestone 2 (`M2_TELEMETRY_PKG_CONTRACT_EXTRACTORS`): Motoko/Observatory Wire Extractor, Multi-Package/CLI Synth & Z3 Contract SFT (~520 LOC) ✅
- **Dependencies**: None (runs in parallel with M1; integrates `quarantine.py` interface)
- **Files**:
  - `tools/finetune/extract_telemetry.py`, `tools/finetune/test_extract_telemetry.py`
  - `tools/finetune/synth_pkg_cli.py`, `tools/finetune/test_synth_pkg_cli.py`
  - `tools/finetune/ai_contract_linter.py`, `tools/finetune/test_ai_contract_linter.py`
- **Acceptance Criteria**:
  - [x] `TST-CORPUS-03`: `extract_telemetry.py` extracts canonical multi-turn episodes from Motoko `.jsonl` wire logs and `observatory.db`, preserving `reasoning_content`, `tool_calls`, and `tool_results`, assigning `weight=0` to failed intermediate edits and `weight=1` to passing recovery turns, and stripping `/Users/<user>/...` host prefixes.
  - [x] `TST-CORPUS-04`: `synth_pkg_cli.py` generates compiler-verified multi-package `ReadFile(dep.ail) -> ReadFile(target.ail) -> EditFile -> ailang check --package` episodes and deterministic CLI discovery episodes (`ailang docs`, `ailang iface -compact`, `ailang builtins list`) with `0` `benchmark/solution.ail` paths.
  - [x] `TST-CORPUS-05`: `ai_contract_linter.py --emit-sft-jsonl` emits canonical single-turn contract synthesis items and multi-turn Z3 counterexample-repair episodes strictly restricted to `verified >= 1`, `counterexample == 0`, and `non_vacuous == True`.

### Milestone 3 (`M3_UNIFIED_DATASET_BUILD`): Manifest-Driven `build_dataset.py`, SHA-256 Provenance & Live Corpus v2 Build (~330 LOC) ✅
- **Dependencies**: `M1_QUARANTINE_HARD_GATE`, `M2_TELEMETRY_PKG_CONTRACT_EXTRACTORS`
- **Files**:
  - `tools/finetune/corpus_manifest.yaml`
  - `tools/finetune/build_dataset.py`, `tools/finetune/test_build_dataset.py`
  - `changelogs/unreleased/2026-12-17-finetune-corpus-v2.md`
- **Acceptance Criteria**:
  - [x] `TST-CORPUS-06`: `build_dataset.py` orchestrates extraction, deduplication (`norm_sha256`), profile ratio sampling (`qwen4-35b-a3b-32k` and `gemma4-12b-v1.2-16k`), family-group 95/5 train/valid split (`train_groups ∩ valid_groups == ∅`), `verify_quarantine.py` hard gate, and emits `provenance.json` with SHA-256 digests of inputs, `quarantine.json`, `ailang --version`, and outputs.
  - [x] Live execution of `build_dataset.py --profile qwen4-35b-a3b-32k` across the Studio rig's clean repos + `2.55 GB` Motoko logs + `observatory.db` succeeds into `~/models/finetune/corpus-v2-qwen4-32k/` with `quarantine_gate: "PASS"` (`0` violations) and `make check-changelog` + `make check-file-sizes` green.

### Milestone 4 (`M4_QWEN4_GATE4_SMOKE`): Qwen4 Template/Mask Verifier & GCP/Colab `80GB` 3D-Expert QLoRA + Gate-4 Harness (~260 LOC) ✅
- **Dependencies**: `M3_UNIFIED_DATASET_BUILD`
- **Files**:
  - `tools/finetune/qwen4_sft.py`, `tools/finetune/test_qwen4_template_mask.py`
  - `tools/finetune/gate4_qwen4_smoke.sh`
- **Acceptance Criteria**:
  - [x] `TST-CORPUS-07`: `qwen4_sft.py` renders canonical `Corpus v2` episodes into Qwen4 `<think>\n...\n</think>` + native `<tool_call>` Jinja format, masks `100%` of `system`, `user`, `tool`, and `weight=0` assistant tokens (`-100`), unmasks `100%` of `weight=1` `<think>` + response/tool-call tokens, and configures PEFT/Unsloth QLoRA with `target_parameters=["mlp.experts.gate_up_proj", "mlp.experts.down_proj"]` + frozen `20.5B` PLE lookup table + step-1 expert gradient assertion.
  - [x] `gate4_qwen4_smoke.sh` passes `bash -n` and provides one-command 100-step GCP/Colab `1×80GB` smoke launch + isolated `:11439` export (`temp=0.0` greedy BST loop check + 4-stream parallel verification) without touching system Ollama `0.40.19` on `:11434/:11435`.

## Focused Validation Gates
- `python3 -m unittest discover -s tools/finetune -p "test_*.py"` (including `test_quarantine.py`, `test_extract_telemetry.py`, `test_synth_pkg_cli.py`, `test_ai_contract_linter.py`, `test_build_dataset.py`, `test_qwen4_template_mask.py`)
- `go test -count=1 ./internal/eval_harness -run "TestFinetune"`
- `make check-file-sizes`
- `make check-changelog`
- `bash -n tools/finetune/gate4_qwen4_smoke.sh`

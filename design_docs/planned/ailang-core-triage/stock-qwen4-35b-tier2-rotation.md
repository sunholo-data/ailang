# Move on-device evals to stock qwen4:35b-a3b as the Tier-2 local model (Mark 2026-12-28)

- **Date**: 2026-12-28
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `qwen4`, `35b-a3b` in `design_docs/ docs/`; `models.yml`; `tier-2`/`on-device` in `design_docs/PROGRAM.md`; `nightly-eval|rotation` in `tools/`; `motoko-local-qwen3-8-27b` in `pkg/modelreg/models.yml`; `.agents/skills/local-model-onboarding/SKILL.md`
- **Estimate**: ~50–90 lines across ≥3 files (`pkg/modelreg/models.yml` new row(s) plus `tools/launchd/os-rotation-filler.sh` / nightly-eval lane wiring plus possibly a runbook note) — exceeds DIRECT_FIX_MAX_LINES (2) and DIRECT_FIX_MAX_FILES (1), so rows 5/6 force design-doc regardless.

## Why

The **model choice** is already ruled on: `docs/docs/finetuning/decisions.md` `D-FT-29` (2026-12-22) recommends stock `qwen4:35b-a3b` (`Q4_K_M`, internal NVMe, `Ollama >= 0.40.21`) as the zero-training Tier-2 local baseline (`21/24 = 87.5%`, `2,269.5` ELO under the full `v0.16.21` prompt), and `docs/docs/finetuning/qwen4-35b-a3b.md` + `docs/docs/models/index.md` bank the Stage-0 numbers. Mark's 2026-12-28 directive (with the `:11439` control measurements, 84.6 tok/s single-stream, 104.1 tok/s 4×128k in 23 GB VRAM) *operationalizes* that decision — and the operational half is not covered anywhere.

Concretely, this repo today has **no `qwen4:35b-a3b` row in `pkg/modelreg/models.yml`** (only qwen3.5/qwen3.6/qwen3.8 families; the dense local arm is `motoko-local-qwen3-8-27b`, api_name `qwen3.8:27b-mxfp8`), so nightly lanes cannot address the model. The report itself leaves the key decision open — *"replacing/alongside dense qwen3.8:27b"* — which is row 3: a choice someone could disagree with, not a mechanical fix.

**The directive has three parts with different homes; the design doc should scope only the repo-ownable one:**

1. **Ollama upgrade (`:11434` 0.40.19 → >=0.40.25, keep `OLLAMA_MODELS` on internal NVMe)** — machine-environment change, not a repo code change. The measured trap is real (USB PLE mmap drops prefill 73.6x), but it belongs in a rig runbook / the `local-model-onboarding` skill's environment checklist, not in `models.yml`. No repo patch is actionable for this; it should be listed as a **prerequisite** with the NVMe constraint called out.
2. **Register stock `qwen4:35b-a3b` in `models.yml` + continuous on-device rotation** — the actionable core. Design questions the doc must settle:
   - Replace `motoko-local-qwen3-8-27b` (and the qwen3.6 rotation arms) or add alongside first? The report says "replacing/alongside" — undecided. Recommendation from the measured data: add alongside for at least one rotation cycle (A/B on the same rig), then retire the dense arm; the qwen3.5 retirement precedent (`models.yml` 2026-08-01 banner: keep the entry, comment out of lanes) shows the replace pattern is non-trivial and history-preserving.
   - Row shape: follow the `motoko-local-*` precedent (~50-line rows: 0/0 pricing, `max_tokens_per_bench: 3000000` equal-work gate per #545 policy, `hard_timeout_secs: 3600`, `agent_model_name: "ollama/qwen4:35b-a3b"` slash form). Likely **three** rows (motoko + opencode + pi arms) if all three harnesses move, matching the "qwen3-6 × 3 harnesses" local-rig lane in `design_docs/PROGRAM.md` (~line 124).
   - Local arms report `default_thinking: "unknown"` — verify the Qwen4 MoE's thinking mode rather than copying the caveat.
   - The known miss cluster (2 of 3 misses = Motoko `compaction_ai.json` `compaction_exhausted` bug #3012) should be cross-referenced, since fixing the harness config would likely move 21/24 → 23/24 and changes what "Tier-2 baseline" means.
3. **Banked Stage-0 results** at `~/models/finetune/eval_qwen4_35b_banked/` — outside the repo; the doc should reference them as the baseline and mirror the headline numbers, not the artifacts.

**Workflow note:** the `local-model-onboarding` skill is the end-to-end process for exactly this (hardware gate → pull → `models.yml` registration → rotation wiring). The design doc should either route execution through it or absorb its checklist; it does not substitute for the design doc, because the skill assumes "a candidate model" and here the decision to make it *the* Tier-2 slot (and the replace-vs-alongside call) needs a ruling first.

**None found** for the registration/rotation work specifically: searches for `qwen4` in `design_docs/` return only the finetune-corpus docs; no planned design doc covers moving the live rotation to this model.

# Published benchmarks as a predictor of AILANG results

Analysis first run 2026-12-08, against `docs/static/benchmarks/latest.json` (v1.0.0-rc.4,
2026-12-06) and the v1.0.0 baseline. Rerun it whenever new models are rated:
`scripts/external_proxy.py` (standard mode) and `scripts/agent_vs_standard.py` (agent vs standard).

## The question

Can a score a lab or leaderboard has already published tell us how a model will do on
AILANG, before we spend anything running it?

**Standard mode: yes, from two sources. Agent mode: no — the harness decides it, and the
current suite no longer separates strong models.**

## Standard mode

Spearman rank correlation between each published score and our AILANG standard-mode ELO
(models with ≥ 20 benchmarks). The "miss" column is leave-one-out: fit a straight line on
the other models, predict this one, average the absolute error in ELO.

| Published source | Models | Spearman | 90% CI | Typical miss |
|---|---|---|---|---|
| **AA FrontierCode 2.0** | 9 | **0.93** | 0.69–1.00 | **52 ELO** |
| **AA Intelligence Index v5.0.2** | 9 | **0.90** | 0.56–1.00 | 81 ELO |
| AA SciCode | 9 | 0.82 | 0.37–1.00 | 88 ELO |
| Arena Text | 7 | 0.79 | 0.27–1.00 | 246 ELO |
| Vals IOI v2 | 14 | 0.74 | 0.39–0.91 | 179 ELO |
| AA Terminal-Bench 4.1 | 10 | 0.64 | 0.05–0.90 | 184 ELO |
| Vals Index v2.2 | 10 | 0.58 | 0.02–0.89 | 120 ELO |
| Vals Terminal-Bench 4.0 | 15 | 0.50 | 0.07–0.78 | 199 ELO |
| Vals SWE-bench Verified | 8 | **−0.19** | −0.75–0.58 | 341 ELO |

How to read the miss: 50 ELO is a 57/43 head-to-head split, 100 ELO is 64/36. So
FrontierCode separates *tiers* (Flash-Lite vs Haiku vs Opus) but cannot call a close pair
(Sonnet 5.5 at 2235 vs GPT-6.1 Terra at 2279). Only our own anchored placement does that.

**Why the agentic and software-engineering benchmarks fail as proxies.**

- *Terminal-Bench measures something standard mode doesn't need.* It scores a model
  driving a shell for a long task. Standard mode is one call plus one repair.
  - Gemini 3.x Flash and 3.1 Pro score 2–20% on Terminal-Bench but rate 2,200–2,280 with
    us — the largest positive outliers on every agentic source.
- *SWE-bench Verified is saturated.* Every model scores 75–95%, and the benchmark is
  widely suspected of training contamination. There is no signal left to correlate.
- *FrontierCode and the Intelligence Index both test writing correct code from a written
  spec under reasoning load.* That is the same skill a model needs to use a language it
  only knows from our teaching prompt.

**Who beats or misses their published score** (FrontierCode fit; run `--residuals`):

| | Model | Difference from prediction |
|---|---|---|
| Better than predicted | gpt6-luna | +122 ELO (+184 on the Intelligence Index) |
| | Gemini 3.x Flash | well above every agentic proxy; AA doesn't list it |
| Worse than predicted | or-hy4-preview | −95 |
| | gemini-3-5-flash-lite | −74 |
| | or-deepseek-v4-flash | −450 to −680 on the Vals sources |

The DeepSeek V4 Flash rating dates from a v0.43 run under a $0.30 cost cap. Read its
`error_category` stream before believing that one.

**Using it for a candidate:**

```bash
python3 .claude/skills/model-manager/scripts/external_proxy.py --predict aa_frontiercode=38 --predict aa_intelligence=47
# AA FrontierCode-AA 2.0: score 38 -> predicted AILANG ELO 2197 (+/- 52 typical, fit on 9 models)
```

This is a **prior, not a placement**. Use it to:
- decide whether a model is worth placing;
- pick a provisional lane;
- spot a surprise afterwards — a placement more than about 2× the typical miss away from
  the prediction is worth checking for a harness problem (truncation, cost cap, wrong
  thinking budget) before calling it the model.

### Out-of-sample check: the in-sample miss is optimistic, and the proxy floors out below ~30B

Later the same day (2026-12-08), the fit was tested on open models it had never seen.
These models have anchored standard ratings that are not in `latest.json`:
- the fine-tuning phase-0 size ladder (`eval_results/finetune-phase0`, v0.57.1, 2026-11-05);
- Kimi K3.1 Pro (`eval_results/v1_0_0_rc4_stage3_full_oc-kimi-k3-1-pro`, rc.4).

To reproduce, run `ailang eval-elo <dir>` on each.

| Model | Measured | Published (AA) | Predicted from FrontierCode / Intelligence | Miss |
|---|---|---|---|---|
| Kimi K3.1 Pro | 2323 | II 47, FC 25.5 | 1974 / 2204 | +348 / **+118** |
| **Qwen3.8 27B** | **2370** | II 20, FC 14.9 | 1785 / 1801 | **+585 / +569** |
| Gemma 4 31B | 1618 | II 4, FC 0 | 1520 / 1562 | +98 / +56 |
| Gemma 4 12B (untrained) | 1535 | no II, FC 0 | 1520 / — | +15 / — |
| Gemma 4 26B-A4B | 1518 | II 4, FC 0 | 1520 / 1562 | −2 / −44 |
| Gemma 4 E4B | 1039 | II 5, FC 0 | 1520 / 1577 | **−481 / −538** |

Mean out-of-sample miss is **255 ELO (FrontierCode)** and **265 ELO (Intelligence)**, against
52 and 81 in-sample. Two reasons:

1. **Floor effect.** Every Gemma 4 size scores 0% on FrontierCode and Terminal-Bench 4.1, and
   AA publishes no Intelligence Index at all for Gemma 4 12B, Ministral 3 8B/14B and Qwen3.5 9B.
   The predictor therefore gives the same ~1,520 to models we measure from 1,039 to 1,618.
   - Below AA Intelligence ~10, a published score cannot rank models for AILANG.
   - SciCode still has some resolution there (Spearman 0.86 over all 17 models), but only
     0.54 within the small open models.
2. **Qwen3.8 27B is a large outlier.** It does about 570 ELO better on AILANG than every
   published source predicts (94% on core + stretch, standard mode, v0.57.1). Its 2370 is NOT
   a head-to-head with Opus 5.5's 2389: the two ratings rest on different benchmark sets and
   versions (Opus: mostly v0.41 rotation, one trial each), and on the 23 benchmarks both ran,
   both passed 100%. Place it on the hard set at the current version before ranking it against
   frontier models. Do not assume a small open model is weak at AILANG because its published
   scores are low — measure it.

**Use the prior only inside the range it was fitted on** (AA Intelligence ≳ 12, FrontierCode ≳ 6).
For small open models, the measured ladder in `docs/docs/finetuning/baseline.md` is the
comparison, not a published score.

## Agent mode

### Why no published score predicts it

1. **The suite is saturated in agent mode.** In the v1.0.0 baseline, the same benchmarks
   ran on the same day in both modes (`scripts/agent_vs_standard.py eval_results/baselines/v1.0.0`):

   | Model | Standard first try | Standard final | Agent | Cost per run, agent vs standard |
   |---|---|---|---|---|
   | claude-haiku-5-5 | 0.86 | 0.90 | **1.00** | 7× |
   | gpt6-luna | 0.88 | 0.88 | **0.98** | 7× |
   | gemini-4-hydrogen | 0.97 | 0.97 | 0.97 | 2× |

   - Agent mode recovered **every** real standard-mode miss: logic errors, compile errors,
     constraint violations and runtime errors. The agent can run the program and read its
     output; the single repair turn of standard mode cannot.
   - Hydrogen's two agent misses were `api_error`, which is infrastructure, not the model.
   - Once everyone passes ~97–100%, an agent ELO among strong models is decided by one to
     three residual failures, often infra or timeouts. It is noise.
   - **Practical rule:** for a model with standard final pass ≥ ~0.85 through a vendor CLI,
     predict agent pass ≈ 1.0. Choose between such models on cost and wall time
     (`efficiencyAgent` in latest.json), not on agent ELO.

2. **The harness moves a model further than the model choice does.** Agent ELO for the
   same weights in different harnesses (latest.json, 2026-12-06):

   | Weights | motoko | pi | opencode | Spread |
   |---|---|---|---|---|
   | qwen3-8-27b | 2260 | 2278 | 2109 | 169 |
   | qwen3-6-35b-a3b | 2191 | 1636 | 1194 | **997** |
   | glm-5-3-flash | 2407 | 2128 | 1737 (lane variant: 2042) | **670** |

   - The whole spread of frontier models in standard mode is about 600 ELO, so the harness
     effect is as large as the model effect.
   - **Weaker weights are more harness-sensitive.** The strong 27B moves 169; the 3B-active
     MoE moves almost 1,000.
   - No published benchmark sees this: they each fix one harness (Vals uses
     mini-swe-agent; AA uses its own).

3. **Old agent rows mis-rank models.** These rows are 8–9 weeks and many prompt, stdlib
   and harness releases apart, and the newer rows also ran a larger benchmark set (62 vs
   46):

   | Model | Agent ELO | Last run |
   |---|---|---|
   | claude-haiku-5-5 | 2815 | rc.4, 2026-12-03 |
   | gpt6-luna | 2634 | rc.4, 2026-12-03 |
   | gpt6-sol | 2304 | v0.52.5, 2026-10-08 |
   | claude-sonnet-5-5 | 2060 | v0.52.5, 2026-10-08 |

   That is why "Haiku beats Sonnet in agent mode" while every published ranking says the
   opposite. Compare agent rows only within one baseline.

### How to predict agent mode anyway

The prediction is a two-step estimate, not a correlation:

1. **Capability floor from standard mode or the published proxy.** If predicted or
   measured standard final pass is ≥ 0.85, predict agent ≈ saturated on the current suite.
   Below that, agent mode recovers *most* misses, but how many depends on step 2.
2. **Harness term, measured once per harness on our side.**
   - Run the smoke tier for the new weights in the target harness. That costs nothing on
     local or flat-rate lanes.
   - Compare with the table above: a harness that loses ~500+ ELO on mid-size open
     weights (opencode on the Qwen 3.x MoEs) will do it again.

To make agent ELO *separate* strong models, rank them on the agent-only, long-horizon
benchmarks only (`docx_reimplement`, `markdown_reimplement`, the `long-frontier` tier)
and treat the rest of the suite as a pass/fail gate. That is a benchmark-suite change, not
a modelling one: see the benchmark-manager skill and `benchmarks/CURATION.md`.

## Refreshing the published scores

`resources/external_scores.json` is keyed by our `models.yml` ids and records its sources
and collection date.

When a new model lands:
- Read its AA model page (`https://artificialanalysis.ai/models/<slug>`), which carries
  the Intelligence Index plus FrontierCode, Terminal-Bench 4.1 and SciCode.
- Add the values under each source key.
- Never fill a cell from a vendor launch post. Vendors report different benchmark
  versions and harnesses, and the 2026-12-08 search found them contradicting each other
  (e.g. Sonnet 5.5 at 70.6% vs 43.0% on "Terminal-Bench 4.0").

Gaps to know about:

- **AA lists current models only.** Retired models drop off (Gemini 3.7 and 3.8 Flash,
  GLM-5.2 and 5.3, GPT-5.6 were absent on 2026-12-08), so the fit grows slowly. Its
  component scores cover the top effort variant only. We run vendor-default effort; on
  2026-12-08, using AA's "High" variant instead gave the same correlation (0.93).
- **Vals archived LiveCodeBench and SWE-bench Verified in 2026-09.** New models will never
  appear there.
- **Arena's server-rendered page shows only the top ~15 rows.** The rest need each model's
  detail page, so that source stays thin.
- **Watch name drift.** AA lists "Tencent Hy4" where we run `hy4-preview`. Vals lists two
  DeepSeek V4.1 Flash variants (plain and "1017").

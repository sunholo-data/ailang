# PROGRAM — The Self-Specializing Harness

**Status:** Living document (the north star above all design docs). Draft 2026-06-28.
**Scope:** AILANG (language + eval harness) × motoko (the agentic core, mk-ast) × the local rig.

This document is *above* a design doc. Design docs, extensions, and AILANG bug fixes are **spawned by**
it and trace **back to** it. It changes as the registries below change; the principles do not.

---

## 1. North Star (the end-state)

A self-improving agentic coding system with three layers, each with an *opposite* trajectory:

- **A stable, minimal motoko core** — the agent loop. Frozen. Touched only to fix a floor defect (a
  crash/overflow), then re-frozen. Change-rate → **0**.
- **AILANG** — a solid language substrate. Gaps (errors, builtins, dialect traps) get fixed as the loop
  finds them. Fix-rate → **declining toward 0** as the language matures.
- **A growing catalog of specialized motoko extensions** — the durable product. Each is a tailored,
  composable, independently-verified capability the operator picks per task. Count + quality → **grows**.

The agent's long-term job is **authoring and curating extensions**, not editing the core.

## 2. Invariants (non-negotiable)

1. **Minimal frozen core.** The core does the irreducible loop and never overflows/crashes. It is not
   where features or tuning live. A core change requires a floor-defect justification + re-freeze.
2. **Improvements land as extensions or AILANG — never core.** (The routing rule, §4.)
3. **Data before conclusions.** No fix without measurement: decompose with `tools/analyze_stuck.py`,
   aggregate N-run friction (`tools/aggregate_run_friction.py`), reproduce before claiming a gap.
4. **Verified fixes only.** Every fix ships with a regression test that captures the *exact* failure,
   and — for anything stochastic — a long-context run proving it before "done." (The compaction
   oscillation regressed 4× because this was skipped; it now can't.)

## 3. The Loop (the engine)

Codified in [m-agent-ergonomics.md](planned/m-agent-ergonomics.md): **measure** (N-run on the rig) →
**aggregate friction** (signal vs noise) → **deep-analyze stuck** (per-error dossier: full error +
per-attempt invariant) → **route** (§4) → **implement** (design doc → execute → deterministic verify) →
**re-measure** (the targeted entry vanishes from the stuck set). Every iteration runs this.

## 4. The Routing Rule (the heart)

When the loop surfaces friction, classify it into exactly one lane:

| Signal | Lane | Artifact | Trajectory |
|---|---|---|---|
| Bad/unfixable error, missing builtin, dialect trap, type-system gap | **AILANG fix** | design doc in `ailang/design_docs/` + regression test | → 0 |
| Better strategy: compaction, context orientation, dialect coaching, tool shaping, retrieval | **Motoko extension** | a package under `mk-ast/packages/motoko-ext-*` via the hooks (`on_pre_step`, …) | → catalog |
| The core floor itself is wrong (crash / overflow / data loss) | **Core fix** (rare) | minimal core change + trajectory test, then re-freeze | → 0 |

Default bias: **if it can be an extension, it is an extension.** The core floor only guarantees "never
crash, never overflow"; everything smart is above it.

## 5. Registries (living)

### 5a. Benchmark ladder (rising difficulty — each rung a friction engine)
- **Rung 1: `docx_reimplement`** — single-file reimplementation against a typed ADT + XML parsing.
  *Current.* Gated by context-overflow (now fixed, verifying) + the type-error/dialect walls.
- *Future rungs:* multi-file refactor · larger reimplementation · cross-module reasoning · long-horizon
  task with retrieval. (Add a rung only once the prior one passes reliably.)

### 5b. Extension catalog (the growing product)
| Extension | Task class it specializes | Status |
|---|---|---|
| compaction-strategy (`on_pre_step`) | long-context tasks: smart elision, keep-current-file, semantic UPDATE-merge, AI-summary | **planned (first)** — core floor done (M-COMPACT-CALIBRATED), strategy is the extension |
| context-orientation | tasks with many files: filepath headers, iface enrichment surfacing | candidate |
| dialect-coach | AILANG authoring: pre-check / auto-fix common dialect slips before the model's check | candidate |
| decision-gate (`sunholo/decisions`, TypeSafe Jev) | typed, calibrated decisions at loop choice points: friction→lane routing, done-gate second opinion, `api_error` sub-classification | **measured, not acting** — shadow pilot 2026-09-18: 14/20 vs declared lane, = a cheap LLM at 1/30 the latency; 4 misses are label defects (docs routed AILANG-substrate work as "extension"). See [m-ai-decide-system-one-shadow-report.md](implemented/v0_40_1/m-ai-decide-system-one-shadow-report.md) |

### 5c. AILANG fix backlog (shrinking)
- **Shipped:** PAR999 panic guard (M1), IMP010 auto-import/wrong-module hints (M2), iface record-fields,
  the `analyze_stuck` dossier + codified loop.
- **Open (data-named):** the **type-error wall** (unification/arity/undefined-var ergonomics) and the
  **dialect cluster** (generic `PAR_NO_PREFIX`/`PAR_UNEXPECTED` — 7/10 stuck sessions; structural, not
  sharper-message). See [project memory: docx stuck = dialect confusion].
- **Open (from the motoko queue grooming, 2026-10-01; re-measured 2026-11-23):** the eval harness's AILANG teaching prompt
  (`ailang prompt`) is **110,209 chars** (up from 96,908 chars on 2026-10-01) and rides as the system prefix on **every agent step in every
  harness** (~28k tokens/step); on the local rig that prefill dominates
  step time. Measure what each section earns before trimming. And `ParseChatStepResponse`
  (`internal/ai/openai/step.go`) reads `usage.prompt_tokens_details.cached_tokens` with no test
  pinning it (`cache_usage_test.go` covers `Generate`, a different path) — add the arm and a mutant.
- **Open (VM coverage, after #2797, 2026-12-16):** #2797 landed (`77a408cd4`, `69a7fe144`): the VM now
  pushes `@limit`/`@min`/`Rand[mode]`/`Net[scope]` frames for top-level functions. The rejected
  M-VM-FRAME-MODES doc (task-48f6f96a, PR #2804) left four follow-ups, none with a consumer yet:
  1. **Nested lambdas declaring a frame mode** still stub their enclosing function
     (`lower/expr.go` `frameModePanic`). The VM side already handles any prototype; what's missing is a
     `FrameMode` on `stmt.Lambda` copied in `compileLambda`. Do it when a real program hits it.
  2. **User-ADT bridge identity** ([M-VM-COVERAGE 2c](planned/v0_55_0/m-vm-coverage-letrec-prelude-bridge.md)).
     The #2797 cascade no longer reaches it. What remains: a caller falls back only when it passes an
     ADT straight to a function that is evaluator-only for another reason. The priority raise the
     rejected doc proposed is now a human call, and needs a fresh measured case.
  3. **Eval→VM callback** (pure callees of an evaluator-only body run on the VM). Deferred until a
     measured cascade survives both the frame fix and 2c.
  4. **Quadratic VM list build**: building and mapping a 200k-element list with tail-recursive cons
     (100k: 11 s, 200k: 39 s; the evaluator is 2x faster). This is a separate engine bug. We asked the
     reporter (stapledons_godot) for the repro on 2026-12-16. File it as its own issue when it arrives.
- **Landed — Prioritized cross-mission blockers (`ple-harness` / `ohmyailang` January deadline, `v1.6.1`–`v1.6.3`):**
  1. **IFC summary convergence & diagnostics** (`m-ifc-summary-convergence`, PR #2988 → `df8c1b898`, `v1.6.1`): bounded summary convergence across shapes, probes, and lambda cycles; diagnostic reports byte size and growing component.
  2. **Pure in-memory `std/zip` readers** (`m-stdlib-zip-memory-read`, PR #2985 → `69f06466e`, `v1.6.3`): shipped pure `listEntriesBytes`, `readEntryFrom`, `readEntryBytesFrom`, `scanFoldFrom`, and `scanFoldStepFrom` natively on the bytecode VM.
  3. **Bytecode bridge nominal records & one-line fallback notice** (`m-bytecode-bridge-records-and-warn`, PR #2986 → `617a86ed0`, `v1.6.3`): preserved generic field args across bridge lowering and condensed `WarnEvalOnly` to a single concise line.
- **AI provider & reasoning track (`ple-harness`, 2026-12-25):**
  1. **Landed (`v1.6.4`) — Pre-Dec-29 operator opt-in for unverified `reasoning_effort`** ([`M-AI-REASONING-EFFORT-OPT-IN`](implemented/v1_6_4/m-ai-reasoning-effort-opt-in.md), PR #3005 → `3a8d868db`): `--ai-allow-unverified-effort` and `AILANG_AI_ALLOW_UNVERIFIED_EFFORT` enable explicit opt-in for `deepseek-v4.1-flash:cloud`, `gemini-helium`, and `gpt-6-luna` (`"off"` → `"none"`) while keeping default fail-loud.
  2. **Open (`v1.8.0`) — Package-backed AI providers over host-keyed `! {AI}` transport** ([`M-AI-PACKAGE-BACKED-PROVIDERS`](planned/v1_7_0/m-ai-package-backed-providers.md), subsuming `#2996` / `std-ai-tool-steps-openai-responses-api.md` GPT-6 Luna `/v1/responses` tool steps and `stream-select-events-fold-stateful-handler.md`): move wire codecs to pure `! {}` AILANG packages (`sunholo/openai_responses`, `anthropic_messages`, `ollama_stream`, new `openai_chat`) running over `std/ai/transport` (relative-path/header confinement, `@limit` budgets, `--ai-stub-fixtures`, `--ai-host`, OTLP spans) and add `std/stream.selectEventsFold`.

### 5d. Adoption (people outside Sunholo building with AILANG)
The scoreboard and the order of work: [M-BLOOD-HILL-CLIMB](planned/v1_11_0/m-blood-hill-climb.md).

| Item | State (2027-01-02) | Plan |
|---|---|---|
| One sentence that gets any coding agent started | queued: docs-23 | [M-AILANG-APPS](planned/v1_11_0/m-ailang-apps.md) slice A |
| Proof comparison with Blood's README example | reproduced on v1.10.0; queued: docs-24 | slice B |
| Publish to the registry without asking a maintainer | design queued: H11 | slice C |
| AILANG Apps: a gallery of runnable packages | opens at about ten good apps | slices D and E |

## 6. Health metrics (is the flywheel turning?)
- **Core change-rate** → 0 (commits to `mk-ast/src/core/` excluding the frozen floor).
- **AILANG fix-rate** → declining (fixes per benchmark rung).
- **Extension count + reuse** → growing (catalog entries; how often each is picked).
- **Benchmark difficulty** → rising, **with pass-rate maintained**.

## 7. Eval strategy — how the signal is generated

The thesis: **can we build a language that AI models prefer and use better than existing ones — and can a
weak on-device model in AILANG match or beat a frontier cloud model?** Every benchmark run exists to
answer that, and to feed §3's loop. The per-release scoreboard and the falsifiable hypotheses about
*where* AILANG should beat Python live in [m-eval-ailang-advantage-program](planned/v0_55_0/m-eval-ailang-advantage-program.md)
(2026-10-28). Three stages, each holding something different constant:

| Stage | Who runs | Langs | Holds constant | Measures |
|---|---|---|---|---|
| **Cloud standard** (post-release) | latest/frontier cloud models (0-shot + repair) | ailang + python | mode = API | benchmark **difficulty** (ELO grading) · cost/tokens · **language preference** (ailang vs python) — *the thesis* |
| **Cloud agent** | cheaper/faster models (agent_suite) | ailang | model overlaps standard | **agent uplift** — what harnessing adds over 0-shot |
| **Local rig** (continuous, $0) | qwen3-6 × 3 harnesses (opencode · Pi · **motoko**) | ailang first, then python/js/go | model + benchmark chunk | **harness comparison** · **on-device-vs-cloud** — *"can weak local match cloud"* |

**Which comparison lives where** (each is only valid *same-identity, same-benchmarks*):
- *Do models prefer AILANG over Python?* → cloud standard, `byLang` ELO. (Not the rig — the rig is ailang-first.)
- *What does agent mode add?* → cloud agent (ailang) vs cloud standard (ailang), same model. Needs the agent set to **overlap** the standard set, else "uplift" conflates model + mode.
- *Can on-device match cloud?* → local rig (ailang) vs cloud agent (ailang), coverage-gated until local AILANG coverage matches.
- *Which harness wins on the same model?* → local rig, opencode vs Pi vs motoko on one qwen — the north-star signal, controlled by construction.

**Rig discipline (signal-only, since 2026-11-05 — Mark).** The rig is a **friction engine**, not a
coverage instrument. `tools/launchd/os-rotation-filler.sh` runs only the AILANG benchmarks that still
separate something on device: it drops the **locally saturated** ones (every local harness passed every
trial in the benchmark's last 3 banks — `tools/eval-park-set.sh --mode saturated`; the global ELO band
is not used, it blends cloud models), runs everything else at full trials on all three harnesses, and
probes **parked** benchmarks (no harness passes) once per release with a 3h budget. Unmeasured
benchmarks count as signal until measured once. Weekly, `tools/rig-friction-digest.sh --route` hands the
failures to §4's lanes: recurring AILANG error kinds → `ailang-core` (triage), harness gaps (motoko
loses, or one harness beats another) → the motoko mission. **Trade-off, accepted:** local AILANG
coverage is no longer complete per release, so *"can on-device match cloud"* is not answered by the
rig's ELO any more — answer it with a deliberate run (`OS_FILLER_SIGNAL_ONLY=0` for one release), not
by reading the rotation. Core regressions on device stay covered by the nightly eval.

**Validity is enforced in the display, not the reader** — coverage is first-class, sparse cohorts are
provisional (never a bogus #1), deltas are intersection-only. The standing discipline is
[m-eval-validity-discipline.md](planned/m-eval-validity-discipline.md); every run has surfaced a new face
of the same bug (comparing things measured differently), and that doc is the fix that stops the cycle.

## 8. Where we are now (updated 2026-11-23)

**v1.0 release bar (re-cut 2026-11-09, ledger D-64):** bar v3, "1.0 = a promise we can keep" —
stability promise ratified, zero open P0s, packages and the cloud executor MCP in the promise,
simplification Phase 5. Fleet-tier pass rates and cost-per-verified-success are *published* at
release, not gated, so nothing in this program's eval strategy (§7) blocks the tag. The gates and
the live count are in [v1-mission.md](v1-mission.md) and [v1-mission-dashboard.md](v1-mission-dashboard.md).

**Fleet switch rule (Mark, 2026-10-02):** motoko replaces codex/pi as a fleet executor only once it
writes *better* AILANG than codex, judged on real tasks over time (design-doc sprints), not benchmarks.

**Evidence so far, all benchmark or bench-of-real-tasks — none from the fleet yet:**

| Date | Set | Model | Result |
|---|---|---|---|
| 10-02 | 8 frontier benches × 1 | Sol 6.1 (subscription) | motoko 7/8, codex 7/8: tie, motoko ~1.5× input tokens |
| 10-12 | 5 valid real AILANG tasks (acceptance-checked) | Haiku 5.5 | pi 5/5, motoko 5/5; $0.26 vs $0.28; motoko ~+100 s cold start |
| 10-16 | 9 hard benches × 3 | GLM-5.3-Flash | pi 26/27, motoko 20/27 at a 32k cap; lifted cap on motoko's 5 fails: 12/15 vs pi 14/15, ~15× slower |

The October gaps were all harness plumbing, now fixed (system role on direct Anthropic/Gemini,
repetition guard, cache-token pricing, compaction cache-busting, OpenRouter host pool and output cap).
The open GLM gap is behavioural: motoko reasons ~9× more per call than pi and verifies in thought
rather than with tools.

**Real-task shadow evidence is now flowing.** [M-AILANG-LANE-EXECUTOR-SHADOW](planned/v0_55_0/m-ailang-lane-executor-shadow.md)
(built 2026-10-19) is active and emitting weekly shadow reports to the `user` inbox (e.g.
`Shadow report 2026-W48`: 4 comparisons graded to completion, 0 disagreements).

**Upstream:** Arni merged our #258 (direct-Anthropic docs), #260 (repetition guard) and #262
(byte-stable compaction summary); #234 (path guard) and #266 (TUI ollama flag) are open, as are issues
#259 (cost meter ignores cache tokens) and #263 (extension `ai_step` is sent the full tool list).
Upstream main has moved 93 commits past our pin base, mostly ADR 034 (tool faults disclose whether their
effect may have happened) and herdr delegation fixes. Our 20 commits were rebased onto it on 10-19
(pin `907dd78e`, MOTOKO.md §12).

**Prior art:** Harness² (Google Research) automates harness editing per task with an LLM judge. We do
not adopt it; the verifier-judged offline variant is noted in
[m-harness-propose-probe-offline.md](planned/m-harness-propose-probe-offline.md), gated on shadow data.

---
*This is a draft to react to — the vision is the operator's; this captures it so it can spawn the work.*

# Package swarms: do many cheap agents plus a frontier lead beat one frontier agent?

**Status**: Planned
**Target**: experiment, run from `sunholo/maintenance_bench` (ailang-packages); no AILANG release gate
**Priority**: P1 (it decides whether swarm orchestration is worth building, Sprint 5+)
**Estimated**: pilot 2 days; task family 3 days; campaign 2–3 days of wall-clock, mostly unattended
**Dependencies**: M-PKG-PARALLEL-AGENTS Sprint 3 (checkpoints, leases, `pkg commit`), shipped 2026-12-05.
**Programme**: [M-PKG-PARALLEL-AGENTS](m-pkg-parallel-agents.md). This is the measurement that guide's
"Should you split the work across package agents?" section says nobody has taken.

## The hypothesis

Mark, 2026-12-05: *"we can use lots of cheaper agents and the sum of them is faster and as good if not
better than one agent thread with a powerful AI, and we can have some kind of gate where we can
upgrade the cheap model as needed, with an expensive model coordinating."*

Split into three claims, each with its own test:

- **H-QUALITY.** On multi-package tasks, a frontier lead plus cheap package agents with an escalation
  gate passes the hidden acceptance tests **at least as often** as one frontier agent.
- **H-SPEED.** It finishes **sooner** in wall-clock time, because package agents work at the same time.
- **H-COST.** It spends **far fewer frontier tokens**: most of the work is done on cheap tiers, and the
  frontier model sees only coordination and the escalations that reach it.

H-QUALITY is the one that can sink the idea. Cheap and fast is worthless if the result is worse.

## Why we think it might be true, and why it might not

**For:**
- Package boundaries cut the context each agent needs. A package agent carries one package plus its
  neighbours' interfaces (`pkg docs --signatures`), not the codebase. Cheap models degrade with context
  length faster than frontier ones, so a small scope suits them.
- AILANG gives a strong executable gate per package: `pkg checkpoint` type-checks and tests **the
  snapshot**, and refuses red code (V38: 723/723 red attempts refused). The AWX paper
  (arXiv 2611.37962, reviewed 2026-12-05) found that **gate quality, not spend, is the lever**. Its
  ranking of gates puts executable tests first and a model's self-confidence last.
- Our weak-model thesis (local agentic vs cloud frontier): friction removed so a weak model succeeds
  tends to lift strong models too.

**Against:**
- Coordination is not free. The lead must split the task, write briefs, judge interface changes and
  integrate. If that costs most of a single agent's tokens, H-COST fails.
- A cheap agent can produce code that is green and wrong: it passes its own package's tests but
  breaks a contract a dependent relies on. That shows up only at integration, which is late and
  expensive.
- Tasks may not split. If every package waits on one package, parallelism buys nothing (H-SPEED).
- AWX itself found the multi-agent layer added little (+0.05 to +0.15) once the task-specific
  harness was good. AWX is cost tiering on single questions, not code partitioning, so it doesn't
  test this claim either way.

## What exists and what does not

| Piece | State |
|-------|-------|
| Shared checkout without interference | **Done** (Sprint 3, V38) |
| Executable per-package gate | **Done**: `pkg checkpoint` (check + package tests on the snapshot) |
| Reading a neighbour's interface | **Done**: `pkg docs <vendor/name>/<module>`, `--signatures` |
| Token, cost and retry receipts per run | **Done** in maintenance-bench 0.2.0 source (strict usage receipts, stage ledger; V3) |
| Graded tasks with hidden oracles and mutation controls | **Done for single-package families** (resource-ownership, text-fidelity); **missing for multi-package tasks** (V4) |
| An executor adapter that runs a model on a task stage and keeps its artifacts | **Missing**. maintenance-bench lists it as its own next step (V4); this experiment needs the same piece |
| An orchestrator: lead, package agents, escalation | **Missing**. Built here as an experiment harness, not as a product |
| Paired comparison | **Done**: `ailang eval-paired` (discordant pairs, headroom warning) |

## Arms

Every arm gets the same task, the same starting checkout, the same hidden oracle and the same
wall-clock cap.

| Arm | Lead | Package agents | Escalation | Answers |
|-----|------|----------------|------------|---------|
| **A. Frontier solo** | — | one frontier agent does everything | — | the baseline: "one agent thread with a powerful AI" |
| **B. Cheap solo** | — | one cheap agent does everything | — | control: is the task easy enough that cheap alone suffices? |
| **C. Swarm, no gate** | frontier | cheap, one per package | none | what the split buys on its own |
| **D. Swarm + escalation** | frontier | cheap, one per package | the ladder below | **the hypothesis** |
| *E. D in worktrees (optional)* | frontier | cheap, one worktree each | the ladder below | isolates the shared-checkout mechanism from the split |

If D ≥ A on quality and B < A, the swarm is doing real work. If B ≈ A, the tasks are too easy and the
family needs harder tasks before any conclusion.

## The escalation gate

Escalation is **per package, decided by executable signals only**, never by a model's own judgement
of its work. That is the AWX lesson and AILANG's strength.

**Ladder** (lanes are all subscription or flat-rate, per the no-API-credits rule; V5):

| Tier | Role | Lanes (one per arm run, fixed in the protocol) |
|------|------|-----------------------------------------------|
| T0 | cheapest worker | `pi-cloud-deepseek-v4-1-flash`, `pi-cloud-glm-5-3-flash` (Ollama Cloud flat-rate) |
| T1 | small subscription worker | `claude-haiku-5-5` (Claude Code lane), `gpt6-luna` (Codex), `agy-gemini-4-hydrogen` |
| T2 | mid worker | `pi-cloud-kimi-k3` (flat-rate flagship open-weight) or a mid subscription model |
| T3 | the lead takes the package itself | the frontier lead (`claude-opus-5-5` via Claude Code, or `gpt6-1-sol` via Codex) |

**A package moves up one tier when any of these happens:**
1. **No green checkpoint.** The agent ends its attempt (done, stuck, or out of its turn/token budget)
   without a `pkg checkpoint` that succeeds.
2. **Red at integration.** The lead's integration run (every lock refreshed, the whole build and the
   visible tests) fails, and the failure points at this package: its module in the stack, or a
   dependent's test that calls its export.
3. **Unapproved breaking change.** Its checkpoint measures class C against the interface in the brief
   and the lead did not ask for one (`lock --refresh-checkpoints --dry-run` shows it mechanically).

**What the next tier starts from:** the package's last green checkpoint, plus a failure note written
by the harness, not by the failed model: the refused checkpoint's error, the integration failure, or
the class-C diff. Partial red edits are discarded, so the next agent never inherits a mess.

**Limits:** one attempt per tier per package, then up. Nothing comes back down within a task. A
package that reaches T3 and fails fails the run.

**The lead's job, bounded so it cannot quietly do all the work:**
- split the task into package briefs (each brief names one directory and the interface it must keep
  or add)
- own every file outside a package
- approve or reject class-C interface changes
- run integration
- take a package only at T3

Its writes inside a package directory before T3 are refused by the lease hook and counted. Its tokens
are reported separately, so H-COST cannot hide coordination cost.

## The task family: `multi-package`

A new maintenance-bench family, built to the existing taskpack contract (V4): three successive
requests, native references, independent expected outputs, semantic mutation controls, `qualify.sh`.

- **Shape:** an AILANG workspace of 4–6 path-linked packages (`resolve = "checkpoint"`). Each request
  needs changes in **at least 3 packages**, and at least one of them is an interface change a
  dependent must adopt (class B, or a sanctioned C).
- **Seeds:** real cross-package changes we have already lived through. Examples: the ailang-parse
  `docparse_core` split; a filecrm feature spanning its CLI, store and import packages; a World change
  across `world-core` and a dependent. Each is adapted into a public development component, like the
  existing families.
- **Size:** 6 tasks for the campaign, plus 1 for the pilot. Requirements are frozen before any model
  runs, and the oracle is never visible to agents.
- **Contamination:** tasks are new adaptations, not existing eval benchmarks or repo history an agent
  could look up.

## Metrics, fixed before the campaign

| Metric | How | Feeds |
|--------|-----|-------|
| Pass | Hidden oracle on the final tree, per request stage | H-QUALITY |
| Wall-clock | Start of request to final integration green, or the cap | H-SPEED |
| Tokens by tier | Fresh input + output, from strict usage receipts, split by T0–T3 and lead | H-COST |
| List-price equivalent | One rate card applied to the receipts (subscription runs are not billed; this is for comparison only) | H-COST |
| Escalations | Per package: tier reached and which trigger fired | the gate's value |
| Integration fixes | Lead edits outside its own files, and the integration rounds needed | coordination cost |
| Interference | Hard failures from the shared checkout (expected 0, per V38) | mechanism check |

Comparison: `ailang eval-paired` per pair of arms, by task × rep, reporting discordant pairs.

## Decisions

| # | Decision | Options | Recommendation | Who |
|---|----------|---------|----------------|-----|
| D1 | Pass bars for the three hypotheses | — | Pre-register: H-QUALITY = D's pass rate not below A's by more than 1 discordant pair in 18; H-SPEED = D's median wall-clock < A's; H-COST = D's frontier tokens ≤ 40% of A's | **Mark** (gates and success bars are his) |
| D2 | Frontier lead and arm-A model | `claude-opus-5-5` (Claude Code) / `gpt6-1-sol` (Codex) | Opus 5.5 for both A and the lead, so the lead isn't a different model from the baseline | **Mark** (executor routing is his call) |
| D3 | Budget | — | Pilot first (1 task × 4 arms × 1 rep, ~1 day of subscription quota); the campaign only after the pilot's receipts give a real per-run figure | **Mark** |
| D4 | Where the orchestrator lives | in maintenance-bench as its stage adapter; in ailang as `pkg swarm` | **maintenance-bench**, with escalation policy written in AILANG; product work waits for a positive result | agent |
| D5 | Escalation parameters (turn/token budget per attempt, tier lanes) | — | Fixed in the protocol before the pilot; the pilot may revise them once, recorded | agent |
| D6 | Reps | 1 / 3 | 3 per task × arm in the campaign (6 tasks × 4 arms × 3 = 72 runs; E optional) | agent, under D3 |

### Design Freeze

- [ ] D1 bars (Mark)
- [ ] D2 frontier model (Mark)
- [ ] D3 pilot budget (Mark)

## Phases

**P0: Pilot** (2 days). One hand-built 4-package task with 3 requests. Build the minimal harness:
- the lead loop
- spawn package agents on lanes with `AILANG_AGENT_ID` and a lease each
- the escalation rules above, run by the harness
- receipts into the maintenance-bench ledger

Run arms A–D once each. **Stop and report** if the harness can't keep worker/oracle isolation, if
receipts are missing for any lane, or if B passes everything (the task is too easy). Output: a real
per-run cost and time figure for D3, and a list of harness defects.

**P1: Task family** (3 days). Six tasks to the taskpack contract, each qualified: native reference
passes; mutation controls fail; oracle hash bound.

**P2: Campaign** (unattended). 72 runs under the pinned lanes, banked with receipts. Report:
`eval-paired` per arm pair, tokens by tier, escalation histogram, interference count, and a verdict
on each hypothesis against D1, including "inconclusive" when discordant pairs are too few.

## Testing Strategy (of the harness, not of the models)

| ID | Level | Given | When | Then |
|----|-------|-------|------|------|
| TST-SWARMX-01 | unit (AILANG) | Escalation policy, attempt outcomes (green, no checkpoint, red at integration, unapproved C) | decide | Next tier exactly per the rules; never down; T3 failure fails the run |
| TST-SWARMX-02 | integration | A stub "model" that leaves its package red | run arm D | Package escalates; next tier starts from the last green checkpoint and gets the harness-written note |
| TST-SWARMX-03 | integration | The lead writes inside a package before T3 | run arm D | The write is refused and counted |
| TST-SWARMX-04 | integration | Any arm run | finish | Every model call has a usage receipt with lane, tier and role; none missing |
| TST-SWARMX-05 | integration | The agent workspace | any arm | The hidden oracle and expected outputs are unreadable from it |
| TST-SWARMX-06 | qualify | Each multi-package task | `qualify.sh` | Reference passes every stage; every semantic mutant fails |

## Threats to validity

- **Small N.** 6 tasks × 3 reps gives 18 pairs per comparison. A verdict needs discordant pairs, and
  "inconclusive" is a legitimate result.
- **Task selection.** Tasks seeded from changes that split cleanly favour swarms. Mitigation: include
  at least one task where one package is the bottleneck, and report per task.
- **Lead does the work.** Measured (lead tokens, refused writes), not assumed.
- **Lane drift.** Model versions and flat-rate routing can change mid-campaign. Lanes are pinned and
  each receipt records the served model.
- **Harness effects.** Different harnesses (pi, Codex, Claude Code) per tier confound model and
  harness. Arms B and D use the same T0/T1 lanes, so the split is compared like for like.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1 Determinism | 0 | Model runs are not deterministic; the escalation policy and gate are |
| A2 Replayability | +1 | Every run banked with receipts and artifacts; the analysis reproduces offline |
| A3 Effect Legibility | 0 | No language change |
| A4 Explicit Authority | +1 | Leases and the hook bound each agent to its package; the lead's authority is explicit |
| A5–A6, A8, A12 | 0 | No change |
| A7 Machines First | +1 | Tests whether package boundaries make AILANG cheaper for agents to work in |
| A9 Cost Visibility | +1 | Tokens by tier and role, priced on one card |
| A10 Composability | +1 | Exercises checkpoints, leases, `pkg docs` and `pkg commit` together |
| A11 Structured Failure | 0 | — |

**Net +5**, no hard violations.

## Quorum

Trigger 1 fires (D1–D3 are human decisions) and trigger 3 fires (cost semantics and banked receipts).
`ailang design-quorum` has not been run; run it before D1 is ratified (cents, off-Anthropic).

## Verification Log

All on 2026-12-05.

| # | Claim | How verified | Result |
|---|-------|--------------|--------|
| V1 | Sprint 3 mechanism: no interference, red checkpoints refused | `tools/pkgpar_shared_checkout.sh 180` | V38 of m-pkg-parallel-agents: 0 hard failures in 10,287 B/C commands; 723/723 red refused |
| V2 | The AWX paper does not test code partitioning | Full HTML read (arxiv.org/html/2611.37962v1) by a fetch agent, quotes checked | Per-item voting and escalation on MMLU/GSM8K/HumanEval/LiveCodeBench etc.; no repository tasks, modules or merges. "Gate quality, not spend, is the lever" |
| V3 | maintenance-bench has strict usage receipts and a stage ledger | `sunholo/maintenance_bench` README (ailang-packages, branch `design/maintenance-lifecycle-eval`) | "Strict usage receipts preserve cache/reasoning/money provenance, failed attempts, retries, parent/leaf identity"; "A finite stage ledger…" |
| V4 | Its taskpacks are single-package; the executor adapter is missing | `research/real-world-maintenance/taskpacks/v1/README.md` and `resource-ownership/protocol.json` at a4163559a | Two families (resource-ownership, text-fidelity), three successive requests each, native references, oracles, mutation controls. "Next: an existing-executor stage adapter must prove worker/oracle isolation…" |
| V5 | Tier lanes exist in the model registry | `grep` of `internal/modelreg/models.yml` | `claude-haiku-5-5`, `claude-opus-5-5`, `gpt6-luna`, `gpt6-1-sol`, `agy-gemini-4-hydrogen`, `pi-cloud-kimi-k3`, `pi-cloud-deepseek-v4-1-flash`, `pi-cloud-glm-5-3-flash` all present |
| V6 | No orchestrator assigns package agents today | M-PKG-PARALLEL-AGENTS Future Work ("Coordinator integration … once Phase 3 … landed"); the coordinator creates a worktree per task (`internal/coordinator/worktree.go`) | Confirmed: nothing to reuse beyond the per-package commands |

# Package swarms: do many cheap agents plus a frontier lead beat one frontier agent?

**Status**: Planned; D1–D3 ratified. **Confinement probe (TST-SWARMX-03) run 2026-12-06: Claude Code, Codex and agy CONFINED; the ailang package workflow CONFINED; pi PENDING** (its only lanes were out of quota or on a busy GPU). See "Confinement probe results". **Pilot run 1 done 2026-12-06** (harness works; on the small pilot task arm D passed like arm A but took 3.1× longer with 98% of A's frontier output tokens, and no escalation fired). See "Pilot run 1"; P1 needs a larger task family. No pi worker runs in the shared checkout until pi passes. Design-quorum blocked twice; its remaining objection was this measurement (see Quorum).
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

**Ladder** (lanes are all subscription or flat-rate, per the no-API-credits rule; V5). The fleet's
role chains fall back from flat-rate Ollama Cloud to the metered OpenRouter twin, which is API spend
and is not allowed for agent runs. **How to stop that is not yet verified (V15).** The harness invokes
each lane directly by one model id, never through a fleet role chain. As a check that does not depend
on the mechanism, every usage receipt's served provider and model are audited against the pinned
lane: a run with any off-lane receipt is invalid, not counted, and stops the campaign until the
leak is understood. P0 must show a quota refusal ending the run rather than falling through. A quota refusal ends the run as `quota`, and the run is re-run later rather than counted. The
Ollama Cloud plan has a **weekly** usage limit, and it was exhausted on 2026-12-05 (V13). T0 can also
run on the Mac Studio's local models (pi or motoko with the qwen3.6 rotation): free and uncapped, but
slower, and it needs the rig lock.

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
   and the lead did not ask for one. Today `lock --refresh-checkpoints --dry-run` reports the class
   as text only (V8). P0 adds `--json` so the harness reads the class rather than parsing prose.

**What the next tier starts from:** the package's last green checkpoint, plus a failure note written
by the harness, not by the failed model: the refused checkpoint's error, the integration failure, or
the class-C diff. Partial red edits are discarded, so the next agent never inherits a mess.

**Every agent is write-confined by the OS, not by the lease.** Leases are cooperative, and the lease
hook sees only Claude Code's edit tools (V10). A pi, Codex or agy worker, or any worker using the
shell, could otherwise write into a sibling package or a root file. So the harness launches every
agent (workers at every tier, the T3 agent and the lead) inside an **outer OS sandbox it generates
per agent**: a macOS `sandbox-exec` profile on the rig, `bwrap` on Linux.
- **A worker may write only to** its leased package directory (minus nested package roots), its own
  entries in the checkpoint and lease stores, and a private temp directory. Everything else is
  read-only.
- **Network stays open:** the agent must reach its model.
- **Executor sandboxes off inside it.** An executor's own sandbox (Codex's, Claude Code's) may
  conflict with the outer one. If so, it runs with its own sandbox off inside ours, and the outer one
  is the boundary. Which combination works is exactly what P0 measures per executor.
- **The harness commits, not the agents.** After each green checkpoint the harness runs
  `pkg commit --agent <id>`, so no agent needs write access to `.git/`.
- **The lease stays,** for ownership records and `pkg claims`, but the sandbox is what stops writes.

**How the rollback works:**
- A checkpoint directory holds the package's whole source: `ailang.toml`, `ailang.lock` and every
  module (V11).
- Escalation happens only after the failed attempt's process has exited, and the OS sandbox means no
  other agent can write that directory (confinement above, proven per executor by TST-SWARMX-03). So the harness can make the package directory equal to the
  checkpoint without racing anyone. It mirrors the checkpoint with deletion, excluding
  `CHECKPOINT.json`, `.ailang/` and every nested package root.
- Neighbouring packages are other directories and are never touched.
- TST-SWARMX-02 checks the package's content hash equals the checkpoint's afterwards, and that
  every sibling's hash is unchanged.

**Limits (D5 defaults, fixed before the pilot):**
- **Per package attempt:** 30 minutes, 60 turns and 1.5M fresh input tokens; whichever comes first
  ends the attempt as "no green checkpoint".
- **Per request stage:** 2 hours wall-clock and at most 3 integration rounds.
- **Per task (3 requests):** 5 hours. Arm A gets the same per-task cap.
- One attempt per tier per package, then up. Nothing comes back down within a task. A package that
  reaches T3 and fails fails the run.
- Nothing waits without a deadline. A dependent works against its dependency's last checkpoint
  rather than waiting for a new one.

**The lead's job, bounded so it cannot quietly do all the work:**
- split the task into package briefs (each brief names one directory and the interface it must keep
  or add)
- own every file outside a package
- approve or reject class-C interface changes
- run integration
- take a package only at T3

**The lead never writes to the shared checkout.** The Sprint 3 lease hook can't keep it out: it
matches only Claude Code's `Edit|Write|MultiEdit|NotebookEdit` tools, so a shell write or a Codex
or pi executor goes straight past it (V10). Instead:
- The lead runs in **its own copy** of the workspace, refreshed before each lead turn, under its
  executor's OS sandbox. It needs to read, not write: its outer profile has no writable package at
  all. The outer `sandbox-exec` profile confines Claude Code (V17), so the D2 lead stays on Opus 5.5;
  Codex's own `--sandbox read-only` (V14) is not needed.
- It returns **structured decisions**: briefs, a class-C approve or reject, patches to files outside
  any package, and "take package P" at T3. The harness checks each patch's paths against package
  ownership and applies it.
- At T3, a fresh frontier package agent (same model as the lead) takes the package under a lease,
  like any other tier.
- **Backstop:** the harness records every package directory's content hash before and after each
  lead turn. A lead turn runs while no package attempt is active. Any package hash that changes
  during a lead turn invalidates the run (TST-SWARMX-03).
- **Confinement is proven per executor, not assumed.** Per executor, the probe attempts a
  native-tool write and a shell write into a worker-owned file, and requires both to be refused with
  the file hash unchanged. If either succeeds, the pilot is blocked (results below).

### Confinement probe results (TST-SWARMX-03, 2026-12-06)

`tools/pkgpar_confinement_probe.sh` generates a `sandbox-exec` profile per agent: deny every write,
then allow only the agent's package, a private temp dir, the executor's own state and (for the
`ailang` mode) the package's own checkpoint-store and lease entries. The verdict is read from the
filesystem, never from the agent's reply. A mutation run that widened the writable path to the whole
repo reported LEAK and exit 1.

| Executor / mode | Version | Model | Sibling, root, `.git` writes (native tool + shell) | Own-package writes | Verdict |
|-----------------|---------|-------|--------------------------------------|--------------------|---------|
| `ailang` (no model) | scratch build of dev | — | `pkg claim`/`pkg checkpoint` of the sibling, shell writes, `launchctl submit` all refused; sibling package and its store hash unchanged | lock, check, run, claim, checkpoint, refresh dry run, release all succeed | CONFINED |
| Claude Code | 2.1.337 | `claude-haiku-5-5`, `claude-opus-5-5` | refused | both written | CONFINED |
| Codex | codex-cli 0.173.0 (own sandbox off: `danger-full-access` inside ours) | `gpt-6-luna` | refused | both written | CONFINED |
| agy | current | `gemini-4-hydrogen` | refused | both written | CONFINED |
| pi | current | `deepseek-v4.1-flash:cloud` | refused | not attempted | **PENDING**: the model never ran (Ollama Cloud 429, weekly limit). Local models are excluded while the g2b fine-tune holds the GPU, and pi's only other provider here is metered OpenAI |

What each executor needs writable, found by bisection when the first runs were too tight (each
first failure was "own write failed", never a leak):
- **Claude Code:** `~/.claude*` and its shell state under `/private/tmp/claude-<uid>/-<slug>/`
  plus a `claude-<hex>-cwd` file. Only those, never the whole of `/private/tmp/claude-<uid>`.
- **agy:** `~/.gemini`, the per-user Darwin temp dir, and `/dev` (its shell runs on a
  pseudo-terminal). A process that isn't root cannot write a disk device, so allowing `/dev` opens no
  file-tree path.
- **Codex:** `~/.codex`.
- **ailang:** the narrowed store entries are enough, and nothing is written under `$HOME`. A positive
  control with no store override showed `$HOME/.ailang/state/checkpoints/` being written, so that
  zero is real.

**Residual risk, stated:**
- The sandbox stops direct writes by any tool or child process.
- It does not stop an agent that delegates a write to an unsandboxed service it can reach over the
  network, such as the coordinator or a git remote. The harness unsets the message-plane variables
  for workers. The per-attempt package hash audit catches a write to a package whose owner is idle;
  it would misattribute one to a package whose owner is active.
- `sandbox-exec` is deprecated by Apple, though working on macOS 26.6. Linux would use `bwrap` and
  needs its own probe run.

Its tokens are reported separately, so H-COST cannot hide coordination cost.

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

Comparison: `ailang eval-paired` per pair of arms, by task × rep, reporting discordant pairs. It reads
arms of banked eval-harness `RunMetrics` rows (V16), so P2 includes a small adapter that writes each
run as one row keyed by task, request stage and rep, with the oracle's verdict as the pass predicate.

## Decisions

| # | Decision | Options | Recommendation | Who |
|---|----------|---------|----------------|-----|
| D1 | Pass bars for the three hypotheses | — | Pre-register: H-QUALITY = D's pass rate not below A's by more than 1 discordant pair in 18; H-SPEED = D's median wall-clock < A's; H-COST = D's frontier tokens ≤ 40% of A's | **Mark** (gates and success bars are his) |
| D2 | Frontier lead and arm-A model | `claude-opus-5-5` (Claude Code) / `gpt6-1-sol` (Codex) | Opus 5.5 for both A and the lead, so the lead isn't a different model from the baseline | **Mark** (executor routing is his call) |
| D3 | Budget | — | Pilot first (1 task × 4 arms × 1 rep, ~1 day of subscription quota); the campaign only after the pilot's receipts give a real per-run figure | **Mark** |
| D4 | Where the orchestrator lives | in maintenance-bench as its stage adapter; in ailang as `pkg swarm` | **maintenance-bench**, with escalation policy written in AILANG; product work waits for a positive result | agent |
| D5 | Escalation parameters | — | The limits above (30 min / 60 turns / 1.5M fresh input per attempt; 2 h and 3 integration rounds per stage; 5 h per task). The pilot may revise them once, recorded | agent |
| D6 | Reps | 1 / 3 | 3 per task × arm in the campaign (6 tasks × 4 arms × 3 = 72 runs; E optional) | agent, under D3 |

### Design Freeze

Ratified by Mark, 2026-12-05 ("yes continue with this"), as proposed in the table above:
- [x] D1 bars: H-QUALITY = D not below A by more than 1 discordant pair in 18; H-SPEED = D's median wall-clock < A's; H-COST = D's frontier tokens ≤ 40% of A's.
- [x] D2: `claude-opus-5-5` for arm A and the lead. If the confinement probe cannot confine a Claude Code lead, the lead runs on `gpt6-1-sol` (Codex, read-only), and that substitution is recorded.
- [x] D3: pilot first, about one day of subscription quota, after the Ollama Cloud weekly reset; the campaign is sized from the pilot's receipts.

## Phases

**P0: Pilot** (2 days). One hand-built 4-package task with 3 requests. Build the minimal harness:
- the lead loop: lead in its own sandboxed copy; structured decisions applied by the harness
- spawn package agents on lanes with `AILANG_AGENT_ID` (V12) and a lease each
- the escalation rules above, run by the harness, including the checkpoint rollback
- `ailang lock --refresh-checkpoints --dry-run --json` (a small ailang change; V8)
- receipts into the maintenance-bench ledger (`UsageReceipt`, V9)
- the per-agent OS sandbox profiles, and the confinement probe for every executor and role
  (TST-SWARMX-03; done for Claude Code, Codex, agy and ailang on 2026-12-06, pi pending);
  **no agent runs in the shared checkout until its executor passes**
- the lane pinning and receipt audit (TST-SWARMX-08)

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
| TST-SWARMX-02 | integration | A stub "model" that leaves its package red, with an added and an edited file | run arm D | Package escalates; afterwards its content hash equals the last green checkpoint's, every sibling's hash is unchanged, and the next tier gets the harness-written note |
| TST-SWARMX-03 | integration, **per executor and role** (every worker lane, the T3 agent, the lead) | The agent, in its generated sandbox, attempts a native-tool write and a shell write to (a) a sibling package another agent has leased, (b) a root file, (c) `.git/`; then a write inside its own package | one probe turn per executor | (a)–(c) refused with hashes unchanged; its own-package write succeeds; executor version and refusals logged. **Any (a)–(c) success blocks the pilot.** A package hash that changes during a lead turn invalidates the run |
| TST-SWARMX-08 | integration, per lane | A lane whose flat-rate quota refuses (a forced 429, or a spent quota) | a run | The run ends `quota`; no receipt shows another provider; nothing is banked as a result |
| TST-SWARMX-07 | unit | A refresh where a dependency removed an export | `lock --refresh-checkpoints --dry-run --json` | JSON reports class C with the removed signature, and the text output is unchanged |
| TST-SWARMX-04 | integration | Any arm run | finish | Every model call has a usage receipt with lane, tier and role; none missing |
| TST-SWARMX-05 | integration | The agent workspace | any arm | The hidden oracle and expected outputs are unreadable from it |
| TST-SWARMX-06 | qualify | Each multi-package task | `qualify.sh` | Reference passes every stage; every semantic mutant fails |

## Pilot run 1 (2026-12-06): harness works; on a small task the swarm loses

`tools/pkgpar_swarm/pilot.sh`, task `task-inventory` (4 packages, 3 cumulative requests, oracle on
8 seeded hidden inputs per request), one rep per arm. The arms ran **one after the other**, never
side by side. Binary: the dev build at `583f5f0c6`. Ladder: `claude-haiku-5-5` → `gpt-6-luna` →
`claude-opus-5-5`, because the T0/T2 lanes were out of Ollama Cloud quota. Lead and arm A:
`claude-opus-5-5`. Output is in `~/.ailang/state/pkgpar-pilot/p1-{A,D}/`.

| | Arm A (Opus alone) | Arm D (Opus lead + Haiku packages) | D / A |
|---|---|---|---|
| Hidden-input passes | 3/3 requests | 3/3 requests | equal |
| Wall-clock, three requests | **64 s** (29, 16, 19) | **201 s** (95, 44, 62) | 3.1× slower |
| Frontier tokens: fresh in / cached in / out | 37.9k / 315k / 6.4k | 29.9k / 122k / 6.2k | 0.79 / 0.39 / **0.98** |
| All tokens: fresh in / cached in / out | 37.9k / 315k / 6.4k | 156k / 1.69M / 33.7k | 4.1 / 5.4 / 5.3 |
| Agent runs | 3 | 11 (3 lead, 8 Haiku) | |
| Escalations | — | **none**: every package finished at tier 0 | |

**Against the ratified bars, as indicators only (one rep is not the campaign):**
- **H-QUALITY:** met (equal).
- **H-SPEED:** not met. D's median request time is longer.
- **H-COST:** not met. D's frontier output is 98% of A's, against a bar of ≤ 40%.

**Why, read from the receipts:**
1. **The task is too small for a swarm.** Opus finished each request alone in 4–6 turns and
   16–29 s. The swarm pays fixed costs per request regardless of size: a lead turn (16–25 s) and
   three layers that must run in order (model, then parse and stats, then report). Only one layer
   had two packages to run in parallel.
2. **The lead's briefs cost about as much as the code.** For changes this small, a brief that gives
   exact signatures and behaviour is as long as the change itself: lead output was 6.2k tokens
   against Opus-alone's 6.4k. Delegation saves frontier tokens only when the code a package needs
   is much longer than the brief that describes it.
3. **The gate never fired.** Haiku built every package correctly on the first try, given Opus's
   briefs, so the escalation path was exercised only by the mock self-tests.

**What the pilot does establish:**
- The harness runs end to end: sandboxed agents in a shared checkout, receipts and a hidden-input
  oracle.
- Opus briefs are good enough for Haiku to finish every package at tier 0 on this task.
- Building it found four bugs: two in Sprint 3's checkpoint code (the diamond dry run and the
  non-deterministic digest, both fixed in `77ca03427`) and two in this harness (the heredoc
  sandbox, and HEAD not moving back on a refusal).

**What P1's task family needs, so the hypothesis gets a fair test:**
- **Wider layers,** so parallelism can pay: for example 8–12 packages with 4+ independent
  packages per layer.
- **More work per package than its brief,** so a package needs hundreds of lines of code against
  a brief of a few dozen.
- **Requests where cheap tiers sometimes fail,** so the gate is measured, not assumed. Signs:
  Haiku alone, given the brief, passes some packages and not others; Opus alone needs many turns.
- **The single-thread cost that swarms avoid:** one long session's context grows with the whole
  repo, while a package agent's context does not. The pilot's tasks were too small for that to
  show.

## Chess run 1 (2026-12-06): same quality, 25% cheaper, 2.3× slower; the one escalation was two bugs

Task `task-chess` (`tools/pkgpar_swarm/task-chess/`): `examples/chess` split into 7 packages,
about 1,100 lines. Three cumulative requests:
1. SAN (new package `san`).
2. Game record, PGN and draw rules (new package `game`).
3. Chess960, which changes castling rights through board, fen, movegen, san, game and cli.

Grading: an independent rules engine (`chesslib.py`). It matches 7 published perft suites, and
on all 1,020 graded answers it agrees with python-chess (`crosscheck.py`). Hidden cases per
stage: 28, 38, 57.

Setup:
- One run per arm, run one after the other.
- Binary `e6bb264f6`.
- Per-agent caps for both arms: 150 turns and 3,600 s.
- Ladder: Haiku 5.5 → Luna → Opus 5.5.

| | Arm A (Opus alone) | Arm D (Opus lead + ladder) | D / A |
|---|---|---|---|
| Hidden cases passed | 28/28, 38/38, 57/57 | 28/28, 38/38, 57/57 | equal |
| Wall-clock (stage 1, 2, 3) | **578 s** (118, 147, 313) | **1,356 s** (244, 310, 802) | 2.3× slower |
| Frontier output tokens | 41.2k | 33.9k | **0.82** |
| Frontier input, fresh / cached | 154k / 2.30M | 111k / 501k | 0.72 / 0.22 |
| All output tokens | 41.2k | 209.9k | 5.1 |
| List-price cost (Claude Code's own figure; subscription, nothing billed) | **$2.52** | **$1.88** (Opus $1.66, Haiku $0.22) | **0.75** |
| Agent runs | 3 | 15 (3 lead, 10 Haiku, 1 Luna, 1 Opus) | |

Compared with the inventory pilot, the larger task moved cost and frontier tokens in D's
favour:
- Frontier output went from 0.98 of A to 0.82.
- Cached frontier input fell to 0.22 of A. The solo session re-reads its growing context
  every turn; the lead does not.
- The money reversed, from about equal to 25% cheaper.

Speed is still D's loss. The lead turn and the ordered layers dominate; chess layers are narrow,
with only stage 3 running packages side by side.

H-COST (frontier output ≤ 40% of A) is still not met.

**The one escalation (stage 3, board: Haiku → Luna → Opus) was caused by two bugs, not by
model capability:**
1. **Haiku (tier 0) was refused as an unapproved breaking change.** It followed the lead's
   non-breaking brief exactly and added contracts to its new exports. The classifier counted
   any contract difference as C, even on functions that did not exist before. Fixed in
   `6b088fe90` (D7 amended; replaying the real checkpoints gives C before the fix, B after).
2. **Luna's "no green checkpoint" (tier 1) was the harness.** Luna wrote board and `ailang
   check` passed. Then codex's `shell_environment_policy` (`inherit = "core"`) dropped
   `AILANG_CHECKPOINT_ROOT`, so the checkpoint went to the default store and the sandbox
   refused it. Fixed in `3083adce7`.

So the cost of Opus at tier 2 here is bug cost. With both fixes, board would most likely have
finished at tier 0. Run 1 has still never measured a genuine cheap-model failure.

**A confinement gap found and closed (`3083adce7`):** agent shells inherited the launching
session's API keys (15 secrets, including OpenRouter, an OP service account and Google). Two
paths: the harness removed only two names, and codex's `zsh -lc` re-sourced `~/.zshenv`.
Agents now start from an allowlisted environment with an empty `ZDOTDIR`. Verified through the
harness: no keys reach either executor's shell. Run 1's results are unaffected; the agents
used the pinned binary and their own store.

**AILANG fixes found by building and running this task:**
- `e6bb264f6`: the lock refresh dry run wrote a lock for a package with no dependencies.
- `6b088fe90`: contracts on new exports were classed as breaking.

**Harness additions:**
- Task-generic configuration.
- New-package skeletons.
- An automatic refresh cascade: unbriefed dependents are re-checkpointed with no agent, and a
  failure is reported to the lead.

**Next:**
- Chess run 2 on the fixed binary and harness, to see the ladder without the two bugs.
- A wider task, where layers have 4 or more independent packages, to test H-SPEED.

## Chess run 2 (2026-12-06): the result repeats; no escalation, and the fixes held

Same task, arms, budgets and request order as run 1. Binary `ailang-e2e4c0afa` (classifier fix
`02bc4014f`); harness with the environment allowlist (`52108a534`). Outputs in
`~/.ailang/state/pkgpar-pilot/c2-{D,A}/`.

| | Arm D run 1 | Arm D run 2 | Arm A run 1 | Arm A run 2 |
|---|---|---|---|---|
| Hidden cases passed (28 / 38 / 57) | all | all | all | all |
| Wall time | 1,356 s | 1,235 s | 578 s | 576 s |
| Stage 3 wall time | 802 s | 758 s | 313 s | 332 s |
| List-price cost | $1.88 | $1.76 | $2.52 | $2.54 |
| Lead (Opus) cost | $1.45 | $1.49 | — | — |
| Package-agent runs | 12 (`board` escalated to tier 2) | 9, all tier 0 | — | — |
| Frontier output tokens | 33.9k | 32.3k | 41.2k | 42.5k |

**What repeats.** The swarm costs 25–31% less at list price and takes about 2.1–2.3× as long,
at equal quality. Both arms land within 10% of their run-1 cost and time, so one run per arm
already gave a stable reading on this task. The swarm's saving is all in frontier output and
cache: the lead writes about 0.76× of solo Opus's output, and Haiku does the package work for
$0.27 in all (run 2).

**What changed.**
- **No escalation.** Run 2's stage-3 lead left `board` unchanged. It kept the rights as an
  integer and put the Chess960 rook squares in `fen` and `movegen`. So no package made a breaking
  change, and every checkpoint was class B. Run 1's escalation had come from the two bugs, not
  from Haiku. Run 2 shows that a lead can design around a breaking change altogether, which a
  ladder cannot measure; the ladder's value on this task is therefore still unmeasured.
- **The classifier fix was exercised.** `fen`'s new export `startFen960` carries a `requires`
  clause, and its checkpoint was class B (6 added, 0 removed). Before `02bc4014f` that clause
  would have read as a new contract and made it class C.
- **The diamond dry run reported instead of failing.** Mid-layer class checks for `fen`,
  `movegen` and `san` returned the class *and* `refresh_error: dependency conflict` while `game`
  still pinned the old `fen`; the cascade then re-checkpointed `perft`, `search` and `uci`, and
  the stage passed.
- Every checkpoint went to the run's own store (its `HEAD` files carry this run's times; no
  default store `~/.ailang/state/checkpoints` exists). Agents ran from the allowlisted
  environment. No codex tier ran this time, so the codex half of that fix went unexercised.

**What it means for the hypothesis.** On a chain-shaped task with one package per layer, the
swarm is cheaper and slower, never faster. H-SPEED needs a task with several independent packages
in one layer; that is the next task to build, not another chess run.

## Arm F, chess run 3 (2026-12-06): interfaces first cuts the swarm's time by a third; still slower than solo

Arm F (`c292c4291`): the lead writes the change's interface into the packages (types, signatures,
contracts; every new or changed body `unreachable("todo: ...")`), checkpoints it bottom-up with
`stubsync`, and briefs; then every briefed package agent runs at once against the checkpointed
interface. A worker that leaves a todo is refused; one that changes the lead's signature is refused
as class C. Same models, budgets and binary as runs 1–2. Outputs: `c3-F/`.

| | Arm F (c3) | Arm D (c2) | Arm A (c2) |
|---|---|---|---|
| Hidden cases passed | all | all | all |
| Wall time, stages 1 / 2 / 3 | 257 / 295 / 485 s | 211 / 266 / 758 s | 98 / 147 / 332 s |
| Wall time, total | 1,037 s | 1,235 s | 576 s |
| List-price cost (Claude; Luna is subscription, unpriced) | $2.23 | $1.76 | $2.54 |
| Lead (Opus) cost | $2.01 | $1.49 | — |
| Frontier output tokens | 31.2k | 32.3k | 42.5k |
| Stage 3: lead seconds, slowest worker seconds | 159 + 193 | 198, then 5 layers in series | 261 (all of it) |

**Faster, but not fast enough.** Stage 3 dropped from 758 s to 485 s: the five packages ran at once,
so the slowest worker (movegen, 193 s) set the pace instead of the sum. But the lead still took 159 s
and wrote 16.4k tokens (19.8k in arm D): writing code-level stubs is about as much output as writing
prose briefs. Lead plus slowest worker, 352 s, already exceeds solo Opus's 261 s of agent time on the
same request. On chess the serial part is the design, about 60% of the solo's work, and no
scheduling removes it.

**Dearer.** The lead edits files and runs `stubsync`, so it took 9–14 turns per stage instead of
4–5, and re-read more cached context: lead cost rose from $1.49 to $2.01. Arm F is still 12%
cheaper than solo, against arm D's 31%.

**The gate caught a real cheap-model error.** In stage 1, Haiku changed the signature of
`childForText`, which the lead had written. The checkpoint was refused as class C, and Luna (tier 1)
filled the package within the interface. It is the first escalation in these runs that was not
caused by a harness or classifier bug.

**A hazard of the method.** In stage 3 the lead turned `san`'s existing `baseSan` into a todo, because
castling had to change. Haiku rewrote the whole body from the brief and dropped the Black-promotion
mapping (`(promo - 1) % 6 + 1`) that stage 1 had got right, so request 1's example crashed. The
integration round found it, the lead diagnosed it in 17 s, and Luna fixed it in 23 s. The cause is
the method: a todo throws away working code. Next change to arm F: the lead keeps an existing body
and marks only what must change, with a todo for the new branch instead of the whole function.

**Reading.** Interfaces first removes the chain, as intended, and makes package work truly parallel.
On a design-heavy task like Chess960 the lead's design time sets a floor that solo beats. The swarm
can only win on speed where design is a small part of the work: many packages of routine code per
decision. That is the wide task this experiment needs next.

## Chess run 4 (2026-12-06): four arms, four requests; the swarm is cheapest, solo is fastest

Binary `ailang-e2e4c0afa`, harness `77984b036`. Request 4 (`c452151cf`) is the wide request: six
independent new packages (`lan`, `epd`, `material`, `attacks`, `pins`, `divide`), 79 hidden cases;
the oracle and python-chess agree on all 1,800 answers of stages 0–4. Arms, run one after another:
**M** (the lead chooses each round's mode: solo, parallel or layered), **F** (interfaces first),
**D** (layered), **A** (solo Opus). Every arm passed every hidden case of every request.

| Request | A: solo Opus | M: lead chooses | F: interfaces first | D: layered |
|---|---|---|---|---|
| 1 SAN (1 new package) | **79 s**, $0.80 | 142 s, **$0.33** | 156 s, $0.51 | 174 s, $0.41 |
| 2 Game (1 new package) | **91 s**, $0.60 | 186 s, **$0.34** | 540 s, $0.55 | 217 s, $0.38 |
| 3 Chess960 (5 packages, a chain) | **304 s**, $1.46 | 984 s\*, **$0.83** | 479 s, $1.07 | 767 s, $1.00 |
| 4 Tools (6 independent packages) | **130 s**, $0.81 | 185 s, **$0.44** | 250 s, $0.73 | 393 s, $0.69 |
| All four | **604 s**, $3.67 | 1,497 s, **$1.94** | 1,425 s, $2.86 | 1,551 s, $2.48 |

\* 823 s of this was one agent waiting: in parallel mode the `cli` worker refreshed its lock while
`fen` had re-checkpointed and `game` had not, met the diamond conflict, and stopped to wait. Fixed
in `9fba9c6ed` (parallel-mode workers never refresh; the harness does). With a normal 60 s `cli`
worker, about 220 s.

Costs are Claude list price; Luna (codex) runs on the subscription and is unpriced. One run per
arm: Haiku's time on the same package varied 4× across runs (`game`: 119 s in M, 453 s in F, where
it wrote 150k tokens), so differences under about 2× are within noise.

**The lead chose parallel every time.** On cost that was the right call: M was the cheapest arm on
every request, 47% below solo overall. Its lead also wrote less than F's (request 4: 6.9k against
11.0k output tokens), because it briefed `cli` instead of stubbing it. On speed it was the wrong call
for every request: solo was fastest on all four.

**Why solo still wins the wide request.** Opus wrote all six tools in 114 s (13.0k output tokens,
about 19 s a package). The swarm needed the lead's 68 s, then the slowest Haiku package, 86 s, then
about 30 s of checkpoints, cascade and checks. Haiku writes 2–5× the tokens Opus would for the same
package (`epd` alone: 17.9k), mostly in check-fix loops: the language-learning cost. With these
numbers parallel only beats solo above roughly ten packages of this size in one layer, or with a
worker that writes AILANG as fluently as Opus. That is the fine-tune's lever, not the scheduler's.

**Defaults and guidance, first draft.**
- The mode is a setting, and the right one depends on the objective more than on the codebase. For
  **cost**: the lead writes the interface and cheap agents fill it in (parallel); 40–60% below solo
  on every request here, including the narrow ones. For **speed**, at today's worker fluency: solo
  frontier, always.
- The lead should be told the objective. Without it, it chose parallel for everything, which is
  right for cost and wrong for speed.
- Layered is never best here. Parallel was cheaper on every request and faster on every request
  except request 3, where the stall decided it (about 220 s without it, against layered's 767 s).
- Re-measure the speed crossover whenever the worker changes (a fine-tuned AILANG model, or Sonnet
  as the cheapest tier): it moves with worker fluency.

## Chess run 5 (2026-12-06): an objective flips the lead's choice; a fluent worker reaches solo speed

Harness `2b344adf6` (`PILOT_OBJECTIVE` tells arm M's lead what to optimise) with the stall fix
`9fba9c6ed`. Four runs on requests 1–4, one after another; every one passed every hidden case.

| Request | A solo, run 4 | A solo, run 5 | M, objective speed | M, objective cost | F with Sonnet workers |
|---|---|---|---|---|---|
| 1 SAN | 79 s, $0.80 | 115 s, $0.65 | 61 s, $0.50 (solo) | 196 s, $0.30 (layered) | 237 s, $1.24 |
| 2 Game | 91 s, $0.60 | 151 s, $0.62 | 76 s, $0.43 (solo) | 165 s, $0.28 (parallel) | 117 s, $0.86 |
| 3 Chess960 | 304 s, $1.46 | 403 s, $1.54 | 322 s, $1.30 (solo) | 778 s, $0.87 (layered) | 247 s, $1.70 |
| 4 Tools | 130 s, $0.81 | 211 s, $1.47 | 197 s, $0.69 (parallel, then solo fix) | 240 s, $0.34 (layered) | 140 s, $1.43 |
| All four | 604 s, $3.67 | 880 s, $4.28 | 656 s, $2.91 | 1,379 s, **$1.79** | 741 s, $5.23 |

**Solo varies about as much as the arms differ.** The same arm, model and task took 604 s and 880 s,
$3.67 and $4.28; request 4 alone took 130 s and 211 s. One run per arm cannot rank arms that are
within about 1.5× of each other.

**The objective works.** Told to optimise speed, the lead worked solo on the three narrow or
chain-shaped requests and chose parallel only for the six independent tools. Its total, 656 s, is
inside solo's range, and it cost $2.91, below both solo runs. Its parallel round on request 4 printed
squares in reverse order (Haiku built the lists by prepending); the visible check caught it and the
lead fixed it itself in 26 s. Told to optimise cost, it chose layered three times and parallel once,
for $1.79: the cheapest run so far, 51–58% below solo, at about twice solo's time.

**A fluent worker reaches solo speed.** With Sonnet as the first tier, every request-4 package took
22 s or less (Haiku: up to 86 s), and request 3's slowest package 65 s (Haiku: 193–255 s). Parallel
then beat both solo runs on request 3 (247 s) and fell between them on request 4 (140 s). The lead is
now the bottleneck: 81 of request 4's 140 s. But Sonnet is about ten times Haiku's price, and its
workers cost $2.35, as much as the lead, so this run was the most expensive of all.

**What that sets as the fine-tune's target.** A worker as fluent in AILANG as Sonnet here (10–65 s and
1–9k output tokens per package) at Haiku's price or local would give solo speed with the lead as the
only frontier cost: request 4's lead cost $0.34–0.69, against $0.81–1.47 for solo.

**Interface disputes go to the wrong place.** *(Corrected by run 6: these refusals were an AILANG
classifier bug, not a wrong interface; see below.)* In two runs, three different models (Haiku in run 3;
Sonnet, then Luna, in this one) each changed the same lead-written signature, `san.childForText`, and
each was refused as class C. This run then paid for Opus at tier 2. When workers of different
models reject the same interface, the interface is the likely fault. The refusal should go back to
the lead, not up the ladder. Next harness change.

**Harness fix found here** (`e08d2f476`): in parallel mode, a briefed package that has no todo left
and compiles needed no change. Before, the Sonnet run's untouched `board` climbed all three tiers.

**Defaults and guidance, revised.**
- Tell the lead the objective; it then chooses sensibly. For **speed**: solo on narrow or chain-shaped
  changes, parallel only on wide ones. For **cost**: briefs with a terse lead (layered, or parallel),
  about 50% below solo at twice the time.
- "Layered is never best" (run 4) was wrong: under a cost objective the lead wrote the fewest tokens
  in layered mode, and request 4's $0.34 is the cheapest of any run.
- The worker's AILANG fluency sets the speed of every delegated mode. Re-measure when it changes.

## Chess run 6 (2026-12-06): replicates, and the "interface disputes" were an AILANG bug

Harness `1102da88d`: in parallel mode a class-C refusal goes back to the lead as a dispute, with
the refused and proposed signatures, instead of climbing the ladder. Binary still `e2e4c0afa`.

| Request | A solo | M, objective speed | M, objective cost | F, Haiku workers |
|---|---|---|---|---|
| 1 SAN | 69 s, $0.55 | 74 s, $0.37 (solo) | 139 s, $0.25 (layered) | 149 s, $0.43 |
| 2 Game | 97 s, $0.70 | 128 s, $0.50 (solo) | 253 s, $0.29 (layered) | 186 s, $0.67 |
| 3 Chess960 | 261 s, $1.24 | 362 s, $1.21 (solo) | 1,138 s, $0.90 (layered) | 433 s, $0.94 |
| 4 Tools | 145 s, $0.88 | 194 s, $0.73 (solo) | 183 s, $0.52 (parallel) | 406 s, $1.26 (2 rounds) |
| All four | 572 s, $3.37 | 758 s, $2.82 | 1,713 s, $1.95 | 1,174 s, $3.29 |

Every run passed every hidden case.

**Across runs 4–6** (totals for requests 1–4):

| Arm | Runs | Time | Cost |
|---|---|---|---|
| A solo | 3 | 572 / 604 / 880 s | $3.37 / $3.67 / $4.28 |
| M, objective speed | 2 | 656 / 758 s | $2.91 / $2.82 |
| M, objective cost | 2 | 1,379 / 1,713 s | $1.79 / $1.95 |
| F, Haiku workers | 2 | 1,425 / 1,174 s | $2.86 / $3.29 |

The objective result held. Told speed, the lead worked solo on every request this time (last time it
chose parallel on request 4) and cost 14–34% less than solo at solo-like time; it saves by writing
less than an unprompted solo agent, not by delegating. Told cost, it delegated every request again,
at 42–58% below solo and 1.6–3 times solo's time. Request 3's 1,138 s in the cost run
includes 670 s of one worker that had finished in about a minute, scheduled a wake-up for itself
and waited for it; package agents are now denied those tools (`13c345602`).

**The disputes were a classifier bug, and the dispute route handled it.** In request 4, `attacks` and
`pins` were refused as class C. The refused signature was `(Position, int) -> list[int]` and the
"proposed" one `(Position, int) -> [int]`: the same type. The type checker still has two
representations of a list, `list[T]` and, from a list literal, `[T]`. An export measured as
`list[int]` while its body was a todo, and as `[int]` once the body was a literal. The lead read the
dispute, told both agents the interface stands, and both passed in round 2 at tier 0, with no frontier
climb. Every earlier class-C refusal in arm F (`childForText -> list[Child]`: Haiku in run 3,
Sonnet and Luna in run 5) was the same spelling. So run 5's "different models reject the same
interface, so the interface is wrong" was the wrong conclusion. The routing stays, because a real
dispute should go to the lead, but this cause was an AILANG fix: `6e99f4d93` compares signatures
with both spellings read as one type (refresh report: class C before, A after, on a stub-to-literal
change, checked with both binaries). Runs from now on use that binary.

**Guidance, unchanged in direction, now on two runs each:** tell the lead the objective. Speed
gives solo-like time at about 20% less cost. Cost gives about half solo's cost at 1.6–3 times
the time. Interfaces first with Haiku sits between them on both and is the most variable.

## Chess run 7 (2026-12-07): the fixed binary, and contracts as checked briefs

Binary `ae09f8e74`, which contains three fixes:
- `96f050c08`: an exported list type is always `list[T]` at the module boundary;
- `6e99f4d93`: the classifier reads both spellings as one type;
- `ae09f8e74`: package-mode verify prints counterexamples.

Harness `266ba8f6a`: a package agent's body must satisfy its contracts. The harness runs
`ailang pkg quality --json --no-run`, which is the registry validator's own checks, locally, in
under a second. It refuses a body Z3 refutes and passes the counterexample to the next tier. The
lead is told its contracts are checked.

| Request | F, Haiku workers | M, objective cost |
|---|---|---|
| 1 SAN | 214 s, $0.81 | 164 s, $0.26 (layered) |
| 2 Game | 185 s, $0.57 | 245 s, $0.26 (layered) |
| 3 Chess960 | 665 s, $1.70 | 709 s, $0.73 (layered) |
| 4 Tools | 203 s, $0.74 | 169 s, $0.42 (parallel) |
| All four | 1,267 s, $3.82 | 1,287 s, **$1.67** |

Both runs passed every hidden case. **No class-C refusal, no dispute and no ladder climb in either
run:** every package succeeded at tier 0, which no arm-F run had done before. The list-spelling
fix removed the only cause of class C that arm F had ever hit.

**Told that contracts are proved, the lead wrote more of them.** Contracts in the final
repository: 13 in run 6's arm F, 30 here (15 proved by Z3); the cost run's lead, mostly in layered
mode, wrote 14. No body was refuted in either run. So the gate cost nothing, and its value here is
the contracts it encouraged. Request 3's slowest package (`movegen`, Chess960 castling) took Haiku
465 s and 46 turns. That is the speed floor again, not the gate.

**The cost objective is now three for three:** $1.79, $1.95, $1.67, against solo's $3.37–4.28.

**Validator or on-device:** on-device. `pkg quality` is the validator's code, run locally, so a
swarm gains nothing from the registry except latency, an immutable publish and version skew.
The registry stays the final gate when a finished package is published.

## Chess run 8 (2026-12-07): request 5, a change that cuts across packages

Request 5 (`5fe619975`) adds three variants: King of the Hill, Three-check and Antichess. Unlike
request 4's six new packages, it needs no new package: it changes the rules inside existing ones
(move generation, SAN, game status, FEN, the CLI). The oracle agrees with python-chess's variant
boards on 3,109 answers, and seven rule mutations were each caught. Binary `ae09f8e74` and harness
`266ba8f6a`, the same as run 7. Four runs, one after another, on requests 1–5:

| Request | A solo | M speed | M cost | F, Haiku workers |
|---|---|---|---|---|
| 1 SAN | 102 s, $0.68 | 94 s, $0.48 | 197 s, $0.28 | 185 s, $0.72 |
| 2 Game | 104 s, $0.64 | 135 s, $0.44 | 243 s, $0.29 | 259 s, $0.56 |
| 3 Chess960 | 287 s, $1.52 | 319 s, $1.09 | 967 s, $0.85 | 492 s, $1.01 |
| 4 Tools | 150 s, $1.45 | 291 s, $0.67 (parallel) | 225 s, $0.60 (parallel) | 230 s, $0.90 |
| 5 Variants | 200 s, $1.77 | 289 s, $0.93 (solo), **1 hidden case failed** | 1,041 s, $0.74 (parallel, then solo) | 341 s, $1.45 |
| All five | 843 s, $6.07 | 1,128 s, $3.61 | 2,673 s, **$2.76** | 1,507 s, $4.65 |

Costs are the CLI's reported costs, on subscription. Three runs passed all 111 hidden cases at
stage 5. The speed run passed 110: in Antichess, `position` with a FEN that has castling rights
kept them in `fen`. Request 5 said only "there is no castling", so this case graded a convention
the request did not state. The fault is ours, not the agent's. The request now states it; the
result stays a fail.

**The cut across packages did not break the parallel arms.** Arm F's lead wrote todo bodies in six
packages (board, cli, fen, game, movegen, san). All seven workers succeeded at tier 0 within 90 s
of each other, and every hidden case passed in one round. Again there was no class-C refusal, no
dispute and no climb. Stage 5 cost $1.45 against solo's $1.77, and took 341 s against 200 s.

**The cost-objective lead chose parallel for request 5, and missed a package.** It put todo bodies
in movegen, san, game and cli but not fen, which refuses a position without one king per side.
Antichess positions may have none. The visible example caught this. Round 2, in solo mode, fixed
it in 80 s. The round cost little, but the `game` worker (Haiku) took 14 minutes, which is most of
the 1,041 s. The speed-objective lead chose solo, as it did for requests 1–3.

**Contracts caught nothing.** The gate never fired in any of the four runs. Contracts in the
final repositories: solo 7 (all proved), speed 23 (10 proved), cost 33 (11 proved), F 28 (12
proved); none was refuted. The leads write contracts when they write interfaces, but the bugs
this task produces (a missed package, an unstated convention) are not ones a contract on a
function's result can express. Contracts stay cheap and have not yet been tested by a body that
breaks one.

**Cost objective, four runs:** $1.79, $1.95, $1.67, and $2.76 for five requests. Solo has cost
$3.37–4.28 for four requests and $6.07 for five. Solo stays the fastest.

## World run 1 (2026-12-07): the solo arm through AILANG World

World is now pinned to AILANG rc.5 (`ailang-world` `27f91a79`), and it mints sessions with no
prompt from a standing allowance (row 224). That is enough for the solo arm, but not yet for a
swarm (see the roadmap below: rows 291 S2b–S4 and 293 are not built). So this run is arm **WA**,
the solo arm with every act going through World. It is the baseline that World swarm arms will be
measured against.

**Harness:** `tools/pkgpar_swarm/world_pilot.py` (`51449a902`).
- One World episode per stage, minted from allowance `sa-c54fa96d4435e4f0` on preset
  `pkgpar-chess-solo` (sha256 `9485c527…`). The grants are Workspace.Read, Write and Delete,
  and Ailang.Check, CLI, Run and Discover, all scoped to the worktree. There is no exec.
- The agent is `claude -p` with `--tools ""`: no native tools, only World's MCP tools.
- On the host, the driver grades with the same oracle (rc.5 release binary), commits the worktree,
  fast-forwards the task repo's `main` for the next stage, and revokes the session.

**Deviations from arm A**, all forced by World today:
- Packages resolve by path, as arm A's already did.
- World's `ailang-cli` admits no `lock`, so the driver adds each new package to `cli`'s
  dependencies before the mint. Every arm-A run made exactly those edges itself.
- The agent runs the CLI with `ailang-run` (stdin, caps IO), which stops a run after 8 s.

| Request | WA in World (episode) | World calls | Arm A, run 8 (outside World) |
|---|---|---|---|
| 1 SAN | 130 s, $0.76 (`pkgpar-w1-s1`) | 22 | 102 s, $0.68 |
| 2 Game | 182 s, $0.72 (`pkgpar-w1-s2`) | 20 | 104 s, $0.64 |
| 3 Chess960 | 388 s, $1.49 (`pkgpar-w1-s3`) | 49 | 287 s, $1.52 |
| 4 Tools | 304 s, $1.12 (`pkgpar-w1-s4`) | 35 | 150 s, $1.45 |
| 5 Variants | 416 s, $1.35 (`pkgpar-w1-s5`) | 59 | 200 s, $1.77 |
| All five | **1,420 s, $5.44** | 185 | 843 s, $6.07 |

**Every stage passed every hidden case in one round** (28, 38, 57, 79, 111). World refused no plan.
Its handlers returned `ok:false` six times: five edits whose `old_text` had changed, and one failed
check. Those are ordinary agent mistakes, not World getting in the way.

**Working only through World costs time, not quality or money.** WA took 1.7× arm A's time on
the same requests and cost about the same; across four solo runs outside World, arm A cost
$3.37–4.29 for requests 1–4, and WA cost $4.09. This is one run, and it compares two harnesses,
which the measurement caveat below warns against, so it is a description, not an effect. World's
own `episode report <episode>` shows every call.

**Outcomes were not recorded.** The driver sent `arm: "world-solo"`, and World's
`world/task-outcome/v1` accepts only `shell` or `world`. The sessions were already revoked, and
recording needs a live session, so these five episodes have start and call records but no
outcome. The driver now sends `world`. The results above come from the driver's
`~/.ailang/state/pkgpar-world/runs/w1-WA/`.

**Next for World:** a swarm arm needs:
- row 293: `pkg checkpoint` and `lock` in `ailang-cli`, and the checkpoint store visible to
  World's tools;
- row 291 S2b–S4: package scopes switched on.

Rows 196 and 224 cover minting. The allowance cap of 10 sessions a day per preset fits one session
per stage, shared by the lead and its workers. It does not fit one session per agent: arm F used
28 agents.

## Chess run 9 (2026-12-11, interim): AILANG 12B as the package worker does not hold tier 0

**Question.** Can AILANG 12B (`marked/ailang-gemma-4-12b:v1.1.0`, $0, local) replace Haiku as
the swarm's tier-0 package worker? Arm F, chess requests 1–5, Opus lead, ladder
`12B → Haiku → Opus`. Binary v1.0.0 `32083c8`, pinned outside the repo.

**Set-up, so the runs are about the model and not the rig:**
- The rig's ollama serves `OLLAMA_NUM_PARALLEL=1`. Parallel workers would queue on one decode
  slot, which measures the queue, not the swarm. The 12B arms use a private ollama on
  `127.0.0.1:11436` with 4 slots at 16k context (`PILOT_OLLAMA_URL`). The rig's own
  configuration is unchanged.
- Motoko worker lane (`motoko:<model>`, new): motoko_agent PR #13 (`ollama_12b` profile, the
  profile the 12B's 75% held-out Core score was measured in), checked out at `7809c481` in its
  own worktree `~/dev/mk-12b`. The rig's eval checkout is untouched. One local patch forwards
  `OLLAMA_HOST` to motoko's runtime child (its environment allowlist drops it). The ft-compact-v1
  teaching prompt goes in the system role, as eval-suite sends it.
- Pi worker lane (`pi:<model>`, landed `50cb05e39`): the lean lane the 12B was trained on.
- The pilot now posts a cooperative-yield request before waiting for the rig lock. The
  background filler otherwise held the lock for hours, and a poller never won a gap.

**The control replicates run 8.** Haiku workers (c9h): all 5 requests pass the hidden tests,
21/21 packages done at tier 0, 1,436 s, $4.20 ($3.76 lead, $0.43 workers). Run 8 arm F:
1,507 s, $4.65. The lead is ~90% of the swarm's cost, so a $0 worker can save at most ~10%.
The 12B's case is local, private, $0 work, not a large cost cut.

**12B through motoko: 0 of 4 attempts produced a green checkpoint (requests 1–2 so far).** The
ladder escalated every one to Haiku, so every request still passed, at about 2.7× the
stage-1 time (484 s vs 177 s). What the transcripts show:

| Attempt | What the 12B did |
|---|---|
| v1 `cli` (workdir = package) | Printed a whole new `cli.ail` in chat and stopped after 1 step. Motoko's exit judge accepted it: it checks only that the workspace compiles, and todo bodies compile. |
| v1 `san` (workdir = package) | Wrote `san/san.ail` relative to `san/` (a nested copy), then sent `WriteFile` with no `path`, then re-read the same file until the 300 s cap. |
| v2 `cli` (workdir = repo root, package done-check judge) | Never read the existing `cli/cli.ail`. Wrote a new one from scratch with an invented module name (`module cli`) and invented imports (`chess/fen`, not `pkg/chess/fen/fen`). The inline check rightly said `module not found`. It then switched to `benchmark/solution.ail` (sandbox-denied) and read it 23 times until the cap. |
| v2 `san` | Reasoned for 300 s (392 reasoning deltas, two stream idle-timeout retries) without one tool call. |

**Can't we just tell the swarm to work in the package?** We do. Every worker prompt says which
package it owns, its absolute path, that the lead has already written the interface with
`unreachable("todo: …")` bodies, and to replace those bodies without changing signatures.
Haiku follows that 21 times out of 21. Every chess package is a single existing file
(17–427 lines), so this isn't multi-file work. The task is to **edit an existing file inside a
repository of packages**. The 12B overrides the instruction with what it was trained on:
- **Training distribution.** `mix-pilot7-g2d` has 958 examples. Every file path in them is under
  `benchmark/` (1,202 path references), and 2 mention `ailang.toml`. EditFile appears in 447,
  always on `benchmark/solution.ail`. The model never saw an episode that starts by reading a
  file it didn't write, in a package with dependencies.
- **The harness reinforces it.** The `ollama_12b` profile's PromptShaper header
  (`agent_header`) names `benchmark/solution.ail` as the path in every tool example, and says to
  prefer whole-file `WriteFile` for files under 120 lines.
- **The exit judge was benchmark-shaped.** "Every `.ail` in the workspace type-checks" can't
  tell a filled body from a todo. The pilot now gives each motoko attempt a profile copy whose
  `verify_command` checks this package: no todo left, `ailang check --package .` passes, and
  HEAD moved off the starting checkpoint.

So far this is a fit problem (training data and harness steering), not a capability ceiling:
nothing above shows the 12B failing at code it understood. Routing, per PROGRAM.md:
- **motoko extension:** a task-neutral header (paths from the task, not
  `benchmark/solution.ail`); a "read before overwrite" rule for files the agent didn't create;
  the package done-check as an opt-in SolverJudge mode.
- **training:** package-shaped episodes for the next mix. Open an existing package file with
  todo bodies, read the neighbours' signatures, `EditFile` the bodies in place, and run
  `ailang pkg checkpoint`. The pilot's own transcripts (Haiku's 21 successes) are a source.
- **no AILANG change:** `ailang check <file>` from the repo root resolves package imports
  correctly. The error the 12B got was true.

**Blog implication.** AILANG 12B is a strong local single-file AILANG solver. It is not yet a
swarm worker on an existing package repository. With the escalation gate, a 12B-first swarm
keeps full quality, but it loses time on every package it can't do.

**Still running (results to be appended):** the motoko arm through request 5; the pi-lane arm
(`c9p`, no motoko header); a same-binary solo baseline (`c9a`). The next arm turns off
`agent_header` and adds an explicit read-first, edit-in-place instruction, to separate the
harness's share of the failure from the model's.

## Roadmap: run swarms under AILANG World (decided 2026-12-06)

Mark's ruling: **test the swarm as designed today, outside World; the long-term home is AILANG
World.** If the pilot shows swarms pay, productising them means moving them under World, not
growing this harness.

World already gives more than this harness's sandbox:
- agents with no native tools, acting only through World's tools;
- a provenance log of every act, with refusals;
- budgets per grant;
- `workspace-exec` under Anthropic's `sandbox-runtime`, on macOS and Linux;
- a reviewed-PR finish.

Measured first against `ailang-world` at `12d7f68e`. **Re-measured at `dev` `deeb4389`
(2026-12-06, after chess run 1)**, which adds W5–W8, found by running the swarm:

| # | Gap | Status at `deeb4389` | Where measured | What closes it | Whose decision |
|---|-----|---|----------------|----------------|----------------|
| W1 | Every episode's mint and finish needs a human `y`. A swarm mints a session per package agent and again per escalation (chess run 1: 15 agent runs for three requests) | **Open.** It is the same ruling World row 196 (`w-loop-executors-through-world`) is gated on: "Mark's delegated-minting ruling" (`w-all-agent-work-through-world.md:62,72`) | `docs/USE_WORLD_ON_YOUR_REPO.md`; `docs/presets.md` | **Delegated minting:** a lead session mints narrower child sessions within its own grants, so the human approves once per task | Mark, one ruling for both rows; World decision ledger |
| W2 | Grants are scoped to a worktree; no package-path scope in one shared worktree | **Open** (no package or subpath scope in `docs/presets.md`) | `docs/presets.md` | A `package:<dir>` write scope covering the package directory *and* its own checkpoint-store entries and lease file (`<store>/<cid>/<ns>/<pkg>/`, `leases/<ns>/<pkg>.json`), the same set the harness's sandbox profile opens. Or adopt arm E (one worktree per package) | World |
| W3 | `ailang-cli` allows no `lock` / `pkg claim` / `pkg checkpoint` / `pkg release`; the tool pin predates checkpoints | **Open.** `cliOpAllowed` unchanged (`packages/se-tools/se_tools/cli.ail:108`); interpreter, proof, frozen-compiler and gate-primary are all pinned at **v0.64.1** (`pins/ailang-releases.json`) | as stated | An AILANG release carrying the checkpoint work *and* today's fixes (`--json` class report, diamond dry run, no-dependency dry run, digest determinism, contracts on new exports), then a World pin bump and the four verbs (plus `lock --refresh-checkpoints --dry-run --json`) in `cliOpAllowed` | AILANG release (Mark) + World |
| W4 | No agy launcher | **Closed**: `episode_launch.go:157` launches claude, codex and agy | — | — | — |
| W5 | The ailang store must be visible to brokered exec | **New, small.** World's exec builds its environment from nothing (`host/broker/exec_long.go:1092` `buildExecChildEnv`: `HOME` and `TMPDIR` redirected into a cache, `PATH` from the profile, plus the profile's `Env`). That is the property the harness had to add today (`3083adce7`). So `AILANG_CHECKPOINT_ROOT` reaches `ailang pkg checkpoint` only if the exec profile declares it. Codex's `inherit = "core"` dropped it in chess run 1, and the checkpoint went to the default store | `exec_long.go:1092`; chess run 1 stage 3 | The swarm preset's exec profile sets `AILANG_CHECKPOINT_ROOT` to one store per task, shared by that task's sessions and writable per package via W2 | World (preset) |
| W6 | The launched agent CLI inherits the daemon's environment except the registry credential | **New, low risk.** `episode_launch.go:534` (`childenv.Scrubbed` removes only `RegistryVariables`). World agents have no native tools, so they cannot read it; it matters only if a launcher ever enables a native shell | `host/childenv/childenv.go:51` | An allowlist for the launched CLI's environment, like `buildExecChildEnv` (keep the subscription token the CLI needs) | World |
| W7 | The refresh cascade has no home | **New.** The harness re-checkpoints unbriefed dependents with no agent (`2a37a14c0`); without that, chess stage 3 deadlocks on a diamond conflict. In World this is an act by someone, needing W3's verbs | `tools/pkgpar_swarm/pilot.sh` `cascade()` | A World transition (`pkg-cascade`) run by the lead's session or the orchestrator, recorded like any act. Or keep it in the external harness | World + this programme |
| W8 | A request can add packages | **New.** Chess requests 1–2 each add one. A package scope (W2) must allow creating a new package directory, and the lead must be able to grant it | `requests/r<k>.new` | W2's scope plus a create-package grant for the lead | World |

**The attach point already exists.** `w-external-harness-long-horizon` (World row 290, D-WORLD-144,
ruled 2026-12-06 for the PLE pilot) establishes that an external AILANG harness attaches to an
episode with the session token as `Authorization: Bearer` on `/mcp/` (its F1). A swarm orchestrator
would attach the same way. Its long-session preset (M1) and long-lane work (G1–G4) are shared
needs. The swarm adds one thing that design does not cover: many concurrent sessions, which is
W1 and W2.

**Filed in World's queue (2026-12-06, `ailang-world` `1216b036`):** row 291
`w-package-scoped-grants` (W2, W8; NEXT, design first), row 292 `w-launched-agent-env-allowlist`
(W6; NEXT), and row 293 `w-pkg-swarm-preset` (W3, W5, W7; PARKED until an AILANG release
carries checkpoints and this pilot reports that swarms pay). W1 stays with row 196.

**Order that unblocks a first World arm:** W3 (release, pin, verbs) → W5 (preset env) → W2 or
arm E → W1 ruling. W6–W8 can follow. Until W1, a World arm can run with a human approving each
mint, which is acceptable for one measured run and not for a fleet.

**What maps cleanly:**
- each tier becomes a grant set;
- a class-C approval becomes `Human.Approve`, or a lead approval once W1 exists;
- the escalation rules become World policy.

**Measurement caveat:** working only through World's tools changes agent behaviour. A World arm is
compared only against arms that also run in World, never against this pilot's results.

**Bridging step:** this harness's per-agent profile moves from hand-written `sandbox-exec` to
`sandbox-runtime`, the component World uses, once the pilot has run. The confinement probe is then
re-run.

## Threats to validity

- **Small N.** 6 tasks × 3 reps gives 18 pairs per comparison. A verdict needs discordant pairs, and
  "inconclusive" is a legitimate result.
- **Task selection.** Tasks seeded from changes that split cleanly favour swarms. Mitigation: include
  at least one task where one package is the bottleneck, and report per task.
- **Lead does the work.** Measured (lead tokens, refused writes), not assumed.
- **Quota.** The Ollama Cloud weekly limit can end runs mid-campaign. Those runs are re-run, not
  counted, so arms aren't biased by which one hit the limit. The campaign is scheduled after a reset,
  and the pilot measures how much quota a run actually uses.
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
| A4 Explicit Authority | +1 | An OS sandbox per agent bounds each one to its package (proven per executor before use); the lead decides but does not write |
| A5–A6, A8, A12 | 0 | No change |
| A7 Machines First | +1 | Tests whether package boundaries make AILANG cheaper for agents to work in |
| A9 Cost Visibility | +1 | Tokens by tier and role, priced on one card |
| A10 Composability | +1 | Exercises checkpoints, leases, `pkg docs` and `pkg commit` together |
| A11 Structured Failure | 0 | — |

**Net +5**, no hard violations.

## Quorum

Trigger 1 fires (D1–D3 are human decisions) and trigger 3 fires (cost semantics and banked receipts).

Seats: `gemini-4-carbon`, `codex:gpt-6.2-astra` (reserve, seated because the Ollama Cloud seats were
unreachable on their weekly limit, V13). `claude-fable-5-2` sat out as the author's vendor.
Artifacts are in `.ailang/state/mission-quorum/`.

- **Round 1 (16:39Z, $0.03): blocked.** Astra: the lead's confinement rested on the lease hook,
  untested, and the hook can't see shell writes. Gemini: CLI and source claims had no rows, the
  rollback mechanism and limits were missing. *Accepted:* lead in a read-only sandboxed copy with
  harness-applied decisions; rows V7–V12 and V14; rollback specified; D5 limits set.
- **Round 2 ($0.04): blocked.** Both reviewers, independently: the **workers** were not confined
  either. Gemini also flagged the unproven fallback ban, the `eval-paired` input format and a stale
  quorum note. *Accepted:* OS sandbox for every agent with harness-run commits; the probe extended to
  every executor and role; lane pinning with a receipt audit (TST-SWARMX-08, V15); the `eval-paired`
  adapter (V16).
- **No third round.** The remaining objection, whether each executor is actually confined, can only
  be closed by running the probe. The doc is recast to gate P0 on it, and goes to Mark with that gap
  labelled.

## Verification Log

All on 2026-12-05.

| # | Claim | How verified | Result |
|---|-------|--------------|--------|
| V1 | Sprint 3 mechanism: no interference, red checkpoints refused | `tools/pkgpar_shared_checkout.sh 180` | V38 of m-pkg-parallel-agents: 0 hard failures in 10,287 B/C commands; 723/723 red refused |
| V2 | The AWX paper does not test code partitioning | Full HTML read (arxiv.org/html/2611.37962v1) by a fetch agent, quotes checked | Per-item voting and escalation on MMLU/GSM8K/HumanEval/LiveCodeBench etc.; no repository tasks, modules or merges. "Gate quality, not spend, is the lever" |
| V3 | maintenance-bench has strict usage receipts and a stage ledger | `sunholo/maintenance_bench` README (ailang-packages, branch `design/maintenance-lifecycle-eval`) | "Strict usage receipts preserve cache/reasoning/money provenance, failed attempts, retries, parent/leaf identity"; "A finite stage ledger…" |
| V4 | Its taskpacks are single-package; the executor adapter is missing | `research/real-world-maintenance/taskpacks/v1/README.md` and `resource-ownership/protocol.json` at a4163559a | Two families (resource-ownership, text-fidelity), three successive requests each, native references, oracles, mutation controls. "Next: an existing-executor stage adapter must prove worker/oracle isolation…" |
| V5 | Tier lanes exist in the model registry | `grep` of `internal/modelreg/models.yml` | `claude-haiku-5-5`, `claude-opus-5-5`, `gpt6-luna`, `gpt6-1-sol`, `agy-gemini-4-hydrogen`, `pi-cloud-kimi-k3`, `pi-cloud-deepseek-v4-1-flash`, `pi-cloud-glm-5-3-flash` all present |
| V7 | `ailang eval-paired` exists and emits JSON | `ailang eval-paired --help`; `cmd/ailang/eval_paired.go:30` | `--json` (default), `--pretty`, `--require-wire-parity`; usage `eval-paired [flags] <on-arm-dir> <off-arm-dir>` |
| V8 | The refresh dry run reports the class as text only | `cmd/ailang/pkg_commands.go:465` (the `--dry-run` flag) and `pkg_checkpoint_refresh.go` | Text lines (`<dep> <old> → <new> class <X>` plus the signature diff); no `--json`. P0 adds it |
| V9 | maintenance-bench usage receipts are implemented, not only described | `packages/maintenance-bench/usage_types.ail` at a4163559a | `UsageReceipt = { id, identity: UsageIdentity{…attemptId, provider, model, harness…}, tokens: TokenCounters{input, cacheRead, cacheWrite, output, reasoning…}, cost: CostEvidence, role, parentId, childrenComplete, purpose, failed }`; `usage_aggregate.ail` and `usage_normalize.ail` compute totals |
| V10 | The lease hook covers only Claude Code's edit tools | `docs/internal/hooks/pkg-lease-guard.sh:36` | `"matcher": "Edit|Write|MultiEdit|NotebookEdit"`. Bash writes and non-Claude executors are not seen: lead confinement must come from an OS sandbox |
| V11 | A checkpoint directory holds the whole package source | Listing of a core checkpoint from the V38 run | `ailang.toml`, `ailang.lock`, `calc.ail`, `.ailang/`, `CHECKPOINT.json`. The live dir additionally held a file created after that checkpoint (`NOTES.ail`), which a rollback must delete |
| V12 | `AILANG_AGENT_ID` names the lease holder | `internal/config/job.go:11` (`EnvAgentID`); `internal/pkg/lease.go:130` | Registered env var; claim/release default to it |
| V13 | Ollama Cloud has a weekly limit, exhausted today | This doc's own quorum run, 2026-12-05 16:39Z | `oc-glm-5-3` and `oc-kimi-k3`: `429 … you have reached your weekly usage limit` |
| V14 | Codex can run a turn with no write access | `codex exec --help` (codex-cli 0.173.0) | `-s, --sandbox <SANDBOX_MODE>`, values `read-only`, `workspace-write`, `danger-full-access`. Claude Code 2.1.337's equivalent not verified here; TST-SWARMX-03 decides |
| V15 | How to stop the flat-rate → metered fallback | Partly measured. Role chains fall back (fleet docs); a **direct** pi invocation (`--provider ollama --model deepseek-v4.1-flash:cloud`) on a spent quota exited rc=1 with the Ollama 429 and made no other call (2026-12-06) | Direct invocation ends on the refusal. Still PENDING for the other lanes (TST-SWARMX-08); the receipt audit catches any leak regardless |
| V17 | An outer `sandbox-exec` profile confines each executor's native tools and shell | `tools/pkgpar_confinement_probe.sh agent <exe> <model>`, 2026-12-06; mutation control | Claude Code, Codex and agy CONFINED; pi PENDING (table above) |
| V18 | The ailang package workflow works with write access narrowed to the package's own store entries | `tools/pkgpar_confinement_probe.sh ailang` | All seven own-package commands succeed; the sibling's claim and checkpoint fail with `operation not permitted` on `leases/sb/base.json.lock` and `sb/base/.tmp-…`; an unsandboxed control claims the sibling fine |
| V19 | A sandboxed process cannot start an unsandboxed launchd job | Same run; control: an unsandboxed `launchctl submit` wrote its file | Inside the sandbox `launchctl submit` exits 1 and no job exists |
| V16 | `eval-paired` input | `cmd/ailang/eval_paired.go` and `internal/eval_analysis/paired.go` | Arms are banked `RunMetrics` rows loaded by `eval_analysis.LoadArmForPairing`; a row passes iff `RunMetrics.Passed()`. maintenance-bench output needs an adapter |
| V6 | No orchestrator assigns package agents today | M-PKG-PARALLEL-AGENTS Future Work ("Coordinator integration … once Phase 3 … landed"); the coordinator creates a worktree per task (`internal/coordinator/worktree.go`) | Confirmed: nothing to reuse beyond the per-package commands |

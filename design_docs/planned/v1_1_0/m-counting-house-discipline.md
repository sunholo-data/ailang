# M-COUNTING-HOUSE-DISCIPLINE: one ledger of intents, tiers, write intents and harm costs for the fleet

**Status**: Planned. Drafted attended 2026-11-30, at Mark's request: "lets do everything and put it in a design doc aside 3".
**Target**: v1.1.0. Six workstreams, each shippable alone; see Implementation Plan.
**Priority**: P1
**Estimated**: about 4 weeks in total, as W1 ≈ 8d, W2 ≈ 4d, W4 ≈ 3d, W5 ≈ 3d, W6 ≈ 3d, W7 ≈ 1d. Doubled from the first guess, because each one unifies machinery that already exists.
**Dependencies**:
- M-AILANG-LANE-EXECUTOR-SHADOW M7: its weekly report is W2/W5's first evidence feed.
- [m-coordinator-auto-approval-policy](../m-coordinator-auto-approval-policy.md) (**planned, not built**): its `decide` function is W1's approval organ. Until it lands, W1 Phase 1 calls the one approval-authority `decide` that exists today (`internal/dashboard_transforms/approval_authority.ail:114`, V25).
- **Shadow v2** (model-override shadow on any agent): **no owning doc yet**; W5's live-evidence path depends on it. See W5 and the open item in Design Freeze.
- [m-mission-runtime-contract](../m-mission-runtime-contract.md): D1 sets "binary owns transitions … models own reasoning".

**Source**: Steve Yegge, *The Counting House* (yegge.ai, 2026-10-27). Read in full on 2026-11-30.

**Quorum**: triggers 1, 2 and 3 fire.
- Trigger 1: design-freeze items, D1–D7 below.
- Trigger 2: the doc overrides shared machinery. Six registry flags are replaced by one tier.
- Trigger 3: it adds banked schema (the intent row, the harm class, the write-intent log).

So run `ailang design-quorum` before sprint planning, with `--max-cost-usd 0.30` because the doc is long.

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Every outward effect passes a mechanical orchestrator whose decisions are pure AILANG functions over gathered facts (D-TRIAGE-8). The model proposes, and the deterministic layer decides. |
| A2: Replayability | +1 | Write intents, decisions and read-backs go to an append-only log keyed by task ID. The fleet's history can be replayed from it. |
| A3: Effect Legibility | +1 | Effects stop being things an agent *did* in a shell and become typed records of what it *asked for*. |
| A4: Explicit Authority | +1 | Coordinator and wrapper effects need an approved write intent; the agent child holds no write credential (D3), so the intent path is the only way a write reaches GitHub. Authority moves to the intent row's tier, which is read in one place. |
| A5: Bounded Verification | +1 | The tier policy and eligibility checks are small, total AILANG functions that can be proved; that is the precedent of Daneel's proven `rungBind`. |
| A6: Safe Concurrency | 0 | No concurrency model change. Idempotency keys make the existing at-least-once delivery effectively-once for more effects. |
| A7: Machines First | +1 | The intent row is the whole of what a dispatched agent may know and do. It is machine-read, not prose in a skill. |
| A8: Minimal Syntax | 0 | No language syntax. |
| A9: Cost Visibility | +1 | Harm-weighted cost goes alongside cost-per-success (W4). A cheap model that makes expensive mistakes stops looking cheap. |
| A10: Composability | +1 | Replaces six overlapping registry flags and three ladders with one tier and one ladder. |
| A11: Structured Failure | +1 | Every refusal, decline and escalation carries a reason code from one closed set (W1/W6). |
| A12: System Boundary | +1 | The coordinator's and wrapper's crossings into GitHub, the message plane and Discord all go through the orchestrator; the agent child has no write path to route (D3). |

**Net Score: +10.** Proceed. No −1 on A1, A3, A4 or A7.

## Problem Statement

Yegge describes two buildings.

- **Wheelhouse**, his software factory: long-lived named agents with inboxes, memories and credentials, held in line by doctrine, human gates and 14 mechanical fences.
- **Counting House**, for work with high volume but low variety: stateless one-shot clerks with no credentials. They earn autonomy **per intent** through evals recorded in a **policy table**. They never write to a system of record; they file **write intents** that a mechanical **Orchestrator** validates, de-duplicates, approves and executes.

We run the first building. In the second, we already have most of the parts, but each was **built separately, after an incident, and none of them shares a vocabulary with the others**.

**Current state, verified in code on 2026-11-30 (Verification Log rows V1–V14):**

| Counting House organ | What we have | Where | Built after |
|---|---|---|---|
| Idempotency | Finalisation ledger: 13 named effects, claim → apply → resolve | `finalization_ledger.go:63-75` | M-COMPLETION-PATH-PARITY |
| Idempotency | Exact-fingerprint dedup, bounded window, never suppressing a failure | `task_dedup.go` | Daneel's retry of a failed push came back "deduplicated" (2026-09-12) |
| Idempotency | Compare-and-set on task status | `task_status_cas.go` | A replayed finalisation reverted a human approval |
| Idempotency | Handoff identity, first write wins | m-task-status-truth D3 | A "fired" boolean could not give exactly-once |
| Eligibility (live re-check) | Landed-card sweep: cards whose PR already merged | `daemon_landed_cards.go`, `ailang coordinator prs --landed` | Cards pending for work already merged |
| Eligibility | PR verdict table, checked against *declared* artifact patterns before merge | `pr_reconcile.go` | 22 abandoned PRs |
| Read-back | Push HEAD, verify the remote ref | `fff2b7cee` | PR failures being swallowed |
| Approval | Human card; `auto_approve_handoffs`/`_to`; `auto_merge`; `auto_merge_code`; `skip_approval`; `work_tier` | `agent_registry.go:104-150` | Each in its own sprint |
| Autonomy per intent | Change classes A/B/C rewrite four of those flags for package messages | `autonomy_router.go:22` | M-PKG-CASCADE-DETERMINISTIC-FIRST |
| Shadow tier | `ShadowOf` child task; push disabled; weekly report | `coordinator_cloud_shadow.go:34`, `shadow_weekly.go` | M-AILANG-LANE-EXECUTOR-SHADOW |
| Exception queue | `reason_code` and `needs_reconciliation`/`outcome_unknown` on **mission work items only** | `mission_work_item_finish.go:29-96` | M-MISSION-RUNTIME-CONTRACT first slice |
| Shadow → act promotion | Backstop sweep in `report` mode "until the count is understood" | `backstop_sweep.go:37` | Unread `pkg:` reports |

**What is missing (each gap has a negative-existence row):**

1. **No write-intent type** (V10). Agents perform outward effects directly. They hold the push credential: `coordinator_cloud_task.go:363-369` records task-389b7a51, where "the agent pushed the branch itself", so no PR was opened and the design doc sat unannounced. The organs above run **after the fact**, as sweeps and reconcilers, not **at intake**. The 16-day approval lockout ([HANDOVER-message-plane-approvals-2026-09-23](../HANDOVER-message-plane-approvals-2026-09-23.md)) is what a missing eligibility gate looks like at the approval step.
2. **No common autonomy ladder.** Three ladders exist, with three vocabularies:
   - the coordinator's six flags plus `work_tier`;
   - the pkg change classes and m-pkg-quality-ladder;
   - Daneel's rungs 0–3 (axiom D1, "earned, not claimed … down is a normal move").

   Only Daneel demotes. Daneel's own roadmap says nine capabilities are "held at rung 3 … the record does not support rung 3".
3. **No harm dimension** (V11). `error_category` (`metrics.go:232-320`) records *why* a run failed, never *what the failure cost*. A wasted retry, a run billed to the wrong project and a red `dev` all score as one failure.
4. **Models are pinned by hand, not promoted on evidence.** `model_resolution.go:12`: 33 of 34 cloud agents carry an explicit `model:` pin. [m-mission-elo-routing](../m-mission-elo-routing.md) D6 specifies per-stratum down-tier probes, but its status is "nothing below is approved to route".
5. **No single reason-code set and no compensation** (V12, V13). Reason codes exist on mission work items only. Saga compensation exists nowhere.

**Impact.** Every incident in the first table cost a day or more to find, and was then fixed in one organ without the others learning from it. That is CLAUDE.md principle 3 (systemic fixes) failing slowly. The cost lever Yegge names ("switching models is the whole point … it's the cost lever") is closed to us while model choice is a hand pin, and that is the lever the local-vs-frontier thesis and the zero-cost-intelligence aim both need.

## Goals

**Primary Goal:** one intent table, one autonomy ladder and one write-intent path for the fleet. Outward effects are proposed by agents and carried out by a mechanical orchestrator. Autonomy and model choice per intent are proposed from outcome evidence, granted by Mark, and lost automatically.

**Success Metrics:**
- **W1.** Zero outward effects (push, PR create, merge, approval card, handoff, message send) carried out by the coordinator or job wrapper outside the write-intent path (TST-CHD-01/02). The agent child cannot push to its task repo but can still fetch it (TST-CHD-03). Every refusal carries a reason code from the closed set.
- **W2.** The six flags are replaced by one `tier` per (agent, intent), with the old flags derived for one release and then deleted. At least one automatic demotion is observed in the dev plane within 30 days, or a recorded reason none was due.
- **W4.** The weekly shadow report and `eval-summary` show harm-weighted cost per verified success next to the existing cost-per-success KPI.
- **W5.** Within the 4 weeks: at least one evidence-backed promotion proposal filed for a cheaper model. Within 8 weeks: at least one intent served by a cheaper model than its current pin, promoted on an approved proposal. At the measured volume (V19) a tier step needs ≥ 2 weeks of live evidence per intent, so the 4-week target is a proposal, not a promotion.
- **W6.** Every dispatched prompt carries the versioned shift-facts header. Hitting a cap ends a run as `escalated` with notes, never as a silent truncation.

## High-Impact Decisions

| # | Decision | Default (recommended) | Why High Impact | Chosen By | Deadline | Change Cost |
|---|----------|----------------------|-----------------|-----------|----------|-------------|
| D1 | **Who promotes.** Yegge has every stakeholder org sign off. Daneel's roadmap says "rung promotions are the human's act". The auto-approval policy says "Mark promotes". | **RULED (Mark, 2026-11-30): every promotion is Mark's decision.** The evidence rule does not promote. It files a **promotion proposal** (one card on the `user` approvals surface, with the evidence attached) and the row moves only when Mark approves. **Demotion stays automatic**: it is the safe direction, and waiting on a human to demote is how a bad row keeps acting. Consistent with Daneel ("rung promotions are the human's act") and the auto-approval policy ("Mark promotes"). | Decides who holds the autonomy lever | human | design | high |
| D2 | **Saga engine.** Temporal, or the existing finalisation ledger extended. | **RULED (Mark, 2026-11-30): no Temporal.** Extend the finalisation ledger with a workflow definition per intent kind (steps, read-back, compensation). | Yegge warns "don't rebuild Temporal". The answer is to not build a general engine: keep each workflow short (every wait becomes a new task, W6), and default compensation to record-and-reconcile, which the ledger already does | human | design | high |
| D3 | **Do agents lose push credentials?** (m-git-guardrails-hookless-executors Option B) | **RE-RULED 2026-11-30 (Mark): the agent child gets a read-only credential.** The wrapper keeps the only write credential. Mechanism: the `AILANG_CHILD_GIT_CREDENTIALS` default flips from `repo` to `none`, the flip m-executor-env-hardening already planned "once nobody needs it" (V24); on a public repo the child still fetches anonymously. A new `read` mode puts a Contents-read-only token in the same URL-scoped credential file for the six agents on private repos that authenticate by token (V23). The alternative Mark raised, a separate non-admin identity for the child, was weighed and rejected **for this decision**: the default branches of `ailang-packages` (28 agents), `docparse`, `email-parse` and `sunholo-platform` have no branch protection and no ruleset (V23), so a non-admin write credential can push to them directly just as an admin one can. Read-only closes every repo; non-admin closes only `ailang`'s `dev` (and `daneel`'s `main`, whose ruleset the bot already cannot bypass). A non-admin identity is still the right fix for a different gap, the **wrapper** running as admin; see Future Work. *History:* the first ruling ("keep, detect and count") rested on a premise the author supplied, that `dev`'s protection means a stray agent push costs visibility, not a broken `dev`. Quorum round 1 caught that it was false (V22): the ruleset blocks only deletion and force-push; the required checks live in branch protection with `enforce_admins: false`; the fleet bot is a repo admin; the cloud `GITHUB_TOKEN` is provisioned from that bot's `gh auth token`; and the agent child receives that token, URL-scoped to its task's repo (V18). So an agent **can** push straight to `dev`, skipping the required checks. Not observed: the three recorded self-pushes went to the agents' own branches (V7, V21). Read-only costs close to nothing: a mid-run push gains the agent nothing, because no PR exists until the wrapper opens it after the agent exits, the child has no `gh` token to read CI anyway, and no agent prompt or skill tells a cloud agent to push (V24). The wrapper (V21) already handles an agent that committed without pushing. The guardrails doc's `git` shim was also rejected: it is software-only and can be bypassed. | Decides whether an agent can push past required checks, or straight to an unprotected default branch | human | design | high |
| D4 | **Harm-class costs.** The dollar or weight per class (W4). | **RULED (Mark, 2026-11-30), as proposed:** H0 = run cost; H1 = amount misspent; H2 = 4h of attended time (≈ the measured cost of a red `dev` or lost work); H3 = blocking (no automatic promotion past `propose` for any intent that can produce H3) | Changes every routing decision downstream | human | design | med |
| D5 | **Does a shadow know it is a shadow?** Yegge: "truth in the prompt… the prompt tells it so". Telling it may change its behaviour and contaminate the A/B. | **RULED (Mark, 2026-11-30): tell it**, with a guard against the A/B contamination Mark raised. (a) **Symmetric headers**: the primary is also told its run may be compared with another harness's, so the only asymmetric line is "your output will not land". (b) **Measure the shift**: shadows have run without the header since 2026-10-19, so pass-rate agreement before and after the header is a natural before/after on the same task stream (`eval-paired`-style discordant pairs). If the shadow's pass rate moves beyond the noise band, the line "will not land" is dropped from the shadow header and that is recorded. (c) The header version is banked on every comparison | Prompt-honesty principle vs measurement validity | human | design | low |
| D6 | **Where the intent table lives** | **A new AILANG module** at `internal/mission/policy/intents.ail` (the directory does not exist yet; m-one-role-table D1/D5, itself planned, names it), called from Go through the embed bridge that already exists: `internal/embed` `NewForModule` + `Call(module, "decide", facts)`, as `internal/riggate/policy.go:60-71` does today (V25). Go gathers facts, AILANG decides (D-TRIAGE-8) | Fixes the policy/shell split for every later workstream | agent | design | med |
| D7 | **Item 3 (human-adjudicated gold set and judge-vs-human agreement) is out.** | **Out, by Mark's ruling 2026-11-30.** See Non-Goals | Removes Yegge's main validation mechanism. W2/W5 must validate on outcomes instead | human | design | high |

### Design Freeze

- [x] D1: promotions are Mark's decision, filed as evidence-backed proposals; demotion automatic (Mark, 2026-11-30)
- [x] D2: no Temporal; extend the finalisation ledger (Mark, 2026-11-30)
- [x] D3: the agent child gets a read-only credential; the wrapper keeps the only write credential (Mark, re-ruled 2026-11-30 after quorum round 1 showed the first ruling's premise false, V22/V23)
- [x] D4: harm-class weights as proposed — H0 run cost, H1 amount misspent, H2 4h attended time, H3 blocking past `propose` (Mark, 2026-11-30)
- [x] D5: shadows are told, with symmetric headers and a before/after measurement (Mark, 2026-11-30)
- [x] D7: item 3 out (Mark, 2026-11-30)
- [ ] D8 (**open, raised by quorum round 2**): W5's live evidence needs shadow v2, which no doc owns (two of three reviewers blocked on this). Options: **(A, recommended)** split W5 into its own doc that also owns shadow v2, gated on the executor-shadow sprint finishing M7; this doc keeps W1, W2, W4, W6 and W7, and its 4-week target loses the W5 metric. (B) Bring shadow v2 into this doc, which grows it by an unestimated amount. (C) Keep W5 on backtest evidence only, for classification intents. Awaiting Mark

## Solution Design

### Overview

Map Yegge's Counting House onto the fleet **without** turning the fleet into one. Software work is high-variety; he says so himself, and that is Wheelhouse territory. The discipline applies at three places:

1. **at every outward effect**: W1, the write-intent path;
2. **on every (agent, intent) pair**: W2 tiers and W5 model promotion;
3. **in every report and prompt**: W4 harm costs, W6 shift facts, W7 the friction histogram.

The fleet's **high-volume, low-variety** work is the natural first ground, and much of it already exists as a counting house in all but name:
- pkg dependency bumps (deterministic-first, change classes);
- feedback triage;
- GitHub issue triage;
- `ai-decide` system-one decision sites;
- Daneel's mail classifier.

**Why this fits the experiment.** AILANG is an experiment in an AI designing the language it would like to build itself. This doc keeps that framing. The policy that governs the builders is itself an AILANG program (D6). Evidence comes from outcomes and AI-vs-AI agreement, not from human scoring (D7). Mark decides promotions on that evidence (D1) and stays the backstop.

### Vocabulary (the one thing every workstream shares)

| Term | Meaning here | Yegge's term |
|---|---|---|
| **Intent** | A kind of fleet work with its own SOP and harm profile, for example `pkg.bump.patch`, `feedback.triage`, `issue.triage`, `design.doc`, `sprint.exec`, `sprint.eval`, `docs.page`, `daneel.reply`. Finer than an inbox: two intents can share one. | intent |
| **Intent row** | One row per (intent, agent): model chain, tier, tool policy, caps, harm weights, evidence counters, owner lane. **All the agent may know.** | policy row |
| **Tier** | `off` · `shadow` · `propose` · `act` | off · shadow · assist · contain/transact |
| **Write intent** | A typed request for an outward effect, filed by an agent and carried out by the orchestrator | write intent |
| **Reason code** | A member of one closed set, carried by every refusal, decline, escalation and terminal non-success | reason code |
| **Harm class** | H0 wasted run · H1 spend harm · H2 shared-state harm · H3 external harm | confusion-matrix cost cell |

**Tier mapping:**

| Tier | Coordinator today | Daneel rung | Meaning |
|---|---|---|---|
| `off` | agent not registered for the intent, or quota PAUSE (m-quota-rationing-routing D-4) | n/a | A human or the next lane handles it |
| `shadow` | `ShadowOf` child task | n/a | Runs unseen, writes nothing, is graded |
| `propose` | approval card; `skip_approval=false` | 2 | Every write intent waits for a human or a policy decision |
| `act` | `auto_approve_*`, `auto_merge*`, `skip_approval` | 3 | Write intents within caps execute without a human |

Yegge's **assist** and **contain** collapse into `propose` and `act`. Our effects are not "reply to a customer"; every one is a write.

### W1: write intents and the mechanical orchestrator

**Components:**

1. **`WriteIntent`**: a typed record.
   - `kind`: one of `PushBranch | PushDirect | OpenPR | MergePR | ApprovalCard | Handoff | SendMessage | PostComment`.
   - `task_id` and `intent`.
   - `target`: repo/branch/PR number/inbox/thread.
   - `precondition`: the state the agent believed, e.g. `pr.state=OPEN, head=<sha>`.
   - `payload`, or a content hash for large payloads.
   - `idempotency_key`.

   The key is `sha256(task_id ‖ kind ‖ target ‖ payload_hash)`. That is Yegge's "case ID, booking ref, action type, amount" tuple; the pattern is reused from `HandoffMessageID`/`PutMessageIfAbsent`.
2. **Intake.** Schema check. A malformed intent goes back to the agent in the same run where possible, with reason `intent_malformed`.
3. **Eligibility.** Re-checks **live state**, not the agent's belief:
   - PR still open and head SHA unchanged;
   - branch exists and is ahead;
   - changed files ⊆ declared `artifact_patterns` (the `pr_reconcile.go` check, moved to intake);
   - the target inbox exists (`ailang messages inboxes`);
   - under the intent row's caps.

   **The landed-card sweep and the PR reconciler become this gate.** Run before the effect, not as a sweep afterwards. The sweeps stay as a safety net, in `report` mode.
4. **Idempotency.** The key is claimed in the finalisation ledger before execution. A replay finds it `done` and reports the stored outcome.
5. **Approval.** The `decide(facts, config) -> Approve | Hold(Clause, reason)` function of [m-coordinator-auto-approval-policy](../m-coordinator-auto-approval-policy.md), extended to take the intent row's **tier**:
   - `act` within caps → Approve;
   - `propose` → an approval card;
   - `shadow` → the intent is recorded and never executed.

   "Who said yes, under which rule" is banked on the record, as in Yegge's approval organ.
6. **Workflow catalog.** One definition per `kind`: ordered steps, a read-back after each write (generalising `fff2b7cee`'s remote-ref check), and a compensation per step. Example, `OpenPR` after `PushBranch`:
   - if PR creation fails, compensate by recording `outcome_unknown` against the pushed branch and filing the PR again on the next sweep;
   - never by deleting the branch, because that destroys evidence.

   **The default compensation is "record and reconcile", not "undo"** (m-mission-runtime-contract's `ambiguous-external-effect`). Undo is used only where the effect is cheap to reverse and the record survives.
7. **Exception queue.** Every non-success resolves to a reason code from one closed set, and the code chooses where it goes:
   - **hard no** (`ineligible_*`, `cap_exceeded`): back to the requester with the reason;
   - **maybe** (`out_of_policy_plausible`): to the `user` approvals surface;
   - **system** (`effect_failed_after_retries`, `outcome_unknown`): to ops (Discord), and to the W7 histogram.

   This generalises the mission work-item `reason_code` column to coordinator tasks. The set is one AILANG ADT, so the exhaustiveness check catches a new code that nobody routes.

**Phases:**
- Phase 1: the intent record, log and key, for the coordinator's **own** effects (approval card, handoff, completion message); these already go through the ledger.
- Phase 2: `OpenPR` and `MergePR` through intake, eligibility and read-back.
- Phase 3 (D3): the wrapper's own push becomes a `PushBranch`/`PushDirect` intent, the only write path. The child's credential becomes read-only: the default `AILANG_CHILD_GIT_CREDENTIALS` flips to `none`, and a new `read` mode serves the six private-repo token agents (V23). An unknown mode stays an error. If the read-only token is not configured, `read` refuses the dispatch with `ineligible_child_credential`. It does not fall back to the write token.
- Phase 4: `SendMessage`/`PostComment` from agents.

### W2: one autonomy ladder, earned and lost per intent

- **The tier is set per (agent, intent, write-intent kind), with an optional target**, not as one scalar per agent. A single scalar cannot reproduce today's flags (quorum round 1: an agent may auto-approve one handoff edge and not others). Measured against the live `config.cloud.yaml` (V20): 49 agents carry only **6 distinct flag combinations**, no agent sets more than one flag, and `auto_merge_code` and `work_tier` are set on none. Each combination maps losslessly:

| Live combination | Agents | Derived rows (kinds not listed are `propose`) |
|---|---:|---|
| none set | 28 | every kind `propose` |
| `auto_approve_handoffs: true` | 12 (`pkg-*`) | `Handoff` → `act`, all targets |
| `auto_merge: true` | 3 (design-doc-creator, -daneel, daneel-executor) | `MergePR` → `act` |
| `skip_approval: true` | 3 (sprint-evaluator, daneel-writer, website-builder) | every kind → `act` |
| `auto_approve_handoff_to: [sprint-evaluator]` | 2 (sprint-executor, -agy) | `Handoff` to `sprint-evaluator` → `act` |
| `auto_approve_handoff_to: [pkg-sunholo-test-pkg-consumer]` | 1 | `Handoff` to that target → `act` |

  `auto_merge_code` maps to `MergePR` restricted to code paths → `act`; it has no users today, which is recorded rather than used as a reason to delete it. The 23 `pkg-*` agents derived from the registry index inherit the `pkg-*` row shape. The flags are **derived** from the rows for one release through a shim (TST-CHD-05 asserts per-agent equality over the live file), and deleted the release after. `work_tier` (tool permission) is a different axis and stays.
- `AdjustAutonomyForChangeClass` (`autonomy_router.go:22`) becomes the first intent split: `pkg.bump.{A,B,C}` are three intents with their own rows. The function becomes a lookup. **Multi-intent agents are not compared against one static flag set:** the equivalence test compares each (agent, class) row against what the router returns today for a message of that class, so it is neither vacuous nor unsatisfiable.
- **Promotion (D1, Mark decides).** One tier at a time, never skipped (Daneel D1). When the evidence rule is met, the policy files a **promotion proposal** with the evidence attached; the row moves only on Mark's approval. A rejected proposal is recorded with its reason, and the rule does not re-propose until new evidence arrives. The rule:
  - **shadow → propose:** ≥ N shadow runs (default 10) in which the shadow's artifact passes the same mechanical acceptance as the primary (build, test, `ailang check`, CI on the branch) in ≥ the primary's pass rate, and no H2/H3 outcome.
  - **propose → act:** ≥ N decided proposals (default 10) with ≥ 90% approved unchanged, and no H2/H3 outcome in the window.

  The criteria are written **before** the evidence exists (Daneel E2), as AILANG constants in the policy module. They decide when a proposal is *filed*, not whether it is granted.
- **Demotion.** Automatic, one tier, on:
  - any H2/H3 outcome attributed to the intent, e.g. a revert of its merge, red `dev` bisected to its commit, or a message recalled;
  - k consecutive `outcome_unknown` results (default 3);
  - the quota PAUSE (m-quota-rationing-routing D-4), which drops to `off` for the duration.

  This follows m-coordinator-auto-approval-policy's P8 pattern: tripped mechanically, re-armed by evidence and never by elapsed time.
- **Unify with Daneel.** The policy module exports the ladder and the rung mapping above. Daneel's `daneel rung` and `daneel evidence` read and write the same row shape. Daneel is a separate repo: this doc defines the shape, and Daneel adopts it in its own design doc on the `daneel-design` inbox. **Daneel is not modified here.**

### W4: cost-weighted outcomes

- New field `harm_class` (`H0..H3`), additive beside `error_category`, on the same pattern as [m-eval-failure-attribution](../m-eval-failure-attribution.md). Historical rows are annotated and never re-banked.
- **Class assignment is mechanical, from observable outcomes**, not judgement:

| Class | Observable | Examples from our history |
|---|---|---|
| H0 wasted run | non-success, no external effect | failed task, retried |
| H1 spend harm | spend outside the row's lane, project or cap | Gemini evals billed to prod instead of the row's project (fixed `223149fc1`); metered spend where flat-rate was available |
| H2 shared-state harm | revert of the intent's merge; red `dev` bisected to it; approval acted on stale state | #1274 and #1318 turned `dev` red via direct pushes (`.claude/rules/dev-workflow.md`) |
| H3 external harm | an effect that left the org and was wrong: message, public comment, mail to a tenant | none recorded. That is why D4 makes it blocking rather than weighted |

- **Report.** Harm-weighted cost per verified success = (run cost + Σ class weight × count) / verified successes. It extends m-cost-per-success-kpi (D-26/D-44) and does not replace it.
- **The literal confusion matrix**, for the intents that are classifications: feedback triage, issue triage, `ClassifyFailure`, Daneel's label set. Truth comes from the eventual outcome, e.g. the issue later closed as X. Each intent states whether it is **precision-first** (anything that merges or sends) or **recall-first** (security, abuse, escalation), and the promotion rule reads the matching metric.

### W5: per-intent model promotion as the cost lever

- The intent row's model chain is ordered **cheapest first**: deterministic → local → flat-rate subscription → metered frontier, matching m-pkg-cascade-deterministic-first.
- **ELO for routing, not Yegge's human-baseline evals** (Mark, 2026-11-30). Yegge scores models against a human gold set. We have no human labels (D7) and nowhere near his volume per intent: he assumes 200–1000 graded cases per intent. Measured 2026-11-30 (V19): in the last 7 days, `dev` took 318 commits and 53 merged PRs, but the prod coordinator dispatched only 40 tasks (172 over 28 days, about 43 a week, across about 8 intents), and only about 10 a week are shadow-eligible (`ailang_only` agents). Most commits come from attended sessions and the local mission loops, which the coordinator never sees. A pairwise rating fit (`eval-elo`) uses sparse, unbalanced data better: not every model runs every task, difficulty is fitted separately from model strength, and an anchored scale survives baseline shifts that move raw pass rates. **The incumbent model is the anchor, and it plays the role of Yegge's human baseline:** a candidate is placed alone against it (anchored placement, never re-rating the comparators).
- **Two questions, two instruments:**
  - *Which model next?* **ELO**, per (intent, model): it orders the chain and picks the next candidate to shadow. This is [m-mission-elo-routing](../m-mission-elo-routing.md) D6, the per-stratum down-tier probe, with **stratum = intent**.
  - *Good enough to move up a tier?* **Absolute bar plus harm gate** (W2's rule and W4's classes), because ELO answers neither. It is relative (the best of three weak models is still weak), and it counts wins, not what the losses cost (a model that wins 9 of 10 and turns `dev` red on the tenth rates well). The promotion proposal Mark approves carries all three: the ELO placement, the outcome pass rate, and the harm record.
- **Backtesting on banked history.** Live volume per intent is low (28 days, V19: design-doc-creator ≈ 10/week, sprint-planner ≈ 8, ailang-core-triage ≈ 6, pkg-sunholo-ailang-parse ≈ 5). For **classification intents** (triage, `ClassifyFailure`, Daneel's labels), whose inputs are banked and whose eventual outcomes are observable later, a candidate is first run **offline on the banked history**. These runs count as shadow evidence and are marked `backtest` on the record, so a proposal shows how much of its evidence is live. For **artifact intents** (design, plan, execute) there is no backtest: the inputs are repo states that cannot be replayed cheaply, so they wait on live shadows.
- **Shadow eligibility must widen.** Executor shadow v1 is `ailang_only` agents only (`shadow_config.go:73`), about 10 tasks a week. W5 depends on a shadow v2 that admits a **model-override** shadow on any agent (same harness, other model), which measures the model and not the harness. This is a dependency, not part of this doc.
- **Mission-loop stages are intents too.** The local mission loops (design → plan → execute → evaluate) produce most of the fleet's commits and never pass through the coordinator. Their work items already carry `reason_code` (m-mission-runtime-contract), so each stage becomes an intent row (`mission.<name>.<stage>`) and banks into the same evidence. Without this, per-intent ELO runs on about 43 tasks a week spread over about 8 intents.
- Evidence sources: executor shadow (M-AILANG-LANE-EXECUTOR-SHADOW: `ShadowOf` with a `model:` override, which D3 of that doc already allows); `eval-elo` per (intent, model); W4's harm-weighted cost.

  A candidate model enters an intent at `shadow` and climbs the W2 ladder under its own row. **It never inherits the incumbent's tier.**
- **First intents**, chosen for high volume, low variety and an H0/H1-only harm profile:
  1. `pkg.bump.A`
  2. `feedback.triage`
  3. `issue.triage`
  4. the `ai-decide` system-one sites
  5. `daneel.classify`, through Daneel's own adoption

  `sprint.exec` and `design.doc` stay hand-pinned until W4 data exists. They are Wheelhouse work.
- The hand pin stays, as an explicit `pin:` with a required `reason:`. A pin with no reason is a lint failure.

### W6: shift facts and a clean end to every run ("clerk welfare")

Yegge's clerk-welfare principles, mapped to lessons this repo has already paid for. Each principle becomes a mechanical rule, not a tone:

| Principle | Rule | Lesson it encodes |
|---|---|---|
| Wake with purpose / truth in the prompt | Every dispatched prompt begins with a **versioned shift-facts header** generated from the intent row: intent, tier ("you are a proposer; nothing you push lands without …"), what is graded and by whom, shadow status (D5), caps. Versioned and reviewed like code; the header version is banked on the run | Teaching goes in the system role; `ailang fmt` told eval models their correct code was wrong for two weeks |
| A clean end to every shift | On `finish_reason=length`, `step_exhausted`, `cost_killed` or token cap, the task ends `escalated` with reason `cap_reached`, **not** `failed`. Handoff notes come from a **resumed final turn** (default 4k tokens) only on harnesses that can resume a finished session: claude can (`--resume`, `internal/executor/claude/claude.go:211-214`, V26). For codex, pi, opencode and motoko this is **PENDING** a one-day spike; until it lands, those runs end `escalated/cap_reached` without notes | Motoko: summary hides truncation; m-mission-iteration-reliability "every non-completed state exposes the next valid action" |
| No drudgery | Agents never poll. Waiting (CI, merge, deploy) is the orchestrator's, and **every wait is bounded**: a write intent with `await: ci_green` carries `await_until` (default 2h for CI, at most 24h for any kind, set per kind in the policy module), persisted on the intent's ledger record. It is resumed by the existing GitHub watcher (`ailang coordinator watcher-status`) when the condition holds, or by the backstop sweep at the deadline. On resume it dispatches a follow-up task; at the deadline it resolves `await_deadline_exceeded` and goes to the system exception queue. No wait has no deadline (TST-CHD-12) | Unbounded mission waits wedged the whole loop |
| Right to decline, dissent with a path | An agent may end with `DECLINED: <reason_code>` plus an optional proposed SOP or skill fix. Declines are not failures in W2's evidence; they feed W7 | m-fleet-role-artifact-contract: a directive that invited wrong work cost a slot |
| Never falsify the record | Turn logs, tool calls, write intents and decisions are append-only and joined by task ID | m-task-status-truth (status lied: age-kill, dropped `blocked`) |
| Structural blamelessness | Scores attach to (intent, model, tier), never to a named agent. A bad score moves the row, and nothing is written into a prompt as reproach | Yegge's "remonstrance, not reprimand" |

**Measured, not assumed.** Yegge's claim that "model anxiety burns more tokens" is his experience, not a measurement. Phase W6-3 is an `eval-paired` A/B of the shift-facts header vs the current prompt on one intent, reporting tokens per verified success and discordant pairs. Rule 3 of PROGRAM.md §2 applies.

### W7: the Bezos histogram

- **Weekly**, in the same post as the shadow report (`shadow_weekly.go`, Mondays): the top 10 reason codes across exception queue, declines and `error_category`, each with its **owner lane** from PROGRAM.md §4 (AILANG fix · motoko extension · core floor) and its harm-weighted cost.
- A code that stays in the top 10 for three weeks without a linked design doc or issue is itself flagged. This closes the loop that CLAUDE.md records as open ("real user feedback once sat unread for weeks").

### Files to Modify/Create

- `internal/mission/policy/intents.ail`: new. Intent rows, ladder, promotion and demotion rules, reason-code ADT; pure and proved where total. ~350 LOC
- `internal/coordinator/write_intent.go`: new. `WriteIntent` record, key derivation, intake. ~250 LOC
- `internal/coordinator/write_intent_workflows.go`: new. Workflow catalog per kind, with read-back and compensation. ~400 LOC
- `internal/coordinator/finalization_ledger.go`: claim write-intent keys alongside effects. ~60 LOC
- `internal/coordinator/agent_registry.go`: `intents:` rows; the six flags derived, then deleted. ~120 LOC
- `internal/coordinator/autonomy_router.go`: becomes a lookup into intent rows. −40 LOC
- `internal/coordinator/daemon_landed_cards.go`, `internal/coordinator/pr_reconcile.go`: logic moved into eligibility; sweeps stay in report mode. ~±150 LOC
- `cmd/ailang/coordinator_cloud_task.go`: the wrapper files `PushBranch`/`OpenPR` intents. ~120 LOC. `internal/config/executor.go` + `cmd/ailang/coordinator_cloud_executor.go` (`childGitCredential`): default `none`, new `read` mode. ~60 LOC
- `internal/eval_harness/metrics.go`: `harm_class` field and classifier. ~80 LOC
- `internal/coordinator/shadow_weekly.go`: harm-weighted column and W7 histogram. ~150 LOC
- `internal/executor/*`: shift-facts header injection; `escalated/cap_reached` on cap for every harness; the resumed notes turn for claude only, others after the spike (V26). ~200 LOC
- `docs/docs/guides/coordinator.md`: intent rows, tiers, reason codes. ~150 lines

## Examples

### Example 1: a pkg patch bump (W1 + W2 + W5)

**Before.** `AdjustAutonomyForChangeClass` sets `SkipApproval`, `AutoMerge` and `AutoApproveHandoffs` to true. The agent clones with a push token, pushes, and the wrapper opens a PR that auto-merges. A stale run and a fresh run for the same bump can both push.

**After.**
- The row `pkg.bump.A × pkg:sunholo/x` has tier `act`, chain `[deterministic, local:qwen…, flat-rate:…]`.
- The deterministic bump runs first. It needs no model, so there is no AI escalation.
- The wrapper files `PushBranch` then `OpenPR` then `MergePR`.
- Eligibility sees the bump already landed on `main`, so `MergePR` is refused with `ineligible_already_landed`. The second run's push is a no-op under its idempotency key.
- The exception queue routes the refusal back as **hard no**.
- The W7 histogram counts it.

### Example 2: a cheaper model earns `feedback.triage` (W5 + W2 + W4)

- `feedback.triage` runs on the incumbent pin at `act`. A local model is added to the row at `shadow`.
- It is backtested on the last 60 banked triages whose issues have since closed, then shadows live triages (≈ 6 a week, V19) for two weeks: about 12 live. Its classifications are scored against the **eventual outcome**: the issue was later closed as a duplicate, fixed, or won't-fix. No human scores them (D7). The proposal shows 60 backtest + 12 live.
- Its recall on `security` is 1.0 and its precision on `bug` is within 2 points of the incumbent, and it causes no H2/H3. So the policy files a promotion proposal with that evidence. Mark approves it, and the row moves to `propose`: its triage writes become approval cards.
- Ten cards later the rule files a second proposal, for `act`. Mark approves it, and the incumbent drops to second in the chain.
- If a later week records one H2, for example a triage that auto-closed a real bug that was then reopened, the row demotes it to `propose`.

## Success Criteria

- [ ] **W1.** All eight write-intent kinds are routed through intake, eligibility, idempotency and approval; replaying any intent executes nothing twice (TST-CHD-01, TST-CHD-02).
- [ ] **W1.** An agent child's `git push` is refused by GitHub, and its `git fetch` succeeds on a public and a private task repo (TST-CHD-03).
- [ ] **W1.** Every terminal non-success on a coordinator task has a reason code from the closed set, and the exhaustiveness test fails on an unrouted code (TST-CHD-04).
- [ ] **W2.** The six flags are derived from the tier with an equivalence test over the live config (TST-CHD-05), then deleted in the following release.
- [ ] **W2.** Promotion and demotion rules are proved total and broken once each (mutation test) (TST-CHD-06).
- [ ] **W4.** `harm_class` is banked on new rows. Classification has golden tests per class (TST-CHD-07). The weekly report shows the harm-weighted KPI.
- [ ] **W5.** One intent's cheaper model is proposed by the rule and approved by Mark on the dev plane, with the evidence attached (TST-CHD-08 is the dev-plane smoke).
- [ ] **W6.** The header version is banked on every run. A capped run ends `escalated` with notes (TST-CHD-09). An `eval-paired` A/B of the header is reported (TST-CHD-10).
- [ ] **W7.** The histogram appears in the weekly post (TST-CHD-11).

## Testing Strategy

| ID | Level | Given | When | Then |
|---|---|---|---|---|
| TST-CHD-01 | unit | a `WriteIntent` with key K already `done` in the ledger | it is replayed | no effect executes; the stored outcome is returned |
| TST-CHD-02 | unit | an `OpenPR` intent whose branch's PR already merged | eligibility runs | refused `ineligible_already_landed`, routed as hard no |
| TST-CHD-03 | integration | a cloud run on a public and on a private task repo, default credential mode | the agent child runs `git fetch` then `git push origin HEAD:refs/heads/x` | the fetch succeeds on both, the push is refused on both, the wrapper's own push still opens the PR; with `read` mode and no read-only token configured, dispatch is refused `ineligible_child_credential` |
| TST-CHD-04 | unit | the reason-code ADT | a new constructor is added without a route | `ailang check` exhaustiveness fails |
| TST-CHD-05 | unit | the live `config.cloud.yaml` (49 agents, 6 combinations) and the 23 index-derived `pkg-*` agents | flags are derived from the (agent, intent, kind[, target]) rows | each agent's derived flags equal its configured flags; for `pkg-*` agents, each (agent, change class) equals `AdjustAutonomyForChangeClass`'s output for that class |
| TST-CHD-06 | unit (AILANG) | the promotion and demotion functions | evidence just under and just over the threshold, and an H2 | no proposal, one proposal for exactly one tier up, one automatic demotion; never skips; never moves the row up without an approval |
| TST-CHD-07 | unit | banked rows fixtured per harm class | the classifier runs | each gets its class; H3 blocks promotion past `propose` |
| TST-CHD-08 | dev-plane smoke | a candidate model at `shadow` on one intent with N passing shadows | the policy runs | one promotion proposal is filed with the evidence; the row moves to `propose` only after approval |
| TST-CHD-09 | integration | a claude run and a pi run that hit their cap | the cap is reached | both end `escalated/cap_reached`; the claude run carries notes from a resumed turn; the pi run carries none until the V26 spike lands |
| TST-CHD-10 | eval | header on vs off, same intent and model | `ailang eval-paired` | tokens per success and discordant pairs reported, with a headroom warning honoured |
| TST-CHD-12 | unit | an intent with `await: ci_green` and `await_until` in the past, condition unmet | the sweep runs | resolved `await_deadline_exceeded`, routed to the system queue, no follow-up dispatched; an intent with no `await_until` is refused at intake |
| TST-CHD-11 | unit | a week of fixtured reason codes | the weekly post builds | the top 10 with owner lanes; codes stuck for 3 weeks are flagged |

## Deferred Decisions

- The exact reason-code set beyond the seeds (`intent_malformed`, `ineligible_*`, `cap_exceeded`, `out_of_policy_plausible`, `effect_failed_after_retries`, `outcome_unknown`, `cap_reached`, `declined_*`). The agent may extend it, as one ADT.
- N and k in the promotion and demotion rules. The agent proposes values; the values are frozen in the policy module before evidence is read.
- Initial intent taxonomy granularity beyond the eight named above. The agent may split; merging two intents needs Mark.
- Header wording. The agent drafts; the first version is reviewed like code in the PR.

## Non-Goals

- **Human-adjudicated gold sets and judge-vs-human agreement (Yegge's "Evals: Scoring Humans", item 3 of the 2026-11-30 discussion).** Out by Mark's ruling (D7). The experiment is that an AI designs a language it would like to build itself, so this design validates promotion on mechanically observable **outcomes** instead: CI, revert, merge, reopen, eventual classification, and on **AI-vs-AI agreement** (executor shadow, design-quorum). It does not score agents against human scorers. Mark decides promotions on the outcome evidence (D1); no human labels cases.
- **Turning the fleet into a Counting House.** Design, sprint execution and evaluation stay Wheelhouse work, at `propose` with hand pins until W4 data says otherwise.
- **Adopting Temporal**, or any general saga engine (D2, Mark 2026-11-30).
- **PII gateway.** We have no customer PII in the fleet. Secrets scoping is [m-fleet-secrets-scope-per-lane](../m-fleet-secrets-scope-per-lane.md).
- **Modifying Daneel.** Daneel adopts the row shape in its own repo.
- **Play time** (Yegge's last welfare principle). Interesting, and measurable later; not needed for the rules above.

## Timeline

- **Week 1:**
  - W1 Phase 1: intent record, key and log for coordinator-owned effects.
  - W2 shim: tier per row, flags derived.
- **Week 2:**
  - W1 Phase 2: PR intents through eligibility, read-back and reason codes.
  - W4: harm class and KPI.
- **Week 3:**
  - W1 Phase 3: wrapper push as an intent; read-only child credential.
  - W6: header and clean end.
  - W7: histogram.
- **Week 4:**
  - W5: first cheaper-model promotion on the dev plane.
  - W1 Phase 4: messages.
  - W6 A/B.
  - Docs.

**Total: about 3.5 weeks.** W2, W4, W6 and W7 do not depend on W1 and can run first.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| We rebuild Temporal badly (Yegge's explicit warning) | High | We don't build a general engine (D2): workflows stay short because every wait becomes a new task, and compensation defaults to record-and-reconcile, which the ledger already does |
| An eligibility gate at intake turns a transient GitHub error into a refusal | Med | Eligibility failures on a *read* are `outcome_unknown` (retry), never `ineligible_*` (hard no) |
| Promotion proposals pile up unread, like the approval queue did (the 16-day lockout, HANDOVER-message-plane-approvals-2026-09-23) | Med | Proposals are few (one per intent per tier) and go in the weekly post, not just the card queue. An unanswered proposal leaves the row where it is, which is the safe default |
| A shadow told it "will not land" behaves differently, contaminating the A/B | Med | D5: symmetric headers, a before/after on the existing shadow stream, and the line dropped if the shift exceeds noise |
| Outcome labels arrive late (an issue closes weeks later), so promotion is slow | Low | Accepted: slow promotion is the safe failure. Shadow evidence accrues meanwhile |
| An agent that needs a mid-run fetch on a private repo breaks when its credential goes | Med | `read` mode for the six private-repo token agents (V23), configured before the default flips; TST-CHD-03 covers fetch on a private repo. A missing read token refuses the dispatch loudly instead of falling back to the write token |
| An agent wastes turns retrying a refused push | Low | No cloud agent prompt or skill asks for a push (V24); the wrapper pushes after exit whatever the agent did (V21) |
| A second implementation of a concept (the seam bug class) | High | Each organ in the first table is **moved**, not copied; the old sweep keeps only report mode |

## Verification Log

| # | Claim | Evidence |
|---|---|---|
| V1 | Six autonomy flags plus `work_tier` live on `AgentConfig` | `internal/coordinator/agent_registry.go:104-150` read 2026-11-30 (`AutoApproveHandoffs:123`, `AutoApproveHandoffTo:131`, `WorkTier`, `AutoMergeCode`, `AutoMerge`, `SkipApproval`) |
| V2 | `work_tier` is tool permission (tier1/tier2), not autonomy | `internal/coordinator/work_tier.go:29-40` |
| V3 | Change classes rewrite three of the flags per package message | `internal/coordinator/autonomy_router.go:22-48` |
| V4 | The finalisation ledger names 13 effects, effectively-once by idempotent effects, not atomicity | `internal/coordinator/finalization_ledger.go:1-75` |
| V5 | Dedup is exact-fingerprint, windowed, and never suppresses a failure | `internal/coordinator/task_dedup.go` header (2026-09-12 Daneel incident) |
| V6 | Status writes are compare-and-set | `internal/coordinator/task_status_cas.go` |
| V7 | Agents hold push credentials and have pushed directly | `cmd/ailang/coordinator_cloud_task.go:363-369` (task-389b7a51); `coordinator_cloud_shadow.go:34` `disableShadowPush` exists for shadows only |
| V8 | 33 of 34 cloud agents are hand-pinned | `internal/coordinator/model_resolution.go:12` |
| V9 | `error_category` records cause, not cost | `internal/eval_harness/metrics.go:232-320` (the full list) |
| V10 | **No write-intent type exists** | `grep -rni "writeintent\|write_intent\|write intent" internal cmd std` → empty |
| V11 | **No harm-class field exists** | `grep -rni "harm_class\|HarmClass" internal cmd` → empty |
| V12 | **Reason codes exist on mission work items only** | `grep -rni "ReasonCode\|reason_code" internal/coordinator cmd/ailang` → only `mission_work_item_*.go` |
| V13 | **No saga or compensation machinery** | `grep -rni "compensat\|saga" internal/coordinator cmd/ailang` → one unrelated comment (`coordinator_approvals_json.go:47`) |
| V14 | Backstop sweep defaults to report mode pending measurement | `internal/coordinator/backstop_sweep.go:37` |
| V15 | Daneel: "earned, not claimed … down is a normal move"; capabilities held at rung 3 without the record | `~/dev/daneel/axioms.md:30`; `~/dev/daneel/roadmap.md:34-35` |
| V16 | Shadow D3 allows a `model:` override, and the weekly report is posted once per ISO week | `design_docs/planned/v0_55_0/m-ailang-lane-executor-shadow.md` D3; `internal/coordinator/shadow_weekly.go` header |
| V18 | The child's git credential is `repo` (read **and** write, URL-scoped) by default or `none`; there is no read-only mode; the parent wrapper keeps `GITHUB_TOKEN` and does the push | `internal/config/executor.go:21-41,102-109`; `cmd/ailang/coordinator_cloud_executor.go:418-448` (`childGitCredential`, `envTokenCredentialHelper`) |
| V19 | Fleet volume, last 7 days | `git log origin/dev --since='7 days ago'` = 318; `gh pr list --state merged` = 53 (47 bot, 6 Dependabot); `ailang coordinator list --remote gcp --limit 1000 --json` = 40 tasks / 7d, 172 / 28d (design-doc-creator 41, sprint-planner 33, ailang-core-triage 23, pkg-sunholo-ailang-parse 22, sprint-executor 15, sprint-evaluator 11); shadow eligibility = `ailang_only` only (`shadow_config.go:73`) |
| V20 | Live flag combinations | `config/config.cloud.yaml` in `ailang-multivac` (HEAD `83a882f`, 2026-11-25), parsed: 49 agents, 6 distinct combinations, none with two flags set; `auto_merge_code` and `work_tier` set on 0 agents. `ailang coordinator agents` additionally derives 23 `pkg-*` agents from the registry index |
| V21 | The wrapper copes with an agent that pushed its own branch | `cmd/ailang/coordinator_cloud_task.go:350-380`: `hasWork` compares against the clone point, not "anything left to push", so a PR is opened either way |
| V22 | What protects `dev` against a direct push | Ruleset `dev` (created 2025-10-22): `deletion`, `non_fast_forward` only, no bypass actors. Branch protection: required checks `test, lint, build, docs-gate, checks`, `enforce_admins: false`. `sunholo-voight-kampff` has `admin` on the repo. Cloud `GITHUB_TOKEN` is provisioned from `gh auth token` (`ailang-multivac/README.md:83`). Read 2026-11-30 |
| V23 | Task-repo inventory: which repos agents work in, their visibility, the bot's role, default-branch protection | `config.cloud.yaml` `workspace:` (49 agents): `ailang-packages` 28, `ailang` 11, `sunholo-websites` 2, `daneel` 2, one each for 11 others. Private repos using token auth: `daneel` (2), `docparse`, `email-parse`, `sunholo-platform`, `sunholo-data.github.io` = 6 agents; `daneel-memory` uses a read-only deploy key. The bot's role, read on 16 repos: `ADMIN` on 11, `WRITE` on 2, `MAINTAIN` on 1, `READ` on 1 (`daneel-memory`), not resolved on 1 (`MarkEdmondson1234/TwilightGame`). Default branches of `ailang-packages`, `docparse`, `email-parse`, `sunholo-platform`: no branch protection (404) and no rules. `daneel` `main`: ruleset `guard` (pull_request, required checks), `current_user_can_bypass: never`. `gh repo view` / `gh api .../rules/branches/...`, read 2026-11-30 |
| V24 | The child's write credential was always meant to go, and no agent is told to push | m-executor-env-hardening (implemented v0_50_0) §D2: the `repo` mode exists only because "a private-repo `git fetch` mid-run is the one behaviour the inventory could not rule out; once a probe task per lane shows nobody needs it, flip the default". `grep -i 'git push'` over `config.cloud.yaml` and `internal/coordinator/*.go` (non-test): no instruction to agents; over `.claude/skills/*/SKILL.md`: only `release-manager` and `post-release`, which are attended |
| V25 | The Go→AILANG policy bridge exists; the modules this doc builds on do not | `internal/embed/embed.go` (`Engine`); `internal/riggate/policy.go:54-83` loads a module with `ailembed.NewForModule` and calls `decide`; `internal/dashboard_transforms/approval_authority.ail:114` `export func decide(decider, trusted)`. `ls internal/mission/policy/`: no such directory. m-one-role-table and m-coordinator-auto-approval-policy are both under `design_docs/planned/`. Read 2026-11-30, after quorum round 2 |
| V26 | Which harnesses can resume a finished session for a notes turn | claude: `--resume <sessionId>` when `task.Iteration > 1` (`internal/executor/claude/claude.go:211-214`). codex, pi, opencode, motoko: not verified (**PENDING** spike). `finish_reason` is parsed in `internal/executor/{claude,codex}` and motoko's parser |
| V17 | The essay's content (tiers, orchestrator organs, welfare list) | Raw text read in full 2026-11-30 |

## Related Documents

**Build on (partial overlap; this doc links rather than repeats):**
- [m-coordinator-auto-approval-policy](../m-coordinator-auto-approval-policy.md): `decide`, the `Clause` ADT, P8 fail-closed trip, off→shadow→on rollout. **It becomes W1's approval organ; its `Clause` seeds the reason codes.**
- [m-triage-mission](../m-triage-mission.md): D-TRIAGE-7 (the agent attests, the coordinator acts), D-TRIAGE-8 (policy in AILANG), Levels 0/1/2.
- [m-mission-runtime-contract](../m-mission-runtime-contract.md): D1, `ambiguous-external-effect`, stable idempotency keys. **W1 extends it to coordinator tasks.**
- [m-task-status-truth](../m-task-status-truth.md): D3 handoff identity, the idempotency-key precedent.
- [m-git-guardrails-hookless-executors](../m-git-guardrails-hookless-executors.md): Option B "agent commits, wrapper pushes" = D3.
- [m-mission-elo-routing](../m-mission-elo-routing.md): D5/D6 down-tier probes and auto-suspend. **W5 is D6 with stratum = intent.**
- [v0_55_0/m-ailang-lane-executor-shadow](../v0_55_0/m-ailang-lane-executor-shadow.md): D4 is the implemented `shadow` tier.
- [m-eval-failure-attribution](../m-eval-failure-attribution.md): the additive-field pattern W4 follows.
- [m-quota-rationing-routing](../m-quota-rationing-routing.md): D-4 PAUSE = tier `off`.
- [v0_40_0/m-pkg-quality-ladder](../v0_40_0/m-pkg-quality-ladder.md) and [implemented/v0_16_0/m-pkg-cascade-deterministic-first](../../implemented/v0_16_0/m-pkg-cascade-deterministic-first.md): the existing per-intent autonomy precedent.
- [m-one-role-table](../m-one-role-table.md): D1/D5, where the policy module lives.

**Adjacent:**
- [m-message-plane-trust](../m-message-plane-trust.md)
- [m-completion-path-parity](../m-completion-path-parity.md)
- [m-mission-iteration-reliability](../m-mission-iteration-reliability.md) (W6 truncation)
- [m-fleet-secrets-scope-per-lane](../m-fleet-secrets-scope-per-lane.md)
- [m-provider-failover](../m-provider-failover.md) (the H0 class)
- [m-ai-decide-system-one-audit](../m-ai-decide-system-one-audit.md) (W5 candidate sites)
- [implemented/v1_0_0/m-cost-per-success-kpi](../../implemented/v1_0_0/m-cost-per-success-kpi.md) (W4 denominator)
- [m-fleet-role-artifact-contract](../m-fleet-role-artifact-contract.md) (W6 prompt honesty)
- [HANDOVER-message-plane-approvals-2026-09-23](../HANDOVER-message-plane-approvals-2026-09-23.md) (the 16-day lockout)
- [v1_1_0/m-agent-orchestration](m-agent-orchestration.md) (std/agent: AILANG governing agent execution, a longer-range home for the orchestrator)

**Search note:** a neural search returned nothing (embedder unavailable on 2026-11-30). Overlap was established by reading the 20 candidate docs and grepping `design_docs/` for `idempoten|saga|write intent|eligib|autonomy|rung|auto_approve|demot|promot|cost per|error class`. Nothing matched "write intent", "saga" or "Counting House".

## References

- Steve Yegge, *The Counting House*, yegge.ai/essays/the-counting-house/, 2026-10-27.
- [Design Axioms](/docs/references/axioms)
- [design_docs/PROGRAM.md](../../PROGRAM.md): §2 invariants 3–4, §4 routing rule, §8 the fleet-switch evidence rule.

## Future Work

- Write the orchestrator itself in AILANG (`std/agent`, m-agent-orchestration), making the fleet's governance the language's largest dogfood program.
- An "Atlas" (Yegge): a judge scores **all** historical tasks per intent, for trend and regression spotting. It needs an AI-vs-outcome-validated judge first.
- **A non-admin identity for the cloud wrapper and coordinator** (raised by Mark while re-ruling D3). The wrapper and coordinator still run on the admin bot's token (V22), so a wrapper bug could push past `dev`'s required checks. Nothing known needs admin: the coordinator merges with `gh pr merge --auto` and no `--admin` (`internal/coordinator/triage_rubric.go:22`). The bot itself cannot simply be demoted, because attended sessions push straight to `dev` as it. A separate write-role identity for the cloud plane would close this. Separately, the four unprotected default branches in V23 want a ruleset whatever identity pushes to them.
- Role-level play sessions for intents (Yegge's last welfare principle), as a measured A/B.

---

**Document created**: 2026-11-30
**Last updated**: 2026-11-30

# M-CLOUD-RETRY-AND-LANE-LIMITS: the cloud lane's truth is its last completion, and its limits are its own config

**Status**: PLANNED 2026-12-15 (unattended design-doc-creator, task-10813554, issue sweep cluster #2720)
**Target**: v1.0.2
**Priority**: P1 (sweep verdict 2026-12-15: KEEP-ORPHAN, high)
**Estimated**: 2–3 days
**Dependencies**: none blocking. Builds on [m-task-status-truth.md](m-task-status-truth.md) (M1–M3 implemented; its D4 *explicitly deferred this design*: "Accepting a late completion over a detector-imposed `failed` … — its own design") and on the attended ruling D-FLEET-39 (fleet-mission.md, answered 2026-11-16, widened to "any cloud task").

---

## Problem statement

Two defects from issue #2720 were re-verified live on `origin/dev` by the 2026-12-15 sweep. They share
one root cause: **the cloud lane's record reads artifacts owned by someone else.** A task's first
terminal completion is treated as the task's final truth even though Cloud Run — not the coordinator —
owns the retry that is still running; and the cloud lane's admission is bounded by a coordinator-local
resource constant (worktree slots) plus a declared-but-never-read config knob, rather than by cloud-lane
config.

### Defect 2 (live): a retried job's success is silently discarded

- Executor jobs run with `maxRetries: 1` (read first-party from the job config, fleet-mission D-FLEET-39
  iteration 75). Attempt 0 fails (lease contention, hard timeout, `signal: killed`), publishes
  `failed`, and the coordinator finalises the task as **failed**.
- Cloud Run then starts attempt 1 of the same execution. It runs the whole task again; on success it
  publishes its own `completed` (each attempt is a fresh process with its own `completionSent` guard,
  `cmd/ailang/coordinator_cloud.go:138-146`).
- The coordinator drops it: `pubsub_completion_handler.go:119` — "task %s already in terminal state %q,
  skipping". The `completion_binding.go` table (`completionArrivalByStatus`, lines 64-90) even documents
  this as *intended*: "a retried job reporting after the first attempt" is listed as a quiet duplicate.
- Measured (fleet-mission.md, row 55, iteration 75): **9 successful attempt-1 completions dropped since
  10-01** — 7 on `ailang-agent-executor-pi`, 2 on codex-go, the latest on 10-21. `task-a87f9332` opened
  **PR #1771** (29 files, landed) and got no evaluator run, no approval, no handoff; the card says
  `failed`. `task-d61964fa` → PR #1849 (merged 10-29) same shape. D-FLEET-39 iteration 165: the drop
  recurred 2026-11-28 under `v0.64.1`.
- `credential_lane.go` (D-FLEET-39's shipped lane) compensates for the hidden retry only while deciding
  whether to *dispatch*; the retry's *result* is still dropped.

### Defect 1 (live): the cloud lane is capped by a coordinator-local constant

- `MaxWorktrees: 3` is hard-coded in both branches of `DefaultConfig()` (`daemon.go:47,54`). It is
  overridable only by the `--max-worktrees` CLI flag (`cmd/ailang/coordinator_lifecycle.go:43-50`); there
  is **no YAML/env config for it** (V-N3), and the cloud coordinator's deployment does not pass the flag.
- On 2026-10-08, six sprint-evaluator handoffs failed with `max worktrees limit reached (3)` and two
  executors timed out at 3 h with 0-byte artifacts while their siblings ran (#2720, as filed).
- In pure cloud mode worktree managers are never constructed (`daemon_tasks_init.go:236-274`), so the
  limit reaches cloud-lane tasks through the **local-mode** worker that shares the store: the local
  `executeTaskQueue` guards only by registry membership (`daemon_tasks_exec.go:85-90`), not by lane
  (V-N6), and `executeTask` gives every non-script agent a worktree slot from the same capped pool
  (`daemon_tasks_exec_run.go:136-160`). A cloud-lane task claimed by a local worker consumes a
  coordinator-local worktree slot it should never touch, and crowds out the worker's own local lane.
- Meanwhile the config knob that operators *believe* bounds cloud parallelism — per-agent
  `max_concurrent_tasks`, declared by every agent in the 2026-08-26 live-config capture (38× `1`, one `2`;
  `testdata/live_cloud_config_20260826.yaml`, defaulted to 1 at `agent_config.go:353`) — is **never read
  anywhere** (V-N2). The cloud dispatch batch is a hard-coded `Limit: 5` (`daemon_tasks_exec.go:119`).

### Adjacent live defect found during verification (same cluster): D-FLEET-39's lane window is inert

The attended fix for the retry-collision half of D-FLEET-39 (`509146d24`) holds a failed task's
credential lane for its retry window by reading `t.CompletedAt`
(`credential_lane.go:93-113`, skips `CompletedAt == nil` at `:100`). But the terminal write the **cloud completion
path** performs goes through `CompareAndSetTaskStatus`, which writes **only `status`** — in both stores
(Firestore `coordinator_status_cas.go:46` `tx.Update(ref, status)`; SQLite `task_status_cas.go:50-66`
`UPDATE tasks SET status = ? …`). Only `MarkTaskFailed` stamps `completed_at`
(`coordinator_transitions.go:141-153`, `store_sqlite_transitions.go:88-96`), and the completion path does
not call it. So a task failed *by a completion* has `completed_at = nil`, the lane window never holds,
and the 2026-10-16 double-drop (task-d61964fa) is live again — re-measured 2026-11-28, iteration 165.
Fixing the supersede (D1) without fixing this would leave the lane dispatching into a live retry even
after the retry's success is correctly banked.

### Impact

- Landed work gets no evaluation, no approval and no handoff: the four-stage pipeline silently dies at
  its middle stages, and a human sees "failed" on work that is already on GitHub.
- The credential lane (one rotating codex/agy credential, `credential_lane.go`) keeps losing tasks to
  the invisible retry.
- The fleet loop burned two months re-triaging these as unworkable fleet-scope tickets (#2720); the sweep
  had to move them here to make progress possible at all.

## Root cause (one pattern, both defects)

Each is a **decision read from the wrong owner**:

| Defect | Decision | Rightful owner | Who the code consults |
|---|---|---|---|
| Retry drop | "is this task over?" | Cloud Run (it still owns attempt 1) | the first completion to arrive |
| Worktree cap | "may this task run?" | the lane's own admission config | a local-lane resource constant |
| Inert lane window | "when did this task finish?" | the write that finished it | a field (`completed_at`) that write never stamps |

This is the same shape m-task-status-truth S1–S4 documented: a decision made in one place, read in
another, with nothing recording the decision. Its D4 named this exact case and deferred it here.

## Goals

**Primary goal:** a retried cloud task's success is never discarded, and every limit that bounds the
cloud lane is explicit config that the cloud path actually reads.

**Success metrics:**
1. On the dev plane, a task whose attempt-0 `failed` completion was applied, followed by an attempt-1
   `completed` completion, ends `pending_approval` (or `completed`/`no_changes` for skip-approval agents)
   with its approval, handoff and evaluation fired — the log says `supersede`, not `skipping`.
2. Zero "max worktrees limit reached" events for cloud-lane agents on any coordinator (local workers leave
   cloud-lane tasks pending; `max_worktrees` is set from config with a log line naming its source).
3. Two concurrent dispatches to an agent with `max_concurrent_tasks: 1` produce exactly one Cloud Run job.
4. A cloud-completion-failed task carries `completed_at`, so `credentialLaneHolder`'s retry window holds.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|----------------|-----------|----------|-------------|
| **D1**: Supersede rule — a *completion-written* failure-column terminal state may be replaced by a later success-column completion; **no attempt field** on the completion; **`maxRetries=0` rejected** | This is the attended ruling (D-FLEET-39, 2026-11-16): "let a completed/no_changes replace a failed that a completion (not the stale detector) wrote"; `max_retries=0` "would have lost all 9". It also sets the guard that keeps human authority (rejected/approved) and detector-imposed failures out of scope | **human (already ruled — D-FLEET-39 A, widened)** | ruled; design encodes it | med |
| **D2**: `max_worktrees` becomes YAML config (precedence CLI flag > YAML > default 3), and worktree managers are created **only for LaneLocal agents** | Changes deployment surface and the local worker's lane contract | agent (design here), human approves doc | design | med |
| **D3**: Cloud dispatch enforces the existing per-agent `max_concurrent_tasks` and a configurable batch size; the cloud finalize CAS stamps `completed_at` in both stores | Turns a decorative config knob into enforcement (behaviour change for >1 settings) and re-arms D-FLEET-39's lane window | agent (design here), human approves doc | design | med |
| Supersede re-finalises through the EXISTING `FinalizeTaskCompletion` with a reopened ledger, not a parallel path | A second finalisation path is exactly what M-COMPLETION-PATH-PARITY deleted | agent | design | med |

### Design Freeze

- [x] D1 supersede rule and its directionality — frozen by the attended ruling (D-FLEET-39 A, 2026-11-16).
- [x] Reuse `FinalizeTaskCompletion` + ledger reopen (no second path).
- [ ] Human approval of this doc (the gate this proposal waits on; per the routing table in AGENTS.md
      this doc proceeds to sprint-planner only after approval).
- [ ] Deployment decision (config-only, out of code scope but blocks metric 2): setting
      `max_concurrent_tasks` values per agent in the live YAML — defaults to 1 already apply, so no
      change is required to ship; operators may raise specific agents afterwards.

## Solution Design

### Overview

Three coordinated changes, one per defect, all inside `internal/coordinator`, `internal/storage`, and
`cmd/ailang`:

1. **Supersede** (closes #2720 defect 2, honours D-FLEET-39 A): the terminal-skip branch in the completion
   handler becomes a three-way decision; an eligible later success re-runs finalisation through the
   existing orchestrator with an audit-preserving ledger reopen and a CAS from the recorded terminal
   status. No `pubsub` schema change at all.
2. **Lane-scoped limits** (closes #2720 defect 1): `max_worktrees` moves to the coordinator YAML; local
   workers create worktree managers only for local-lane agents and skip cloud-lane tasks in
   `executeTaskQueue`, mirroring the dispatch-side local-lane skip that already exists
   (`daemon_tasks_exec.go:243`).
3. **Cloud admission by config** (closes #2720 defect 1's second half, plus the inert lane window):
   `dispatchTasksCloud` enforces per-agent `max_concurrent_tasks` and reads its batch size from config;
   the completion-path CAS stamps `completed_at` so the credential-lane retry window works.

### D1 — the supersede rule (attempt truth)

**Eligibility, exactly** (the handler's terminal-skip branch at `pubsub_completion_handler.go:117-122`
becomes this):

A completion for a task in a terminal state is a **supersede candidate** iff ALL hold:

1. `IsTerminalStatus(task.Status)` and the status is **failure-column**: `failed` only. (`escalated`,
   `blocked` are failure-column outcomes but the ruling names `completed`/`no_changes` as the
   replacement *for a `failed`*; widening the source set is a deferred decision below. Success-column
   terminals — `pending_approval`, `completed`, `no_changes` — and human resolutions — `rejected`,
   `cancelled` — are never superseded: a human or a later attempt has already spoken with more
   authority, the exact doctrine `task_status_cas.go:26-29` states.)
2. The terminal state was **written by a completion**: the task's finalization ledger holds a
   `done`/`superseded` entry for `EffectTaskStatus` (`finalization_ledger.go:117-121`). The stale
   detector never writes the ledger (V-N9: it calls `MarkTaskFailed` directly,
   `stale_task_detector.go:128`), so detector-imposed failures — m-task-status-truth D4's case — stay
   excluded, as that doc reserved.
3. The incoming completion maps to a **success-column outcome**: `completed` or `no_changes`
   (`CompletionOutcomeOf`, `task_finalize_escalation.go:51`). A later `failed`/`blocked`/`escalated`
   over a `failed` is skipped as today (same outcome class; nothing to correct).

Otherwise: skip, exactly as today. The skip log line gains the reason ("terminal state
pending_approval is success-column", "written by the stale detector, not a completion", …) so the next
incident has an answer in the log instead of a re-derivation.

**Application.** On eligibility, `handleCompletion` calls the same `FinalizeTaskCompletion` with
`FinalizeInput.Supersedes: true` (new field). Three things change under the flag:

- **Ledger reopen, audit-preserving** (`finalization_ledger.go`, new `reopenForSupersede`): each live
  effect key from the failed round is moved to `superseded:<effect>` with its entry intact (state, at,
  attempt, error), and the live keys are cleared. The failed round stays readable on the task record;
  the effects re-run on clean keys. This is the only new ledger operation: today **no reopen exists** —
  `Claim` is a no-op on done entries by design (V-N8), which is precisely why a plain re-finalise would
  skip `task_status` and leave the task failed.
- **CAS from the recorded status**: `applyTaskStatus` compares-and-sets from `[task.Status]` (the status
  the handler fetched) instead of `FinalizableFrom()`. `CompareAndSetTaskStatus` already takes an
  arbitrary expected list (both stores); no store signature changes. If a human rejected the task in
  the window between fetch and CAS, the CAS returns not-applied → the effect records itself
  `FinalizationSuperseded` and nothing regresses — the existing safety property, extended to this
  transition.
- **Effects re-run**: `stage_status` → awaiting_approval/completed, `metrics` → the retry's (absolute
  writes, `task_finalize.go:342-361`, chain aggregates recomputed), `approval`/`handoff`/`evaluation`
  fire for the first time (they were outcome-inapplicable in the failed round and never claimed —
  `wantsApproval/wantsHandoff/wantsEvaluation` are false for `OutcomeFailed`,
  `task_finalize.go:408-427`, `task_finalize_evaluation.go:17-23`). Idempotency of each is already
  first-write-wins (`CreateApprovalIfAbsent`, `HandoffMessageIDForWork` + `PutMessageIfAbsent`), so a
  redelivery cannot double-fire. `stage_error` from the failed round is cleared by the supersede round
  (`applyStageStatus` writes the stage's new status; the stage's error field must be explicitly cleared
  in the same write — the observatory Backend's stage-error update is reused with an empty message).

**Why no attempt field.** The ruling's insight, verified structurally here:

- *Directionality replaces ordering.* Pub/Sub delivers the completions topic at-least-once with **no
  ordering key** (V-N5: `PublishCompletion`, `publisher.go:192-209`, unlike `PublishTask` which sets
  `OrderingKey: agentID`). Attempt numbers would have to be compared, recorded and reasoned about under
  reordering; the one-directional rule needs nothing: a success-column terminal can never be regressed
  by any later arrival (guard 1), and a failure-column arrival over any terminal is skipped (guard 3).
- *The dangerous cross-execution case is structurally closed.* A second Cloud Run *execution* of the
  same task only exists via the stale detector's re-dispatch, which requires a non-terminal task
  (`ShouldReDispatch`, `retry_chain.go:100-104`); a task only reaches terminal from a completion, and a
  completion implies no second execution was started. So supersede candidates can only ever be the
  in-execution retry the ruling targets.
- *Old images.* The coordinator change is safe to deploy before or after any executor image change:
  nothing in the completion payload changes. An old image's retry completion simply keeps today's
  behaviour until the coordinator lands, then starts superseding.

**Concurrency argument (no new locks).** If attempt-0's failure and attempt-1's success are processed
concurrently by two coordinator instances, the CAS decides: `queued→failed` and `queued→pending_approval`
are both conditional on the same source; exactly one lands, the loser's `task_status` effect records
`FinalizationSuperseded`, and the ledger/first-write-wins guards keep every side effect single. If the
failure lands first, the success arrives against `failed` and takes the supersede path. Both orders
converge to the success outcome with exactly one approval/handoff/evaluation.

**What the agent's inbox sees.** `postCompletionNotification` runs per applied completion, so the agent's
inbox holds the failure notice then the success notice, timestamped. The portal and sidecar poll the
latest; keeping both is the truthful record (and the failure notice is already public history in the
thread).

### D2 — `max_worktrees` is config, and local-only

- `CoordinatorConfig` gains `MaxWorktrees int \`yaml:"max_worktrees"\`` (`agent_config.go`, after
  `MergeBranch`). Resolution order: `--max-worktrees` flag > YAML > default 3. The daemon logs the
  effective value with its source at init: `MaxWorktrees: 5 (yaml)`. Validation: a YAML value < 1 is a
  load error naming the file and key — no silent fallback to the default (AGENTS.md guardrail).
- Local-mode worktree managers are created **only for agents whose `ResolveLane() == LaneLocal`**
  (`daemon_tasks_init.go:236-247`); the log line says so per skipped agent
  (`agent %q is execution_lane=cloud; no local worktree manager`). Cloud mode stays exactly as is
  (managers never constructed — pinned by a test, V-N7).
- The local `executeTaskQueue` gains the lane mirror of the dispatch-side skip at `daemon_tasks_exec.go:243`:
  a task whose agent resolves `LaneCloud` is left pending with a log line ("cloud-lane task %s is not
  executed by a local worker; left for the cloud coordinator"), the same refusal shape as the
  not-served-by-this-coordinator skip at `daemon_tasks_exec.go:85-90`. A local worker can no longer
  take a worktree slot for — or run — a cloud-lane task.

### D3 — cloud admission by explicit config, and a truthful finish clock

- **Enforce `max_concurrent_tasks`** in `dispatchTasksCloud`: before dispatching, count the store's
  `queued`+`running` tasks for the agent (one `ListTasks` per tick, next to the credential-lane check at
  `daemon_tasks_exec.go:185-201`); if the count is at the agent's limit, leave the task pending with a
  log line and `requeueClaimedTask` — the exact pattern the credential lane already uses. This makes the
  declared knob (`agent_config.go:353`, all live agents say 1) real. In-flight counting uses the store,
  not memory, so scale-to-zero and multi-instance coordinators agree.
- **Batch size from config**: `CoordinatorConfig.CloudDispatchBatch int \`yaml:"cloud_dispatch_batch"\``
  (default 5 = today's hard-coded `Limit: 5`, `daemon_tasks_exec.go:119`; ≤0 in YAML is a load error).
- **Stamp `completed_at` in the completion-path CAS** (both stores): `CompareAndSetTaskStatus` writes
  `{status, completed_at}` in the same conditional write — Firestore inside the existing transaction
  (`coordinator_status_cas.go:36-47`), SQLite in the existing `UPDATE` (`task_status_cas.go:50-66`). This
  is not cosmetic: `credentialLaneHolder`'s retry window (`credential_lane.go:93-113`) reads
  `CompletedAt` and skips nil, so until this lands the lane keeps dispatching into a live Cloud Run
  retry (re-measured 2026-11-28, iteration 165). With D1's supersede landing in the same release, the
  window and the supersede agree: the lane holds for the retry's duration, and the retry's result is
  banked.

### Implementation Plan

**Phase 1 — supersede** (~1 day)
- [ ] `finalization_ledger.go`: `reopenForSupersede` (move live keys to `superseded:<effect>`, keep
      entries; no-op on absent ledger), with unit tests incl. "audit entries survive a second reopen".
- [ ] `task_finalize.go`: `FinalizeInput.Supersedes`; `applyTaskStatus` CAS source = `[task.Status]` when
      superseding; `applyStageStatus` clears the stage error in the supersede round.
- [ ] `pubsub_completion_handler.go`: replace the terminal-skip with the three-way decision (skip with
      reason / supersede / unchanged path); reason strings stable enough for log-based alerting.
- [ ] Tests: the 3×3 terminal-status × incoming-outcome matrix; the two-completion convergence race
      (sequential and interleaved orderings); mutation-check each guard (drop guard 2 → a
      detector-failed task gets superseded: test must fail).

**Phase 2 — lane-scoped limits and cloud admission** (~1 day)
- [ ] `agent_config.go`: `MaxWorktrees`, `CloudDispatchBatch` fields + validation; precedence + sourced
      log line in daemon init; `cmd/ailang/coordinator_lifecycle.go` flag precedence.
- [ ] `daemon_tasks_init.go`: LaneLocal-only worktree managers; `daemon_tasks_exec.go` local queue:
      cloud-lane skip.
- [ ] `dispatchTasksCloud`: per-agent concurrency gate + batch from config.
- [ ] Both stores' `CompareAndSetTaskStatus`: stamp `completed_at`; store-parity test (a
      completion-failed task reads non-nil `completed_at` on SQLite AND Firestore emulation).
- [ ] Tests: cloud-lane task never consumes a worktree slot on a local worker; agent at
      `max_concurrent_tasks: 1` dispatches once across two ticks; `credentialLaneHolder` holds a
      completion-failed task within its window (currently impossible — the test fails before the fix).

**Phase 3 — wiring, docs, verification** (~0.5 day)
- [ ] Docs: coordinator config reference (`docs/docs/`) gains `max_worktrees`, `cloud_dispatch_batch`;
      `--max-worktrees` help text updated (cmd/ailang/coordinator_lifecycle.go:483).
- [ ] Dev-plane live proof (below), recorded as V-rows.

### Files to Modify/Create

**New files:** none (all edits in existing files; one new test file per area is expected).

**Modified files:**
- `internal/coordinator/finalization_ledger.go` — reopen op + audit keys (~30 LOC)
- `internal/coordinator/task_finalize.go` — `Supersedes` input, CAS source, stage-error clear (~35 LOC)
- `internal/coordinator/pubsub_completion_handler.go` — three-way terminal decision (~30 LOC)
- `internal/coordinator/agent_config.go` — two config fields + validation + precedence (~25 LOC)
- `internal/coordinator/daemon_tasks_init.go` — LaneLocal-only managers (~15 LOC)
- `internal/coordinator/daemon_tasks_exec.go` — local-lane skip, concurrency gate, batch from config (~40 LOC)
- `internal/storage/firestore/coordinator_status_cas.go`, `internal/coordinator/task_status_cas.go` — stamp `completed_at` (~10 LOC each)
- `cmd/ailang/coordinator_lifecycle.go` — flag precedence + help text (~10 LOC)

No changes to: `internal/pubsub/**` (no schema change), `internal/dispatch/**`, the executor job
wrapper, or any terraform (job `maxRetries: 1` stays, per the ruling).

## Issue coverage (#2720)

| #2720 defect | Closed by | Notes |
|---|---|---|
| 1. `cloud-lane-capped-by-local-worktree-limit` | **D2 + D3** | Limit is config (`max_worktrees`), local-lane-only managers, local workers never take cloud-lane tasks; cloud parallelism bounded by enforced `max_concurrent_tasks` + `cloud_dispatch_batch`. |
| 2. `job-retry-success-dropped-after-failed-completion` | **D1** | Supersede, per attended ruling D-FLEET-39 A. `maxRetries=0` alternative explicitly rejected by the ruling (it would have lost all 9 recovered successes). The adjacent D-FLEET-39 lane window is re-armed by D3's `completed_at` stamp. |
| 3. `crash:sprint-executor:sigbus-ram-tmp-full-make-test` | **Out of scope — stays open**, one ask partially covered | (a) scoped verification and (b) scratch-on-disk are executor job wrapper / image / terraform changes in the *multivac* deployment repo, not this repo's coordinator plane. (c) crash-as-completion: a crashed container publishes nothing, so D1 does not apply; the failure is already bounded by the stale detector's `queued_at` clock (m-task-status-truth D1, implemented) at the 3 h timeout — the remaining gap (a 2–2.5 h silent window and a "timeout" that isn't the crash's cause) needs a job-level crash reporter (e.g. a wrapper-stage exit trap publishing `failed`, or a Cloud Run execution-state poll), which is a different component with a different owner. Recorded here so it is not lost; recommend filing against the executor wrapper. |

## Examples

### The dropped retry, end to end (dev-plane proof plan for supersede)

```
# attempt 0 of a Cloud Run execution fails and is banked by a completion:
CompletionHandler: task task-XXX -> failed (branch=…, turns=2 …) applied=[task_status stage_status …]

# Cloud Run's retry succeeds and publishes completed. Today:
CompletionHandler: task task-XXX already in terminal state "failed", skipping     ← the drop

# After D1:
CompletionHandler: task task-XXX terminal failed (completion-written); incoming completed — SUPERSEDE
CompletionHandler: task task-XXX -> completed (branch=…, turns=14 …) applied=[task_status stage_status
    stage_session metrics approval handoff evaluation] superseded_rounds=1
# the task record now reads pending_approval/completed; the failed round survives on
# task.finalization["superseded:task_status"]; PR's evaluator runs; handoffs fire once.
```

### Local worker, cloud-lane task

```
# Today (local-mode coordinator sharing the store): the task is claimed and executed in a
# worktree from the capped pool → "WARN: Task … worktree limit reached, resetting to pending"
# retry-loops, crowding out local-lane tasks.

# After D2: executeTaskQueue skips it before claiming a slot:
Skipping task task-XXX: agent "sprint-evaluator" is execution_lane=cloud; left for the cloud coordinator
```

## Success Criteria

- [ ] Supersede matrix test: for every terminal status × every incoming outcome, the outcome is
      {supersede applied, skip-with-reason}, and the applied set matches the outcome matrix
      (`completion_matrix_test.go` pattern). Mutation-checked per guard.
- [ ] Convergence test: failure-then-success and success-then-failure (concurrent instances) both end
      in the success column with exactly one approval/handoff/evaluation (assert BOTH "exactly one row"
      and "that row is delivered" — the m-task-status-truth M3 lesson).
- [ ] A completion-failed task reads non-nil `completed_at` on both stores; `credentialLaneHolder` holds
      it for `timeout + credentialLaneRetryGrace`.
- [ ] Cloud-lane agent never gets a worktree manager on a local worker; cloud-lane task in a local
      worker's store stays pending (asserted against a local registry containing a cloud-lane agent).
- [ ] `max_concurrent_tasks: 1` agent: two pending tasks across ticks → exactly one dispatch; second
      stays pending with the logged reason.
- [ ] `ailang coordinator start` logs `MaxWorktrees: N (flag|yaml|default)`; invalid YAML values are load
      errors.
- [ ] `make test`, `make lint`, `make check-boundaries` green; `go test ./internal/coordinator/ ./internal/storage/... ./cmd/ailang/`.
- [ ] Dev-plane live proof recorded as V-rows (see Testing Strategy).

## Testing Strategy

**Unit tests** — the matrices and guards above; ledger reopen audit-survival; CAS stamping parity;
config precedence and validation; concurrency gate.

**Integration tests** — handler end-to-end against a SQLite store with a fake registry
(the `completion_matrix_test.go` harness): attempt-0 failed applied, then attempt-1 completed delivered
→ full success-column effect set fires once; redelivery of attempt-0's failure after the supersede →
skip with reason, no regression.

**Manual / dev-plane** (mirrors m-task-status-truth M4, on `ailang-multivac-dev`):
1. Dispatch a task to an agent whose job fails attempt 0 and succeeds attempt 1 (a probe directive that
   fails on a missing input then a fixed one, or replay the recorded attempt-1 completion for a dev task
   by publishing to the completions topic) → confirm the supersede log line, task status, approval and
   evaluator task.
2. Set `max_worktrees: 1` in the dev YAML with two local-lane agents → confirm the second task waits
   pending, and the log names the source `(yaml)`.
3. Confirm a completion-failed dev task shows a finish time and the credential lane holds a subsequent
   codex dispatch for its window.

## Deferred Decisions

- May a later `escalated` or `blocked` supersede a completion-written `failed`? The ruling names only
  `completed`/`no_changes`; escalation carries pushed work and handoff notes, so it is plausibly
  supersede-worthy, but it fires no approval — **human may widen**; the guard is one constant away.
- Per-agent `max_concurrent_tasks` values in the live YAML (beyond the existing default of 1) —
  **operator decision** at deploy time; no code change needed.
- A crash reporter for defect 3(c) — **whoever owns the executor job wrapper**; this doc records the gap,
  does not design it.

## Non-Goals

- **No attempt-number field on `pubsub.TaskCompletion`.** The ruling says a supersede needs none; the
  one-directional rule plus CAS convergence covers the retry case without a payload change or a
  deployment ordering constraint. (If cross-execution supersede is ever wanted, it needs execution
  identity, not attempt counts — a different design.)
- **No change to `maxRetries` on the Cloud Run jobs.** Ruled out by D-FLEET-39's answer (A, widened);
  `max_retries=0` would have lost all 9 recovered successes.
- **Not superseding detector-imposed failures or human resolutions** — m-task-status-truth D4 keeps its
  reserved scope; `rejected`/`cancelled` stay human-authoritative.
- **No second finalisation path.** Everything flows through `FinalizeTaskCompletion`; the ledger gains
  one operation, not a parallel bookkeeping scheme.
- **Defect 3 (a)/(b)** (scoped verification, disk scratch) — executor image / deployment repo.

## Timeline

- Day 1: Phase 1 (supersede) + tests.
- Day 2: Phase 2 (limits, admission, `completed_at`) + tests.
- Day 3: Phase 3 (docs, dev-plane proof, V-rows), buffer for review fixes.

Total: ~3 days.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Supersede re-fires an effect that DID run in the failed round (e.g. `completion_message`, harm class) | double record | Reopen is explicit per effect key; effects inapplicable to the failed round never claimed; tests assert the applied set exactly; audit entries make any mistake readable |
| Late-arriving OLD failure over a superseded success regresses the task | lost work | Impossible by directionality: failure-column arrivals over any terminal are skipped; success-column terminals are never superseded |
| Enforcing `max_concurrent_tasks` slows pipelines that (accidentally) relied on unbounded parallelism | throughput regression | The live-config capture declares 1 for every agent but one (38× `1`, 1× `2`), so the gate makes reality match the declaration almost everywhere; the one `2` gets its declared pair — and the credential-lane gate already serialises codex/agy anyway |
| `completed_at` stamping changes a field another reader depends on | unknown reader | `completed_at` is only read as "when the task finished" (lane window, stats); grep-verified readers listed in V-N10; store-parity test |
| Local workers' registries legitimately include cloud-lane agents they mirror (if any today) | a task stops being executed locally | That execution was already the wrong lane (the 2026-08-27 rig incident); the skip is the fix, and it is logged loudly per task |

## Axiom Compliance

This is coordinator/infra Go code, not a language change — no AILANG semantics touched. Scored against
the program axioms as they apply to harness determinism:

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Supersede outcome is a pure function of (terminal status, ledger, incoming outcome); the CAS decides all races deterministically |
| A2: Replayability | +1 | Redelivery of either attempt converges to the same record; ledger audit keeps the failed round replayable |
| A3: Effect Legibility | +1 | Every limit the cloud lane obeys becomes a named, logged config source |
| A4: Explicit Authority | +1 | Human resolutions and detector failures are explicitly NOT superseded; retry authority stays Cloud Run's, truth authority the completion's |
| A5: Bounded Verification | +1 | Matrix tests bound the whole terminal×outcome space |
| A6: Safe Concurrency | +1 | No new locks; existing CAS + first-write-wins extend to the new transition |
| A7: Machines First | +1 | Skip reasons and supersede log lines are stable, greppable strings for alerting |
| A8: Minimal Syntax | 0 | No language surface |
| A9: Cost Visibility | +1 | The retry's real metrics replace the failed attempt's; lane windows stop paying for doomed executions |
| A10: Composability | +1 | Reuses FinalizeTaskCompletion, ledger, CAS, credential lane — one new operation |
| A11: Structured Failure | +1 | Supersede is a first-class recorded state, not an error path |
| A12: System Boundary | +1 | Local/cloud lane boundary enforced in both directions (dispatch skip existed; worker skip added) |

**Net Score: +11** → **Decision: Move forward** (subject to human approval of this doc).

Hard violations: none (A1/A3/A4/A7 all +1).

## Related Documents

- [m-task-status-truth.md](m-task-status-truth.md) (planned; M1–M3 implemented) — the adjacent
  stale-sweep case; its **D4 explicitly reserved this design**. This doc implements D-FLEET-39 option A's
  completion-side half and stays inside D4's exclusion (detector-imposed failures are not superseded).
- [m-completion-path-parity.md](m-completion-path-parity.md) (implemented) — the one-finaliser
  architecture this design extends; `FinalizationSuperseded` already exists as a state, this design
  gives it a legitimate new producer.
- [fleet-mission.md](../fleet-mission.md) D-FLEET-39 (rows 54-55) — the attended ruling (2026-11-16)
  this design encodes, and the iteration-165 finding (inert lane window) D3 fixes.
- [m-cloud-plane-fallback-lanes.md](m-cloud-plane-fallback-lanes.md), [m-agy-cloud-executor.md](m-agy-cloud-executor.md) — the credential lanes D3's fix re-arms.
- Search-collision note (duplicate gate): the create-script's top match,
  [m-eval-stream-health-retry.md](v0_29_0/m-eval-stream-health-retry.md), is eval-harness stream death
  detection — keyword collision on "retry", no overlap (read, confirmed distinct).

## References

- Issue #2720 (this cluster's parent); sweep verdict 2026-12-15.
- m-task-status-truth D4; D-FLEET-39 attended answer A (2026-11-16) and its widening note.

## Verification Log

Every load-bearing premise has a row. Claim classes per the design-doc-creator skill: language-claim
gate not applicable — **this doc makes no AILANG-language claims** (pure Go coordinator design; nothing
to `ailang check`). Every negative-existence claim carries its grep/read evidence.

| # | Claim | Evidence (read/grep at HEAD `396f2bb9`, 2026-12-15) |
|---|---|---|
| V-N1 | `pubsub.TaskCompletion` has **no** attempt/publish-time field | Read `internal/pubsub/topics.go:66-160` (full struct: TaskID…HeaderVersion); only "attempt" hit is a comment about branch names (:126) |
| V-N2 | `max_concurrent_tasks` is **never enforced** | `grep -rn "MaxConcurrentTasks" internal/ --include=*.go \| grep -v _test \| grep -v testdata` → 3 hits: declaration (`agent_registry.go:181`), defaulting (`agent_config.go:353`), one literal (`pipeline_config.go:105`). None is a dispatch check; `dispatchTasksCloud` (`daemon_tasks_exec.go:114-…`) has no per-agent count |
| V-N3 | No YAML/env config exists for the worktree limit | `CoordinatorConfig` struct read, `agent_config.go:52-110`: no worktree/batch field. `grep -rn "max_worktrees" internal/` → 0. `grep -rn MaxWorktrees cmd/ailang/` → only the `--max-worktrees` flag (`coordinator_lifecycle.go:43-50,192,483`) |
| V-N4 | The cloud completion path's status write stamps **no** `completed_at` (both stores) | Firestore: `coordinator_status_cas.go:46` — the transaction writes only `{status}`. SQLite: `task_status_cas.go:50-66` — `UPDATE tasks SET status = ? …`. Contrast `MarkTaskFailed`: `coordinator_transitions.go:141-153` and `store_sqlite_transitions.go:86-96` DO stamp it |
| V-N5 | Completions publish with **no ordering key** (delivery order not guaranteed) | `publisher.go:192-209` `PublishCompletion` sets only agent_id/workspace/status attributes; contrast `PublishTask` at `:183` which sets `OrderingKey: agentID` |
| V-N6 | The local execution path has **no lane guard** | `grep -n "ResolveLane" internal/coordinator/daemon_tasks_exec_run.go` → 0 hits; the only lane checks in `daemon_tasks_exec.go` (:163, :243) are both in the CLOUD dispatch path. Local queue skips only on registry membership (`daemon_tasks_exec.go:85-90`) |
| V-N7 | Cloud mode constructs **no** worktree managers | Read `daemon_tasks_init.go:236-274`: `if mode != CoordinatorModeCloud` guards both per-agent and legacy manager creation |
| V-N8 | **No ledger reopen exists** — `Claim` no-ops on done entries | Read `finalization_ledger.go:133-149`: "Claiming an effect already done or superseded is a no-op". No function clears/rekeys entries (methods enumerated: IsDone, IsExhausted, Claim, Resolve, IsStale) |
| V-N9 | The stale detector writes **no** finalization ledger | Read `stale_task_detector.go:90-160` (`MarkTaskFailed` at `:145`) + chain close + notification; no `SetTaskFinalization`/`FinalizeTaskCompletion` call. So a done `EffectTaskStatus` ledger entry is completion-path-authored — the supersede guard |
| V-N10 | `completed_at` readers | `grep -rn "CompletedAt" internal/coordinator/*.go \| grep -v _test` → `credential_lane.go:100/110` (lane window — skips nil at `:100`), stats/report rendering; no reader treats nil as "not finished" |
| V-P1 | The terminal skip is live at `pubsub_completion_handler.go:119` | Read :117-122: "task %s already in terminal state %q, skipping"; binding table (`completion_binding.go:45-90`) lists "a retried job reporting after the first attempt" as an intended duplicate |
| V-P2 | `MaxWorktrees: 3` hard-coded in both defaults | Read `daemon.go:47,54` (both `DefaultConfig` branches) |
| V-P3 | Dispatch batch `Limit: 5` hard-coded | Read `daemon_tasks_exec.go:119` |
| V-P4 | Cloud Run exposes the retry to the job as attempt numbers; the executor wrapper does not read them today | `CLOUD_RUN_TASK_ATTEMPT` is whitelisted in `executor/envpolicy.go:80` (the env var reaches job containers); `grep attempt cmd/ailang/coordinator_cloud*.go` shows the wrapper never reads it. Used only to REJECT an attempt-field design, not to build on |
| V-P5 | 9 attempt-1 successes dropped since 10-01; `maxRetries: 1` on both jobs; ruling wording | `design_docs/fleet-mission.md` D-FLEET-39 row (iteration 75) and rows 54-55; `credential_lane.go:34` documents `maxRetries: 1` from the job config; task-a87f9332 → PR #1771, task-d61964fa → PR #1849 |
| V-P6 | m-task-status-truth D4 reserved this design | Read `m-task-status-truth.md` D4 first bullet: "Accepting a late completion over a detector-imposed failed … — its own design" |
| V-P7 | Failed-round effects never claimed approval/handoff/evaluation | Read `task_finalize.go:182-193` (run list) + `:408-427` + `task_finalize_evaluation.go:17-23`: all three `wants*` are false for `OutcomeFailed`, so they were skipped, not claimed — a supersede re-run fires them fresh with no double-fire risk |
| V-P8 | Approval/handoff/evaluation writes are first-write-wins | `CreateApprovalIfAbsent` (`task_finalize_approval.go:111`); `PutMessageIfAbsent` + `HandoffMessageIDForWork` (m-task-status-truth D3/V12, verified there against both stores) |
| V-P9 | Supersede candidates can only be in-execution retries (no cross-execution race) | `ShouldReDispatch` requires `!IsTerminalStatus` (`retry_chain.go:100-104`); a task reaches terminal only via a completion; the detector's query lists only `queued/running` (`stale_task_detector.go:196-198`) |
| V-P10 | Effect metrics are absolute writes, chain aggregates recomputed | Read `task_finalize.go:342-361`: `SetStageMetrics` + `RecomputeChainAggregates` — a supersede round replaces the failed attempt's metrics with the retry's |
| V-Q1 | Quorum attempted (optional step), 2026-12-15T11:21Z | `ailang design-quorum` run on this doc: every independent seat ABSENT by name (codex quota; gemini/oc-kimi/oc-glm unreachable), synthesis **BLOCKED on zero signal** — an environment fact (no off-Anthropic API auth in this session), not a reviewer rejection. Controller in-session verdict: pass. Artifact `.ailang/state/mission-quorum/m-cloud-retry-and-lane-limits-2026-12-15T11-21-20Z.json`; block appended to `design_docs/v1-mission-log.md`. The human approving this doc is the real review gate |

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15

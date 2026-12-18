# Sprint Plan: M-COUNTING-HOUSE-DISCIPLINE

**Design doc:** [m-counting-house-discipline.md](m-counting-house-discipline.md). Ratified for sprint by Mark on 2026-11-30, after quorum round 2.
**Sprint JSON:** `.ailang/state/sprints/sprint_M-COUNTING-HOUSE-DISCIPLINE.json`
**AILANG prompt version loaded:** v0.16.21 (`ailang prompt --version-active`)

## Summary

| | |
|---|---|
| **Goal** | One intent table, one autonomy ladder and one write-intent path for the fleet (W1, W2, W4, W6, W7). W5 was split out by D8. |
| **Duration** | 12 milestones, about 19 working days at design-doc estimates. Each milestone is sized for one executor run. |
| **Total** | ~4,000 LOC (sum of milestone estimates; ~2,700 implementation + ~1,300 tests and docs) |
| **Risk** | Medium-high. The work touches the coordinator's live effect paths (approval, handoff, PR, merge). Every milestone moves an organ; none copies one (design doc Risks, seam bug class). |

## Rulings carried into the plan (no human-decision gates)

All decisions D1–D8 are **ruled**. None is open, so **this plan has no human-decision gates**.

- **D1:** promotions are filed as proposals and Mark approves them. Demotion is automatic.
- **D2:** no Temporal. The finalisation ledger is extended.
- **D3:** the child credential becomes read-only. The default goes to `none`, and a new `read` mode covers private repos.
- **D4:** H0 = run cost; H1 = amount misspent; H2 = 4h attended time; H3 = blocking past `propose`.
- **D5:** shadows are told, with symmetric headers. The header version is banked.
- **D6:** the policy lives in an AILANG module at `internal/mission/policy/intents.ail`, behind the `internal/embed` bridge.
- **D7:** no human gold set.
- **D8:** W5 is out of this sprint.

Agent-resolvable items, from the doc's Deferred Decisions, are decided by the executor and recorded in the milestone notes:
- the reason-code set beyond the seeds;
- N and k, frozen before any evidence is read;
- the intent split;
- the header wording.

## Current Status Analysis

- **Nothing built yet.** The verification log confirms four absences:
  - no write-intent type (V10);
  - no `harm_class` field (V11);
  - reason codes only on mission work items (V12);
  - no `internal/mission/policy/` directory (V25).
- **Reusable pieces that exist:**
  - finalisation ledger: 13 effects, `internal/coordinator/finalization_ledger.go:63-75`;
  - dedup: `task_dedup.go`;
  - compare-and-set on task status: `task_status_cas.go`;
  - landed-card sweep: `daemon_landed_cards.go`;
  - PR verdicts: `pr_reconcile.go`;
  - push read-back: `fff2b7cee`;
  - weekly shadow post: `shadow_weekly.go`;
  - mission work-item `reason_code`: `mission_work_item_finish.go`;
  - the embed bridge: `internal/embed`, with `internal/riggate/policy.go` as the pattern.
- **Velocity:** the last 14 days were dominated by release work (v1.0.0-rc.2) and agent sprints. Milestones are sized at ≤ ~400 LOC, one executor run each, matching the recent sprints in `.ailang/state/sprints/`.

### Planning-time discovery (shapes M1)

The coordinator images copy only `/usr/local/bin/ailang`, not the source tree (`internal/feedbackgate/shadow_program.go` header, citing `docker/Dockerfile.agent-base:68`). `embed.NewForModule` resolves a module from `AILANG_PROJECT_ROOT` or from the working directory upward (`internal/embed/root.go:82`). In the prod coordinator that finds nothing.

So a repo-relative policy module would fail to load in exactly the place it matters. **M1 must carry `intents.ail` inside the binary with `//go:embed`**, write it to a directory at startup (`MaterializeShadowProgram` is the precedent), and load it with `embed.New(root)` + `Load`.

There is no Go copy of the rule. If the module cannot load, the coordinator refuses to start the intent path; it does not fall back (CLAUDE.md principle 2; the riggate precedent).

### File-size watch

- `internal/coordinator/agent_registry.go` is **774 lines**. New registry code goes in a companion file, `agent_registry_intents.go`.
- `internal/eval_harness/metrics.go` (583 lines) can take the W4 field. The classifier goes in `harm_class.go`.
- `cmd/ailang/coordinator_cloud_task.go` (482) and `coordinator_cloud_executor.go` (455) are both fine.

## Registry Reuse Audit

| Milestone(s) | `ailang pkg search` terms | Inspected | Decision |
|---|---|---|---|
| M1, M7, M11 (policy ADTs, ladder, histogram) | `policy`, `reason code` | `sunholo/billing_entitlements@0.4.3` (pure billing plan / quota policy) | **none**: billing entitlements, not autonomy tiers or reason routing |
| M3, M4, M10, M12 (write intents, ledger, awaits) | `idempotency`, `ledger` | `sunholo/relativity@0.14.0` (unrelated hit on "ledger") | **none**: no idempotency/ledger package exists; the coordinator ledger is internal Go |
| M2, M5, M6, M8, M9 (registry rows, credentials, harm class, executors, header) | covered by the above | — | **none**: internal coordinator, executor and eval-harness plumbing with no package-shaped capability |

## Proposed Milestones

Validation for every milestone:
- `make test-changed`;
- `make lint`;
- `make check-file-sizes`;
- `make check-changelog` once a fragment exists;
- `make verify-examples` where an example is added;
- `ailang check` on any `.ail`.

**Never `make test`**: CI runs it.

Changelog:
- one fragment, `changelogs/unreleased/2026-11-30-counting-house-discipline.md`;
- each milestone appends its `### Added|Changed` lines.

### M1_POLICY_MODULE: the policy module and its Go bridge (W2/W1 core) ✅

**Goal:** One AILANG module that holds the shared vocabulary, so every later milestone *calls* the policy instead of re-deciding it in Go.
**Estimated:** 350 `.ail` + 150 Go + 150 tests = **650 LOC**. Duration: 1.5 days.

**Tasks:**
- `internal/mission/policy/intents.ail` defines:
  - `Tier = Off | Shadow | Propose | Act`;
  - `WriteKind` (the 8 kinds);
  - `HarmClass = H0 | H1 | H2 | H3`;
  - `ReasonCode`, seeded with `intent_malformed`, `ineligible_already_landed`, `ineligible_head_moved`, `ineligible_not_ahead`, `ineligible_artifact_patterns`, `ineligible_inbox_unknown`, `ineligible_child_credential`, `cap_exceeded`, `out_of_policy_plausible`, `effect_failed_after_retries`, `outcome_unknown`, `cap_reached`, `await_deadline_exceeded`, `declined_*`;
  - `Queue = HardNo | Maybe | System`;
  - `route : ReasonCode -> Queue`, an exhaustive match;
  - `decide(row, kind, facts) -> Approve | Hold(reason) | RecordOnly`, where `act` within caps approves, `propose` holds for a card, and `shadow` records only;
  - `promotionDue(evidence, row) -> Option[Tier]`: one step up, never skipping, never past `propose` when H3 is possible (D4);
  - `demote(event, row) -> Tier`: one step down on H2/H3 or on k consecutive `outcome_unknown`; `Off` on PAUSE;
  - N = 10 and k = 3 as named constants;
  - contracts (`requires`/`ensures`) on `promotionDue`/`demote`, and inline tests.
- `internal/mission/policy/policy.go`:
  - `//go:embed intents.ail` (plus the manifest, if imports need one);
  - `Materialize(dir)`;
  - `Load() (*Policy, error)`;
  - typed Go wrappers `Decide`, `Route`, `PromotionDue`, `Demote`, `ToGo`-decoded as in `riggate/policy.go`.
- Showcase checklist for `intents.ail`:
  - **contracts:** include, `ensures` "result is at most one tier from input" on both ladder functions;
  - **effects:** include, pure `! {}` throughout;
  - **inline tests:** include, `tests` on `route` and on each ladder function.

**Acceptance Criteria:**
- [x] Adding a `ReasonCode` constructor without a `route` arm fails `ailang check` (exhaustiveness) — **TST-CHD-04**
- [x] Ladder functions: evidence just under and just over N gives no step / exactly one step up; an H2 gives exactly one step down; no path skips a tier; nothing ever moves up without an approval input — **TST-CHD-06**, run both as AILANG inline tests and through the Go bridge
- [x] Mutation-tested: break the threshold comparison and the no-skip guard, and watch the tests fail (memory: mutation-test via a scratchpad copy)
- [x] `Load()` works with cwd outside the repo (the embedded copy is materialised to a temp dir), and fails loudly, not with a fallback, when the materialised module is corrupt
- [x] `ailang check internal/mission/policy/intents.ail` is clean; `make test-changed` and `make lint` pass

**Risks:** the embedded module imports stdlib that needs a manifest. Mitigation: copy the feedbackgate pattern, which embeds `ailang.toml` and the lockfile too.

### M2_INTENT_ROWS: intent rows replace the six flags (W2 shim) ✅

**Goal:** The tier is set per (agent, intent, kind[, target]), and today's six flags are *derived* from rows for one release.
**Estimated:** 220 + 130 tests = **350 LOC**. Duration: 1.5 days. **Depends:** M1.

**Tasks:**
- `internal/coordinator/agent_registry_intents.go`, the companion file (the registry is at 774 lines):
  - `IntentRow{Intent, Kind, Target, Tier}`;
  - `AgentConfig.Intents`;
  - `RowsFromFlags(agent)`, the lossless mapping table in the design doc's W2 section;
  - `FlagsFromRows(rows)`.
- Loading rules:
  - an agent with explicit `intents:` gets its flags derived from them;
  - an agent without gets rows derived from its flags;
  - an agent declaring both, inconsistently, is a load error.
- `autonomy_router.go`: `AdjustAutonomyForChangeClass` becomes a lookup of the `pkg.bump.{A,B,C}` rows.
- `internal/coordinator/testdata/live_flags.yaml`: **only** `id` plus the six flag fields for the 49 agents in `ailang-multivac/config/config.cloud.yaml`, extracted by a script. The ailang repo is public, so no other config content goes in.

**Acceptance Criteria:**
- [x] For every one of the 49 agents, the derived flags equal the configured flags. For `pkg-*` agents, each (agent, change class) equals what `AdjustAutonomyForChangeClass` returned before the change, captured as golden values before editing — **TST-CHD-05**
- [x] An inconsistent `intents:` plus flags declaration is a load error that names the agent
- [x] `make test-changed`, `make lint` and `make check-file-sizes` pass

**Risks:** the router's prior output is not captured before the edit. Mitigation: the first task is writing the golden test against the *unchanged* router.

### M3_WRITE_INTENT_CORE: write-intent record, key and ledger claim (W1 Phase 1) ✅

**Goal:** The coordinator's own outward effects become `WriteIntent` records with an idempotency key, claimed in the finalisation ledger before they execute. The effects in scope are approval card, handoff and completion message.
**Estimated:** 250 + 120 tests = **370 LOC**. Duration: 1.5 days. **Depends:** M1.

**Tasks:**
- `internal/coordinator/write_intent.go`:
  - the `WriteIntent` struct (kind, task_id, intent, target, precondition, payload hash, key);
  - `Key() = sha256(task_id‖kind‖target‖payload_hash)`;
  - `Intake()` schema check, which returns `intent_malformed`;
  - an append-only intent log next to the ledger.
- `finalization_ledger.go`: claim the write-intent key alongside the effect. A replay finds `done` and returns the stored outcome.
- Route `EffectApproval`, `EffectHandoff` and `EffectCompletionMsg` through `WriteIntent` + `policy.Decide`. Today's behaviour is unchanged, because the M2 rows reproduce today's flags.

**Acceptance Criteria:**
- [x] Replaying an intent whose key is already `done` executes nothing and returns the stored outcome — **TST-CHD-01**
- [x] The existing handoff-identity and finalisation tests pass unchanged; any assertion that has to change is reported in the milestone notes, not silently edited
- [x] `make test-changed` and `make lint` pass

**Risks:** a second idempotency mechanism beside `HandoffMessageID`. Mitigation: the key derivation *reuses* the HandoffMessageID scheme for `Handoff`, and the test asserts that the two are equal.

### M4_PR_INTENTS: OpenPR and MergePR through eligibility and read-back (W1 Phase 2) ✅

**Goal:** PR creation and merge pass intake, a **live** eligibility check, approval, a read-back and record-and-reconcile compensation. The landed-card and PR-verdict logic moves into eligibility; the sweeps stay as report-mode safety nets.
**Estimated:** 280 + 140 tests = **420 LOC**. Duration: 2 days. **Depends:** M3.

**Tasks:**
- `internal/coordinator/write_intent_workflows.go`: a catalog entry per kind (steps, read-back, compensation), filled for `OpenPR` and `MergePR`.
- Eligibility facts, gathered in Go and decided in AILANG:
  - PR still open, head SHA unchanged;
  - branch ahead;
  - changed files ⊆ declared `artifact_patterns` (moved from `pr_reconcile.go`);
  - already landed (moved from `daemon_landed_cards.go`).
- A failure on a *read* is `outcome_unknown` (retry), never `ineligible_*` (design doc Risks).
- The read-back after the merge confirms the merged state. Compensation records `outcome_unknown` and never deletes a branch.

**Acceptance Criteria:**
- [x] An `OpenPR` whose branch's PR already merged is refused `ineligible_already_landed` and routed HardNo — **TST-CHD-02**
- [x] A GitHub read error during eligibility yields `outcome_unknown`, not `ineligible_*`
- [x] `pr_reconcile.go` and `daemon_landed_cards.go` call the moved eligibility functions, so one implementation remains; the existing tests for both pass
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).** Deviation: the job keeps opening PRs and reports its decisions in the completion (`TaskCompletion.Intents`), which the finaliser adds to the ledger. Moving PR creation into the coordinator would change both sides of the job/coordinator contract at once, so a new job deployed before a new coordinator would push work nobody opens a PR for. There is no separate `write_intent_workflows.go` catalog: the steps live in `GateJobIntent` (approval, then live eligibility, then exec), and the read-back lives in each exec. The docs-only floor and the code-mode gates stay in `maybeEnableAutoMerge`, as the effect's own preconditions, behind the policy's scope check.

### M5_CHILD_READONLY: read-only child credential; wrapper push as an intent (W1 Phase 3, D3) ✅

**Goal:** The agent child cannot push; the wrapper's push is a `PushBranch` intent and the only write path.
**Estimated:** 140 + 110 tests = **250 LOC**. Duration: 1 day. **Depends:** M3.

**Tasks:**
- `internal/config/executor.go`:
  - default `AILANG_CHILD_GIT_CREDENTIALS` = `none`;
  - a new `read` mode, whose read-only token comes from a **new** registry env var, `AILANG_CHILD_GIT_READ_TOKEN`, registered in the `internal/config` Registry (forbidigo forbids a raw `os.Getenv`);
  - an unknown mode stays an error.
- `cmd/ailang/coordinator_cloud_executor.go` `childGitCredential`:
  - `read` writes the read token into the same URL-scoped credential file;
  - `read` without a token refuses the dispatch with `ineligible_child_credential`;
  - it **never** falls back to `GITHUB_TOKEN`.
- `cmd/ailang/coordinator_cloud_task.go`: the wrapper's push is filed as `PushBranch` through M3/M4. The existing push-verify read-back becomes the intent's read-back.

**Acceptance Criteria:**
- [x] The default mode writes no credential file and sets no child git credential config. `read` mode writes a file holding the read token and **not** `GITHUB_TOKEN`. `read` with no token refuses with `ineligible_child_credential`. The wrapper's own push still lands and opens the PR (extend the `coordinator_cloud_selfpush_test.go` harness, which uses a local bare remote) — **TST-CHD-03** (local half; GitHub refusing the push is the post-sprint dev-plane smoke)
- [x] No secret value appears in any test or log output
- [x] `make test-changed` and `make lint` pass; the new env var shows up in the config registry listing

**Done (2026-12-01).** `repo` mode is kept as an explicit rollback lever, and is deleted once `read` is rolled out. The env-var reference is regenerated (`make docs-env`).

### M6_HARM_CLASS: harm class and harm-weighted cost (W4) ✅

**Goal:** Every new banked row carries `harm_class`, set mechanically from observable outcomes. The weekly report shows harm-weighted cost per verified success.
**Estimated:** 200 + 120 tests = **320 LOC**. Duration: 1.5 days. **Depends:** M1 (the `HarmClass` ADT).

**Tasks:**
- `internal/eval_harness/harm_class.go`: `ClassifyHarm(row facts)`, implementing the doc's W4 table. Additive beside `error_category`; historical rows are never re-banked.
- `harm_class` on the coordinator task's result and on eval rows.
- `internal/coordinator/shadow_weekly.go`: the harm-weighted cost column, (run cost + Σ weight × count) / verified successes, with D4's weights.

**Acceptance Criteria:**
- [x] Rows fixtured per class get the right class; an H3-capable intent cannot be promoted past `propose` — **TST-CHD-07** (`TestHarmClassPerFixtureAndH3BlocksPromotion`, plus `TestLogBanksHarmClass` and `TestFinalizeRecordsHarmClassPerOutcome` for the two observers)
- [x] The weekly post golden test includes the harm-weighted column beside cost per success (`testdata/shadow_report.golden.md`, `TestShadowReportHarmWeighted`)
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).**

The rule lives in the policy module (`classifyHarm`, `worseHarm`, `h3Possible`, `h2AttendedHours`). `eval_harness/harm_class.go` only reads facts. Deviations:

- **No schema change.** The coordinator records the class in the task's finalisation ledger (`harm_class` entry), not a new task column. The ledger is already the task's one record, and both stores carry it as JSON.
- **The column is in `shadow_report.go`, not `shadow_weekly.go`.** The weekly post renders the report's Markdown.
- **Two units, not one.** The KPI is reported as dollars plus attended hours: D4 prices H2 in hours, and no dollar rate for an hour was ruled.
- **H0 adds no extra weight.** Its harm is its run cost, which the run-cost term already counts.

Observable today:

- Eval rows: pass or not (`none`/`H0`).
- Tasks: outcome, and credit-cap overrun (`H1`).
- H2 and H3 happen after the run. M7 records them with `RecordHarm`, which only ever raises the class.

### M7_LADDER_WIRING: promotion proposals and automatic demotion (W2, D1) ✅

**Goal:** The ladder actually moves. The policy files promotion proposals as cards on the `user` approvals surface; demotion happens automatically.
**Estimated:** 200 + 110 tests = **310 LOC**. Duration: 1.5 days. **Depends:** M1, M2, M6.

**Tasks:**
- `internal/coordinator/intent_ladder.go`:
  - gather evidence per row (shadow agreement, decided proposals, harm events);
  - call `policy.PromotionDue`; when it is due, file **one** proposal card with the evidence attached;
  - a rejected proposal is recorded with its reason, and is not re-proposed until new evidence arrives.
- Demotion triggers: an H2/H3 attributed to the row, k consecutive `outcome_unknown`, the quota PAUSE.
- The row change is persisted and written to the intent log ("who, under which rule").

**Acceptance Criteria:**
- [x] Evidence at N files exactly one proposal, and the row does not move until it is approved. An H2 demotes one tier with no human. A rejected proposal is not re-filed on the same evidence — **TST-CHD-06** (Go/coordinator half): `TestLadderProposesOnceMovesOnlyOnApprovalAndDemotesOnH2`, end to end on the store and registry in `TestLadderProposalCardApprovalAndHarmThroughTheRegistry`
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).**

Files:

- `intent_ladder.go`: the row record.
- `intent_ladder_store.go` and `storage/firestore/coordinator_ladder.go`: the store, one JSON document per row in both backends.
- `intent_ladder_apply.go`: the registry swap, `RecordLadderEvent`, the proposal card.
- `intent_ladder_daemon.go`: the evidence sources and the tick.
- `cmd/ailang/coordinator_ladder.go`: `coordinator ladder list|approve|reject|harm`.

Deviations and decisions:

- **The proposal card is a `user` inbox request, not an approval-request record.** The approval path requires a task in `pending_approval` and merges worktrees, so a promotion there would have needed a branch through the merge path.
- **A rejection spends its evidence.** "Not re-proposed until new evidence arrives" means a fresh window of N. Every tier change also starts a fresh window.
- **The row's log is the intent log for row changes.** Each entry records who, under which rule.
- **v1 ladders the agent-wide rows only.** `pkg.bump.*` rows are chosen per message and are not laddered yet.

Evidence wired today:

- an answered approval card counts for the `approval_card` row at `propose`;
- graded shadow comparisons count for rows at `shadow` (no config row is at `shadow` today);
- the job's intent results feed the `outcome_unknown` streak;
- `ladder harm` records an H2/H3 by hand.

Not wired:

- **The quota PAUSE.** It lives in the rig's mission loop, not the coordinator. The pause and resume events exist and are tested.
- **Detecting reverts or a red `dev` automatically.** Reported by hand for now.

### M8_CLEAN_END: a capped run ends escalated, not failed (W6) ✅

**Goal:** `finish_reason=length`, `step_exhausted`, `cost_killed` and token cap all end a task `escalated` with reason `cap_reached`. A claude run gets a resumed final turn that writes handoff notes.
**Estimated:** 170 + 100 tests = **270 LOC**. Duration: 1 day. **Depends:** M1.

**Tasks:**
- Map each harness's cap signal to `cap_reached`. Signals are parsed in `internal/executor/{claude,codex}` and motoko's parser (V26).
- claude: on cap, run one `--resume <sessionId>` turn capped at 4k tokens, with a fixed "write handoff notes" prompt, and attach the notes to the task.
- codex, pi, opencode, motoko: `escalated/cap_reached` with no notes. Record in the milestone notes which of them could resume; that is the V26 spike, done as reading only.

**Acceptance Criteria:**
- [x] Simulated capped claude and pi runs both end `escalated/cap_reached`; the claude run carries notes from the resumed turn and the pi run carries none — **TST-CHD-09**. Job half: `TestCappedRunsEscalateAndOnlyClaudeWritesNotes`. Coordinator half: `TestCappedCompletionEndsEscalatedNotFailed`.
- [x] No capped run ends `failed`: covered on the cloud path, the local daemon path (`TestLocalExecuteTaskEscalatesACappedRun`) and the published status (`TestJobCompletionStatus`).
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).**

Decisions:

- **`escalated` is a real task status, not `blocked`.** The PR reconcile closes a blocked task's PR ("never started"), and a capped run's branch holds real work.
- **The status tables say how every consumer treats it:** PR leave, dedup suppress, completion arrival allowed, observatory not-success.
- **On the wire, the job sends Status `failed` plus `cap_signal`/`handoff_notes`.** An older coordinator therefore records what it always did, instead of dropping an unknown status. That is the M-TASK-STATUS-TRUTH S2 hazard.
- **A capped run's work is now committed and pushed, with no PR.** Before this, it was lost when the executor returned an error. With no error string, it was published `completed` and opened as a PR.
- **No notes turn after a cost cap on the credit lane:** that lane's cost cap is a hard money ceiling.

V26 spike (read only):

- **claude:** resumes (`--resume`) and advertises `CapSessionResume`.
- **opencode:** already passes `--session <id>` on a resumed task, but does not advertise the capability, and its session store is not kept past the job.
- **pi:** writes sessions under a per-task `--session-dir` with an id, so a resume is plausible. Nothing resumes today.
- **codex, motoko:** no resume path.
- **managed_agents:** advertises resume, but is not a lane harness.

Only claude is enabled (`handoffNotesHarnesses`).

### M9_SHIFT_FACTS_HEADER: versioned shift-facts header (W6, D5) ✅

**Goal:** Every dispatched prompt starts with a header generated from the intent row. The header covers intent, tier, what is graded and by whom, shadow status and caps. Its version is banked on the run.
**Estimated:** 150 + 90 tests = **240 LOC**. Duration: 1 day. **Depends:** M2.

**Tasks:**
- `internal/coordinator/shift_facts.go`: `HeaderFor(row, shadow bool) (text, version)`.
- **Symmetric headers (D5):** a primary is told its run may be compared with another harness's; the only asymmetric line is the shadow's "your output will not land".
- Inject into the system role, per memory: teaching goes in the system role.
- Bank `header_version` on the task and on the `ShadowComparison`.

**Acceptance Criteria:**
- [x] Golden headers for primary and shadow differ only in the "will not land" line (`TestShiftFactsGoldenPrimaryAndShadowDifferOnlyInWillNotLand`, `testdata/shift_facts_{primary,shadow}.golden.txt`)
- [x] `header_version` is banked on each run and comparison: completion (`TestHeaderVersionIsBankedOnTheRun`), task ledger and both comparison sides (`TestFinalizeShadowComparisonBothSides`)
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).**

The header is built at dispatch from the trusted registry (`HeaderFor(agent, shadow, caps)`). It is recomputed for the shadow in `shadowDispatchParams`, sent as `AILANG_SHIFT_FACTS{,_VERSION}`, and delivered by the job.

The system-role decision:

- The claude executor delivered `SystemPrompt` as `--system-prompt-file`, which REPLACES Claude Code's default system prompt.
- Cloud claude tasks had no `SystemPrompt`, so using it would have stripped the harness's tool instructions.
- A new `Task.AppendSystemPrompt` and `CapAppendSystemPrompt` deliver it as `--append-system-prompt-file` instead.
- Executors without the capability get the header ahead of the directive, as they already do with system text.

The version is banked from what the job reports, not from what was dispatched, so an older job that ignored the header banks none.

Gaps:

- The local daemon path builds its own system prompt and gets no header.
- The primary-dispatch call site in `dispatchTasksCloud` has no test, because reaching `Dispatch` needs the Pub/Sub harness. The shadow and env seams are tested.
- TST-CHD-10, the before/after on the shadow stream, stays post-sprint and attended.

**Not in this milestone:** TST-CHD-10, the `eval-paired` A/B. It spends money on real evals, so it runs attended after the sprint (see Post-sprint).

### M10_BOUNDED_AWAITS: every wait has a deadline (W6) ✅

**Goal:** A write intent that waits (`await: ci_green`) carries `await_until`: default 2h for CI, at most 24h. The GitHub watcher resumes it when the condition holds; at the deadline the backstop sweep resolves it `await_deadline_exceeded`.
**Estimated:** 150 + 90 tests = **240 LOC**. Duration: 1 day. **Depends:** M3, M4.

**Acceptance Criteria:**
- [x] An intent with `await_until` in the past and the condition unmet resolves `await_deadline_exceeded`, routes to System and dispatches no follow-up. An intent with no `await_until` is refused at intake — **TST-CHD-12**: `TestAwaitPastDeadlineResolvesExceededWithNoFollowUp`, `TestWaitWithoutDeadlineIsRefusedAtIntake`
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).**

The rules are in the policy module: `awaitDefaultMinutes` (ci_green 120), `awaitMaxMinutes` (1440), `awaitIntake`, `awaitSettle`.

Deviations:

- **The landed-card sweep settles the waits, not the GitHub watcher.** The watcher polls issue labels; the sweep already reads each pending card's PR state. No new store: the wait lives on the intent's ledger record, as the design says.
- **Resuming does not dispatch a new follow-up task.** For today's only wait (an armed auto-merge), the follow-up is the existing merged-PR → card → handoff flow, which runs unchanged once the wait is met.
- **There is no exception-queue store yet.** An exceeded wait is recorded on the ledger with its reason code and logged as `EXCEPTION queue=system`; M11's histogram reads the codes.

Gaps:

- The sweep covers tasks in `pending_approval`.
- The job's auto-merge call site is untested (it needs a GitHub call). The shared `WithCIAwait` and the `prs` path are tested.

### M11_HISTOGRAM: the weekly top 10 reason codes (W7) ✅

**Goal:** The weekly post lists the top 10 reason codes across the exception queue, declines and `error_category`. Each has its owner lane (PROGRAM.md §4) and harm-weighted cost. A code that stays in the top 10 for three weeks with no linked doc or issue is flagged.
**Estimated:** 120 + 80 tests = **200 LOC**. Duration: 0.5 days. **Depends:** M1, M6.

**Acceptance Criteria:**
- [x] A fixtured week builds the top 10 with owner lanes, and a code stuck for 3 weeks is flagged — **TST-CHD-11**: `TestReasonHistogramTopTenLanesAndStuck`, golden `testdata/weekly_histogram.golden.md`
- [x] `make test-changed` and `make lint` pass

**Done (2026-12-01).**

`reason_histogram.go` builds the histogram from tasks and their ledgers. `ownerLane` and `trackedBy` live in the policy module.

Deviations:

- **Most coordinator codes are fleet machinery, which §4 does not cover.** They say `fleet` instead of being forced into a lane. Only `cap_reached` maps to a §4 lane (motoko extension).
- **"error_category" here is the coordinator's failure class** (`error:transport|model`). Eval rows' `error_category` lives with the eval results, out of the coordinator's reach.
- **There are no declines yet.** No agent emits `DECLINED:`, and nothing would count one.
- **The Monday post now also goes out when nothing is shadowed but the week had codes.**

### M12_MESSAGE_INTENTS_DOCS: message intents and documentation (W1 Phase 4) ✅

**Goal:** `SendMessage` and `PostComment` go through the write-intent path, so all eight kinds are routed. The coordinator guide documents intent rows, tiers and reason codes.
**Estimated:** 150 + 80 tests + ~150 lines of docs = **380**. Duration: 1 day. **Depends:** M3.

**Acceptance Criteria:**
- [x] All eight kinds pass intake, eligibility, idempotency and approval, and replaying any of them executes nothing twice — **TST-CHD-01** extended over all kinds: `TestEveryKindPassesTheGateOnceAndReplaysWithoutExecuting`
- [x] The `docs/docs/guides/coordinator.md` section on intent rows, tiers and reason codes exists, with its examples tagged or passing `make check-doc-samples` (YAML only; the gate passes)
- [x] The changelog fragment covers all milestones; `make check-changelog` passes

**Done (2026-12-02).**

- **`send_message`:** the coordinator's "approval needed" notice is a `send_message` intent, keyed by its message id.
- **`post_comment`:** every TaskChain issue comment is a `post_comment` intent on the task's ledger (`TaskChain.postComment`).
- **Eligibility** is the policy module's new `eligibleMessage`. The ledger gate gained the eligibility step `GateJobIntent` already had, read after approval and just before the effect.
- **Tests:** 14 of 14 mutants caught.

Deviations:

- **Both kinds run at a fixed `NoticeTier = act`, not the agent's row.** A notice to a person is itself the proposal (as `OpenPRTier`). With no row declared, an agent's row would be `propose`, which would hold every notice and comment for approval.
- **An agent's own in-run sends are not routed** (`ailang messages send`, `gh issue comment` from inside the job). The job has no hook between the agent's tool call and the effect. Routing them means the wrapper owning the outbound channel, as D3 did for pushes. This is the one remaining gap in "all eight kinds routed": every kind goes through the gate, but not every sender does yet.
- **`ApprovalNoticeInbox` never returns an empty inbox.** Its fallback is `approvals`, so the old `inbox == ""` early return was dead code. The eligibility read (`InboxKnown`) is the check that keeps holding if that resolver changes.

## Success Metrics

- TST-CHD-01 to TST-CHD-07, TST-CHD-09, TST-CHD-11 and TST-CHD-12 pass in `make test-changed` for their packages.
- The TST-CHD-03 local half passes.
- TST-CHD-10 and the GitHub half of TST-CHD-03 are post-sprint.
- No organ is duplicated: each moved function has one definition, checked by grep in each milestone's notes.
- `make simplicity-audit` shows no regression in the duplicate-symbol count.

## Post-sprint (attended; not executor work)

1. **Read-only credential (GitHub App route, decided 2026-12-02):**
   - Mark chose the org's existing read-only GitHub App (App ID 5553522), not a fine-grained PAT. The read/write platform app (5678273) is never used here, because the job holds the key.
   - Code landed: `read` mode mints a per-task token from that app (`AILANG_CHILD_GIT_APP_ID` plus `AILANG_CHILD_GIT_APP_KEY`). Each token covers one repository, is contents:read only, and expires within 1h. A failed mint refuses the dispatch `ineligible_child_credential`.
   - Done 2026-12-02:
     - The existing 1Password key (`GITHUB_APP_PRIVATE_KEY`, stored on one line; the parser accepts that) is in `ailang-child-git-app-key` (prod) and `ailang-dev-child-git-app-key` (dev).
     - The app is installed on all repos.
     - Live check against GitHub: a token minted for `daneel` reads it; the same token gets "Repository not found" on `sunholo-platform`; ref creation returns 403; `git push` is refused. This is the credential-level GitHub half of TST-CHD-03.
     - Multivac `terraform/child_git.tf` (multivac commit 22971ef) mounts the app key and ID on all 12 executor jobs. Dev is set to `read`; prod is pinned to `repo`.
   - ✅ Dev's first `read` dispatch: see item 2.
   - ✅ Prod switched to `read` 2026-12-15 (multivac 16a645e), once prod images ran v1.0.0:
     - The apply imported the secret and granted both agent lanes access to it; 12 executor jobs now carry the key, the app ID and `read`.
     - The two `*-claude-credit` jobs leave the mode unset, so v1.0.0's default `none` applies: the child gets no git credential at all.
     - The same commit bumped the stale prod `executor_mcp_image_tag` pin from v0.62.3 to v1.0.0. The v1.0.0 promote had rolled the service to `:latest`, so without the bump the apply would have downgraded the public executor.
     - The push touched both terraform and `config.cloud.yaml`, so `config-prod` and `agents-prod` both fired. `config-prod` lost the state lock and failed without changing anything; `agents-prod` handed off to the full pipeline, which applied.
     - Rollback: set `child_git_credentials = "repo"` in prod tfvars and promote.
     - First prod tasks in `read` mode, 2026-12-15 10:05Z: task-80b81f4b and task-3074b701 (`ailang-core-triage`, `sunholo-data/ailang`). Each minted a token, and the wrapper pushed and opened PRs #2768 and #2769. No agent push attempts appear in the logs.
   - Remaining: watch the first day of prod tasks for agents retrying `git push`, and for `ineligible_child_credential` refusals.
   - The mode is job-wide, not per agent: `read` on a job covers every agent it runs. That is harmless for public repos, since the app reads them too, or the app can be installed on all repos.
   - Do all of this **before** the release that ships M5's default flip (design doc Risks).
   - Known limit: tokens expire after 1h. A child that fetches more than an hour into a 2h run gets a 401.
2. **Dev-plane smoke for TST-CHD-03:** ✅ passed 2026-12-02.
   - The task ran as dev execution `ailang-dev-agent-executor-pi-pg589`: task-301771ed on `site-sunholo`, private repo `sunholo-data.github.io`.
   - The job minted a token with app 5553522, scoped to that repo with contents:read only.
   - The child's environment withheld `GITHUB_TOKEN` and `AILANG_CHILD_GIT_APP_KEY`.
   - The child's `git fetch` succeeded.
   - The child's own `git push` was refused: "Write access to repository not granted" (403).
   - The wrapper pushed the branch, verified it on origin, and opened PR #152. The PR was then closed unmerged and its branch deleted.
   - Total cost $0.0053.
   - Seen in passing: every policy load prints a `MOD010 (temp-path)` warning, because the module is materialised under a temp dir. It is harmless noise in job logs.
3. **TST-CHD-10:** an `eval-paired` A/B of the header on one intent, on a quoted budget.
4. **Flag deletion:** the release after next deletes the six derived flags (design doc W2).

## Dependencies

```
M1 ─┬─ M2 ─┬─ M7 ──┐
    │      └─ M9   │
    ├─ M3 ─┬─ M4 ─ M10
    │      ├─ M5
    │      └─ M12
    ├─ M6 ─┬─ M7
    │      └─ M11
    └─ M8
```

Order of execution: M1, M2, M3, M4, M5, M6, M7, M8, M9, M10, M11, M12.

## Open Questions

None. All decisions are ruled, and the agent-resolvable items are listed under Rulings.

### Added — M-COUNTING-HOUSE-DISCIPLINE M1: the fleet's intent policy, in AILANG

- `internal/mission/policy/intents.ail` is the one vocabulary for fleet autonomy:
  - tiers `off | shadow | propose | act`;
  - the eight write-intent kinds;
  - harm classes H0–H3;
  - the closed set of reason codes, each routed to one queue (`hard_no`, `maybe`, `system`) by an exhaustive match;
  - the approval decision per tier;
  - the promotion and demotion ladder.
- The ladder rules:
  - the rule only files a proposal, one tier up and never a skip;
  - the row moves only on an approval (D1);
  - demotion is automatic: one tier on H2/H3 or three consecutive `outcome_unknown`, and `off` on a quota pause.
- The ladder's integer core (`stepDown`, `approvedRank`, `shadowReady`, `proposeReady`) is proved with `ailang verify`.
- `internal/mission/policy` (Go) carries the module inside the binary with `//go:embed`, because the coordinator images have no source tree. It writes the module out at load time and compiles it there. There is no Go copy of any rule: a module that cannot load is an error.

### Fixed — `internal/embed`: a local module that fails the type checker no longer loads

- `Engine.Load` discarded the pipeline's compile error and elaborated the module anyway through `LoadAndEvaluate`, which skips the pipeline's checks (match exhaustiveness, IFC, typed holes). So an embedded AILANG policy with a non-exhaustive match loaded and ran.
- A compile error is now returned whenever the module's source is under the engine's root. The fall-through is kept only for preloaded package modules with no local file.
- Regression test: `internal/embed/load_checks_test.go`.

### Changed — M-COUNTING-HOUSE-DISCIPLINE M2: agent autonomy is intent rows; the five flags are derived

- `AgentConfig.Intents` holds rows of (intent, write-intent kind, optional target, tier).
- **Behaviour today is unchanged.** An agent that declares only the old flags (today's config) gets its rows derived from them at registration. An agent that declares `intents:` gets the five flags (`auto_approve_handoffs`, `auto_approve_handoff_to`, `auto_merge`, `auto_merge_code`, `skip_approval`) derived from the rows.
- Declaring both, inconsistently, is a load error that names the agent, and so is an unknown tier.
- The mapping is lossless over all 49 live agents (`testdata/live_flags_20261125.yaml`).
- `work_tier` is a different axis and is unchanged.
- The flags are deleted the release after next.
- `AdjustAutonomyForChangeClass` treats a package message's class as an intent (`pkg.bump.A/B/C`) and applies that intent's rows. An agent's own rows for the class replace the default table.
- Its output equals the pre-change router's for every flag shape and class. The golden (`testdata/autonomy_router_golden.json`) was committed before the router changed.

### Changed — M-COUNTING-HOUSE-DISCIPLINE M3: handoffs are write intents, decided by the policy

- A handoff edge is now a `WriteIntent` whose idempotency key is its handoff message id. The handoff tier comes from the agent's handoff rows, and the policy module decides whether the edge auto-dispatches (`act`) or waits in the approval card (`propose`).
- The decision, rule and outcome are recorded under `intent:<key>` in the task's finalisation ledger. A replayed key executes nothing and returns the stored outcome.
- `AgentConfig.AutoApprovesHandoffTo` is now the single policy-backed answer for every caller: finaliser, daemon completion, approval-time handoff and boot recovery.
- If the policy cannot answer, the edge is held for approval and the failure is logged. Holding sends the decision to a human, the safe direction; it never dispatches.
- `skip_approval` maps to `(approval_card, act)`. The design doc's first mapping ("every kind act") over-stated it: the flag never auto-approved a handoff or a merge.

### Changed — M-COUNTING-HOUSE-DISCIPLINE M4: opening and merging PRs are write intents, with live eligibility

- The policy module decides PR eligibility (`eligiblePR`) from facts Go reads immediately before the effect:
  - open_pr: already landed → not ahead;
  - merge_pr: already landed → head moved → not ahead → files outside the declared `artifact_patterns`.
  - A read that failed is `outcome_unknown` (retried), never an `ineligible_*` refusal.
- The cloud job opens the PR and enables auto-merge under `GateJobIntent`.
  - It no longer opens a PR for a branch whose PR already merged (`ineligible_already_landed`, routed to `hard_no`), and that is not a task failure.
  - Auto-merge is recorded as held when the agent has no auto-merge grant.
  - The job sends its decisions home in a new optional completion field, `intents`. The finaliser adds them to the task's ledger under `intent:<key>`. Either side can deploy first: an older coordinator ignores the field, and an older job sends none.
- `ailang coordinator prs --apply` and the approval-time PR reconcile merge under the same gate:
  - they re-read the PR just before merging;
  - they read it back afterwards (`merged`, or `merge_pending` while `--auto` waits on checks; a failed read-back is `outcome_unknown`);
  - they record the result in the task's ledger.
  - Compensation never deletes a branch.
- One implementation remains of each check:
  - `coordinator.FilesOutsidePatterns` serves both `DecidePR` and the job's auto-merge check;
  - `coordinator.LookupSettledPR` (was `lookupSettledPRREST`) serves both the landed-card sweep and the job.
- The job keeps opening PRs, rather than the coordinator. Moving it would change both sides of the job/coordinator contract together, and a new job deployed before a new coordinator would push work that nobody opens a PR for.

### Changed — M-COUNTING-HOUSE-DISCIPLINE M5: the agent child holds no push credential; the job's push is the only write path (D3)

- **`AILANG_CHILD_GIT_CREDENTIALS` now defaults to `none`** (was `repo`). A cloud job's agent child gets no git credential at all; the job clones, pushes and opens the PR.
- New `read` mode: the child gets a 0600, URL-scoped credential file holding the new **read-only** `AILANG_CHILD_GIT_READ_TOKEN`.
  - `read` without that token refuses the dispatch (`ineligible_child_credential`).
  - It never falls back to `GITHUB_TOKEN`.
- `repo` (the child gets `GITHUB_TOKEN`, URL-scoped) stays selectable as the rollback lever, and is deleted once `read` is rolled out.
- **Before the release that carries this:** agents whose child must fetch a private repository need `read` mode and the read token (post-sprint step in the sprint plan).
- The job's push is a `push_branch` write intent. The existing check that the remote ref equals HEAD is its read-back, and the record goes home in the completion's `intents`.

### Added — M-COUNTING-HOUSE-DISCIPLINE M6: harm class on every new result, and harm-weighted cost per verified success (W4, D4)

- **`harm_class`** (`none`, `H0`–`H3`) records what a run cost beyond its own spend. It sits beside `error_category`, which records why a run failed.
  - The rule is `classifyHarm` in the policy module (`internal/mission/policy/intents.ail`): the worst observed class wins.
  - An absent value means unclassified: rows banked before this change are never re-banked, and readers must not count them as `none`.
- **Eval rows** get the class at `MetricsLogger.Log`. A row that did not pass (`Passed()`) is `H0`.
  - H1–H3 need facts a row does not carry when it is banked, so eval rows bank `none` or `H0` today.
- **Coordinator tasks** record the class in the task's finalisation ledger (`harm_class` entry), which both stores already persist as JSON.
  - Only a completed run is clean. `failed`, `no_changes` and `blocked` are `H0`.
  - A guarded credit-lane agent that spends past `credit_max_cost_usd` is `H1`, with the overrun recorded as the amount misspent.
  - A later event can raise the class and never lowers it (`RecordHarm`). The ladder (M7) uses this to record reverts and other after-the-fact harm.
- **Shadow comparisons** carry each side's class.
- **The weekly shadow report** has a new "Cost per verified success" section, showing cost per success and the harm-weighted figure beside it:
  - the harm-weighted figure is (run cost + H1 misspent) per success, plus D4's 4 attended hours per H2;
  - dollars and hours are reported side by side, because no dollar rate for an attended hour was ruled;
  - H3 has no weight and is flagged as blocking.
- `policy.H3Possible(kinds)` is true when an intent includes `send_message` or `post_comment`; such an intent is never proposed past `propose`.
- `policy.Shared()` is the process's one loaded policy. The coordinator and the eval harness share it.

### Added — M-COUNTING-HOUSE-DISCIPLINE M7: the autonomy ladder moves (W2, D1)

- **Each agent-wide intent row now has live state**: its tier, the evidence gathered since it last moved, any promotion proposal, and a log of every change saying who made it and under which rule.
  - Stored as one JSON document per row, in SQLite (`intent_ladder` table) and in Firestore (`intent_ladder` collection).
  - The rules are the policy module's: `promotionDue`, `applyApproval`, `demote`.
- **Promotion (D1).**
  - When the rule is met, the coordinator files **one** proposal card on the `user` inbox. It shows the evidence and the two commands that answer it.
  - The row moves only when the operator approves: `ailang coordinator ladder approve <row> <proposal>`.
  - A rejection (`ladder reject … --reason`) is recorded with its reason and spends the evidence. The rule files again only after a fresh window reaches the threshold.
  - Unattended sessions (mission controller, coordinator task) are told a promotion is not theirs to answer.
- **Demotion: automatic, one tier, no human.**
  - An H2/H3 attributed to the row. `ladder harm <task> H2|H3 --kind …` records one after the fact, such as a revert, and raises the task's harm class too.
  - Three consecutive `outcome_unknown` results on the job's intents.
  - A pause event, which drops the row to `off` and restores it on resume. Nothing in the coordinator raises it yet: the quota PAUSE lives in the rig's mission loop.
- **Evidence sources:**
  - an answered approval card counts as a decided proposal for the agent's `approval_card` row while that row is at `propose` (it counts as "unchanged" only for a first-iteration approval);
  - graded shadow comparisons count for rows at `shadow`;
  - the job's intent results feed the `outcome_unknown` streak.
  - Every event is counted once (keyed), and only inside the row's current window.
- **A moved row reaches the decisions.** The registry swaps in the agent with the row's tier and re-derives the five autonomy flags, so every flag reader sees the ladder's tier. It does this at start-up and every five minutes, picking up decisions made from another machine.
  - `handoffTier` now returns the deciding row's own tier: the target's row, else the every-target row. So a demoted or paused grant is decided at `propose` or `off`.
  - A config edit wins over the ladder's record.
- `ailang coordinator ladder list [--json]` shows every row.

### Changed — M-COUNTING-HOUSE-DISCIPLINE M8: a capped run ends escalated, not failed (W6)

- **New terminal task status `escalated`, reason `cap_reached`.** A run that stopped on a cap ends here, for every harness:
  - output truncated at the token cap (`length`);
  - out of turns or steps (`step_exhausted`, including claude's `max_turns`);
  - a cost budget (`cost_killed`);
  - the cumulative-token ceiling (`token_cap`).
  - `executor.CapSignal` is the one place that says which finish reasons are caps. Timeouts, idle kills and crashes stay failures.
- **The cloud job keeps a capped run's work.** It commits and pushes the task branch but opens no PR for unfinished work.
  - Before this, a capped run that returned an error lost its work with the container.
  - A capped run with no error string was published `completed` and opened as a PR.
- **Handoff notes.** On claude, one resumed turn (`--resume <session>`, output capped at 4096 tokens, 10-minute limit) writes notes for whoever picks the work up.
  - No notes turn after a cost cap on the guarded API-credit lane, where it would spend past a hard budget.
  - codex, pi, opencode and motoko escalate without notes.
- **Deploy order is safe.** The job reports the cap as facts beside its status (`cap_signal` and `handoff_notes` on the completion, status still `failed`). A coordinator that predates the fields records the run as it always did; this one ends it `escalated`.
- **The escalation is recorded:** in the task's finalisation ledger (`escalation` entry), and in the stage error, which names the cap and carries the notes.
- **How other code treats `escalated`:**
  - the PR reconcile leaves its branch;
  - dedup suppresses an identical request;
  - the observatory maps it to its not-success bucket;
  - an evaluator that hits a cap gives an UNAVAILABLE verdict.
- **The local daemon path** escalates capped runs too and keeps the worktree. It has no notes turn.

### Added — M-COUNTING-HOUSE-DISCIPLINE M9: a versioned shift-facts header on every dispatched run (W6, D5)

- **Every cloud dispatch now carries a short header of the run's facts**, generated from the agent's intent rows (`coordinator.HeaderFor`):
  - what happens to its work (proposer, or no approval card / auto-merge);
  - what checks it (CI, the evaluator, a person);
  - whether it may be compared with another harness's run;
  - its limits, including that reaching one ends the run escalated, not failed.
- **D5:** a shadow's header differs from the primary's by one line only, "Your output will not land". A golden test enforces this.
- **The wording is versioned (`sf-1`).** A test pins the rendered text's hash to the version, so a wording change fails until the version is bumped.
- **Delivered in the system role.**
  - Claude Code gets it with `--append-system-prompt-file`, added to its own system prompt, never replacing it. This uses the new `Task.AppendSystemPrompt` and capability `CapAppendSystemPrompt`.
  - Other harnesses get it ahead of the directive, which is where they put system text anyway.
  - New job env vars: `AILANG_SHIFT_FACTS`, `AILANG_SHIFT_FACTS_VERSION`.
- **`header_version` is banked as the job reports it.**
  - On the completion.
  - On the task's finalisation ledger (`shift_facts` entry).
  - On both sides of every shadow comparison.
  - Absent means the run had no header: every run before this, an older job, and a deterministic path that called no model.

### Added — M-COUNTING-HOUSE-DISCIPLINE M10: every wait has a deadline (W6)

- **A write intent whose effect completes later carries `await` and `await_until`.**
  - Today that means an auto-merge armed by the job, or a `coordinator prs` merge left `merge_pending` by `--auto`: GitHub merges once CI is green.
  - The rules live in the policy module: `ci_green` defaults to a 2h deadline, and no wait may exceed 24h.
- **Intake refuses a waiting intent without a valid deadline** (`await_missing_deadline`), in both gates, through one shared intake.
- **The wait is recorded only when the effect actually ran and is waiting.** A hold, a refusal, a failure or an immediate merge records none.
- **The coordinator's landed-card sweep settles the waits on each pending card**, since it already reads the PR there:
  - merged meets the wait;
  - closed ends it;
  - open past the deadline resolves `await_deadline_exceeded` on the intent's ledger record, logs it as a system-queue exception, and dispatches nothing.

### Added — M-COUNTING-HOUSE-DISCIPLINE M11: the weekly top 10 reason codes (W7)

- **The Monday post to the `user` inbox now lists the week's top 10 reason codes.** Each row shows count, tasks, queue, owner lane, harm-weighted cost, and the doc or issue tracking it.
- **Where the codes come from, for the tasks of the last 7 days:**
  - the reason codes on their write-intent records (the exception queue as the ledger holds it);
  - escalations (`cap_reached`);
  - failures (`error:transport` / `error:model`, via `ClassifyFailure`).
- **Owner lanes** (`ownerLane`, policy module) use PROGRAM.md §4's terms where one fits. Fleet machinery says `fleet`. An untriaged model failure says `unrouted`. The match over reason codes is exhaustive, so a new code cannot exist without an owner.
- **A code in the top 10 three weeks running with nothing tracking it is flagged ⚑.** The `trackedBy` table lives in the policy module. The three weeks are recomputed from the tasks, so the flag keeps no state of its own.
- **The post goes out when either part has something to say.** Previously it went out only when some agent was shadowed.

### Changed — M-COUNTING-HOUSE-DISCIPLINE M12: the coordinator's notices and issue comments are write intents; all eight kinds are routed

- **The "approval needed" notice is a `send_message` intent**, keyed by its message id, so the ledger and `PutMessageIfAbsent` share one identity.
  - Its eligibility is a live read: an agent serves the inbox, it is declared human-triage, or it is the `approvals` inbox. Otherwise it is recorded `ineligible_inbox_unknown` on the ledger, where the weekly histogram sees it.
- **Every comment the staged GitHub pipeline posts on an issue is a `post_comment` intent** on the task's ledger.
  - A re-run stage hook no longer posts the same comment twice.
  - A comment that names no issue is refused `intent_malformed`.
  - A failed post stays pending and is posted by the next run.
- **The rule is the policy module's new `eligibleMessage`.** A failed read is `outcome_unknown`, as for a PR.
- **Both run at tier `act` (`NoticeTier`).** A notice to a person is itself the proposal, as opening a PR is.
- **The ledger gate gained the eligibility step** the job's gate already had. It reads live state after approval and just before the effect, and records an ineligible intent as refused without executing it.
- **Not yet routed:** a message or comment an agent sends itself from inside its run (`ailang messages send`, `gh issue comment`). Routing those means the job wrapper owning the agent's outbound channel, as it does for pushes since M5.
- **Docs:** the coordinator guide has a new section, "Intent rows, tiers and reason codes".

### Added — read-mode child credentials minted by a read-only GitHub App

`AILANG_CHILD_GIT_CREDENTIALS=read` can now mint the agent child's token per task from a GitHub App holding contents:read only (`AILANG_CHILD_GIT_APP_ID` plus `AILANG_CHILD_GIT_APP_KEY`, the PEM key from Secret Manager), instead of sharing one long-lived `AILANG_CHILD_GIT_READ_TOKEN`. Each token covers the task's repository alone, asks for contents:read only, and expires within the hour, so nothing needs rotating. A token GitHub reports with any wider permission is refused. The app takes precedence when both are set. A failed mint (app not installed on the repository, unusable key, GitHub error, non-github.com repository) refuses the dispatch `ineligible_child_credential`; it never falls back to the static token or to `GITHUB_TOKEN`. The key is credential-shaped, so the child never inherits it. The minter is `internal/executor/ghapp.go` (an RS256 app JWT signed with the standard library, no new dependency).

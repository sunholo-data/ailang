# Fleet Mission Log

Append-only, one entry per iteration, newest at the bottom. Charter: [fleet-mission.md](fleet-mission.md).

> **Older entries are ARCHIVED.** This file holds the newest 20. The full record of every
> iteration is in `fleet-mission-log-archive.md`, and a one-line index of ALL of them —
> the thing to grep before picking work, so the loop never repeats itself — is in
> `fleet-mission-index.md`.

## 164 — 2026-12-02 — LANDED #2580 (carrying #2578): D-FLEET-50's temp-path guard and D-FLEET-49's fleet idle fingerprint are on dev as `6b460bdfd`, after dev's `checks` red cleared (`a66b85410`); rebased because the scope guard refused a dev merge, patch-id identical to the judged diff (independent sonnet judge LAND-WITH-CONDITIONS 82%) [HARNESS]

**Pick**: iteration 163's **Next** item 1. Dev's required `checks` is green again, so merge #2580, which carries #2578, then run `make test-launchd-drivers` on the merged origin/dev. D-FLEET-52, which asked whether the fleet may fix that red itself, has been overtaken: attended `a66b85410` archived the superseded finetune doc. The row stays OPEN for Mark.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration164/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` plus 13 resources) matches origin/dev per file at the resolved symlink target. Pin = origin/dev = `a3572ea43`, drift 0.
- 0 allowlisted directives on #2504 (18 comments, whole issue read).
- Self-notices rc 0: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–163.
- Ledger rc 0 (50 rows on origin/dev).
- Tickets: 19, identical to 163's post-resolution set ([diff](fleet-mission-evidence/iteration164/ticket-diff.txt) empty).
- Open fleet PRs #2578 and #2580 (stacked, carrying the 161–163 records), so #2580's branch was this fire's Gate-1 input.
- Dev `a3572ea43`: required `test`, `lint`, `build`, `docs-gate`, `checks` all green; SonarCloud red (not required).

**Did**:
- Merged origin/dev into the branch: clean. Then the fleet pre-push scope guard **refused** the push, because a merge commit's first-parent diff carries dev's own language-core and finetune files. The guard was not routed around (no `--no-verify`, no server-side update-branch).
- Instead, rebased the 12 PR commits from merge-base `433529cd1` onto `a3572ea43`, with no conflicts. The PR's net diff patch-id is `f2cf7b1f…` both before and after, and the tree `6e336e64e` is identical to the merge tree. Force-pushed with lease (`a7042e306` → `0d9f2816c`).
- Local gates on that tree:
  - `make test-launchd-drivers`: all 65 suites passed.
  - `shellcheck-autopush`, `check-planned-status`, `check-changelog` and `check-file-sizes`: rc 0.
- Done-gate dry-runs of the patched driver (`AILANG_DRIVER_PINNED=0d9f2816c`):
  - triage healthy: `lanes=ok`;
  - triage under a simulated Anthropic drought: designer → codex, evaluator → minimax, DRY RUN ok;
  - fleet under a synthetic empty-state HOME: `19 open ticket signature(s) — proceeding`, DRY RUN ok.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 71,351 tok): **LAND-WITH-CONDITIONS 82%** ([judge](fleet-mission-evidence/iteration164/judge.md)).
  - It verified the patch-id, and that dev changed 0 of the PR's 108 files since the old base.
  - It **refuted the dry-runs as proof of the fingerprint path**: the pre-check is skipped under `MISSION_DRY_RUN=1`. The real proof is `test_mission_fleet_idle.sh` (match, change, expiry and failure arms), which is one of the 65.
  - Strongest objection: the fleet fingerprint omits dev HEAD and open PRs, so after a judged NONE a new fleet PR can wait up to the 24-h expiry. This is bounded and within D-FLEET-49 = A's named inputs, so it does not hold the merge.
- PR CI at `0d9f2816c`: 23/23 green, CLEAN. `gh pr merge 2580 --squash --match-head-commit` → **`6b460bdfd`**. Its tree equals the tested tree, so the local 65/65 is a reading of origin/dev itself.
- #2578: commented first (comment count 1 → 2), then closed unmerged, naming the squash SHA.
- Merge CI on dev `6b460bdfd`: see **Landing**.

**Ruled out**:
- Merging dev into a fleet PR branch. The scope guard judges the merge commit's first-parent diff and refuses it. Rebase, then force-push with lease.
- GitHub's server-side `update-branch` to get past that refusal: it would land the same commit the guard just refused, i.e. routing around a guardrail.
- Merging #2578 first and #2580 second: it doubles the CI waits for no gain. #2578's commits are a strict subset of #2580's, so it closed with a pointer instead.
- Resolving any ticket for D-FLEET-49 or D-FLEET-50: neither has a ticket (both were attended rulings).

**Retro lane**:
- Friction 1 (first-hand): the fleet's PR-update move is "rebase, never merge dev", because the scope guard sees a merge commit's first-parent diff. Nothing in Gate 3b says so, and a merge is the natural first try. First instance, so recorded and not yet a skill edit.
- Friction 2 (judge-found): the charter's done-gate says "dry-run healthy and degraded", but `MISSION_DRY_RUN=1` skips every pre-check that runs before the probes (the idle fingerprints). For a pre-check change, the dry-run proves only wiring, and the done-gate should name the suite that drives the pre-check instead. First instance; recorded.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed (both rulings were ticketless).
- Clause 3 MET (19 open).
- Clause 4: **advanced**. The fleet now takes the idle pre-check, so a fire matching the last judged NONE exits before any probe or spawn, once a NONE is judged and recorded.
- Clause 5: preserved. The done-gate ran: surface edited, reach is the push to origin/dev, dry-runs plus the pre-check suite, `make test-launchd-drivers` 65/65, nothing reloaded mid-iteration.

**Validation**: darwin/arm64, bash 3.2.57. `mission_decisions.sh --check` rc 0 on the record branch. STATUS rotation asserted (see the record commit). Closing-keyword scan of #2580's body: 0 hits, and the control fired.

**Landing**: LANDED. Merge `6b460bdfd07ac30fbdb0ed64300d8b6f6bb2e7c3` on dev (#2580, carrying #2578). Push CI on the merge has the required `build`, `checks`, `lint` and `test` all success, and no check red at 20:45Z. (`docs-gate` does not run on a dev push. Non-required Build and Sonar runs were still pending at read time.)

**Next**:
1. The first live fleet fire on `6b460bdfd` must check its driver log for a `cannot read idle fingerprint` line (judge condition 3; a protection-API read failure makes the arm fail open and save nothing). The first NONE fire must confirm that the idle record is written only after a sustained NONE (condition 4).
2. D-FLEET-46 = A: the next ticket in the class is the `509146d24` trio (`executor:codex-credential-collision-drops-automatic-planner-handoffs`, `executor:codex-credential-lease-collision-fails-concurrent-dispatch`, `coordinator:job-retry-success-dropped-after-failed-completion`). Re-check each ticket's own repro at HEAD.
3. Under D-FLEET-50 = A, when a fire has room: validate `ticket resolve --sha` (163's Friction 1).

**Routing evidence**: base=`a3572ea434937d38b5c509ef126fdc0330970260`@2026-12-02T19:50:02Z (Gate 1). Landing base is the same SHA (the rebase target).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. No doc; the code was designed and built at 161 and 162.
- Planner: not spawned. No new plan.
- Executor: not spawned. The landing (rebase, push, merge) is controller bookkeeping on judged code.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 71,351 tok.
- Judge independence: sonnet ≠ opus controller; the generators (161, 162) were codex and opus.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work: nothing to design, plan or build.
- Cost: metered $0.

## 165 — 2026-12-03 — D-FLEET-46 = A re-check: none of the `509146d24` trio is resolvable, because the 11-16 codex-lane fix is inert in prod: the cloud completion path never writes `completed_at`, so a failed task never holds the lane, and T1's exact repro recurred on 2026-11-28 under `v0.64.1` (independent sonnet judge AGREE 90%) [HARNESS]

**Pick**: iteration 164's **Next**. Item 1: confirm this fire's idle fingerprint read. Item 2: under D-FLEET-46 = A, re-check the `509146d24` trio against each ticket's own repro at HEAD before resolving one.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration165/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` plus 13 resources) matches origin/dev per file at the resolved symlink target. Pin = origin/dev = `6b460bdfd`, drift 0.
- 0 allowlisted directives on #2504 (20 comments) or #2445 (30 comments); whole-issue reads, as no watermark files exist.
- Self-notices rc 0: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–164.
- Tickets: 19, the same set as 164.
- Open fleet PR #2630 (`fleet/i164-record`, CLEAN) carries the 164 record, so its branch was this fire's Gate-1 input and this record stacks on it.
- Dev `6b460bdfd`: `CI` and `Build and Release` success; 18 check runs, none red.

**Did**:
- Item 1: this fire's driver log reads `fleet: idle snapshot taken … required=5 red=0`, so the protection-API read succeeded (judge condition 3 from 164). The one `cannot read idle fingerprint` grep hit is the log quoting 164's own instruction, not a driver line. Condition 4 (the first NONE fire) is still unobserved.
- Item 2: `509146d24` is an ancestor of origin/dev and of `v0.64.1`; its lane tests pass at HEAD. Prod logs, however, show T1's exact repro on 2026-11-28 under coordinator revision `ailang-coordinator-00273-m4w` (image tag `v0.64.1`):
  - task-a2ab3af9 (sprint-executor, codex) went `failed` at 14:38:27Z and its Cloud Run retry was running by 14:39;
  - the automatic `handoff:sprint-planner` task-0a62d908 was dispatched at 14:41:02Z with no lane-hold line;
  - both of its attempts died `credential already owned`, and its second completion was skipped as `already in terminal state "failed"` (T3's shape).
- Root cause: `credentialLaneHolder` skips a failed task with `CompletedAt == nil`, and the cloud completion path finalizes via `CompareAndSetTaskStatus`, which writes only `status` in both stores. The fix's test seeds the failed task with `MarkTaskFailed`, which does write `completed_at`, so the test passes on a path prod never takes. Prod data: 40 of the 60 newest failed tasks lack `completed_at`, including all 13 created after 2026-11-04T18:01Z (control: 17 of 20 completed tasks carry it).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 67,383 tok): **AGREE 90%** ([judge](fleet-mission-evidence/iteration165/judge.md)). It confirmed all six claims, and reproduced the root cause by mutation in a deleted temp test: a task failed through the CAS has `completed_at=<nil>` and holds nothing.
- No ticket resolved. The fix (`internal/coordinator/**`, `internal/storage/**`) is outside the fleet allowlist, so it is routed to V1 under D-FLEET-39 A ("an attended or V1 session") with the evidence.

**Ruled out**:
- Resolving T1 on the strength of the merged fix and its green tests: the fix has never fired in prod, and the repro recurred after release.
- Resolving T2 on the in-tick `claimedLanes` map: it serialises only within one dispatch tick, and T2's retryable-contention ask is unbuilt.
- Resolving T3: the terminal-status skip in `pubsub_completion_handler.go` is unchanged at HEAD.
- The 50-row failed-task scan as the cause: both 11-28 tasks are near the top of it.
- A fallback timestamp in `credentialLaneHolder` when `completed_at` is nil: a silent guessed value (CLAUDE.md principle 2). The CAS should write the field.

**Retro lane**:
- Friction 1 (first-hand): D-FLEET-46 = A's "re-check at HEAD that the merged fix covers the repro" reads as a code check, and the code check passes: the fix is merged and its tests are green. Only prod logs showed the fix inert. For a cloud-plane ticket the re-check must include a prod read since the release. First instance; recorded, not yet a skill edit.
- Friction 2 (first-hand): the seam pattern again. The fix tested the lane against a store helper (`MarkTaskFailed`) that the prod completion path does not call. Recorded for the routing note to V1.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. The trio stays open, and correctly: T1 recurred.
- Clause 3 MET (19 open).
- Clause 4: the fleet idle pre-check read succeeded on this live fire; a NONE fire is still unobserved.
- Clause 5: preserved (nothing landed except this record).

**Validation**: darwin/arm64. `mission_decisions.sh --check` on the record branch (see the record commit). STATUS rotation asserted.

**Landing**: record-only, on PR #2630's branch with the 164 record.

**Next**:
1. Check the V1 reply on the codex-lane routing. When a fix that writes `completed_at` on the CAS path lands and is released, re-check T1 and T2 against prod logs after the release, not only at HEAD.
2. D-FLEET-46 = A, next ticket in the class: the `ad2148b23` pair (`executor:3h-timeout-from-queue-and-unsliced-sprints`, `executor:timeout-loses-work-and-may-never-start`). Re-check each repro at HEAD **and** in prod since the release.
3. Watch for the first fleet NONE fire (164 judge condition 4).

**Routing evidence**: base=`6b460bdfd07ac30fbdb0ed64300d8b6f6bb2e7c3`@2026-12-03T02:48:23Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. Nothing to design.
- Planner: not spawned. Nothing to plan.
- Executor: not spawned. Nothing to build in fleet scope.
- Evaluator: resolver `agent-tool sonnet`. Ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 67,383 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work.
- Cost: metered $0.

## 166 — 2026-12-03 — D-FLEET-46 = A: RESOLVED the `ad2148b23` pair (`executor:3h-timeout-from-queue-and-unsliced-sprints`, `executor:timeout-loses-work-and-may-never-start`): the shutdown-strand fix fired in prod twice after its release and both tasks recovered, with 0 stale-detector timeouts in the 30-day log window (independent sonnet judge RESOLVE-BOTH 80%) [ADMIN]

**Pick**: iteration 165's **Next**. Item 1: V1's reply on the codex-lane routing. Item 2: under D-FLEET-46 = A, the `ad2148b23` pair, re-checked at HEAD **and** in prod since the release (165's friction 1).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration166/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` plus 13 resources, at both the resolved symlink target and the pin) matches origin/dev per file. Pin = origin/dev = `04fa116fc`, drift 0.
- 0 allowlisted directives on #2504 (21 comments). Self-notices rc 0: 0 crash notices; the same two transcript-scan notices on #2445 as 156–165.
- No open fleet PR: #2630 (the 164 and 165 records) merged as `5e4079f66`, so origin/dev was this fire's Gate-1 input.
- Dev `04fa116fc`: `CI`, `Build and Release` and Docs deploy success; 24 check runs, none red.
- Tickets: 19 at the start, the same set as 165.

**Did**:
- Item 1: no reply. The `mission-v1` message from 165 (`inbox_1796266719701_28bca885`) is still unread, and V1's kill switch is set, so V1 will not pick it up. Under D-FLEET-39 A only an attended session can now take the fix.
- Item 2, at HEAD: `ad2148b23` is an ancestor of origin/dev, `v0.60.6` and `v0.64.1`. `TestTaskClaimedDuringShutdownIsRequeued` and `TestTransientDispatchErrorRequeuesAfterShutdown` pass. The other fixes D-FLEET-40 cites are on origin/dev: `dbe4b26a3`, `face88a3f` and `3f9a0c092`.
- Item 2, in prod since the release (Cloud Logging, project `ailang-multivac`; the `_Default` bucket keeps 30 days, so the window opens about 11-03):
  - Two shutdown strands of exactly D-FLEET-40's shape. On 2026-11-21, task-207a73de's dispatch failed with `context canceled` 0.7 ms after `Received signal: terminated` on revision `00262-tzn`. It was re-dispatched 22 min later and completed (PR #2443 merged). On 2026-11-30, task-a12e45ac failed the same way on `00273-m4w`, was re-dispatched 48 min later and finished `no_changes`. Before the fix this shape was failed at 3 h by the stale detector (task-d82dc6c8 10-01, task-18a82186 10-16).
  - Prod ran the fixed code: both revisions log `daemon_tasks_exec.go:445`, the line of that Printf in `ad2148b23`, `v0.60.6` and `v0.64.1` (it is 443 in `ad2148b23^`).
  - 0 `stale task detector: marking task` lines, 0 `Failed to publish task` and 0 `was claimed but not dispatched` since 11-03. Controls: the detector's started/stopped lines are present, and the same non-heartbeat filter returns two in-window `query error` events (11-05, 11-25).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 54,019 tok): **RESOLVE-BOTH 80%** ([judge](fleet-mission-evidence/iteration166/judge.md)). It confirmed C1–C5 and found no third strand and no other stale-detector wording. Its strongest objection is the volume: two strands in about two weeks of fixed code. D-FLEET-40 makes the remaining timeout shapes non-goals until one is measured. Its conditions are carried in the resolution text.
- Resolved both tickets with `--sha ad2148b2339567e3937df6970869829689478a3e`; both replied to `attended`. Open tickets 19 → 17. Queue row 56 tagged.

**Ruled out**:
- Resolving on the merged fix and green tests alone (165's lesson): the prod read was made, and it is positive, not just an absence.
- The 22–48 min wait before re-dispatch as a new instance of the ticket's harm: it is well under 3 h and both tasks finished. It is recorded in the resolution as an observed residual, not a defect.
- Claiming the SIGBUS half: the original six timeouts were SIGBUS. That stays on D-FLEET-23 and the open `crash:sprint-executor:sigbus-ram-tmp-full-make-test`. The 0 `Container terminated on signal` count in job logs since 11-03 has no in-window positive control and is not used.

**Retro lane**:
- Friction 1 (first-hand, the second instance after 165): for a cloud-plane ticket, the D-FLEET-46 re-check was settled by the prod read, not by the code read. Here the prod read confirmed the fix; at 165 it refuted one. Two instances, so it now qualifies for a skill edit, but the rule is fleet-charter specific (D-FLEET-46's wording), so it belongs in the charter row, not the shared skill. Not edited this fire: the charter's D-FLEET-46 row is Mark's ruling text, and the loop does not rewrite rulings.
- Friction 2: the shell has no `timeout`/`gtimeout`, so the first two bounded `gcloud` calls failed rc 127 before running. `gcloud logging read` bounds itself with `--limit`. Recorded.
- Friction 3: the judge searched `SIGTERM` and missed the `Received signal: terminated` wording. The evidence file carried the lines. A claim's grep string belongs in the judge brief.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: two tickets closed, filed 10-12, so about 52 days. Not a turnaround win; it reduces the backlog.
- Clause 3 MET (17 open).
- Clause 4: this fire's idle snapshot (`b4d38434…`) is byte-identical to 165's; a NONE fire is still unobserved. The ticket set changed, so the next fire's snapshot will differ.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. `mission_decisions.sh --check` and `go test ./internal/mission/ -run Canonical` on the record branch (see the record commit). STATUS rotation asserted.

**Landing**: record-only, PR from `fleet/i166-record`.

**Next**:
1. The codex-lane fix (165) needs an attended session: V1 is disabled. Watch for one landing, then re-check T1/T2 against prod logs after its release.
2. D-FLEET-46 = A, next ticket in the class: row 68 `quorum:claude-p-ration-usage-429` (`0222baeb9`). Re-check at HEAD and in its own surface since the release. Row 78 (`disk-full:rig-data-volume`) waits on its sprint closing.
3. Watch for the first fleet NONE fire (164 judge condition 4).

**Routing evidence**: base=`04fa116fca722367212cdc33f12c822e40bcc588`@2026-12-03T09:27:50Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. Nothing to design.
- Planner: not spawned. Nothing to plan.
- Executor: not spawned. Nothing to build in fleet scope.
- Evaluator: resolver `agent-tool sonnet`. Ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 54,019 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work: a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 167 — 2026-12-03 — D-FLEET-46 = A: RESOLVED `quorum:claude-p-ration-usage-429` (`0222baeb9`): after the fix, 12 of 12 `@claude-p` quorum seats ran, 6 of them stapledon's, with the usage reading still `unknown`; before it, 11 of 11 were refused (independent sonnet judge RESOLVE 86%); dev `lint` red from attended `9574a1f00` handed to Mark [ADMIN]

**Pick**: iteration 166's **Next**. Item 1, the codex-lane fix, has no taker: V1 is still disabled. Item 2: queue row 68 under D-FLEET-46 = A, re-checked at HEAD and in its own surface (the quorum artifacts) since the merge. Item 3, a NONE fire, could not be observed: the snapshot changed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration167/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=openrouter google`.
- Running skill (`SKILL.md` plus 13 resources) matches origin/dev per file, at the resolved symlink target and in the pin. The pin `0baeaf336` is 2 commits behind origin/dev `7d3dd7a9f`, and neither commit touches the skill.
- 0 allowlisted directives on #2504 (22 comments). Self-notices: 0 crash notices; the same two transcript-scan notices on #2445 as 156–166.
- No open fleet PR.
- Dev `7d3dd7a9f`: `Build and Release` and Docs deploy success. **`CI` is red on the required `lint` job**, on 10 consecutive dev runs since attended `9574a1f00` (09:56Z); the last green is `edf6d893e`. The only error is `internal/eval_harness/runner_empty_code_test.go:6:31: SA1012` (a nil Context). This is outside fleet scope, and V1 (the owner) is disabled, so it went to Mark (`user` inbox `inbox_1796305441626_98773a2c`, [text](fleet-mission-evidence/iteration167/dev-red-handoff.txt)).
- Tickets: 17 at the start, the same set as after 166.

**Did**:
- At HEAD: `0222baeb9` is an ancestor of origin/dev and in `v0.60.6`..`v0.64.1`. `anthropicSeatRefused` is unchanged (`a.Blocked() && a.State != "unknown"`). `TestAnthropicSeatRefused_UnreadableIsNotExhausted` passes.
- The precondition is still live: `ailang mission quota --bucket anthropic` prints `unknown [ENFORCED] — … HTTP 429; CLI fallback also failed`. So the seat runs on exactly the reading the ticket was about.
- Quorum artifacts, split by file mtime at the merge:
  - Before: 125 files, 11 `@claude-p` seats. All 11 were absent `quota` with `Anthropic bucket blocked by the mission ration`, and 0 were present.
  - After: 40 files, 12 seats. All 12 were present with a verdict and tokens, and 0 were absent.
  - The 12 post-merge seats: 6 in `stapledons-godot`, the ticket's own repo, and 6 in `world`. 6 ran `claude-sonnet-5`, then 6 ran `claude-fable-5-2` after the 11-25 pool change.
  - Controls: the ticket's own artifact carries the error verbatim. Other models still show as absent after the merge (7 quota, 2 unreachable, 1 invalid, 1 not-allowlisted).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 50,680 tok): **RESOLVE 86%** ([judge](fleet-mission-evidence/iteration167/judge.md)). It split on `iso_ts` and counted 15 before / 12 after.
  - Its strongest objection: the unit test covers the helper, not the `quorumSeatRunner` call site. The live artifacts are the backstop.
  - It wrote that no post-merge seat was stapledon's. Re-measured by directory, 6 are, so the record uses the re-measured count.
- Resolved with `--sha 0222baeb94bd8951c55bb14ce34033195de08258`, and the reply went to stapledon. The call-site test gap and the `design-review --reviewer …@claude-p` unknown-model side note are recorded in the resolution as residuals. Open tickets 17 → 16. Queue row 68 tagged.

**Ruled out**:
- Resolving on the merged fix and green test alone (165's lesson): the artifact read was made, and it is positive (12 seats ran), not just an absence of errors.
- Attributing post-fix presence to a quota that became readable: the reading is still `unknown` today.
- The 7 post-merge `mission ration` strings as a recurrence: all 7 are codex seats.
- Fixing the dev red in fleet: `internal/eval_harness` is outside the write scope.

**Retro lane**:
- Friction 1: the judge under-stated a finding (stapledon coverage). That is already covered by Gate 2's rule that a judge's finding can be under-stated as easily as over-stated. No edit.
- Friction 2: a `find` whose roots were `~/.ailang/state/...` paths, after `cd /tmp`, was refused by the home-sweep hook as "rooted at //". The same `find` with absolute `$Q=/Users/…/.ailang/state` roots ran. One instance; recorded only.
- Friction 3: 166 friction 1 (a prod or surface read settles a D-FLEET-46 re-check) held again here, for the third instance. It is still charter-specific ruling text, so not edited by the loop.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 10-21, about 43 days ago, so it reduces the backlog but is not a turnaround win.
- Clause 3 MET (16 open).
- Clause 4: a NONE fire is still unobserved (this fire's snapshot differs: `red=1`, tickets 17).
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical` and the STATUS rotation assertions.

**Landing**: record-only, PR from `fleet/i167-record`. It is blocked by dev's required `lint` red until an attended fix lands.

**Next**:
1. Merge the i167 record PR once dev's `lint` is green (attended fix for `9574a1f00`).
2. The codex-lane fix (165) still needs an attended session; then re-check T1/T2 in prod.
3. D-FLEET-46 = A row 78 (`disk-full:rig-data-volume`): check whether M-MISSION-WORKTREE-SLOTS has closed.
4. Watch for the first fleet NONE fire (164 judge condition 4).

**Routing evidence**: base=`7d3dd7a9f35b70ab1d94fa01a8687b4f7fd3073b`@2026-12-03T13:43:06Z (Gate 4; the Gate 1 base was the same SHA at 13:38:52Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build in fleet scope.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 50,680 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 168 — 2026-12-03 — D-FLEET-46 = A: RESOLVED `ci:verify-gap-map-workflow-wiring` (`cb6bb75be`): the attended fix is the ticket's own option 2, a one-target documented exemption; the test passes at HEAD, an overlay mutant reproduces the ticket's exact failure, and there were 0 recurrences in dev CI 11-25..12-03; dev's new required `checks` red (planned-status, attended `21c8d5d83`) handed to Mark (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 71, the first of rows 71–73. Those rows were parked at iteration 137 on the D-FLEET-46 question, with attended fix `cb6bb75be`, and D-FLEET-46 = A (12-01) resolves this class one per fire. On iteration 167's **Next**: item 1 (merge #2632) is blocked because dev is red. Item 2 (codex-lane fix) has no attended taker. Item 3 (row 78) was re-measured and is not resolvable: `sprint_M-MISSION-WORKTREE-SLOTS.json` is still `in_progress`, with M4 `passes=null` and last written 11-30. Item 4 (NONE fire) is unobservable because the snapshot changed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration168/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: the codex `gpt-6.2-sol` planner and executor are over the daily ration (rc=75), so they were handed to opus and haiku. `MISSION_OVER_RATION=codex openrouter google`.
- The running skill (`SKILL.md` plus 13 resources) matches origin/dev per file at the resolved symlink target. The pin is origin/dev `57b5ad65c` (drift 0).
- 0 allowlisted directives on #2504 (23 comments). Self-notices: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–167.
- Open fleet PR #2632 (`fleet/i167-record`) carries iteration 167, so it was this iteration's Gate-1 input. This record stacks on it.
- Dev `57b5ad65c`: `Build and Release` and Docs deploy success. `CI` is red on two required jobs.
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31`, red on 12 runs since attended `9574a1f00`. Already with Mark.
  - **New:** `checks`: `make check-planned-status` finds `design_docs/planned/v1_0_0/m-let-chain-equation-body.md` marked Implemented while still in `planned/`, from attended `21c8d5d83` (13:32Z). It is a different doc from D-FLEET-52's original case, and D-FLEET-52 is still OPEN with default B, so the fleet held. Sent to Mark: `user` `inbox_1796328250704_00593ad3`, [text](fleet-mission-evidence/iteration168/dev-red-handoff.txt).
- Tickets: 16 at the start. Idle snapshot `tickets=16 … required=5 red=2`.

**Did**:
- At HEAD:
  - `cb6bb75be` is an ancestor of origin/dev, in v0.61.1+. For this ticket it adds one entry to `notWiredIntoCIVerify` (`internal/cihygiene/gate_wiring_test.go:45`): `verify-gap-map`, with the reason "developer-local verification sweep across eight sibling downstream repositories (not checked out in CI)".
  - That is the ticket's option 2, and the guard is intact for every other target, as the ticket asked.
  - `go test -run TestVerifyTargetsAreWiredIntoAWorkflow` passes.
  - A `go test -overlay` mutant without the entry (tree untouched) fails rc=1 with `not wired into any workflow: verify-gap-map`, the ticket's exact failure.
- Dev CI, 11-25..11-30:
  - 144 runs. All 37 failed `test` jobs were read in full.
  - `cihygiene` is `ok` in 36. The 37th (11-26, `cc58e9a8a`) failed on a different test, `TestGoTestTimeoutIsDerived`.
  - 0 hits for the ticket's test.
  - Each log's single `verify-gap-map` hit was the `tools/verify-gap-map` package passing, which serves as the positive control.
  - One run's job list returned HTTP 502 and was not read.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 53,607 tok): **RESOLVE 90%** ([judge](fleet-mission-evidence/iteration168/judge.md)).
  - It made its own overlay mutation and sampled 100 runs from 11-30: 0 `test` failures.
  - Its strongest objection: no owner ruling chose the exemption over wiring the target into a workflow.
- Resolved with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`. The reply went to triage, and the residuals are in the resolution text. Open tickets 16 → 15. Queue row 71 tagged.

**Ruled out**:
- Resolving rows 72 and 73 in the same fire: D-FLEET-46 A says one per fire, even though they share `cb6bb75be`.
- Resolving row 78: its sprint is still `in_progress`.
- Reading 37/37 `verify-gap-map` grep hits as recurrences: each one is the `tools/verify-gap-map` package's own `ok` line.
- Clearing the new `checks` red under D-FLEET-52: that row is still OPEN, and its default is B.

**Retro lane**:
- Friction 1: the judge brief asked for "runs after 11-25" with `--limit 100`. That limit covered only 11-30 onward. The controller closed the gap with a `--created` range. Brief wording, one instance, recorded only.
- Friction 2: the ticket's subject name is also a package name, so a grep for the subject hit every log. Rule 3d (read the hit) caught it. Already covered; no edit.
- Friction 3: rows 71–73 have met the D-FLEET-46 predicate since iteration 139, yet no **Next** from 163 to 167 named them. The D-FLEET-46 ledger row lists only the first nine tickets. This **Next** names them. Charter-specific, recorded only.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 11-24, 9 days ago, so it is not a turnaround win.
- Clause 3 MET (15 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, and the STATUS rotation assertions.

**Landing**: record-only. It is stacked on `fleet/i167-record` (#2632), which dev's required `lint` and `checks` reds block until attended fixes land.

**Next**:
1. Merge #2632 (167 and 168 records) once dev's `lint` and `checks` are green.
2. D-FLEET-46 = A rows 72 (`ci:agy-pin-test-home-isolation`) and 73 (`ci:modelreg-qwen-slug-pricing-mismatch`), one per fire, same `cb6bb75be`.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes. The codex-lane fix (165) is still attended-only.
4. Watch for the first fleet NONE fire.

**Routing evidence**: base=`86379b35f14b392018d3ce452a3a025b33f1f40b`@2026-12-03T20:05:53Z (Gate 4). The Gate 1 base was `57b5ad65cbac3b3855d5bee9af11ebaf72d8dc96`@2026-12-03T19:53:11Z. Dev moved by one data-only commit, `86379b35f` (`docs/static/benchmarks/latest.json`), which touches neither red; its CI was in progress at Gate 4.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (resolver `opus fail-closed:env-pin`; the driver handed codex to opus over the ration). Nothing to plan.
- Executor: not spawned (resolver `recipe claude:claude-haiku-5-5`; codex over the ration). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 53,607 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 169 — 2026-12-04 — D-FLEET-46 = A: RESOLVED `ci:agy-pin-test-home-isolation` (`cb6bb75be`): the attended fix swaps the hand-rolled HOME for `testutil.SetHomeDir`; the gate passes at HEAD, a scratch-copy mutant reproduces the ticket's exact failure, and 0 recurrences in every failed dev `checks` log 11-25..12-03; dev's `lint` and `checks` reds unchanged and still with Mark (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 72, as iteration 168's **Next** item 2 named. It was parked at iteration 137 on the D-FLEET-46 question, with attended fix `cb6bb75be`, and D-FLEET-46 = A (12-01) resolves this class one per fire. The rest of 168's **Next**: item 1 (merge #2632) is blocked because dev is still red. Item 3 (row 78) was re-measured and is not resolvable: `sprint_M-MISSION-WORKTREE-SLOTS.json` is still `in_progress`, last written 11-30 10:10. The codex-lane fix (165) still has no attended taker. Item 4 (NONE fire) is unobservable because the snapshot changed (tickets 16 → 15).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration169/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing as configured: no routing note this fire. `MISSION_OVER_RATION=google`.
- The running skill (`SKILL.md` plus 13 resources) matches origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `b4b924f81` (drift 0).
- 0 allowlisted directives on #2504 (24 comments). Self-notices: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–168.
- Open fleet PR #2632 (`fleet/i167-record`, head `34f72ded6`) carries iterations 167 and 168, so it was this iteration's Gate-1 input. This record stacks on it.
- Dev `b4b924f81`: `Build and Release` and Docs deploy success. `CI` is red on the same two required jobs as at 168, both attended and both already with Mark:
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31` (`9574a1f00`).
  - `checks`: `make check-planned-status` on the rc.5 let-chain doc still in `planned/` (`21c8d5d83`). D-FLEET-52 is still OPEN with default B, so the fleet held.
- Tickets: 15 at the start. Idle snapshot `tickets=15 … required=5 red=2`.

**Did**:
- At HEAD:
  - `cb6bb75be` is an ancestor of origin/dev, in v0.61.1+. In `internal/executor/agy/pin_test.go` it replaces `t.Setenv("HOME", home)` with `testutil.SetHomeDir(t, home)` and adds `//go:build !windows` (also on three sibling agy test files).
  - `scripts/check_home_isolation.sh` passes (2596 test files scanned, rc=0).
  - A scratch-copy mutant (`HOME_ISOLATION_ROOT` on a copy of `internal/executor/agy/`, tree untouched) with the line reverted fails rc=1 with `hand-rolled HOME override … internal/executor/agy/pin_test.go:39`, the ticket's exact message (36 then, 39 now). The unmutated copy passes as the control.
  - `TestDefaultAgyPath_PrefersPinnedInstall` passes.
- Dev CI, 11-25..12-03:
  - 222 `CI` runs, 79 failed. Every failed run's `checks` log was read (29 jobs, ANSI-stripped, 130–181 KB each).
  - 0 hits for `hand-rolled HOME` or `agy/pin_test.go`.
  - Positive control: the gate's output lines are present in 28 of 29. The 29th (11-25 20:26Z) stopped earlier at `check-boundaries`, so the gate never ran there and it is not counted as clean.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 50,435 tok): **RESOLVE 90%** ([judge](fleet-mission-evidence/iteration169/judge.md)).
  - It built its own mutant and read 40 `checks` logs from 11-30..12-03: 0 hits, and the gate's OK line in all 40.
  - Its strongest objection: the same commit's `!windows` tag means the agy tests no longer run on Windows, so the Windows failure was suppressed as well as fixed. The ticket's repro is the isolation-guard finding, which holds.
  - Its claim that the gate scans regardless of build tags was re-checked before use: the gate enumerates with `find` (`scripts/check_home_isolation.sh:53`).
- Resolved with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`. The reply went to triage, and the residuals (Windows gap, the guard's documented uncovered classes) are in the resolution text. Open tickets 15 → 14. Queue row 72 tagged.

**Ruled out**:
- Resolving row 73 in the same fire: D-FLEET-46 A says one per fire, even though it shares `cb6bb75be`.
- Resolving row 78: its sprint is still `in_progress`.
- Counting the 11-25 `checks` log that stopped at `check-boundaries` as clean: the gate never ran in it.
- Clearing the `checks` red under D-FLEET-52: that row is still OPEN, and its default is B.

**Retro lane**:
- Friction 1: the judge's CI enumeration (`--created ">=2026-11-25T07:15Z"` at a 100-run limit) returned only 11-30 onward, so the limit, not the date, set its window. This is instance 2 of iteration 168's friction 1. The controller's own enumeration covered the gap (222 runs, `--limit 400`). Process-fix candidate for the fleet's judge brief: state the date range, and require the judge to print the earliest `createdAt` it got back. Two instances, both in this charter's D-FLEET-46 briefs, so it is recorded and not yet a skill edit.
- Friction 2: the planner resolver answered `agent-tool opus fail-closed:no-doc` while the role is pinned `codex:gpt-6.2-sol`. That is `role-spawn-routing.md` §2's known disagreement. No spawn was needed, so there was no denial. Already covered; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 11-24, 10 days ago, so it is not a turnaround win.
- Clause 3 MET (14 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, and the STATUS rotation assertions.

**Landing**: record-only. It is stacked on `fleet/i168-record`'s head on `fleet/i167-record` (#2632), which dev's required `lint` and `checks` reds block until attended fixes land.

**Next**:
1. Merge #2632 (the 167–169 records) once dev's `lint` and `checks` are green.
2. D-FLEET-46 = A row 73 (`ci:modelreg-qwen-slug-pricing-mismatch`), same `cb6bb75be`.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes. The codex-lane fix (165) is still attended-only.
4. Watch for the first fleet NONE fire.

**Routing evidence**: base=`b4b924f8176336875ca2087d78275b429d4294e7`@2026-12-04T02:19:12Z (Gate 4). The Gate 1 base was the same SHA at 02:09:59Z; dev did not move.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 50,435 tok.
- Judge independence: sonnet ≠ opus controller. The brief gave the question and the ticket's evidence, not the controller's method or results.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 170 — 2026-12-04 — D-FLEET-46 = A: RESOLVED `ci:modelreg-qwen-slug-pricing-mismatch` (`cb6bb75be`): the attended fix gives `or-qwen3-8-27b` the `pi-or-qwen3-8-27b` rate; the test passes at HEAD, a scratch-copy mutant reproduces the ticket's exact failure, and 0 recurrences in every failed dev `test` log 11-25..12-04; dev's `lint` and `checks` reds unchanged and still with Mark (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 73, as iteration 169's **Next** item 2 named. It was parked at iteration 137 on the D-FLEET-46 question, with attended fix `cb6bb75be`, and D-FLEET-46 = A (12-01) resolves this class one per fire. The rest of 169's **Next**: item 1 (merge #2632) is blocked because dev is still red. Item 3 (row 78) was not re-measured, since this fire's one resolution went to row 73. Item 4 (NONE fire) does not apply, because a pick was made.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration170/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing as configured: no routing note this fire. `MISSION_OVER_RATION=google`.
- The running skill (`SKILL.md` plus 13 resources) matches origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `b9f303103` (drift 0).
- 0 allowlisted directives on #2504 (25 comments). Self-notices: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–169.
- Open fleet PR #2632 (`fleet/i167-record`, head `787bec2a3`) carries iterations 167–169, so it was this iteration's Gate-1 input. This record stacks on it.
- Dev `b9f303103`: `Build and Release` and Docs deploy success. `CI` is red on the same two required jobs as at 169, both attended and both already with Mark:
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31` (`9574a1f00`).
  - `checks`: `make check-planned-status` on the rc.5 doc still in `planned/` (`21c8d5d83`). D-FLEET-52 is still OPEN with default B, so the fleet held.
  - `SonarCloud Code Analysis` cancelled (not required).
- Tickets: 14 at the start.

**Did**:
- At HEAD:
  - `cb6bb75be` is an ancestor of origin/dev. In `internal/modelreg/models.yml` it changes `or-qwen3-8-27b` from `0.000425`/`0.00255` to `0.000035`/`0.0015` per 1K, the `pi-or-qwen3-8-27b` rate.
  - `TestModels_PricingIsSlugConsistent` passes.
  - Scratch-copy mutant: the test reads `../modelreg/models.yml` relative to its working directory, so one `go test -c` binary was run from an unmutated copy and from a copy with the two old rate lines restored. The tree was untouched. The control passes. The mutant fails rc=1 with `"openrouter|qwen/qwen3.8-27b" has 2 different recorded prices` (`or-qwen3-8-27b` vs `pi-or-qwen3-8-27b`), the ticket's exact failure.
- Dev CI, 2026-11-25T07:16Z..2026-12-04T08:25Z:
  - 226 `CI` runs, 82 failed. In those 82 runs the `test` job failed 37 times; all 37 logs were read (ANSI-stripped, 100–362 KB each).
  - 0 hits for `TestModels_PricingIsSlugConsistent` or `qwen3.8-27b`.
  - Positive controls: the `ok … internal/eval_harness` package line is in all 37, and the filed pre-fix job 138560725486 gives 4 hits for the same pattern.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 54,340 tok): **RESOLVE 90%** ([judge](fleet-mission-evidence/iteration170/judge.md)).
  - By its own routes it reproduced the failure on an archive of the filed commit `c6b634d55`, built its own mutant, and read all 124 failed-job logs in the same window: 0 hits, positive control 2 hits in the filed log.
  - It printed its window (earliest 07:16:00Z 11-25, latest 08:25:06Z 12-04, 226 runs, not truncated), as iteration 169's friction 1 asked.
  - Its strongest objection: the ticket says the correct vendor rate needs owner evidence, and the fix's chosen rate (OpenRouter `/api/v1/models`, 2026-11-24) is unverified. The ticket's repro is the internal-consistency test, which holds whichever rate is right, so this is a residual, not a blocker.
  - Its claim that dev had moved was re-checked before use: dev `b63f78721` differs from the Gate-1 base only in docs and `tools/thirdparty-bench/`, and the qwen rows and the test are unchanged.
- Resolved with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`. The reply went to triage, and the residuals (vendor rate not owner-verified; `make verify-model-pricing` is the networked check and not a CI gate; the commit's other changes out of scope) are in the resolution text. Open tickets 14 → 13. Queue row 73 tagged.

**Ruled out**:
- Resolving row 78 in the same fire: D-FLEET-46 A says one per fire.
- Reading the first package-line count (0 of 37) as "the test never ran": the pattern assumed spaces where the log has a tab. The corrected pattern reads 37 of 37.
- Clearing the `checks` red under D-FLEET-52: that row is still OPEN, and its default is B.
- Verifying the vendor rate against OpenRouter: the ticket's repro is internal consistency, and the rate is the owner's call.

**Retro lane**:
- Friction 1: the controller's own positive-control pattern was wrong first time (`ok +github…` against a tab-separated line) and read 0 of 37. The control caught it, which is what it is for. Already covered by verification rule 3a; no edit.
- Iteration 169's friction 1 (judge CI window set by `--limit`, not by date): the remedy, stating the date range and requiring the judge to print its earliest `createdAt`, was applied in this brief, and the judge's window was complete (226 runs, the same count the controller got). This is a process-fix candidate that worked once in use. It is still recorded and not yet a skill edit.
- Friction 2: the planner resolver again answered `agent-tool opus fail-closed:no-doc` against a `codex:gpt-6.2-sol` pin (`role-spawn-routing.md` §2). No spawn was needed. Already covered; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 11-24, 10 days ago, so it is not a turnaround win.
- Clause 3 MET (13 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, and the STATUS rotation assertions.

**Landing**: record-only. It is stacked on iteration 169's head on `fleet/i167-record` (#2632), which dev's required `lint` and `checks` reds block until attended fixes land.

**Next**:
1. Merge #2632 (the 167–170 records) once dev's `lint` and `checks` are green.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes. The codex-lane fix (165) is still attended-only.
3. Watch for the first fleet NONE fire. With rows 72 and 73 resolved, D-FLEET-46's resolvable rows are exhausted until row 78's sprint closes.

**Routing evidence**: base=`b63f7872120f786d5451f38f54f8c5e036af4dbe`@2026-12-04T08:37:11Z (Gate 4). The Gate 1 base was `b9f30310363054e31b42ab1730b7f401e5c89ab2`@2026-12-04T08:24:10Z; dev moved by one docs-only commit.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 54,340 tok.
- Judge independence: sonnet ≠ opus controller. The brief gave the question, the ticket's evidence and the required CI date range, not the controller's method or results.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 171 — 2026-12-04 — D-FLEET-18 = A: RESOLVED `eval:motoko-connection-probe-orphaned` (kept, the fleet owns it; `b1942b7f9`): the ruling folded this ticket in and both its steps are on dev (guard arm `97e792147`, flake fix `b1942b7f9`); the self-test passes at HEAD, 61 arms. The controller's draft was NONE; the independent sonnet judge found the row (PICK 60%). The reply's `sha` was hand-expanded wrong and has been corrected to motoko [ADMIN]

**Pick**: queue row 58. Iteration 170's **Next**: item 1 (merge #2632) is blocked, because dev is still red on the same two required jobs. Item 2 (row 78) was re-measured and is not resolvable: the sprint JSON on origin/dev is `in_progress`, last updated 11-30. Item 3 (a NONE fire) is not applicable, because a pick was made. The controller's own Gate-2 screen came out NONE. The independent judge, briefed with the open question and not with that draft, answered PICK row 58 at 60%: D-FLEET-18 = A (attended 11-16) folded this ticket in, and the ruling has been executed. Iteration 153 had ruled this resolution out for two reasons, an unbuilt guard arm and an OPEN D-FLEET-46. Both are gone: the arm landed at 116, and 46 was resolved 12-01.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration171/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file. The pin is origin/dev `64e5e4ee8` (drift 0).
- 0 allowlisted directives on #2504 (26 comments). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–170.
- Open fleet PR #2632 carries 167–170, and this record stacks on it.
- Dev `64e5e4ee8`: the same two required reds as at 170.
  - `lint`: SA1012, attended `9574a1f00`.
  - `checks`: planned-status on the rc.5 doc.
- No harness path has changed since 170's base. Tickets: 13 at the start, none with a `last_seen` after 11-30.

**Did**:
- Re-checked the judge's finding first-party before acting on it:
  - D-FLEET-18's row text names this ticket and says "Under A the fleet could own the pair". The ruled answer is A.
  - `97e792147` and `b1942b7f9` are both ancestors of origin/dev. The allowlist arm is at `tools/launchd/githooks/pre-push:34`, and the test wiring at `make/test.mk:141,158-159`.
  - `/bin/bash tools/eval/test_motoko_connection_probe.sh` at `64e5e4ee8`: rc 0, `PASS: 61 probe self-test arms ran`. Every "fail" match is an arm name.
  - Dev run 47304982400: `launchd drivers (bash 3.2)` success.
- Resolved the ticket ([resolution](fleet-mission-evidence/iteration171/resolution.txt)): kept, with the fleet as owner, and the reply went to motoko. Open tickets 13 → 12. Queue row 58 retagged. Residuals stated in the resolution:
  - The unmerged `sprint/motoko-iter39-armcount-r3` (`f6750002d`) is still on origin.
  - The probe has no consumer outside its own suite.
  - Retiring it later needs a new ruling, and `scripts/test_check_referenced_paths.sh:45-46` also names both files.
- **Controller error, corrected:** the `--sha` value was hand-expanded from the short SHA, not taken from `git rev-parse`. The reply `inbox_1796395836123_e8431cc8` carries a SHA that does not exist. `ticket resolve` cannot be re-run on a closed ticket. So a correction went to `mission-motoko` (`inbox_1796395865307_20919c93`, category `harness-resolved-correction`) giving `b1942b7f9b8fbd53c41d1c712b27397b90626d3a`, verified with `git cat-file -e`. Its body was confirmed with `read --peek` and the message was left unread. Motoko is disabled, so nothing has acted on the wrong value yet.

**Ruled out**:
- Pick NONE: the controller's draft, overturned by the judge's finding and confirmed first-party.
- Resolving `messaging:pubsub-notify-wrong-project` or `reporting:daneel-reports-not-declared-triage`: config rollouts with no commit, which D-FLEET-46 excludes by name.
- Row 78: its sprint is still `in_progress`.
- Clearing either dev red: `lint` is outside fleet scope, and `checks` falls under D-FLEET-52, which is OPEN with default B. Even A-general would leave #2632 blocked on `lint`.
- Merging the motoko armcount branch: out of this ticket's ask, and not the fleet's work.

**Retro lane**:
- Friction 1: the controller hand-typed a full SHA, which is the memory rule "never hand-expand SHAs". `git rev-parse` returns any 40-hex string unchanged, so only `git cat-file -e` would have caught it. The CLI `ticket resolve --sha` does not validate either. This is a candidate harness defect, but the fleet does not self-source work, so it is recorded here only. One instance, so no skill edit.
- Friction 2: the controller's NONE screen reused 153's ruled-out reasoning for row 58 without re-measuring that reasoning's premises. Generator ≠ judge caught it. This is the Gate-2 "a blocked thing is exactly the thing nobody re-measures" rule. Already covered; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 10-01, 64 days ago, so it is not a turnaround win.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the STATUS rotation assertions, the secret scan and the routing-models check.

**Landing**: record-only, stacked on 170's head on `fleet/i167-record` (#2632). That PR stays blocked until dev's `lint` and `checks` reds clear.

**Next**:
1. Merge #2632 (167–171) once dev's `lint` and `checks` are green.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. The codex-lane `completed_at` fix (165), attended.
4. The first NONE fire. Before calling the next one, re-screen every RESOLVED ruling whose class ticket is still open, not only D-FLEET-46's.

**Routing evidence**: base=`64e5e4ee89c28517f70c27f0e80e5978611eb4ee`@2026-12-04T14:51:23Z (Gate 4; the Gate 1 base was the same SHA @14:43:02Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 99,569 tok.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs, not the controller's NONE draft, and the judge disagreed with that draft.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a ticket resolution under a ruling is bookkeeping.
- Cost: metered $0.

## 172 — 2026-12-04 — #2632 rebased onto a green dev and landed with the 167–172 records; re-screen of every RESOLVED ruling with an open ticket finds three tickets whose fix is live but has no commit to cite, filed as D-FLEET-53 for Mark (independent sonnet judge PICK (d) 60%) [ADMIN]

**Pick**: iteration 171's **Next** items 1 and 4. Item 1 (merge #2632) became routable: dev went green. Item 4 asked for a re-screen of every RESOLVED ruling whose ticket is still open before the next NONE fire. Both are bookkeeping, so standing rule 1's second pick applies. Items 2 (row 78) and 3 (the codex-lane fix) were re-measured and are unchanged.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration172/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `f8537f354` (drift 0).
- 0 allowlisted directives on #2504 (27 comments). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–171.
- Dev `f8537f354`: all 22 check-runs green, including `lint`, `checks` and SonarCloud. The 167–171 reds were cleared by attended `adf344ada`/`ce175c94d`.
- No harness path has changed since 171's base. Tickets: 12, none with a `last_seen` after 11-30.

**Did**:
- Rebased #2632 (`fleet/i167-record`) from base `7d3dd7a9f` onto `f8537f354` in the `record` slot. All five commits keep their patch-ids; pushed with `--force-with-lease` from `36a1f1bad`. This record stacks on it, so the PR now carries 167–172.
- Screened all 12 open tickets against their rulings, first-party and read-only:
  - `reporting:daneel-reports-not-declared-triage` (D-FLEET-22 = A): `daneel-reports` is TRIAGE in the prod registry. Live, no commit.
  - `messaging:pubsub-notify-wrong-project` (D-FLEET-19 = A): rig ADC quota project is `ailang-multivac`, written 10-16, no recurrence. Live, no commit.
  - `ci:sonar-new-code-coverage-agy` (no ruling): SonarCloud Quality Gate passed, new coverage 90.94% (the ticket had 26.2%). Most likely the new-code window rolled. No commit.
  - `crash:sprint-executor:sigbus-ram-tmp-full-make-test` (D-FLEET-23 = A): part (3) landed attended as #2346 → `4b1ff6ce7` on 11-16, which no record had cited; asks (1) and (2) are unbuilt.
  - The rest are unchanged: the codex trio (inert in prod, 165), `coordinator:cloud-lane-capped-by-local-worktree-limit` (`MaxWorktrees: 3` unchanged), `ci:distinct-build-test-failures` (outside allowlist), `disk-full:rig-data-volume` (sprint still `in_progress`), and the D-FLEET-44/45 tickets (OPEN).
- Ran the independent judge on the open question, without the controller's draft. It answered PICK (d) 60%: one new decision row for the three live-but-commitless tickets. The controller's draft reached the same action, and the judge's load-bearing claims were re-checked first-party ([judge](fleet-mission-evidence/iteration172/judge.md)).
- Filed **D-FLEET-53** (OPEN, default B): may the fleet resolve a ticket whose fix is measurably live but has no origin/dev commit to cite, citing the record commit as `--sha`? Options A (recommended), A-narrow (the two with attended rulings only) and B.
- Corrected row 27 to cite `4b1ff6ce7` (#2346).

**Ruled out**:
- Resolving the three tickets now: the Guardrail requires `--sha <commit on origin/dev>`, and D-FLEET-46 excludes rows 18 and 24 by name. Hence the decision row.
- Resolving `crash:sprint-executor:sigbus-ram-tmp-full-make-test` on `4b1ff6ce7`: it covers part (3) only.
- A merge commit instead of a rebase for #2632: the scope guard refused a dev merge at iteration 164, and the rebase is patch-id identical.
- Filing a new queue row for `coordinator:cloud-lane-capped-by-local-worktree-limit` (the judge noted it has none): it is coordinator code under D-FLEET-37/40 and nothing changed; noted in the judge file only.

**Retro lane**:
- Friction 1: three iterations (165, 171, this one) re-screened rows 18 and 24 and could only rule them out, because the `--sha` rule has no path for a fix that is not a commit. D-FLEET-53 asks Mark for one. No skill edit: this is a charter question, not a skill defect.
- Friction 2: the record missed an attended merge (`4b1ff6ce7`) for 18 days. The D-FLEET-46 class list was compiled from a list of merges at iteration 123, not from a `git log --grep` per ruling. One instance, so no skill edit; the correction is in row 27.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. Three are now gated on D-FLEET-53 rather than on missing work.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (52 rows valid), `go test ./internal/mission/ -run Canonical`, the STATUS rotation assertions (charter 451 → 452 = +4 −4 +1 ledger row; 169 present in the archive, 168 control present; 3 stamps), the secret scan and the routing-models check.

**Landing**: record-only, stacked on #2632 (167–172), merged at Gate 3b once its checks pass on the rebased head.

**Next**:
1. D-FLEET-53 once answered: under A or A-narrow, resolve one of its tickets per fire.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise the first NONE fire: every RESOLVED ruling with an open ticket was screened here.

**Routing evidence**: base=`f8537f354a82a05e1612820ed615a532bdf94b40`@2026-12-04T21:05:37Z (Gate 4; the Gate 1 base was `f8537f354a82a05e1612820ed615a532bdf94b40`@2026-12-04T20:55:54Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 121,292 tok.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs, not the controller's draft.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a rebase and a decision row are bookkeeping.
- Cost: metered $0.

## 173 — 2026-12-05 — First NONE fire: no input changed since 172, and every open ticket is gated on a ruling, an unclosed sprint, attended work or scope (independent sonnet judge NONE 80%); the non-required macOS flake in `internal/effects` was handed to V1 [ADMIN]

**Pick**: NONE. Iteration 172's **Next** was re-measured item by item:
1. D-FLEET-53 is unanswered.
2. Row 78's sprint is still `in_progress`.
3. The codex-lane fix has no taker.
4. "Otherwise the first NONE fire" is this fire.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration173/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` empty; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `1e6e86ff5` (drift 0).
- 0 allowlisted directives on #2504 (28 comments, all the loop's). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–172.
- No open `fleet/` PR. #2632 merged as `1e6e86ff5`, carrying 167–172.
- Dev `1e6e86ff5`: `CI` success, and the required contexts (`test`, `lint`, `build`, `docs-gate`, `checks`) are green.
  - One non-required red: `Build and Release` / `Build macos-latest`. The failing test is `TestRuntimeNestedStopUsesRemainingDeadline` (`internal/effects/process_runtime_lifetime_test.go:288`). It is in a 5.6 MB log with 26,161 `--- PASS:` lines as the control.
  - The same test failed on dev `b63f78721` and was green on the runs between. The sibling macOS leg on `1e6e86ff5` passed. #2632 is docs-only, and the test file has been unchanged since 10-11.
- Tickets: 12. None has a `last_seen` after 11-30 ([tickets](fleet-mission-evidence/iteration173/tickets.json)).
- Ledger: no commit after 172's record. OPEN rows: D-FLEET-44, 45, 52, 53.

**Did**:
- Screened for a pick. The controller came out NONE:
  - D-FLEET-53 is unanswered (default B).
  - D-FLEET-44 and D-FLEET-45 are design-gated: their A options are design revisions, not in-scope code steps that lack a diff.
  - D-FLEET-52 is overtaken.
  - Row 78's sprint is unclosed.
  - The codex trio waits on the attended `completed_at` fix.
  - The other tickets are unchanged from 172's per-ticket screen.
- Ran the independent judge without the controller's draft. It answered NONE 80% ([judge](fleet-mission-evidence/iteration173/judge.md)). Its strongest objection was that a bookkeeping pick (refreshing an OPEN row) is defensible. It rejected that itself, because the refresh would be a re-ask of an OPEN row.
- Handed the macOS flake to `mission-v1` (`inbox_1796443319899_905bbd75`). Gate 1's scope rule makes V1 the owner of a language-core red, and fleet's write scope excludes `internal/effects`.
- Promoted the idle fingerprint at Gate 5, after this record's PR merged (see Landing).

**Ruled out**:
- Attributing the macOS red to #2632: it is docs-only, the sibling macOS leg passed, and the same test failed at `b63f78721`.
- A bookkeeping pick (refreshing measurements on D-FLEET-44, 45 or 53): it re-asks OPEN rows, which is self-sourcing. Both controller and judge reached this.
- Re-screening every ticket from scratch: nothing changed since 172's full first-party screen. The changed inputs (directives, ticket dates, ledger, sprint JSON, dev checks) were each measured twice, once by the controller and once by the judge.
- Writing to the `mission-fleet` inbox, or reading it: unread = open.

**Retro lane**:
- Friction 1: the judge returned after 4 tool calls and carried most per-ticket predicates from 172 as "unverified". It said so itself. For a no-change fire, that depth is proportionate: the controller measured the same changed inputs separately. One instance, and the brief already asks for verification, so no skill edit.
- Friction 2: the Gate-1 scope rule tells a non-owning mission to hand a red to its owner. Iteration 172 noted this same flake on #2504 but did not hand it off. One instance, corrected this fire, so no skill edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed.
- Clause 3 MET (12 open).
- Clause 4: first NONE fire. The idle record makes the next matching fire exit before any probe.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit, ran:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The STATUS rotation assertions: charter 451 → 451 = +4 −4. 170 is present in the archive, the 169 control is present, the queue section is byte-identical, and there are 3 stamps.
- The secret scan and the routing-models check.

**Landing**: record-only PR `fleet/i173-record`, merged at Gate 3b once its checks pass. The idle fingerprint is promoted only after that merge, so no fleet PR is left open.

**Next**:
1. D-FLEET-53 once answered: under A or A-narrow, resolve one of its tickets per fire.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle: the next fire exits before any probe until a ticket, directive, ledger row or required check changes.

**Routing evidence**: base=`1e6e86ff5949c332d371b51e2ff0bd64cb7c0dd6`@2026-12-05T04:01:06Z (Gate 4; the Gate 1 base was `1e6e86ff5949c332d371b51e2ff0bd64cb7c0dd6`@2026-12-05T03:57:58Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (`recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (`recipe codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (`recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: `agent-tool sonnet`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 61,221 tok, 4 tool calls.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs, not the controller's draft.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because this was a NONE fire.
- Cost: metered $0.

## 174 — 2026-12-05 — NONE: new ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77) is only partly fixed by attended `438904551`: `checks` is green, but the Windows walk test still fails, and a new required `docs-gate` red (a bare `<dep>` in package-publishing.md, `e4bc2d4fd`) sits on dev. Both reds were handed to V1 (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 173's **Next** was re-measured item by item:
1. D-FLEET-53 is unanswered.
2. Row 78's sprint is still `in_progress`.
3. The codex-lane fix has no taker.
4. The fire woke, so it was not idle. The driver's idle pre-check saw tickets 12 → 13, unread 52 → 53, and dev's required red count 0 → 1.

The one new input is ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures`. It is not resolvable yet.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration174/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` empty; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file. The pin is origin/dev `d98ba4f4b` (drift 0).
- 0 allowlisted directives on #2504 (29 comments). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–173.
- No open `fleet/` PR.
- Tickets: 13. The new one was filed by triage 77 at 15:08Z (1 slot, blocking none). The other 12 have the same `last_seen` as at 173 ([tickets](fleet-mission-evidence/iteration174/tickets.json)).
- Ledger valid, 52 rows. OPEN rows: D-FLEET-44, 45, 52, 53.
- Dev moved through three heads during the fire: `d98ba4f4b` → `9e5f3c13c` → `636440ce7`, all attended M-PKG-PARALLEL-AGENTS, std/yaml, Tessera and docs work. Required contexts: `test`, `lint`, `build`, `docs-gate`, `checks`.
  - `d98ba4f4b`: `checks` red.
  - `9e5f3c13c`, the first head that carries `438904551`: `checks` green, `docs-gate` red.
  - `docs-build` (job 145743218479) fails on MDX: "Expected a closing tag for `<dep>`" at `docs/docs/guides/package-publishing.md:40`, last touched by `e4bc2d4fd`.
  - Non-required `test-windows` (job 145743225814, 72,873 B, 176 package result lines) has three `--- FAIL` lines: `TestContentHashToleratesConcurrentAtomicWrites` (`walk_test.go:96`, 50 of 1322 hashes, "being used by another process"), `TestLeaseConcurrentClaimsOneWinner` and `TestLeaseConcurrentTakeoverOneWinner`.
  - Neither file changed between `9e5f3c13c` and `636440ce7`.

**Did**:
- Screened the new ticket against the rulings.
  - D-FLEET-46 = A covers it as a class. Iterations 169 and 170 resolved triage CI tickets with attended fixes under it.
  - That ruling requires the fix to cover the ticket's own repro, and `438904551` covers 2 of its 3 named failures. The ticket stays open.
  - Added queue row 80 with its resolve predicate: `test-windows` passes the named tests, citing the completing commit.
- Ran the independent judge on the open question, before the controller had any draft (CI was still running). It answered NONE 85% ([judge](fleet-mission-evidence/iteration174/judge.md)).
  - The controller verified the judge's two load-bearing claims first-party, from the job logs.
  - The controller also corrected one of the judge's claims, that D-FLEET-46 names a fixed set of tickets: precedents 169 and 170 say otherwise. The verdict is unchanged.
- Handed both reds to `mission-v1` (`inbox_1796489609523_3060531a`, body verified with `read --peek --json`). Gate 1's scope rule makes V1 the owner, and the fleet's write scope excludes both test files.
  - The `docs-gate` red sits in `docs/**`, which is inside fleet scope. Clearing a required dev red there is exactly the OPEN D-FLEET-52 (default B), so the fleet did not touch it.
  - This is D-FLEET-52's second live instance.

**Ruled out**:
- Resolving the new ticket citing `438904551`: the walk test it names still fails on Windows at `9e5f3c13c`.
- Resolving it as moot under D-FLEET-17: that ruling is about a different red, and this red is not gone.
- Fixing the `<dep>` MDX red: it is in scope, but D-FLEET-52 is OPEN with default B, and the loop may not act ahead of an OPEN ruling.
- Re-asking D-FLEET-52: it is unchanged and still OPEN. The new instance is evidence for the digest, not a new ask.
- Writing to or reading the `mission-fleet` inbox: unread = open.

**Retro lane**:
- Friction 1: the judge read D-FLEET-46 as a fixed set of tickets, missing iterations 169 and 170's precedent. The controller caught it, and it did not change the verdict. One instance, so no skill edit.
- Friction 2: dev's head moved twice during the fire, so the base the judge measured (`9e5f3c13c`) differs from the record base (`636440ce7`). The controller checked that no later commit touched either red's files. This is already covered by Gate 1's re-read rule; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. The new ticket's 48 h window runs to 12-07 15:08Z. It depends on an attended Windows fix.
- Clause 3 MET (13 open).
- Clause 4: unchanged. This fire woke on a real input change, which is correct behaviour.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit, ran:
- `mission_decisions.sh --check` (52 rows).
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: charter +5 −4 (stamp +4, row 80 +1, archived stamp −4). 171 is present in the archive, the 170 control is present, and there are 3 stamps.
- The secret scan and the routing-models check.

**Landing**: record-only PR `fleet/i174-record`, merged at Gate 3b if its required checks pass. Dev's `docs-gate` red may block it. If so, the PR stays open for the next fire, and the idle record is not promoted unless the only blocker is that dev red.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`636440ce7269f1d017c27b26db13de484856f23e` (record slot; the Gate 1 base was `d98ba4f4b0575458af8ddeaadd39233095b6c22b`@2026-12-05T16:29:12Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 59,218 tok, 6 tool calls, about 20 min (mostly a bounded CI wait).
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs; no controller draft existed yet.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because this was a NONE fire.
- Cost: metered $0.

## 175 — 2026-12-06 — NONE: the only changed input is dev's `docs-gate` going green (attended `69a8bf1ca` fixed 174's MDX `<dep>` red); row 80's Windows walk test still fails, so no ticket is resolvable; 174's fire died rc=143 after completing, killed by the stall watchdog with a descendant alive (independent sonnet judge NONE 90%) [ADMIN]

**Pick**: NONE. Iteration 174's **Next** was re-measured item by item:
1. Row 80 is not resolvable. `TestContentHashToleratesConcurrentAtomicWrites` still fails on Windows at `6ed1a1589` (`walk_test.go:96`, 79 of 2681 hashes).
2. D-FLEET-53 is unanswered.
3. Row 78's sprint is still `in_progress`.
4. The codex-lane fix has no taker.
5. The fire woke, so it was not idle. The driver's idle pre-check saw one change from 174's snapshot: dev's required red count went 1 → 0.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration175/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty.
- Skill files match origin/dev per file. The pin is origin/dev `6ed1a1589` (drift 0).
- 0 allowlisted directives on #2504 (31 comments).
- Self-notices **rc 1**: one crash notice, #2504 at 12-05 17:29Z with rc=143. Also the same two transcript-scan notices on #2445 as 156–174.
- The dead fire is **iteration 174** (`fleet-1796488086-3866`), and it is credited here once for that URL.
  - Its driver log shows the full report, then `STALL: … NO PROGRESS across 5 samples (600s) with a descendant alive ≥2400s — killing early`, then `slot-verdict: KILLED at=complete rc=143`.
  - Traces: (a) no open `fleet/` PR; (b) the record slot held `fleet/i174-record` at `83fe4ce7a`, clean, and an ancestor of origin/dev; (c) no uncommitted state.
  - Nothing was lost. #2645 was merged, the report was posted and the idle record was promoted. The kill came after completion.
- Tickets: 13, the same set and `last_seen` as 174 ([tickets](fleet-mission-evidence/iteration175/tickets.json)).
- Ledger valid, 52 rows. OPEN rows: D-FLEET-44, 45, 52, 53. Charter and `fleet-rulings.md` unchanged since 174.
- Dev `6ed1a1589`: `test`, `lint`, `build` and `checks` are green.
  - `docs-gate` is path-filtered and did not run on this design-doc head. It is green on attended `69a8bf1ca` and red on its parent `238618283`, so 174's MDX red (D-FLEET-52's second live instance) was cleared by attended work.
  - Non-required reds: `test-windows`, `Build windows-latest` (the walk test and the two lease tests from `669c489f0`) and SonarCloud.

**Did**:
- Ran the independent judge before showing it any controller screen. It answered NONE 90% ([judge](fleet-mission-evidence/iteration175/judge.md)).
- Verified the judge's four UNMEASURED items first-party. The one that mattered, whether `docs-gate` passes, is confirmed: branch protection requires it, and it last ran green on `69a8bf1ca`.
- Ran Gate 2's died-mid-flight traces for 174's crash notice and credited the orphan.

**Ruled out**:
- Resolving row 80 under D-FLEET-46 = A: the named walk test still fails on Windows.
- Handing the Windows reds to V1 again: they are unchanged since 174's handoff (`inbox_1796489609523_3060531a`).
- Asking about D-FLEET-52 again: the instance that prompted it was cleared attended. The row stays OPEN for Mark, and the loop may not resolve it.
- Filing a ticket for 174's post-completion stall kill: it is the first `KILLED` line in `mission-fleet-slot-verdicts.log`, and no work was lost. It is recorded here so that a second instance can be counted.
- Writing to or reading the `mission-fleet` inbox: unread = open.

**Retro lane**:
- Friction 1: iteration 174 was killed by the stall watchdog after its report, with a descendant alive for at least 2400 s. One instance, so no skill edit. The likely candidate is a background poller outliving the work (standing rule 7's "kill the poller watching the old subject"). That is not measured: the descendant's argv is not in the log.
- Friction 2: the judge could not find `docs-gate` among HEAD's check-runs and marked it UNMEASURED. It is path-filtered. Gate 1's rule already says a missing run is "unverified, not green", and the controller resolved it from the last head where it ran. No edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. Row 80's 48 h window runs to 12-07 15:08Z, and it depends on an attended Windows fix.
- Clause 3 MET (13 open).
- Clause 4: this fire woke on a real input change, so it is correctly not idle.
- Clause 5 preserved (no code landed).
- Harness share over the last 20 iterations: 5/20.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit, ran:
- `mission_decisions.sh --check` (52 rows).
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions.
- The secret scan and the routing-models check.

**Landing**: record-only PR `fleet/i175-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`6ed1a1589b01b903ada640840687baef7406ec1b`@2026-12-05T23:33:41Z (record slot; the Gate 1 base was `6ed1a1589b01b903ada640840687baef7406ec1b`@2026-12-05T23:31:20Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 58,184 tok, 4 tool calls, about 41 s.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and pointers to the inputs, not the controller's screen.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because this was a NONE fire.
- Cost: metered $0.

## 176 — 2026-12-06 — `idle-fingerprint:own-record-merge-rewakes-nightly` LANDED + RESOLVED: #2647 → `48c8b60fc` makes the idle fingerprint hash a nightly report's failing target set per report kind instead of its comment id, so a record-only merge's nightly re-run no longer wakes stapledon (independent sonnet judge PASS 86, 0 blocking; 34/34 mutants killed) [HARNESS]

**Pick**: the one new ticket, `idle-fingerprint:own-record-merge-rewakes-nightly` (stapledon 149, 12-06 02:13Z, 1 slot, blocking none), queue row 81. Iteration 175's **Next** was re-measured first:
1. Row 80 is not resolvable: `test-windows` and `Build windows-latest` are still red at `9828199bc`.
2. D-FLEET-53 is unanswered.
3. Row 78's sprint is still `in_progress`.
4. The codex-lane fix has no taker.
5. The fire woke on the new ticket (13 → 14 open; [ticket diff](fleet-mission-evidence/iteration176/ticket-diff.txt)).
The ticket is in fleet Authority (`tools/launchd/**`) and is mechanical: it changes an idle-skip input, not routing, lane order, quota or billing, so it is not HD-2a (same class as rows 76 and 77, landed autonomously at 143 and 146).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration176/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, read from the resolved symlink. The pin is origin/dev `9828199bc` (drift 0).
- 0 allowlisted directives on #2504 (32 comments; no watermark file, whole issue read).
- Self-notices rc 0 with `verdict: 1 crash notice`: the 12-05 17:29Z rc=143 kill of iteration 174, already credited at 175. The same two transcript-scan notices on #2445 (`fleet-1795741616-87106`, `fleet-1795874975-65601`) as 156–175; key names only in the private controlplane notice.
- Died-mid-flight traces: no open `fleet/` PR; plan, exec, judge and record slots acquired clean.
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged.
- Dev `9828199bc`: required `test`, `lint`, `build`, `docs-gate`, `checks` green. Non-required reds: SonarCloud, `test-windows`, `Build windows-latest` (rows 79 and 80).

**Reproduction** (first-party, stapledons-godot #392, 59 comments, 50 reports): the last four reports (7427131313, 7432523493, 7447604795, 7452115521) are on four heads and each carries exactly `Failing targets (2): ui-theme-check basis-gate`. The line comes from `tools/rig_nightly.sh` (`sed s/^rig-check: failed targets /Failing targets /`). 45 of 50 reports carry it; 4 older make-test reports and the 1 make-golden report do not. With the pristine helper, stapledon's live inputs already hash `cdb0be…` against its 03:32 record `c2eccb…`, i.e. the 05:13 report would wake it again.

**Did**:
- Baselined the directive's gate list on pristine `9828199bc` (false-green 4): plain test rc 0, `--mutations` 29 KILLED, `make check-changelog` rc 0; `shellcheck -s bash` is rc 1 on an SC1091 info only, so the directive used `shellcheck -x` (rc 0).
- Planner (codex, plan slot): [plan](fleet-mission-evidence/iteration176/plan.md). Executor (codex, exec slot): helper, test (5 arms on real #392 bodies, 5 mutants), fixture `tools/launchd/idle-fingerprint-nightly-392.json` extracted by `jq` from the API capture, gate-5-retro prose, changelog ([report](fleet-mission-evidence/iteration176/executor-report.md)).
- The codex sandbox refused the `.agents/` mirror write; the controller applied the identical hunk (both copies `cmp`-equal; `test_agents_skills_sync.sh` ok).
- Re-ran every gate outside the sandbox at `e83605d21`: plain rc 0; `--mutations` 34/34 KILLED; `make test-launchd-drivers` 65/65 suites; `shellcheck -x` rc 0; changelog rc 0.
- Independent judge (sonnet) PASS 86, 0 blocking ([judge](fleet-mission-evidence/iteration176/judge.md)). Its Q1 was re-derived by a second route: the committed jq program on live #392 prefixes gives identical rows for n = 55…59 and different rows at n = 40 (7 reds).
- Done-gate: healthy (`lanes=ok`) and degraded (`lanes=DEGRADED(1)`, `codex:bogus`) dry-runs under the idle, armed stapledon profile, pinned to `e83605d21`, no pidfile written; bare helper on stapledon's live inputs rc 0 (`3ba48f…`).
- PR #2647: required checks green on `e83605d21`; merged `48c8b60fc`; dev required checks green on the merge. Ticket resolved with `--sha 48c8b60fc`.

**Ruled out**:
- The ticket's second suggestion (ignore head changes that touch only record files): the head is not what wakes stapledon here; its `head=` already excludes record paths. The nightly comment is the input, so the target set is the fix.
- Fingerprinting the latest report overall rather than per kind: a golden report between two make-test reports would flip the row each time.
- A design doc: a one-helper fix whose plan carries the design choice (precedent 142, 145).

**Retro lane**:
- Friction 1: the codex sandbox refuses writes under `.agents/`, so a plan naming both skill mirrors cannot complete inside the executor. One instance; no skill edit. Next time, name the `.agents/` mirror as a controller step in the directive.
- Friction 2: the plain `shellcheck -s bash` named in iteration 145's directive is rc 1 at base on an SC1091 info; false-green 4's baseline caught it before the directive went out. No edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: this ticket was filed 12-06 02:13Z and resolved the same morning, about 6 h.
- Clause 3 MET (13 open).
- Clause 4: a woken fire, correctly not idle.
- Clause 5 preserved: the done-gate passed.
- Harness share over the last 20 iterations: 5/20.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions (charter 452 → 453, archive 990 → 994, `ITERATION 173` in the archive = 1, control `ITERATION 172` = 1); the secret scan; the routing-models check.

**Landing**: build PR #2647 merged `48c8b60fc`; record PR `fleet/i176-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle. Expect stapledon to fire once on the hash-format change.

**Routing evidence**: base=`9828199bce9e204a4f16bfb3569de8907f0414bb`@2026-12-06T05:59:11Z (Gate 1; the exec slot's paired read matched, drift 0).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc warranted for a one-helper fix; the plan carries the design choice. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`; the role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0), 1 run (80,807 tok). `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`, 1 run (87,663 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, judge slot at `e83605d21`, 1 spawn (74,503 tok, 16 tool calls, 214 s). Judge independence: sonnet is distinct from the generator (codex) and the controller (opus).
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. The table routes planner and executor through the codex recipe, not the Agent tool, and they ran there. The evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 177 — 2026-12-06 — NONE: no input changed since 176 (same 13 tickets as 175's set, no ruling, no directive); row 80's Windows walk test still fails at `89ed8fbbd`, row 78's sprint is still `in_progress`, and attended #2635 (iteration-state prune) does not change row 78's predicate (independent sonnet judge NONE 88%) [ADMIN]

**Pick**: NONE. Iteration 176's **Next** was re-measured item by item:
1. Row 80 is not resolvable. The newest completed dev CI run, 47649394352 on `89ed8fbbd`, still fails `TestContentHashToleratesConcurrentAtomicWrites` on Windows (`walk_test.go:96`, 67 of 1714 hashes; job log 70,946 B).
2. D-FLEET-53 is unanswered: 0 allowlisted directives in 33 comments on #2504.
3. Row 78's sprint `M-MISSION-WORKTREE-SLOTS` is still `in_progress`.
4. The codex-lane fix has no taker.
5. Why the fire ran: 176 picked work, so no idle record existed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration177/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at both the resolved symlink target and the pin CWD copy. The pin is origin/dev `2a37a14c0` (drift 0).
- Self-notices rc 1 on the 12-05 17:29Z rc=143 kill of iteration 174, already credited at 175. The same two transcript-scan notices on #2445 as 156–176; key names only in the private controlplane notice.
- Died-mid-flight traces: no open `fleet/` PR. The slots hold only 176's landed residue. No orphan.
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged; no attended flip.
- Tickets: 13, with signatures and `last_seen` identical to 175's set ([tickets.json](fleet-mission-evidence/iteration177/tickets.json)).
- Dev HEAD `2a37a14c0`: every required context was pending or queued, because dev CI was backlogged (the runs for `58161bd68` and `2a37a14c0` were still queued). The last completed run's only failing job is the non-required `test-windows`.
- Since 176's record, dev has seen attended pkg, PLE, swarm and finetuning work, plus attended #2635 (`920bbd24f`): a prune of old `~/.ailang/state/<mission>-iter*` directories in `mission-control.sh`, and a shared-`GOCACHE` rule in `gate-3-route.md`.

**Did**:
- Ran the independent judge before showing it any controller screen. It answered NONE 88% ([judge](fleet-mission-evidence/iteration177/judge.md)).
- Verified first-party the judge's load-bearing claim: D-FLEET-46's answer gates row 78 on the sprint closing, and the sprint JSON in the source clone reads `in_progress`.
- Checked the driver's failed idle snapshot ("required contexts unresolved after dev lookback"). `fleet_required` walks 8 first-parent commits. Here those were `2a37a14c0` … `77ca03427`: one push tip still running, the rest intra-push commits with no runs. The completed `89ed8fbbd` is an ancestor outside the window.
- Annotated rows 78 and 80 with this fire's readings. Rotated the 174 stamp into the status archive.

**Ruled out**:
- Resolving row 78 on the strength of #2635: D-FLEET-46's recorded answer names the sprint close as the trigger. The judge raised it as the only candidate for a contrary pick and declined it on the same grounds.
- Resolving row 80: its named test still fails.
- Fixing the idle-snapshot failure under D-FLEET-50: it is the designed fail-closed path for unsettled CI, and no slot was lost (176 recorded nothing for this fire to match). It costs a slot only when a no-pick fire coincides with a dev CI backlog deeper than 8 first-parent commits. It is recorded here so that a second instance can be counted.
- Writing to or reading the `mission-fleet` inbox: unread = open.

**Retro lane**:
- Friction 1: the idle snapshot can fail during a long attended push streak, because direct pushes leave intra-push commits with no runs, and a queued tip settles nothing. One instance, no measured cost, so no edit. If a later no-pick fire loses its idle record this way, the candidate fix is in `fleet_required`: walk to the newest commit that has runs, not a fixed count.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. Row 80's 48 h window runs to 12-07 15:08Z, and it depends on an attended Windows fix.
- Clause 3 MET (13 open).
- Clause 4: this fire was not idle-eligible, because 176 picked work.
- Clause 5 preserved (no code landed).
- Harness share over the last 20 iterations: 5/20.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit, ran:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: charter 453 → 453; archive 994 → 998; `ITERATION 174` in the archive = 1 (control `ITERATION 173` = 1); queue row 80 still present.
- The secret scan and the routing-models check.

**Landing**: record-only PR `fleet/i177-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`2a37a14c009f1942a063958256861bc5a6671062`@2026-12-06T13:26:15Z (record slot, Gate 4; the Gate 1 base was `2a37a14c009f1942a063958256861bc5a6671062`@2026-12-06T13:22:53Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 69,807 tok, 6 tool calls, about 41 s.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and pointers to the inputs, not the controller's screen or verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on the Agent tool. Designer, planner and executor had no work on a NONE fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 178 — 2026-12-06 — `idle-fingerprint:controller-inbox-ack-rewakes-next-fire` LANDED + RESOLVED: #2661 → `98162eb3d` makes `--record` keep only the snapshot's inbox ids that are still unread, so a message the controller acknowledged during a no-pick fire no longer wakes the next fire (independent sonnet judge PASS 91, 0 blocking; 39/39 mutants killed) [HARNESS]

**Pick**: the one new ticket, `idle-fingerprint:controller-inbox-ack-rewakes-next-fire` (stapledon 151, 12-06 15:10Z, 1 slot, blocking none), queue row 82. Iteration 177's **Next** was re-measured first:
1. Row 80 is not resolvable: the last completed dev runs, on `2b344adf6`, still fail `TestContentHashToleratesConcurrentAtomicWrites` on Windows (`test-windows` 46 of 1326 hashes, `Build windows-latest` 83 of 1939), plus `TestLeaseConcurrent{Takeover,Claims}OneWinner`.
2. D-FLEET-53 is unanswered: 0 allowlisted directives in 35 comments on #2504.
3. Row 78's sprint is still `in_progress`.
4. The codex-lane fix has no taker.
5. The fire woke on the new ticket (13 → 14 open; [ticket diff](fleet-mission-evidence/iteration178/ticket-diff.txt)).
The ticket is in fleet Authority (`tools/launchd/**`) and mechanical: an idle-skip input, not routing, lane order, quota or billing, so not HD-2a (same class as rows 76, 77 and 81).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration178/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at both the resolved symlink target and the pin CWD copy. The pin sat one commit behind (`2b344adf6`); moved detached to origin/dev `92569f680` before reading code.
- Self-notices rc 1 on the 12-05 17:29Z rc=143 kill of iteration 174, already credited at 175. The same two transcript-scan notices on #2445 as 156–177; key names only in the private controlplane notice.
- Died-mid-flight traces: no open `fleet/` PR; plan, exec, judge and record slots acquired clean.
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged; no attended flip.

**Reproduction** (first-party, `/tmp/ailang-mission-stapledon.log`): `09:34:19 idle snapshot … 53d704cd… head=7d3b689 ledger=173 open=3 directives=0 inbox=1 red=0` (iteration 150, recorded) then `16:07:05 … 3ba48fc5… head=7d3b689 ledger=173 open=3 directives=0 inbox=0 red=0` (iteration 151, a full fire). Only `inbox` differs. At HEAD `--record` promotes `head -1` of the pending file unchanged, so any message the controller acknowledges is still in the record.

**Did**:
- Baselined the directive's gate list on pristine `92569f680`: plain rc 0; `--mutations` 34 KILLED; `shellcheck -x` on the helper and its test rc 0; `make check-changelog` rc 0; `test_mission_fleet_idle.sh` rc 0.
- Planner (codex, plan slot; [directive](fleet-mission-evidence/iteration178/planner-directive.txt), [plan](fleet-mission-evidence/iteration178/plan.md)). The controller fixed the design in the directive (rows in the same pending file, intersection only, loud promote-unchanged fallback, fatal on corrupt rows); the planner wrote the code, eight test arms, five mutants, two mutant re-anchors, and found a second consumer, `test_mission_fleet_idle.sh`.
- Executor (codex, exec slot; [directive](fleet-mission-evidence/iteration178/executor-directive.txt), [report](fleet-mission-evidence/iteration178/executor-report.md)): no deviations. The controller applied the identical `.agents/` gate-5-retro hunk (the sandbox refuses `.agents/`; `cmp` equal, `test_agents_skills_sync.sh` 7/0).
- Re-ran every gate outside the sandbox at `5179f651a` ([controller gates](fleet-mission-evidence/iteration178/controller-gates.md)): plain rc 0; `--mutations` 39/39 KILLED; fleet-idle 12 PASS; `make test-launchd-drivers` 65/65 suites; shellcheck and changelog rc 0; real `~/.ailang/state` fingerprints unchanged.
- Independent judge (sonnet, judge slot) PASS 91, 0 blocking ([judge](fleet-mission-evidence/iteration178/judge.md)). It reproduced the ticket scenario itself (record `2c2c54b1…` = next bare read, ≠ snapshot `68e97f91…`, `inbox=0`) and ran 10 hand mutations of its own (9 killed, 1 equivalent). Its load-bearing claim was re-derived by a second route: the suite's `promote-unchanged` mutant (the old behaviour) dies at `FAIL acknowledged inbox ID kept record awake` in the controller's own run.
- Done-gate: healthy (`lanes=ok`) and degraded (`lanes=DEGRADED(1)`, `codex:bogus`) dry-runs under the idle, armed stapledon profile, pinned to `5179f651a`, no pidfile written. The bare helper on stapledon's live inputs prints `3ba48fc5…` both before and after the change, equal to its record, so the deploy wakes no mission.
- PR #2661: required checks green on `5179f651a`; merged `98162eb3d`; dev required checks green on the merge. Ticket resolved with `--sha 98162eb3d`.

**Ruled out**:
- Re-reading every input at record time: that would absorb an attended ruling landing mid-fire, the property `--record` was built to keep.
- A sidecar file for the rows: the driver removes and tests only the pending path, so a second file would need driver changes and a second cleanup path.
- Failing `--record` when the inbox read fails: promoting line 1 unchanged is today's behaviour and can only cost one extra wake, never a missed one; it warns on stderr.
- A design doc: a one-helper fix whose directive and plan carry the design (precedent 142, 145, 176).

**Retro lane**:
- Friction 1: the executor directive listed `shellcheck -x -s bash tools/launchd/test_mission_fleet_idle.sh` as an rc-0 gate, and it is rc 1 at base on info findings. The baseline ran after the directive went out, because the planner named that file. The executor reported it correctly and the comparison with base held. One instance; no edit. Next time, baseline every file a plan adds to the gate list before writing the executor directive.
- Friction 2: the dev-side poll first required all 5 required contexts, but `docs-gate` is path-filtered on dev pushes (176's merge carried 4). The controller caught it from the poll log, stopped that poller and restarted with 4 under a fresh verdict path. One instance; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: this ticket was filed 12-06 15:10Z and resolved the same evening, about 7.5 h.
- Clause 3 MET (13 open).
- Clause 4: a woken fire, correctly not idle.
- Clause 5 preserved: the done-gate passed.
- Harness share over the last 20 iterations: 6/20.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions; the secret scan; the routing-models check.

**Landing**: build PR #2661 merged `98162eb3d`; record PR `fleet/i178-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`92569f680398c7fd6350e94f6f3377a8f875ff3e`@2026-12-06T20:19:54Z (Gate 1; the exec slot's paired read matched, drift 0).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver not consulted for a spawn. **Not spawned**: no design doc warranted for a one-helper fix; the directive and plan carry the design. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`; the role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0), 1 run (98,800 tok). `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`, 1 run (121,591 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, judge slot at `5179f651a`, 1 spawn (78,271 tok, 10 tool calls, 678 s). Judge independence: cross-vendor (sonnet vs the codex generator; controller opus).
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. The table routes planner and executor through the codex recipe, not the Agent tool, and they ran there. The evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 179 — 2026-12-07 — NONE: no input changed since 178 except 178's own resolved ticket leaving the set (13 open, no ruling, no directive); row 80's Windows walk test still fails at `5c555324c`, row 78's sprint is still `in_progress` (independent sonnet judge NONE 90%) [ADMIN]

**Pick**: NONE. Iteration 178's **Next** was re-measured item by item:
1. Row 80 is not resolvable. Dev HEAD `5c555324c` (run 47723616254) still fails `TestContentHashToleratesConcurrentAtomicWrites` on Windows (`test-windows` job 146316842549, `walk_test.go:96`, 114 of 3011 hashes; job log 69,904 B with ANSI).
2. D-FLEET-53 is unanswered: 0 allowlisted directives in 36 comments on #2504.
3. Row 78's sprint `M-MISSION-WORKTREE-SLOTS` is still `in_progress`.
4. The codex-lane fix has no taker.
5. Why the fire ran: 178 picked work, so no idle record existed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration179/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target; the pin CWD is origin/dev `5c555324c` (drift 0).
- Self-notices rc 1 on the 12-05 17:29Z rc=143 kill of iteration 174, already credited at 175. The same two transcript-scan notices on #2445 as 156–178; key names only in the private controlplane notice.
- Died-mid-flight traces: no open `fleet/` PR; the record slot acquired clean.
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged; no attended flip.
- Tickets: 13. Against 178's snapshot the only change is the removal of 178's own resolved `idle-fingerprint:controller-inbox-ack-rewakes-next-fire`; no `last_seen` changed ([tickets.json](fleet-mission-evidence/iteration179/tickets.json)).
- Dev HEAD `5c555324c`: 22 check-runs; non-green are the non-required `test-windows`, `Build windows-latest` and SonarCloud. The driver's idle snapshot succeeded this fire (`required=5 red=0`).
- Since 178's base `92569f680`, the only dev commit on mission paths is 178's own `5179f651a`; the rest are pkgpar tooling, chess-run docs, finetuning docs and a `pkg checkpoint` type fix.

**Did**:
- Ran the independent judge before showing it any controller screen. It answered NONE 90% ([judge](fleet-mission-evidence/iteration179/judge.md)).
- Verified first-party the judge's load-bearing claims: the ticket diff (only the 178 removal), the row 80 failure on HEAD's own `test-windows` log, and the sprint JSON reading `in_progress`.
- Annotated rows 78 and 80 with this fire's readings. Rotated the 176 stamp into the status archive.

**Ruled out**:
- A draft PR for row 80's Windows race: the judge's strongest objection. The failing tests are in `internal/pkg` and `internal/runner`, which the Authority section refuses, and the row is parked as out of Authority.
- Resolving row 78 early: D-FLEET-46's recorded answer names the sprint close as the trigger.
- Writing to or reading the `mission-fleet` inbox: unread = open.

**Retro lane**:
- No new friction. No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. Row 80's 48 h window runs to 12-07 15:08Z and depends on an attended Windows fix.
- Clause 3 MET (13 open).
- Clause 4: this fire was not idle-eligible, because 178 picked; it records an idle fingerprint at Gate 5 so the next unchanged fire is free.
- Clause 5 preserved (no code landed).
- Harness share over the last 20 iterations: 6/20.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions; the secret scan; the routing-models check.

**Landing**: record-only PR `fleet/i179-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`5c555324c752b3dd13e6f52f380a8573372cca80`@2026-12-07T04:01:27Z (Gate 4; the Gate 1 base was `5c555324c752b3dd13e6f52f380a8573372cca80`@2026-12-07T03:59:15Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 58,555 tok, 7 tool calls, about 46 s.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and pointers to the inputs, not the controller's screen or verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on the Agent tool. Designer, planner and executor had no work on a NONE fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 180 — 2026-12-07 — `driver:late-kill-misreads-ff-pulled-record-as-landed` LANDED + RESOLVED: #2669 → `127f315dd` makes a late-kill notice require the new log heading to be written by this fire (git blame: uncommitted, or committed at or after the fire's start), so a fast-forward that pulls an older record no longer hides a crash; iteration 179's orphaned record landed with it (independent sonnet judge PASS 82 then PASS 90, 0 blocking; 8 of the 9 round-1 survivors killed, the ninth unreachable) [HARNESS]

**Pick**: the one new ticket, `driver:late-kill-misreads-ff-pulled-record-as-landed` (world 490, 12-07 06:59Z, 1 slot, blocking none), queue row 83. Iteration 179's **Next** was re-measured first:
1. Row 80 flipped: dev `109f11983` (attended Windows sharing-violation retry) has `test-windows` and `Build windows-latest` green for the first time since the row was filed. D-FLEET-46 = A resolves one such ticket per fire as bookkeeping, and this fire carries a build, so row 80 is next fire's first item, after a `--- PASS:` proof from the job log.
2. D-FLEET-53 is unanswered: 0 allowlisted directives in 37 comments on #2504.
3. Row 78's sprint is still `in_progress`.
4. The codex-lane fix has no taker.
5. The fire woke on the new ticket (13 → 14 open; [ticket diff](fleet-mission-evidence/iteration180/ticket-diff.txt)).
The ticket is in fleet Authority (`tools/launchd/**`) and mechanical: notice classification, not routing, lane order, quota or billing, so not HD-2a.

**Orphan credited — iteration 179**: its fire hit `You've hit your weekly limit · resets 6am (Europe/Copenhagen)` and the driver logged `slot-verdict: CRASHED at=gate-3b rc=1` (12-07 04:21Z). It had pushed its record PR #2664 (`fleet/i179-record`, required checks green) but never merged it, posted no report and recorded no idle fingerprint. Gate 0's self-notice read caught the crash notice (rc=1, iteration 179) correctly: the fleet's log does not change during a fire, so the ticket's defect could not hide it. This record stacks on that branch, and #2664 lands both.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration180/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target; the pin CWD is origin/dev `109f11983` (drift 0).
- Self-notices: verdict "A FIRE DIED" on the 12-07 04:21Z rc=1 notice (iteration 179, credited above) and the 12-05 rc=143 notice (174, credited at 175). The same two transcript-scan notices on #2445 as 156–179; key names only in the private controlplane notice.
- Died-mid-flight traces: open `fleet/i179-record` PR #2664 (iteration 179); plan, exec, judge and record slots acquired clean.
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged; no attended flip.
- Base drift: the shared ref moved `109f11983` → `26d3ed274` between Gate 1 and the exec slot (one docs-only `docs(pkgpar)` commit, no mission path); benign, the exec slot was based there.

**Reproduction** (first-party): `/tmp/ailang-mission-world.log` 05:17:50 `slot-verdict: CRASHED at=gate-3 rc=1 … elapsed_s=7790`, then 05:18:18 `iteration exited rc=1 AFTER recording itself — late kill, work landed`. The world checkout's reflog shows `merge origin/dev: Fast-forward` to `0f202d05` at 03:09:09, 25 s after the 03:08:44 start; `0f202d05` is the #843 merge carrying iteration 488's record commits `3298e326` (00:19:16) and `e88ba6ad` (00:20:54). The driver at HEAD tested only `post_last_record != pre_last_record`.

**Did**:
- Baselined on pristine `109f11983`: notice suite rc 0, 115/0 (191 s); shellcheck 26 driver and 23 test findings (rc 1 at base, so the gate is "no new finding"); `make check-changelog` rc 0.
- Planner (codex, plan slot; [directive](fleet-mission-evidence/iteration180/planner-directive.txt), [plan](fleet-mission-evidence/iteration180/plan.md)). The controller fixed the design in the directive: blame the exact heading line, count it as this fire's only when uncommitted or committed at or after `START_EPOCH`, fail closed on any attribution doubt. The planner found the extraction path for both suites, the git-fixture isolation, six arms and four mutants, and measured one limitation (committer time, not author time, is what reaches the repo).
- Executor round 1 (codex, exec slot; [directive](fleet-mission-evidence/iteration180/executor-directive.txt), [report](fleet-mission-evidence/iteration180/executor-report.md)): no deviations; 121/0, capacity 21/0, m1–m4 red.
- Controller gates outside the sandbox ([controller gates](fleet-mission-evidence/iteration180/controller-gates.md)): `make test-launchd-drivers` 65/65 suites at `37398143c`.
- Judge round 1 (sonnet, judge slot) PASS 82, 0 blocking ([judge](fleet-mission-evidence/iteration180/judge.md)): 20 hand mutants, 11 killed and 9 survived (its summary line says "12 killed, 8 survived"; its own table lists 9), all on the fail-closed and blame-shape checks, plus `committer-time` → `author-time`. Its strongest objection was that the safety property (failure never reads as landed, the ticket's own class) was pinned by no test.
- Executor round 2 (codex; [directive](fleet-mission-evidence/iteration180/executor-directive-r2.txt), [report](fleet-mission-evidence/iteration180/executor-report-r2.md)): tests and changelog only. RA-g (older author date, current committer date) and RU-1..RU-9 (direct calls against a git stub printing a captured `--porcelain` sample with one field changed; rc and exact reason asserted). 131/0. Its mutation runs used a disposable timing adapter; the controller re-ran the 8 reachable survivors at stock timing (the ninth, M13, guards an unreachable epoch case) in scratch trees: all red, unmutated scratch control 131/0.
- Judge round 2 (sonnet, second judge slot) PASS 90, 0 blocking ([judge](fleet-mission-evidence/iteration180/judge-r2.md)): N1–N3 closed, N4 (a comment naming the false-crash cost cases) open, non-blocking; 11 new mutants, 6 killed, 5 survived, all unreachable from real `git blame -L n,n` output.
- Done-gate: healthy (`lanes=ok`) and degraded (`lanes=DEGRADED(1)`, `codex:bogus`) dry-runs under the idle, armed stapledon profile, pinned to `37398143c`; no pidfile written; stapledon's idle record unchanged.
- PR #2669: required checks green on `ca309c91d`, then all 22 check-runs green including `launchd drivers (bash 3.2)` and both `Build macos-latest` legs; merged `127f315dd` (merge commit, head-pinned).

**Ruled out**:
- Comparing iteration numbers, or reading origin's log at fire start: the first cannot tell a pulled record from a written one, and the second needs a network fetch on the exit path.
- Author time instead of committer time: a rebase, cherry-pick or PR merge during the fire keeps an old author time, which would turn a landed record into a false crash notice (RA-g pins this).
- Fixing V1's R7 (pinned detached worktrees never see the record): it fails toward the crash notice, the safe direction, and is not this ticket.
- Judge correction: round 2 wrote that neither suite is referenced from the Makefile or CI. Both are in `LAUNCHD_SUITES` (`make/test.mk:78`, `:113`), and the PR's macOS `launchd drivers (bash 3.2)` job ran them.
- Resolving row 80 in the same fire: D-FLEET-46 = A is one per fire.

**Retro lane**:
- Friction 1: round 1's mutant set came from the plan, which listed the four branches the fix was about, and missed the fail-closed branches the fix's safety rests on; the judge's own mutations found 8 survivors. One instance in this mission; rule 3n (anchor mutants to the diff) already covers it, and the planner directive did not quote it. No edit.
- Friction 2: the executor's mutant runs used `MC_NOTIFY_DRIVER` copies outside the tree, which fail the `wiring` arm for location. Scratch trees that keep `tools/pi-extensions/` beside the driver fix it (controller control run 131/0). One instance; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: this ticket was filed 12-07 06:59Z and resolved the same day (about 5.5 h).
- Clause 3 MET (13 open).
- Clause 4: a woken fire, correctly not idle.
- Clause 5 preserved: the done-gate passed.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; the STATUS rotation assertions; the index regeneration; the secret scan on every staged evidence file.

**Landing**: build PR #2669 merged `127f315dd`; record commit stacked on `fleet/i179-record`, which lands 179 and 180 together through #2664 at Gate 3b.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A after proving `--- PASS: TestContentHashToleratesConcurrentAtomicWrites` in a green `test-windows` log on dev.
2. The weekly external-issue sweep (first fire after this rotation).
3. D-FLEET-53 once answered.
4. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
5. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`109f1198307f6e328395e6089e3b067b00537527`@2026-12-07T10:22:52Z (Gate 1); exec slot based at `26d3ed2746f12d7d5b141b907754e4763df72b73`@2026-12-07T10:38:18Z (benign drift, docs only).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5`. **Not spawned**: no design doc warranted for a one-function fix; the directive and plan carry the design (precedent 142, 145, 176, 178).
- Planner: resolver `agent-tool opus fail-closed:no-doc`; the role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0), 1 run (149,958 tok). `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`, 2 runs (104,721 + 269,400 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, own judge slots, 2 spawns (round 1 at `37398143c`: 81,382 tok, 13 tool calls, 598 s; round 2 at `ca309c91d`: 64,260 tok, 20 tool calls, 1,067 s). Judge independence: cross-vendor (sonnet vs the codex generator; controller opus).
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. The table routes planner and executor through the codex recipe, not the Agent tool, and they ran there. The evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 181 — 2026-12-07 — D-FLEET-46 = A: RESOLVED `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (`acaf9a301`): all three shapes green at `5219f456d`, the Windows walk test `--- PASS` on all 10 dev heads since `acaf9a301` after FAIL at `3c4ab6c10` and `5fe619975`; iteration 180's credit to `109f11983` corrected; weekly issue sweep 0 new items (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 80, item 1 of iteration 180's **Next**, plus the weekly external-issue sweep (item 2; first fire after the 12-07 rotation, and 180 did not run it). Both are bookkeeping. The rest of 180's **Next**:
- D-FLEET-53 is unanswered: 0 allowlisted directives on #2670 (3 comments) or #2504 (38).
- Row 78's sprint is still `in_progress`.
- The codex-lane fix has no taker.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration181/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at the resolved symlink target and at the pin CWD copy. The pin is origin/dev `5219f456d` (drift 0).
- Self-notices rc 1 on two crash notices, both already credited: 12-05 rc=143 (iteration 174, at 175) and 12-07 04:21Z rc=1 (iteration 179, at 180). 0 transcript notices. No watermark file exists for #2670 or #2504, so both were read whole.
- Died-mid-flight traces: no open fleet PR; the record slot acquired clean at `5219f456d`.
- Iteration 180's #2670 addendum said the rig binary was SIGKILLed on every exec. It no longer holds: `ailang --version` rc 0 (v1.0.0-rc.5, `109f119`).
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged; no attended flip.
- Tickets: 13 at the start, the same set as after 180.
- Dev `5219f456d`: 26 check-runs, all success.

**Did**:
- Row 80, first-party ([Windows runs](fleet-mission-evidence/iteration181/windows-runs.md)):
  - `test-windows` (CI) runs the Go suite non-verbose (64 KB, 4 `=== RUN`), so it cannot show `--- PASS:`. `Build windows-latest` ("Build and Release") runs it verbose (about 6.39 MB, 26,265 `=== RUN` per log), and that is where the proof lives.
  - 12 Build logs, 3c4ab6c10 through 5219f456d. The walk test FAILs at `3c4ab6c10` and `5fe619975` and PASSes on all 10 heads from `acaf9a301` to `5219f456d`. `TestPkgDocsModuleFromCache` passes in all 12. `checks` is green at HEAD.
  - `acaf9a301` makes `isWindowsTransient` accept Errno 32 (ERROR_SHARING_VIOLATION) under GOOS=windows; its message records the walk test still failing (87 of 1998) after `3c4ab6c10`. `109f11983`, which iteration 180 credited, fixed `TestCheckpointResolutionDuringPublishes` (fb69af5e3's failure, where the walk test already passed).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 66,841 tok): **RESOLVE 90%**, citing `acaf9a301` ([judge](fleet-mission-evidence/iteration181/judge.md)).
  - It was given the question, the ticket's filing text and a pointer to row 80 marked as claims, not the controller's table or verdict.
  - It read 31 Windows job logs over 17 heads (12-06 21:18Z to 12-07 15:08Z) and found the same FAIL→PASS boundary and the same correction to row 80, plus three wording errors in the row.
  - Its strongest objection: a race can recur; 10 consecutive passes is evidence, not proof. Not blocking; a recurrence is a new ticket.
  - The controller re-read its load-bearing jobs (the two FAILs and the first PASS) by the same job ids.
- Resolved with `--sha acaf9a301981381411f20ed21500d54a78339354`; triage replied. Open tickets 13 → 12. Row 80 tagged.
- Weekly external-issue sweep ([table](fleet-mission-evidence/iteration181/issue-sweep.md)): 145 open issues, matching the search total of 145. 131 have zero mentions across charter, log, log archive, status archive, dashboard and index. The 70 filed since the 11-30 sweep are language core, stdlib, CLI, coordinator, rig-lock/eval, Daneel, package and IFC reports and the two bookkeeping threads. None is in fleet Authority; 0 new queue items. Positive control fires; a fresh negative literal reads 0.

**Ruled out**:
- Citing `109f11983`, as row 80 and iteration 180 did: the walk test passed before it, at `acaf9a301` and `fb69af5e3`.
- Taking the `--- PASS:` proof from `test-windows`: that job is non-verbose, so an empty grep there says nothing.
- Resolving row 78 too: its sprint is still `in_progress`, and D-FLEET-46 = A is one per fire anyway.
- Queueing any swept issue: the harness-shaped titles (#2598, #2607 coordinator; #2605, #2589 rig lock and eval) sit in `internal/coordinator`, eval tooling or Daneel, outside the Authority allowlist.
- An idle fingerprint record: this fire picked and resolved a ticket.

**Retro lane**:
- Friction 1: iteration 180 recorded the wrong completing commit for row 80, because it saw `test-windows` turn green on `109f11983` and took the nearest attended Windows commit. `test-windows` cannot show which test passed. One instance; verification rule 3b (match a passing check's scope to the sentence) already covers it. No edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed, filed 12-05 15:08Z, resolved about 53 h later; the fix was attended.
- Clause 3 MET (12 open).
- Clause 4: a picking fire, correctly not idle.
- Clause 5 preserved (no code landed).
- Harness share over the last 20 iterations: 6/20 (all tagged).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions (charter line count, 178 in the archive, a queue row present); the routing-models check; the secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i181-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 78 once M-MISSION-WORKTREE-SLOTS closes (D-FLEET-46 = A).
2. D-FLEET-53 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle: a judged NONE fire, then the idle fingerprint.

**Routing evidence**: base=`5219f456dff4d5a5ae46350dcd28890858593f70`@2026-12-07T18:51:07Z (Gate 1); record slot based at the same SHA (18:59:38Z read, no drift).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 66,841 tok, 11 tool calls, about 222 s.
- Judge independence: sonnet ≠ opus controller. The brief carried the question, the ticket text and pointers, not the controller's results.
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. The evaluator ran on the Agent tool. Designer, planner and executor had no work, because a D-FLEET-46 resolution and an issue sweep are bookkeeping. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 182 — 2026-12-08 — `recipe:codex-role-gocache-not-forwarded` LANDED + RESOLVED: #2679 → `f07a5b5b2` makes `mc_codex_env_args` forward exactly `GOCACHE` and `GOMODCACHE` into codex shells, and the Gate-3 recipe export both, so a codex planner or executor builds against the mission Go cache, not the sandbox-denied default (independent sonnet judge PASS 92, 0 blocking; the base helper turns 3 of the 6 new arms red) [HARNESS]

**Pick**: the fire woke on two new tickets (12 → 14 open), both 1 slot, blocking none: `skill:weekly-report-lookup-picks-copy-without-mission` (stapledon 153, 12-07 22:40Z) and `recipe:codex-role-gocache-not-forwarded` (world 494, 12-07 23:30Z). Took the second: it cost World 494 a judge FAIL 67, and it hits the fleet's own codex planner and executor. The first had a working workaround; it is queue row 85, next. Iteration 181's **Next**, re-measured:
- Row 78's sprint is still `in_progress`.
- D-FLEET-53 is unanswered: 0 allowlisted directives on #2670 (4 comments) or #2504 (38).
- The codex-lane `completed_at` fix has no taker.
The ticket is in fleet Authority (`tools/launchd/**`, `.claude/skills/mission-*/**`, `.agents/skills/mission-*/**`) and mechanical (env forwarding: not routing, lane order, quota or billing), so not HD-2a.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration182/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target. The pin is origin/dev `376c6b7b0` (drift 0).
- Self-notices rc 1 on two crash notices, both already credited: 12-05 rc=143 (iteration 174, at 175) and 12-07 04:21Z rc=1 (iteration 179, at 180). 0 transcript notices from earlier fires. No watermark file for #2670 or #2504, so both were read whole.
- Died-mid-flight traces: no open fleet PR; plan, exec, judge and record slots acquired clean.
- Ledger valid; OPEN D-FLEET-44, 45, 52, 53, unchanged; no attended flip.
- Dev `376c6b7b0`: 14 check-runs, none red. `Build and Release` on that push sat `queued` for about 7 h with 0 jobs, then a second run hit `startup_failure` with 0 jobs. No step ran, so the cause was the provider, not code. The dev push of `f07a5b5b2` ran normally. V1 owns repo reds; recorded only.

**Reproduction** (first-party, `376c6b7b0`):
- `mc_codex_env_args` with both vars exported: `forwarded=51`, and neither name appeared in argv.
- Inside `codex sandbox` with those args, `GOCACHE` and `GOMODCACHE` were unset and `go env GOCACHE` = `~/Library/Caches/go-build`. Outside, it was `~/.cache/ailang-mission-go`.
- In the recipe, `GOMODCACHE=$(go env GOMODCACHE)` was never exported, so the wrapper process could not see it even with the helper fixed.

**Did**:
- Baselined on pristine `376c6b7b0`: `test_codex_controller_env.sh` 18/0; `bash -n` and `shellcheck -x` rc 0 on both shell files; `make check-changelog` rc 0; `test_secrets_scope_dry_run.sh` rc 0.
- Planner: codex, plan slot ([directive](fleet-mission-evidence/iteration182/planner-directive.txt), [plan](fleet-mission-evidence/iteration182/plan.md)). The controller fixed the design: two exact names, no wildcard, no default, and the recipe `export`. The planner scanned every codex launch path and added arms (a)–(e).
- Executor: codex, exec slot ([directive](fleet-mission-evidence/iteration182/executor-directive.txt), [report](fleet-mission-evidence/iteration182/executor-report.md)). No deviations; `bounded` left unchanged as directed. The 6 real-codex arms were UNINFORMATIVE UNDER SANDBOX (nested `sandbox_apply: Operation not permitted`), and the executor labelled them so.
- Controller, outside the sandbox: `.agents` mirror synced (`cmp` clean). The suite ran 24/0, or 18/0 with 4 skips without codex.
- Mutation: the new suite on a scratch `tools/` copy holding the base helper gives `passed=21 failed=3` (argv, go-cache-e2e forwarding, mutation-drop-gocache).
- With the fix, inside `codex sandbox`, `go env GOCACHE` = `~/.cache/ailang-mission-go`, rc 0.
- `make test-launchd-drivers`: all 65 suites passed (470 s).
- Dry-runs under the idle, armed stapledon profile, pinned to `993b21ae5`, both rc 0: healthy `lanes=ok`; degraded (`codex:bogus`) `lanes=DEGRADED(1)`, handed to haiku. No pidfile written; stapledon's idle fingerprint unchanged.
- Judge: sonnet, own judge slot, PASS 92, 0 blocking ([judge](fleet-mission-evidence/iteration182/judge.md)). Its own mutants: drop GOCACHE (3 red), drop GOMODCACHE (2 red), `GO*` wildcard (2 red), base helper (3 red). Dropping the recipe `export` survives, because it is prose.
- PR #2679: the required `build`, `checks`, `docs-gate`, `lint` and `test` all passed, as did `launchd drivers (bash 3.2)`.
  - One `Build macos-latest` leg failed `TestRuntimeNestedStopUsesRemainingDeadline` (`internal/effects`, untouched, 0.02 s: "stalled nested cleanup reported success"). The other macOS leg passed it on the same tree in the same run (0.15 s), so it is a timing flake. Re-run fired.
  - Merged with a merge commit, `--match-head-commit 993b21ae5` → `f07a5b5b2`.

**Ruled out**:
- A `GO*` wildcard: it would forward `GOFLAGS`, `GOPROXY`, `GOPRIVATE` and `GOTOOLCHAIN`, which change build behaviour inside a role; an arm pins them out.
- A default GOCACHE when unset: that is a silent fallback. Unset forwards nothing, and Go keeps its own default.
- Routing the other codex launchers (`mission codex-exec`, the quorum seat, `lane-probe.sh`) through the helper: none runs Go in a role. Not this ticket.
- Changing the existing `bounded` test helper, as the plan proposed: it is unnecessary, and the directive forbade it.
- Treating the macOS leg failure as caused by this diff: the diff has no Go, and the twin leg passed the same test.

**Retro lane**:
- Friction 1: a controller `sed -E` redaction (`\s`, which BSD sed does not support) printed a credential value from `~/.codex/config.toml` into this fire's transcript. The key name is in the private controlplane notice; it needs rotating. Gate 0 already says to read the environment by name, and the operator memory says never to print secret values. The friction is reading a secrets-bearing config at all: `grep -n` for key names, or `awk -F=` printing `$1` only. One instance this fire; the rule covers it. No skill edit.
- Friction 2: the recipe's prose ("inherits `$GOCACHE`") stood as a claim no test could check. The judge's strongest objection is the same shape, aimed at `--add-dir`. One instance; no edit.
- No skill edit this fire (the gate-3-route.md change is the ticket's fix, not a retro edit).

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: this ticket was filed 12-07 23:30Z and resolved about 4 h later.
- Clause 3 MET (13 open).
- Clause 4: a woken fire, correctly not idle.
- Clause 5 preserved: the done-gate passed.
- Harness share over the last 20 iterations: 6/20 (all tagged).
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions (charter 457 → 459 lines, 179 in the archive once, 3 stamps live); the routing-models check; the secret scan on every staged evidence file.

**Landing**: build PR #2679 merged `f07a5b5b2`; record-only PR `fleet/i182-record`, merged at Gate 3b once its required checks pass.

**Next**:
1. Row 85: `skill:weekly-report-lookup-picks-copy-without-mission`, after a first-party repro.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes (D-FLEET-46 = A).
3. D-FLEET-53 once answered.
4. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`376c6b7b0cc815b3047a08945419e88603f136fc`@2026-12-08T02:23:06Z (Gate 1); exec slot based at the same SHA (02:30:30Z read, no drift); record slot at `f07a5b5b2`.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc was warranted for a two-name allowlist fix; the directive and plan carry the design (precedent 142, 145, 176, 178, 180).
- Planner: resolver `agent-tool opus fail-closed:no-doc`; the role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0). 1 run, 119,504 tok. `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. 1 run, 61,088 tok.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, own judge slot. 1 spawn, 61,043 tok, 8 tool calls, about 91 s.
- Judge independence: cross-vendor (sonnet vs the codex generator; controller opus). The brief carried the ticket text and questions, not the controller's results or verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. Planner and executor ran on the codex recipe, which is what the table routes them to; the evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 183 — 2026-12-08 — Gate-1 dev red from attended `4a0668a1e`: the fleet-scope half (`test_codex_quota_admission.sh` still pinned the old haiku executor rung) built as #2682 and judged PASS 92, then SUPERSEDED by attended `edea2df77`, which fixed both halves; #2682 closed unmerged [HARNESS]

**Pick**: Gate 1 found dev red, and it outranked iteration 182's **Next** (row 85). Every head since attended `4a0668a1e` (08:24Z) failed two things; parent `96283538f` had 0 red.
- The non-required `launchd drivers (bash 3.2)`: 1 of 65 suites, `test_codex_quota_admission.sh` prints `FAIL opus-before-pi positive: opus claude:claude-sonnet-5-5 probes=2`. The commit moved the driver's executor Anthropic rung default from haiku to sonnet and updated `test_mission_routing.sh`, but not this test.
- The required `test`: `TestDriverPiOpenRouterRungsAreHeld`. The new rungs `pi:openrouter/z-ai/glm-5.4` and `moonshotai/kimi-k3.1-pro` have no pi registry row and no canonical `maxTokens`.

V1, which owns repo reds, is disabled. Half 1 is in Authority (`tools/launchd/**`; D-FLEET-50 = A; precedent row 38). It is also the fleet's own done-gate suite, so every ticket fix was blocked behind it. Half 2 is outside Authority (`internal/modelreg/**`, `tools/pi-extensions/models.mission.json`) and is billing-guard class (HD-2a), so it was to park for Mark. A controlplane CLAIM (`inbox_1796723263317_709fb4dd`) named both halves.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration183/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev, at both the resolved symlink target and the CWD copy. The pin is origin/dev `6868b3ece` (drift 0).
- Self-notices rc 1 on the two crash notices already credited at 175 and 180. 0 transcript notices. No watermark file for #2670 or #2504, so both were read whole.
- 0 allowlisted directives: #2670 (5 comments), #2504 (38).
- Died-mid-flight traces: no open fleet PR, and no slot or branch newer than 182.
- Ledger valid; OPEN D-FLEET-44, 45, 52, 53, unchanged.

**Did**:
- Reproduced both failures first-party at `6868b3ece`. The installed rig pi config has no entry for either new rung; control: the old rungs read `maxTokens=32000`.
- Baselined on the pristine plan slot. In the mission session env, `test_mission_routing.sh` reads rc 1 (2 FAIL); under `env -i` it reads rc 0, 146/0. The mission env leaks into two arms, so the gate is run clean.
- Planner: codex `gpt-6.2-sol`, plan slot ([directive](fleet-mission-evidence/iteration183/planner-directive.txt), [plan](fleet-mission-evidence/iteration183/plan.md)). Test-only expectations with an independent sonnet literal; comment-only driver and env edits; a scan of every other haiku mention (all fixtures or history).
- Executor: codex `gpt-6.2-sol`, exec slot ([directive](fleet-mission-evidence/iteration183/executor-directive.txt), [report](fleet-mission-evidence/iteration183/executor-report.md)). No deviations. In-sandbox routing results were labelled UNINFORMATIVE.
- Controller, outside the sandbox:
  - Admission test rc 0.
  - 0 non-comment changed lines in the driver and env files; `_ex_rung` byte-identical.
  - Clean-env routing 146/0; `bash -n` rc 0 ×4; shellcheck headers 21/23/3/3 → 20/23/3/3; `make check-changelog` rc 0.
  - Mutation (driver default → haiku) rc 1 with the exact FAIL line.
  - `make test-launchd-drivers` 65/65.
  - Dry-runs under the idle, armed stapledon profile, pinned to `94df7983c`: healthy `lanes=ok`; degraded (`codex:bogus`) handed to `claude:claude-sonnet-5-5`. No pidfile; stapledon state unchanged.
- Judge: sonnet, own judge slot, PASS 92, 0 blocking ([judge](fleet-mission-evidence/iteration183/judge.md)). Its 9 driver mutants were all killed: default haiku, empty or opus; `fb` handoff removed; chain export dropped; probe removed or inverted; ledger text changed.
- Committed `94df7983c` and opened #2682.
- While its CI ran, attended `edea2df77` (10:59 CET) landed on dev. It makes the same test edit (sonnet literal) plus a 2-line driver note. It also adds `pi-or-glm-5-4` / `pi-or-kimi-k3-1-pro` registry rows and canonical entries at `maxTokens 65536`, which clears half 2 as well. Its message records the sonnet rung as Mark's attended model upgrade.
- Closed #2682 as superseded (comment posted first, count 0 → 1), deleted its branch, and stopped its CI poller.

**Ruled out**:
- Reverting the driver default to haiku: a routing change (HD-2a), and the attended `edea2df77` confirms sonnet was intended.
- Fixing `TestDriverPiOpenRouterRungsAreHeld` from the fleet: the two files are outside the scope guard, and a cap value is a billing-guard choice. Moot now that `edea2df77` landed it.
- Rebasing #2682 for its extra comment wording (the stale "Set …sonnet… to go back" line, and the two env comments that still say haiku): cosmetic, no ticket, so it would be self-sourced ("while I'm here").
- Filing D-FLEET-54 for half 2: drafted, not filed, because the attended fix made it moot.
- Reading the session-env `test_mission_routing.sh` FAILs as a code red: they vanish under `env -i` on the same tree.

**Retro lane**:
- Friction 1: an attended session fixed the same red about 40 minutes after the CLAIM, in the same file, so the fleet's build was wasted. The CLAIM reached `controlplane`, but nothing tells the controller when a claimed item lands elsewhere. The Gate-2 fresh-origin check runs only at pick time, and the iteration has no re-fetch before the build. One instance; no skill edit.
- Friction 2: `test_mission_routing.sh` reads red in the mission session because exported routing vars leak into two arms. Iteration 182's planner reported the same arms as sandbox artifacts. One instance as an environment cause; recorded.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket in play.
- Clause 3 MET (13 open).
- Clause 4: a woken fire, correctly not idle.
- Clause 5 preserved: nothing landed by the fleet.
- Goal unmoved (harness work by charter, superseded).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (52 rows valid); `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation (charter 459 → 459 lines, 180 moved to the archive once, 3 stamps live); the routing-models check; the secret scan on every staged evidence file.

**Landing**: build PR #2682 CLOSED unmerged (superseded by attended `edea2df77`). Record-only PR `fleet/i183-record`, merged at Gate 3b once its required checks pass on a dev base that `edea2df77` has turned green.

**Next**:
1. Row 85: `skill:weekly-report-lookup-picks-copy-without-mission`, after a first-party repro.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. D-FLEET-53 once answered.
4. The codex-lane `completed_at` fix (165), attended.
5. Attended, rig-only: add the two new rungs to `~/.pi/agent/models.json` (row 86).

**Routing evidence**: base=`6868b3ece1ed853fa59c148b59198a6401cd1b23`@2026-12-08T09:44:23Z (Gate 1). Exec slot at the same SHA (09:54:19Z snap, no drift). Record slot at `edea2df77` (origin/dev moved during the fire: attended).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc was warranted for a test-expectation fix (precedent 142, 145, 176, 178, 180, 182).
- Planner: resolver `agent-tool opus fail-closed:no-doc`. The role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0). 1 run, 116,550 tok.
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. 1 run, 108,848 tok.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, own judge slot. 1 spawn, 61,918 tok, 9 tool calls, about 71 s.
- Judge independence: cross-vendor (sonnet vs the codex generator; controller opus). The brief carried the item and questions, not the controller's results or verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. Planner and executor ran on the codex recipe, which is what the table routes them to; the evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 184 — 2026-12-08 — `skill:weekly-report-lookup-picks-copy-without-mission` BUILT as #2689 (judge sonnet PASS 90, 0 blocking; 7/7 real mutants killed; 66/66 launchd suites), merge BLOCKED only on dev's required `lint`, red since attended `ac80fdb45` (`os.Getenv` in `internal/executor/pi/args.go`, outside fleet scope); record stacked on the PR, ticket stays open [HARNESS]

**Pick**: iteration 183's **Next** (1), queue row 85. Gate 1 found dev red at `b79857dc7`: `test` (`TestIsolationEnvAndWriteAudit`, `tools/downstream`) and `Build macos-latest` (`TestRuntimeNestedStopUsesRemainingDeadline`, `internal/effects`). The commit is docs-only and its parent `d4b923dfa` was green; `go test ./tools/downstream -run TestIsolationEnvAndWriteAudit -count=20` passed locally; both failed jobs passed on re-run (attempt 2). Flakes, outside Authority, so they did not outrank the pick. The higher-slot tickets (rows 18 and 24) wait on D-FLEET-53; the rest are ruling-gated, out of Authority, or waiting on a sprint. In Authority (`.claude/skills/mission-*/**`, `.agents/skills/mission-*/**`, `scripts/test_mission_*`, `make/test.mk`) and mechanical, so not HD-2a.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration184/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev, at both the resolved symlink target and the CWD copy. The pin is origin/dev `b79857dc7` (drift 0).
- Self-notices rc 1 on the two crash notices already credited at 175 and 180. 0 transcript notices. No watermark file for #2670 or #2504, so both were read whole.
- 0 allowlisted directives: #2670 (6 comments). No rotation due (#2670 created 12-07 12:14Z, after the Monday boundary).
- Died-mid-flight traces: no open fleet PR; the newest fleet branch and slot were iteration 183's.
- Ledger valid; OPEN D-FLEET-44, 45, 52, 53, unchanged.

**Reproduction** (first-party, real rig copies, `python3 <copy> --mission <m>`):
- Driver pin and `~/dev/sunholo-data/ailang`: stapledon rc 0 2953 B, fleet rc 0 2083 B, v1 rc 0 2166 B.
- `~/dev/sunholo-data/ailang-motoko` (last commit 09-30): `--help` mentions `--mission`, but stapledon and fleet each give rc 1 and 0 B ("unknown mission"); v1 rc 0.
- End to end (snippet extracted from the skill file, CWD without `tools/`, real `$HOME`, stub `gh`): the base snippet posts nothing and prints "weekly report generated but did not post"; the new snippet posts the 2,938 B stapledon report.

**Did**:
- Planner: codex `gpt-6.2-sol`, plan slot ([directive](fleet-mission-evidence/iteration184/planner-directive.txt), [plan](fleet-mission-evidence/iteration184/plan.md)). The controller fixed the design: driver pin first, then repo-local, the ailang checkout and the motoko checkout; a copy qualifies only if it generates a non-empty report for `$MISSION_NAME` with rc 0; the output file is removed before each try; a loud line naming every copy tried, with rc and bytes; the snippet between extraction markers. The planner added the inode witness for the stale-file arm, because `>` truncation alone would hide a missing `rm -f`.
- Executor: codex `gpt-6.2-sol`, exec slot ([directive](fleet-mission-evidence/iteration184/executor-directive.txt), [report](fleet-mission-evidence/iteration184/executor-report.md)). No deviations; no sandbox denials. The new suite `scripts/test_mission_weekly_opener.sh` extracts the snippet from `gate-5-retro.md` and runs 8 arms under `env -i` with fixture copies and a stub `gh`; extraction fails loudly on missing, duplicated or reordered markers.
- Controller, outside the sandbox:
  - `.agents` mirror synced (`cmp` clean); `test_agents_skills_sync.sh` 7/0.
  - Suite 8/0 with `MUTANT RED b`; `bash -n`, `shellcheck -x`, `make check-changelog` rc 0.
  - Mutation in the judge slot: dropping the driver-pin candidate gives `FAIL a`, rc 1.
  - `make test-launchd-drivers`: all 66 suites passed (524 s). The pristine-base run read 64/65, its one red the load-sensitive fork-rate arm of `test_motoko_connection_probe.sh` ("instrument failure, not a verdict"), which ran beside the codex executor and passed in the later run.
  - Dry-runs under the idle, armed stapledon profile, pinned to `c82331f8a`: healthy rc 0 `lanes=ok`; degraded (`codex:bogus`) rc 0 `lanes=DEGRADED(1)`, handed to `claude:claude-sonnet-5-5`. No pidfile; stapledon state unchanged.
- Judge: sonnet, own judge slot, PASS 90, 0 blocking ([judge](fleet-mission-evidence/iteration184/judge.md)). Mutants: drop `[ -s ]` (arm c red), drop `rm -f` (f), motoko first (c), drop the pin candidate (a), the old `--help` check (a), post failure exits 1 (g), diagnostic without rc/bytes (e); two no-op controls survived as expected. Deductions: no unset-`TMPDIR` arm and no real-generator arm (the controller's end-to-end run above covers the second), stale "falls through to `echo`" wording in (a), and the dropped war story in (d).
- Committed `c82331f8a`, pushed (pre-push scope guard passed), opened #2689.
- Gate 3b: every PR check passed except the required `lint`: `internal/executor/pi/args.go:103:32: use of os.Getenv forbidden … (forbidigo)`. That line is not in this diff. It arrived with attended `ac80fdb45` (17:52 CET), which landed on dev after this branch's base, and dev's own `lint` at `ac80fdb45` is `failure`. The PR merge ref inherits it, so a rebase cannot clear it. Handed off on controlplane (`inbox_1796749745713_78ad8bc7`, payload verified). A bounded 45-minute dev watcher timed out with dev still on `ac80fdb45`.

**Ruled out**:
- Fixing `args.go` from the fleet: `internal/executor/**` is outside the scope guard. V1, the repo-red owner, is disabled.
- Merging #2689 past the red, or behind auto-merge: an armed auto-merge on an inherited red never re-runs (Gate 3b), and a required check is not the fleet's to bypass.
- Resolving the ticket now: no fix commit is on origin/dev yet.
- Reading dev's `b79857dc7` reds as code: docs-only commit, green parent, 20/20 local, both re-runs green.
- Dropping the motoko copy from the lookup: harmless last under the generation check, and the ticket asked only for the per-mission check and the pin-first order.
- Rewriting the stale "falls through to `echo`" wording in (a): judge nit, cosmetic, no ticket.

**Retro lane**:
- Friction 1: for the second fire running, an attended commit landed on dev mid-iteration and changed what the fleet's PR could do (183: superseded the build; 184: a new required red). Different mechanisms (duplicate work, inherited red); one instance each. No skill edit.
- Friction 2: the pristine-base `make test-launchd-drivers` was run concurrently with the codex executor, which tripped the load-sensitive probe arm and cost a second full run to read the base. The operator memory already names that arm as load-sensitive. One instance; recorded.
- No skill edit this fire (the `gate-5-retro.md` change is the ticket's fix, not a retro edit).

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: this ticket was filed 12-07 22:40Z; built and judged by about 17:51Z on 12-08 (about 19 h), not yet resolved.
- Clause 3 MET (13 open).
- Clause 4: a picking fire, correctly not idle.
- Clause 5 preserved: the done-gate passed; nothing merged.
- Harness share over the last 20 iterations: 7/20 (all tagged).
- Goal unmoved (harness work by charter; not landed).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions; the routing-models check; the secret scan on every staged evidence file.

**Landing**: PR #2689 OPEN (head `c82331f8a` plus this record), blocked only on dev's required `lint` from attended `ac80fdb45`. The next fire merges it once dev's `lint` is green, after a rebase so the checks re-run, then resolves the ticket citing the fix commit.

**Next**:
1. Merge #2689 once dev's `lint` is green (rebase first; the inherited check never re-runs on its own), then resolve `skill:weekly-report-lookup-picks-copy-without-mission` with the fix commit's SHA on origin/dev.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. D-FLEET-53 once answered.
4. The codex-lane `completed_at` fix (165), attended.
5. Attended, rig-only: add the two new rungs to `~/.pi/agent/models.json` (row 86).

**Routing evidence**: base=`ac80fdb45882fc1f446ae32fe3593dcdc5acb0d5`@2026-12-08T17:09:34Z (Gate 4). Gate 1 base `b79857dc7ad33172c375375493e694341f006c74`@2026-12-08T16:33:49Z; the exec slot was based at `b79857dc7` (16:42:46Z read, no drift); origin/dev then moved to attended `ac80fdb45` during the fire.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc was warranted for a skill-snippet fix; the directive and plan carry the design (precedent 142, 145, 176, 178, 180, 182, 183).
- Planner: resolver `agent-tool opus fail-closed:no-doc`; the role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0). 1 run, 72,736 tok. `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. 1 run, 68,224 tok.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, own judge slot. 1 spawn, 57,782 tok, 5 tool calls, about 73 s.
- Judge independence: cross-vendor (sonnet vs the codex generator; controller opus). The brief carried the ticket and questions, not the controller's results or verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, the evaluator required. Planner and executor ran on the codex recipe, which is what the table routes them to; the evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 185 — 2026-12-09 — NONE: #2689 still blocked only on dev's required `lint` (`os.Getenv` at `internal/executor/pi/args.go:103`, outside fleet scope), unchanged at `aef7201ef`; the other 12 tickets are ruling-gated, out of Authority, or waiting on an unclosed sprint (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 184's **Next** was re-measured item by item:
1. #2689 cannot merge. Dev HEAD `aef7201ef` still fails the required `lint` (job 147878620550, log 53,234 B): its one `##[error]` is `internal/executor/pi/args.go:103:32` (`os.Getenv`, forbidigo), the same line attended `ac80fdb45` introduced. The two dev commits since (`7ad01037a`, `aef7201ef`) are docs and finetune records; none touches `internal/executor/pi` or a mission path. The PR is `BLOCKED` with every other check green, so a rebase cannot clear it.
2. Row 78's sprint `M-MISSION-WORKTREE-SLOTS` is still `in_progress` (M4 not passed).
3. D-FLEET-53 is unanswered: 0 allowlisted directives in 7 comments on #2670.
4. and 5. are attended work with no taker.
6. Why the fire ran: 184 picked work, so no idle record existed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration185/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target. The pin is origin/dev `aef7201ef` (drift 0).
- Self-notices rc 1 on the two crash notices already credited at 175 and 180. 0 transcript notices. No watermark file for #2670 or #2504, so both were read whole.
- Died-mid-flight traces: the only open fleet PR is #2689, which carries iteration 184's record; this record stacks on it.
- Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53, unchanged.
- Tickets: 13, the same set as 184's. Dev's non-green checks are the required `lint` and the non-required SonarCloud.

**Did**:
- Ran the independent judge before showing it any controller screen. It answered NONE 85% ([judge](fleet-mission-evidence/iteration185/judge.md)) and screened all 13 tickets and the four OPEN rows against the draft-diff guardrail: none qualifies.
- Verified first-party the judge's load-bearing claims: the PR state, dev's `lint` log, the line at HEAD, and the sprint JSON reading `in_progress`.
- Annotated rows 78 and 85 with this fire's readings. Rotated the 182 stamp into the status archive.

**Ruled out**:
- Fixing `args.go` from the fleet (the judge's strongest objection): `internal/executor/**` is outside the scope guard, and the getter it needs belongs with that file. Handed to Mark at 184 (controlplane) and escalated by triage 83 (D-TRIAGE-96); no new hand-off sent.
- Rebasing #2689 now: the red is on dev itself, so the merge ref inherits it.
- A bounded dev-green watcher: 184 ran 45 minutes with no change, and at 01:00 CET an attended fix is unlikely inside a slot. Dev turning green changes the fleet fingerprint, which wakes the next fire.
- Writing to or reading the `mission-fleet` inbox: unread = open.

**Retro lane**:
- No new friction. No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. Row 85 (filed 12-07 22:40Z) passes 48 h at 12-09 22:40Z; landing depends on an attended `lint` fix.
- Clause 3 MET (13 open).
- Clause 4: this fire was not idle-eligible, because 184 picked; it records an idle fingerprint at Gate 5 so the next unchanged fire is free. #2689 stays open, blocked only on a required dev red, which the idle rule allows.
- Clause 5 preserved (no code landed).
- Harness share over the last 20 iterations: 6/20 (all tagged).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions; the routing-models check; the secret scan on every staged evidence file.

**Landing**: record stacked on PR #2689 (`fleet/i184-weekly-opener`). The next fire whose fingerprint changes because dev's `lint` went green rebases #2689, merges it, and resolves row 85 citing the fix commit.

**Next**:
1. Merge #2689 once dev's `lint` is green (rebase first; the inherited check never re-runs on its own), then resolve `skill:weekly-report-lookup-picks-copy-without-mission` with the fix commit's SHA on origin/dev.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. D-FLEET-53 once answered.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`aef7201efb88fc11cb10c95f14114f7d1bb96926`@2026-12-09T00:02:04Z (Gate 4; the Gate 1 base was `aef7201efb88fc11cb10c95f14114f7d1bb96926`@2026-12-08T23:58:55Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 71,268 tok, 7 tool calls, about 44 s.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and pointers to the inputs, not the controller's screen or verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on the Agent tool. Designer, planner and executor had no work on a NONE fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 186 — 2026-12-09 — `skill:weekly-report-lookup-picks-copy-without-mission` LANDED + RESOLVED: #2689 rebased onto `803c49d9d` and merged as `92bde8879` (fix `a43ce905c`) once dev's required `lint` went green at attended `6081fc49c`; the merge's required `checks` is red from attended `2be61ef62`, inherited from the parent (independent sonnet judge PASS 90, 0 blocking) [HARNESS]

**Pick**: row 85, iteration 185's **Next** (1). Its only blocker was dev's required `lint`, and attended `6081fc49c` cleared it (the `AILANG_PI_EXTRA_EXT` read moved into `internal/config`; CI success at `6081fc49c` and `1f9893b50`). The work was already built and judged at 184, so this fire's deliverable was to verify and land it, not redo it.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration186/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target.
- Self-notices: the two crash notices on #2504 already credited at 175 and 180. 0 transcript notices. No watermark file for #2670 or #2504, so both were read whole.
- Directives: 0 allowlisted in 8 comments on #2670. Ledger valid, 52 rows; OPEN D-FLEET-44, 45, 52, 53.
- Open fleet PR #2689 carried 184 and 185's records, so Gate 1 read the record from that branch.
- Dev at Gate 1: `0333c8782` red on `checks`, `launchd drivers` and `test`, all from the stale release-manager `.agents` mirror and context budget, which `803c49d9d` fixes.
- Tickets: 13, the same set as 185's.

**Did**:
- Rebased #2689 in exec slot `exec-1` onto `803c49d9d`. The rebase was clean, and `git range-diff` shows all three commits patch-identical to the judged ones. Force-pushed with lease; head `a2e0194b4`.
- Ran the local gates on that head: opener suite 8/0; `test_agents_skills_sync.sh` rc 0; `make check-changelog` and `make check-context-docs` rc 0; `make test-launchd-drivers` all 66 suites passed.
- Ran the independent judge on the rebased head before reading CI: PASS 90, 0 blocking, 6 of 7 mutants killed and the survivor equivalent ([judge](fleet-mission-evidence/iteration186/judge.md)). It reported 7 mutants from 4 tool calls, so its claims were re-measured. The scratch directories exist, and the controller's own scratch mutant (drop `&& [ -s "$WK" ]`) dies on arm c while the unmutated copy passes.
- PR checks on `a2e0194b4`: all five required (`test`, `lint`, `build`, `docs-gate`, `checks`) green. `test-windows` and `Build windows-latest` red on `TestModuleRoot`, identical on dev `803c49d9d`, from attended `d856dd091`, and fixed on dev by attended `39788852e` during the fire. `checks` took 45 min against 12–17 min on the two dev runs before it, then passed.
- Merged with `--merge --match-head-commit a2e0194b4…` → `92bde8879` (12:54:50Z).
- Polled the merge's check-runs: `test`, `lint`, `build`, `launchd drivers (bash 3.2)`, `test-windows`, `Build ubuntu/windows`, `govulncheck` and SonarCloud green. `checks` red, its one `##[error]` being `check-planned-status` on `design_docs/planned/m-diag-12b-round7-fixes.md` (`**Status**: Implemented`), added by attended `2be61ef62`. The parent `f456e5783` is red the same way, so the red is inherited (Gate 3b (c)), not a blocker. Both `Build macos-latest` legs stayed queued for a runner past 13:20Z; they are not required.
- Resolved the ticket with `--sha 92bde8879`; the CLI replied to stapledon. Open tickets 13 → 12.
- Annotated D-FLEET-52 with the second instance and revised its recommendation to A-general. Updated row 85 and rotated the 183 STATUS stamp into the archive.

**Ruled out**:
- Fixing `m-diag-12b-round7-fixes.md` from the fleet. It sits inside fleet write scope, but D-FLEET-52 is OPEN with default B. Same hold as 161–164.
- Treating the merge's `checks` red as this PR's. The red is on the parent, and the PR's own `checks` on `a2e0194b4` passed before `2be61ef62` reached dev.
- Waiting for the queued macOS `Build` legs. They are not required, and the same workflow's ubuntu and windows legs passed on the merge.
- Re-running the planner or executor. Nothing changed in the fix: range-diff `=` on all three commits.

**Retro lane**:
- No new skill friction.
- The D-FLEET-52 class recurred (2026-12-01 `a177cb6fd`, 2026-12-09 `2be61ef62`). That is routed to Mark as a revised recommendation on the existing row, not as a skill edit.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 85 was filed 12-07 22:40Z and resolved about 12-09 13:25Z, about 39 h, within 48 h.
- Clause 3 MET (12 open).
- Clause 4: a picking fire, correctly not idle.
- Clause 5 preserved: the done-gate passed (pushed to origin/dev, launchd suites 66/66, the dry-runs from 184 unchanged by a patch-identical rebase).
- Harness share over the last 20 iterations: 7/20 (all tagged).
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`; `go test ./internal/mission/ -run Canonical`; the stamp regex; the STATUS rotation assertions (charter 460 → 456 after rotation → 460 with the 186 stamp, 183 in the archive once, 3 stamps live); the routing-models check; the secret scan on every staged evidence file.

**Landing**: build PR #2689 merged `92bde8879`. Record-only PR `fleet/i186-record`. It inherits dev's required `checks` red, so it merges once an attended fix clears that doc, or under D-FLEET-52 = A.

**Next**:
1. Merge the 186 record PR once dev's `checks` is green.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. D-FLEET-52 and D-FLEET-53 once answered.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`92bde8879778a833a1bb24d0a85d3e4f887a5ff5`@2026-12-09T13:25:25Z (Gate 4; the Gate 1 base was `803c49d9d8b8a1b1ecbb6c721a8bcc04fdaa5c90`@2026-12-09T12:07:24Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Built and judged at 184; nothing to design.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). The rebase was patch-identical, so there was nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). The controller did the mechanical rebase; no code changed.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 52,211 tok, 4 tool calls, about 52 s.
- Judge independence: sonnet ≠ opus controller, and it was not shown the 184 verdict as binding or the controller's reading.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on the Agent tool. Designer, planner and executor had no work on a land-only fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 187 — 2026-12-09 — 186 record PR #2697 rebased (patch-identical) and landed once attended `e9c211d98` cleared dev's required `checks` red; no ticket workable (12 open, all ruling-gated, out of Authority, or sprint-gated), so record-only (independent sonnet judge LAND-RECORD-ONLY 85%) [ADMIN]

**Pick**: iteration 186's **Next** (1), merging the 186 record PR once dev's `checks` is green. Attended `e9c211d98` moved `m-diag-12b-round7-fixes.md` to `implemented/v1_0_1`, and dev `CI` has been green from `ab45db1ea` to `9e8e1400b`. That met the condition. No ticket or OPEN row is workable, so this is a bookkeeping pick.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration187/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, both at the resolved symlink target and in the pin.
- Self-notices: rc 1 on the two crash notices on #2504, both already credited (at 175 and 180). 0 transcript notices. No watermark file for #2670 or #2504, so both were read whole.
- Directives: 0 allowlisted in 9 comments on #2670.
- Ledger valid, 52 rows. OPEN rows are D-FLEET-44, 45, 52 and 53, unchanged.
- Open fleet PR #2697 carried 186's record, so Gate 1 read the record from that branch.
- Tickets: 12, which is 186's set less row 85.
- Row 78's sprint is still `in_progress`.
- New required check on dev: `race-core` (attended `ab45db1ea`, `7e0fdf57e`).

**Did**:
- Re-created `fleet/i186-record` in slot `record-1` from `f6b4b5510`. Rebased it onto `ab44f829f`, with one clean intermediate rebase onto `5aef0ada4`. `range-diff` is `=`. The diff touches only `design_docs/fleet-mission*`.
- Ran the independent judge on the pick before writing this record: LAND-RECORD-ONLY, about 85% ([judge](fleet-mission-evidence/iteration187/judge.md)). The controller re-measured its load-bearing claims: range-diff, the planned doc's absence, the dev CI list, the ticket-set diff and the sprint status.
- Stacked this record on the branch and force-pushed with lease to #2697. The merge is gated on the PR's own required checks (Landing below).

**Ruled out**:
- Picking a ticket. All 12 are ruling-gated (D-FLEET-45, D-FLEET-53 class), out of Authority (coordinator, executor or CI test code), or sprint-gated (row 78). The judge found none new since 186.
- A draft diff for an OPEN row. D-FLEET-52 has no code step left: its second instance cleared attended. D-FLEET-44 and D-FLEET-45 default to B and are design-blocked. D-FLEET-53's action is a resolve, not code.
- Closing D-FLEET-52 because its case cleared. The loop never resolves its own rows, so it stays OPEN for Mark.
- A fresh PR instead of reusing #2697. Reusing it keeps the records one linear chain (Gate 1 rule).

**Retro lane**:
- No new skill friction.
- D-FLEET-52's class has now opened and cleared attended twice (`a177cb6fd`→`a66b85410`, `2be61ef62`→`e9c211d98`). Each time a fleet record PR waited about a day. That stays on the existing row and is not a skill edit.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket in play.
- Clause 3 MET (12 open).
- Clause 4: a fire with open tickets, correctly not idle.
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: 184 moved to the archive, and 3 stamps stay live.
- The routing-models check.
- The secret scan on every staged evidence file.

**Landing**: record-only PR #2697 (`fleet/i186-record`), carrying 186 and 187. It merges when its own required checks are green, `race-core` included; the outcome is in the Gate-5 report on #2670. If a required check goes red for a non-fleet reason, it holds and the next fire re-measures.

**Next**:
1. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
2. D-FLEET-52 and D-FLEET-53 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`ab44f829f` (record slot; the Gate 1 base was `5aef0ada44e3e0f0d12e592b7de8fd28fb53199f`@2026-12-09T19:28:59Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). The controller did the mechanical patch-identical rebase; no code changed.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 56,880 tok, 6 tool calls, about 33 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on the Agent tool. Designer, planner and executor had no work on a record-only fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 188 — 2026-12-10 — NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 187, and none is workable (ruling-gated, out of Authority, or sprint-gated); dev `lint` red at `7c7204fcd` is a `sum.golang.org` network error in `install-lint`, re-run (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 187's **Next** was (1) row 78 once M-MISSION-WORKTREE-SLOTS closes, (2) D-FLEET-52 and D-FLEET-53 once answered, (3) the codex-lane `completed_at` fix, attended, and (4) otherwise idle. None of (1)–(3) moved, so the fire is (4). 187's record PR #2697 merged as `f24c4d33c` before this fire, so nothing needed landing.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration188/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 12 compared `resources/*.md` match origin/dev per file at the resolved symlink target. The pin is at origin/dev.
- Self-notices: rc 1 on the same two #2504 crash notices, both already credited (175 and 180). 0 transcript notices.
- Directives: 0 allowlisted in 10 comments on #2670.
- Ledger valid, 52 rows. OPEN rows are D-FLEET-44, 45, 52 and 53, unchanged.
- Tickets: 12, identical to 187's (signature, `slots_lost`, `last_seen`).
- Row 78's sprint is still `in_progress`, last touched 2026-11-30.
- Died-mid-flight traces: no open `fleet/` PR. The slots hold only merged branches or old scratch.
- Dev `CI` at `7c7204fcd` is red on `lint` only:
  - `install-lint` failed verifying `gomodguard@v1.4.1` and `predeclared@v0.2.2` against `sum.golang.org`, with a `stream error ... INTERNAL_ERROR`. That is a network failure, not code.
  - Parent `f24c4d33c` is green on all 19 checks.
  - The controller re-ran the failed job (run 48391276522, attempt 2). V1 owns repo reds.

**Did**:
- Ran the independent judge on the pick before writing this record: NONE, about 85% ([judge](fleet-mission-evidence/iteration188/judge.md)).
- The controller re-measured the judge's load-bearing claims: the ticket diff, the ledger `--check`/`--open`, the sprint status, the `lint` job log (53,770 B, two `##[error]` network lines) and the parent's green.
- Wrote this record from slot `record-1` at `7c7204fcd` on `fleet/i188-record`.

**Ruled out**:
- Picking a ticket. All 12 are ruling-gated (D-FLEET-44, 45, 53), out of Authority (coordinator, executor or CI test code), already attended-fixed, or sprint-gated (row 78), as in 187.
- A draft diff for D-FLEET-44's option A, which is the judge's strongest objection. The row asks Mark whether to *request* a corrected design, after two blocked quorum rounds. The default is B, and any revision still needs Mark's design approval. Building it now would be self-sourcing a ruling.
- Treating dev's `lint` red as a fleet pick. It is infra, it is not in fleet scope, and it is not the fleet's doing (Gate 1 ownership rule). A re-run is the whole response.
- Closing D-FLEET-52 because its case cleared. The loop never resolves its own rows.

**Retro lane**:
- No new skill friction.
- Harness share over the last 20 log headlines: 7/20 (all 20 tagged). For the fleet that is its product work, not a breach.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket in play.
- Clause 3 MET (12 open).
- Clause 4: a fire with open tickets, correctly not idle. It records the idle fingerprint if its record PR merges this fire.
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: 185 moved to the archive, and 3 stamps stay live.
- The routing-models check.
- The secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i188-record`, merged when its own required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
2. D-FLEET-44, 45, 52 and 53 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`7c7204fcd` (record slot; the Gate 1 base was `7c7204fcd068e727785094c5216d9b8e33df64df`@2026-12-10T02:14:01Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). No pick, so nothing to design.
- Planner: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 63,644 tok, 8 tool calls, about 56 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work on a no-pick fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 189 — 2026-12-10 — NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 188, and none is workable (ruling-gated, out of Authority, or sprint-gated); dev green on all 19 checks at `cd5181b43` (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 188's **Next** was (1) row 78 once M-MISSION-WORKTREE-SLOTS closes, (2) D-FLEET-44, 45, 52 and 53 once answered, (3) the codex-lane `completed_at` fix, attended, and (4) otherwise idle. None of (1)–(3) moved, so the fire is (4). 188's record PR #2699 merged as `1af172eb5` before this fire, so nothing needed landing.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration189/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at both the resolved symlink target and the pin's own copy. The pin is at origin/dev.
- Self-notices: rc 1 on the same two #2504 crash notices, both already credited (175 and 180). 0 transcript notices.
- Directives: 0 allowlisted in 11 comments on #2670.
- Ledger valid, 52 rows. OPEN rows are D-FLEET-44, 45, 52 and 53, unchanged.
- Tickets: 12, identical to 188's (signature, `slots_lost`, `last_seen`).
- Row 78's sprint is still `in_progress`, last touched 2026-11-30. M1–M3 pass; M4's notes keep `passes` null until "one real fire per mission observed", an attended closure.
- Commits since 188's base `7c7204fcd`: 188's record and attended docs/finetune/README/MOTOKO commits. None touches a harness path or a ticket's subject.
- Died-mid-flight traces: no open `fleet/` PR. Slot `record-1` acquired clean.
- Dev `CI` and `Build and Release` green at `cd5181b43`; `check-runs` 19, none red. 188's `lint` network red cleared.

**Did**:
- Ran the independent judge on the pick before writing this record: NONE, about 85% ([judge](fleet-mission-evidence/iteration189/judge.md)).
- The controller re-measured the judge's load-bearing claims: the ticket diff, the ledger `--check`/`--open`, the sprint JSON (for the judge's staleness objection) and dev's check-runs.
- Wrote this record from slot `record-1` at `cd5181b43` on `fleet/i189-record`.

**Ruled out**:
- Picking a ticket. All 12 are ruling-gated (D-FLEET-44, 45, 53), out of Authority (coordinator, executor or CI test code), attended, or sprint-gated (row 78), as in 188.
- Treating the sprint as stale and unblocking row 78. M4's open criterion is an observation the attended sprint owner records; marking it would be closing someone else's sprint.
- Acting on D-FLEET-52 because it has recurred. Dev is green, and the loop never resolves its own rows.

**Retro lane**:
- No new skill friction. One controller-side slip: the first resource-drift loop compared the wrong paths (`resources/` prefix missing) and printed DIFF for every file; re-run with the right paths, all SAME. The skill's own snippet is correct.
- Harness share over the last 20 log headlines: 7/20 (all 20 tagged). For the fleet that is its product work, not a breach.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket in play.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire with open tickets; it records the idle fingerprint if its record PR merges this fire.
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: 186 moved to the archive, and 3 stamps stay live.
- The secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i189-record`, merged when its own required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
2. D-FLEET-44, 45, 52 and 53 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`cd5181b43` (record slot; the Gate 1 base was `cd5181b43b7b029ba5c4ce213d89e597aab3da5f`@2026-12-10T09:05:09Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). No pick, so nothing to design.
- Planner: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 57,007 tok, 3 tool calls, about 23 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work on a no-pick fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

## 190 — 2026-12-11 — NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 189, and none is workable (ruling-gated, out of Authority, or sprint-gated); new non-required `govulncheck` red on dev, fix outside Authority, handed to Mark (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 189's **Next** was (1) row 78 once M-MISSION-WORKTREE-SLOTS closes, (2) D-FLEET-44, 45, 52 and 53 once answered, (3) the codex-lane `completed_at` fix, attended, and (4) otherwise idle. None of (1)–(3) moved, so the fire is (4). 189's record PR #2701 merged as `19863f735` before this fire, so nothing needed landing.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration190/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=openrouter google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at both the resolved symlink target and the pin's own copy. The pin is at origin/dev.
- Self-notices: the same two #2504 crash notices, both already credited (175 and 180). 0 transcript notices.
- Directives: 0 allowlisted in 12 comments on #2670.
- Ledger valid, 52 rows. OPEN rows are D-FLEET-44, 45, 52 and 53, unchanged.
- Tickets: 12, identical to 189's (signature, `slots_lost`, `last_seen`, `blocking`).
- Row 78's sprint is still `in_progress`, last touched 2026-11-30.
- Commits since 189's base `cd5181b43`: 24 — 189's record, attended docs/finetune/`executor_oauth` work, and 18 `ailang-core-triage` design docs. None touches a harness path or a ticket's subject.
- Died-mid-flight traces: no open `fleet/` PR. Slot `record-1` acquired clean.
- Dev required contexts green at `62f080718`. **New non-required red:** `govulncheck (vuln gate)` on every commit since `0b83b0a5d` (a docs-only commit; green on parent `2da4e5644`), so a time-based advisory drop. The CI filter names GO-2026-7037, 7039, 7049, 7051 and 7052 as reachable and unallowlisted, plus module-level GO-2026-7038. Local `govulncheck ./...` on go1.26.11 names the fix: Go 1.26.12 and `golang.org/x/net` v0.64.0.

**Did**:
- Ran the independent judge on the pick before writing this record: NONE, about 85% ([judge](fleet-mission-evidence/iteration190/judge.md)).
- Checked the judge's strongest objection first-hand: `ci:distinct-build-test-failures` names tests in `cmd/ailang`, `internal/daemon` and `internal/run` only, none in the Authority allowlist.
- Handed the `govulncheck` red to Mark's `user` inbox: the fix touches `go.mod`, `go.sum` and workflow `go-version` pins, which the charter's Authority refuses, and V1, the repo's owner, is disabled (Gate 1 owning-mission rule). No open PR carries either bump (dependabot #2673 does not).
- Wrote this record from slot `record-1` at `62f080718` on `fleet/i190-record`.

**Ruled out**:
- Picking a ticket. All 12 are ruling-gated (D-FLEET-44, 45, 53), out of Authority (coordinator, executor, CI test code or rig infra), or sprint-gated (row 78), as in 189.
- Fixing the `govulncheck` red. Outside Authority, not a ticket, not a required check; it does not block fleet PRs.
- Filing a decision row for it. It asks nothing the loop needs answered; the owner can act on the hand-off directly.

**Retro lane**:
- No new skill friction. One controller-side slip: the first local `govulncheck` run used `timeout`, which the rig does not have (rc 127, nothing ran); re-run under `perl -e 'alarm 300; exec @ARGV'`.
- Harness share over the last 20 log headlines: 7/20 (all 20 tagged). For the fleet that is its product work, not a breach.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket in play.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire with open tickets; it records the idle fingerprint if its record PR merges this fire.
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: 187 moved to the archive (archive count 1, control 186 count 1), and 3 stamps stay live.
- The secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i190-record`, merged when its own required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
2. D-FLEET-44, 45, 52 and 53 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`62f080718` (record slot; the Gate 1 base was `62f080718f2f0cf4400a71adb5e2f461cdc059f6`@2026-12-11T09:55:34Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). No pick, so nothing to design.
- Planner: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 62,402 tok, 6 tool calls, about 30 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work on a no-pick fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

**Gate 5 addendum (after #2712 merged as `d890f065a`)**: the idle fingerprint was **not** recorded. `idle-fingerprint.sh --record` returned rc 1 because the driver took no snapshot this fire: its log reads `required contexts unresolved after dev lookback … unresolved: docs-gate`. Measured cause: `fleet_required()` resolves each required context over the newest 8 first-parent dev commits, and `docs-gate` runs on a dev push only when docs paths change; the 18 back-to-back `ailang-core-triage` commits of 2026-12-11 08:15 (design_docs/planned only) filled the window, and the newest dev commit with a `docs-gate` run is `2da4e5644`. It fails closed (a missing verdict, not a wrong one), but every fleet fire runs in full until a docs-path push lands within the window, so clause 4 is lost meanwhile. `ailang mission ticket file` refuses the fleet as filer ("the fleet mission works tickets; it does not file them"), so it went to Mark in the #2670 report rather than the queue. The Gate-5 digest's "idle fingerprint recorded" was wrong and is corrected there.

## 191 — 2026-12-11 — NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 190, and none is workable (ruling-gated, out of Authority, or sprint-gated); 190's `govulncheck` hand-off cleared by attended #2714, required `race-core` network red re-run green (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 190's **Next** was (1) row 78 once M-MISSION-WORKTREE-SLOTS closes, (2) D-FLEET-44, 45, 52 and 53 once answered, (3) the codex-lane `completed_at` fix, attended, and (4) otherwise idle. None of (1)–(3) moved, so the fire is (4). 190's record PR #2712 and addendum PR #2713 both merged before this fire, so nothing needed landing.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration191/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured: `MISSION_ROUTING_NOTE` empty, `MISSION_OVER_RATION=openrouter google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at both the resolved symlink target and the pin's own copy. The pin is at origin/dev.
- Self-notices: the same two #2504 crash notices, both already credited (175 and 180). 0 transcript notices.
- Directives: 0 allowlisted in 14 comments on #2670.
- Ledger valid, 52 rows. OPEN rows are D-FLEET-44, 45, 52 and 53, unchanged.
- Tickets: 12, identical to 190's (signature, `slots_lost`, `last_seen`, `blocking`).
- Row 78's sprint is still `in_progress`, last touched 2026-11-30.
- Commits since 190's base `62f080718`: 5 — 190's record and addendum, and attended `b9da179b6` (#2714, 55 files: `go.mod`, `go.sum`, seven workflows, `cmd/ailang/pkg_*`, `internal/runner`, docker). None touches a harness path or a ticket's subject.
- Died-mid-flight traces: no open `fleet/` PR. Slot `record-1` acquired clean.
- The driver took an idle snapshot this fire (`required=6 red=1`): 190's `docs-gate unresolved over the dev lookback` defect did not recur, because `docs-gate` ran on `b9da179b6`.
- Dev CI at `b9da179b6`: 190's non-required `govulncheck` red is now green (#2714 bumped Go and `golang.org/x/net`). Required `race-core` was red at "Download all Go modules" on a `sum.golang.org` `stream error … INTERNAL_ERROR` (infra, the class of 188's `lint`). I re-ran the failed jobs and the re-run `race-core` went green, so all six required contexts are green. Non-required `test-windows` and `Build ubuntu-latest` are red, outside Authority.

**Did**:
- Ran the independent judge on the pick before writing this record: NONE, about 85% ([judge](fleet-mission-evidence/iteration191/judge.md)).
- Checked the judge's strongest objection first-hand: `ci:distinct-build-test-failures` names `run_policy_owned_test.go` and `daemon_test.go` tests; #2714 touches neither file, and both are outside Authority.
- Re-ran dev run `48791298951`'s failed jobs (`gh run rerun --failed`); bounded poll to `race-core` success.
- Wrote this record from slot `record-1` at `b9da179b6` on `fleet/i191-record`.

**Ruled out**:
- Picking a ticket. All 12 are ruling-gated (D-FLEET-44, 45, 53), out of Authority (coordinator, executor, CI test code or rig infra), or sprint-gated (row 78), as in 190.
- Treating the `race-core` red as code. Its only error is the `sum.golang.org` stream reset during module download, and the identical re-run passed.

**Retro lane**:
- No new skill friction.
- Harness share over the last 20 log headlines: 7/20 (all 20 tagged). For the fleet that is its product work, not a breach.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket in play.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire with open tickets. Its snapshot was taken, so it can record the idle fingerprint if its record PR merges this fire.
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: 188 moved to the archive, and 3 stamps stay live.
- The secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i191-record`, merged when its own required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
2. D-FLEET-44, 45, 52 and 53 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`b9da179b694284c906d87506cbb132b42ba5b2aa`@2026-12-11T16:42:19Z (record gate4; Gate 1 base was the same SHA @2026-12-11T16:39:41Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). No pick, so nothing to design.
- Planner: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 51,295 tok, 5 tool calls, about 28 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work on a no-pick fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0.

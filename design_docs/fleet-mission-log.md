# Fleet Mission Log

Append-only, one entry per iteration, newest at the bottom. Charter: [fleet-mission.md](fleet-mission.md).

> **Older entries are ARCHIVED.** This file holds the newest 20. The full record of every
> iteration is in `fleet-mission-log-archive.md`, and a one-line index of ALL of them —
> the thing to grep before picking work, so the loop never repeats itself — is in
> `fleet-mission-index.md`.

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

## 192 — 2026-12-12 — idle-precheck ticket DESIGNED and PARKED on new ask D-FLEET-54: the design quorum blocked twice on the only buildable part (absent required context), so nothing was built; expiry, dev-check input and re-screen cap go to Mark as one ruling; attended D-FLEET-44/45/52/53 acknowledged (independent sonnet judge PASS 78) [HARNESS]

**Pick**: `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (attended, 12-11 21:10Z, 1 slot). It ties `disk:rig-data-volume-94pct-mission-gocache-at-cap` on slots lost. I took it because it was filed first and is Mark's direct ask ("if nothing to do, it shouldn't spend so long deciding"). Disk is not urgent: `/System/Volumes/Data` is at 90% with 93 GiB free.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration192/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev. The pin is at origin/dev `4c791a908`.
- Self-notices: the same two #2504 crash notices, already credited at 175 and 180. 0 transcript notices.
- Directives: 0 allowlisted in 15 comments on #2670.
- **Attended `4c791a908` (12-11 22:02)** recorded D-FLEET-44 = B, 45 = B, 52 = A-general and 53 = A, and closed M-MISSION-WORKTREE-SLOTS. That moves both of 191's blocked **Next** items.
  - `mission_ledger_provenance.sh` reads `verdict=fleet` for all four, because the commit used the bot identity rather than `mission_answer.sh --commit`.
  - I did not re-open them. No fleet fire ran between 18:10:59 and the 22:03:59 `no open tickets` line, and the commit has no PR (a direct push, which is the attended path). Triage ran only `DRY RUN`s, docs was disabled, and stapledon had finished at 21:44.
  - Nothing this fire depended on them, because their tickets were already closed.
- The attended session also closed all 12 tickets and filed the two above.
- Dev CI at `4c791a908`: 23 checks, none red. No open `fleet/` PR.

**Did**:
- Designer `claude:claude-opus-5-5` (claude-sub recipe) wrote [m-fleet-idle-precheck-cost](planned/v1_0_1/m-fleet-idle-precheck-cost.md), 338 lines with a 16-row Verification Log. Its split:
  - Causes 1 (the 24-h expiry) and 2 (dev required-check flips) change D-FLEET-49 = A.
  - The re-screen cap is routing.
  - Cause 3, the snapshot dying when a required context has no run in the 8-commit lookback, was the only build scope.
- Quorum round 1 (author benched; `glm`/`kimi` absent, unreachable) was BLOCKED by astra and gemini-4-neon: pending runs were folded into `absent`. I measured it first-hand. The per-SHA verdict is set only when every matching run is completed, so a pending context stays null and today's helper dies (fail-open). The objection holds.
- Revision 1 (resumed session): `absent` only on zero runs over the full window, and pending refuses. It also states the D-FLEET-49 invariant.
- Quorum round 2 was BLOCKED again on two objections:
  - astra: a 40-commit walk lets a context pending at the tip resolve to an older green at commit 9 or later, and skip a fire.
  - gemini: a single renamed context reads `absent` forever, and the 12-06 case was never measured.
- Under the one-revision protocol the build parks. No planner or executor ran.
- Filed **D-FLEET-54** (OPEN), merging the doc's proposed 54/55/56. Recommended A:
  - Fleet expiry of 7 days.
  - Required checks hashed only while a fleet PR is open, which also makes cause 3 moot.
  - A sonnet 20-min re-screen on an expired match.
- Queue: row 87 PARKED (this ticket), row 88 NEXT (the disk ticket), row 78 closed (superseded).
- Evaluator: PASS 78 ([judge](fleet-mission-evidence/iteration192/judge.md)). I applied its three non-blocking wording fixes to D-FLEET-54 and row 78.

**Ruled out**:
- A third design round: the protocol allows one revision and one re-quorum.
- Building cause 3 over the block: that would force a guardrail.
- Re-opening D-FLEET-44/45/52/53 on `verdict=fleet`: on this rig that instrument cannot separate an attended session from the loop when an attended session commits as the bot (CLAUDE.md principle 4), and the timeline excludes every loop.

**Retro lane**:
- Friction 1: attended rulings committed without `mission_answer.sh --commit` read `verdict=fleet`, and rule 6(b) then prescribes re-opening Mark's own answers. First instance; recorded, not a skill edit.
- Friction 2: `resources/codex-lane-false-greens.md` carries false-green (5) twice, verbatim (lines 68–112 and 114–158). First instance.
- Harness share, last 20 log headlines including this one: 8/20 (all 20 tagged). For the fleet that is its product work.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 87 is ruling-gated, so its 48-h turnaround depends on D-FLEET-54. Row 88 is workable next fire.
- Clause 3 MET (2 open).
- Clause 4 MET (no-ticket fires idle).
- Clause 5 preserved: nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64.
- `mission_decisions.sh --check`: 53 rows.
- STATUS rotation: charter 464 → 464, archive +4, `ITERATION 189` present in the archive (control 188 present), 3 stamps live.
- The stamp regex.
- `go test ./internal/mission/ -run Canonical`.
- The routing-models check.
- The secret scan on every staged evidence file.
- Base `make test-launchd-drivers`: rc 0 in 367 s (baseline for the next build).

**Landing**: record PR `fleet/i192-idle-precheck`, merged when its required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 88, the disk ticket: a GOCACHE bound proposed as a decision row against D3, plus a one-off clean that needs no ruling.
2. Row 87 once D-FLEET-54 is answered.
3. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`4c791a9089ec14f3148f26d407582adbba5dae9a`@2026-12-11T23:12:07Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. Ran `claude:claude-opus-5-5` via `claude-sub`, probe rc 0. Create: 42,489 output tok, 33 turns, 489 s. Revision: 19,535 output tok, 26 turns, 185 s. One doc plus one protocol revision.
- Quorum: two rounds, $0.0441 and $0.0517. FLAG: `mission_routing_models_check.sh --entry 192` rc 1 on `gpt-6.3-astra`, which the `design-quorum` CLI seated itself; it is outside `AllowedOpenAIModels` (D-FLEET-12). Open PR #2721 (triage) moves codex roles to GPT-6.3 Astra. Seats were `codex:gpt-6.3-astra` and `gemini-4-neon` (reserve); `oc-glm-5-4` and `oc-kimi-k3-1-pro` were absent (unreachable) both rounds. Anthropic was benched as the author's vendor.
- Planner: resolver `agent-tool opus fail-closed:no-doc`, pin `codex:gpt-6.2-sol`. Not spawned: the build parked at quorum.
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. Not spawned: no plan.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Ran as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 76,564 tok, 6 tool calls, 54 s.
- Judge independence: sonnet is not the opus designer or controller, and the decisions were handed to it as claims to verify.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Designer and evaluator ran. Planner and executor were not reached because the design was quorum-blocked. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered about $0.10 (quorum). Quota buckets: claude (designer), codex (astra quorum seat).

## 193 — 2026-12-12 — disk ticket DELIVERED: a one-off 72-hour trim freed 28 GiB of the mission Go cache, and the bounded policy went to Mark as new ask D-FLEET-55 (cap-only age trim, default C keeps D3); quorum blocked twice, round-2 fixes applied under the narrow-refinement carve-out (independent sonnet judge PASS 82) [HARNESS]

**Pick**: row 88, `disk:rig-data-volume-94pct-mission-gocache-at-cap` (attended, 12-11 21:10Z, 1 slot), 192's **Next** (1). Row 87 stays parked: D-FLEET-54 is unanswered.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration193/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. SKILL.md and all 13 resources match origin/dev; pin at origin/dev `87e53fe5b`.
- Directives: 0 allowlisted in 16 comments on #2670. Self-notices: the same two #2504 crash notices, already credited at 175 and 180.
- Dev at `87e53fe5b`: 19 checks, none red. No open `fleet/` PR, no orphaned iteration-193 work.

**Did**:
- Measured first: volume 90% (94.8 GiB free), mission cache 39.8 GiB, and Go's own 5-day trim working (0 GB older than 144 h). The cache is about five days of mission builds at ~8 GB/day.
- One-off clean, which the ticket says needs no ruling: an age trim of the 00..ff buckets, not a wipe, so builds in flight (world was live) kept their warm entries. It removed 42,579 files 72 h or older in 10 s. Cache 39.8 → 11.6 GiB; free 94.8 → 123.1 GiB.
- Designer `codex:gpt-6.2-sol` (the rotation's turn) wrote [m-fleet-mission-gocache-bound](planned/v1_0_1/m-fleet-mission-gocache-bound.md).
- Quorum r1 BLOCKED: fable said the launchd `find` semantics were unverified, and gemini said a binary driver path bypasses the block. I measured both:
  - In the Claude Code tool shell `find` is a function running an embedded bfs. The launchd PATH resolves `/usr/bin/find`. On this rig both read `-mtime +2` as 72 h or older (fixtures at 47/49/60/71/73 h), so my trim's real cut was 72 h, not the 48 h I first told the designer.
  - `AILANG_MISSION_WORK_ITEM` is set by no plist and no registry entry, and a binary-path fire never exports the mission cache.
  - The designer revised: `/usr/bin/find -mmin +4320`, a Conflict Surface section, figures restated in hours.
- Quorum r2 BLOCKED, both objections on the new 100 GiB free-space floor, each with a concrete `proposed_fix` and neither disputing the direction. I applied them under the narrow-refinement carve-out:
  - Fable's own conditional fix dropped the floor: the cache sat at 37–39 GB on every fire while free space moved 59 → 94.8 GiB (V28).
  - Added V27 (notice titles carry the date; a same-day duplicate counts as delivered), V29 (10-s trial), and V30 (no other disk monitor in `tools/launchd` or the rig LaunchAgents).
  - The lock descriptor is closed for bounded children; TST-02/03 were rewritten and TST-10 added.
- Filed **D-FLEET-55** (OPEN): A = cap-only 72-h trim under a cache-wide lock, bounded and logged; B = `go clean -cache` at the cap; C = D3 as ratified (default).
- Evaluator: PASS 82 ([judge](fleet-mission-evidence/iteration193/judge.md)). I applied its five non-blocking fixes. Its strongest objection, that the cap would not have fired at the ticket's own 39.8 GiB reading because it bounds the cache and not the volume, is now stated in the doc and the row. I re-measured its residual count: 119 old files inside Go's `*-d/` executable directories (one level below a depth-limited `find`); the rest had aged past 72 h after the trim.
- Queue row 88 DELIVERED. I resolve the ticket once this record merges (D-FLEET-53 = A; judge C8: resolve), and D-FLEET-55 tracks the build.

**Ruled out**:
- A full `go clean -cache` for the one-off: it makes every mission's next build cold and races live builds.
- A free-space floor trigger: the volume's swing came from consumers outside fleet scope (V28).
- A third quorum round: the protocol allows one revision and one re-quorum. The carve-out applied the reviewers' own fixes instead.
- Building the trim now: it changes ratified D3, so it is a ruling.

**Retro lane**:
- Friction 1: in the Claude Code tool shell `find` is a bfs function, so a controller's measurements and a launchd driver use different `find`s. Here they agreed, but my "2 days" claim to the designer was wrong until the fixtures pinned 72 h. First instance; recorded, not a skill edit.
- Friction 2: my first Gate-1 resource diff printed DIFF for every file because the loop dropped the `resources/` prefix. A negative control caught it. First instance.
- Harness share, last 20 log headlines including this one: 9/20 (all 20 tagged). For the fleet that is its product work.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 88 delivered about 10 h after filing; row 87 ruling-gated on D-FLEET-54.
- Clause 3 MET (1 open after the resolve).
- Clause 4 MET.
- Clause 5 preserved: no harness change shipped.
- Goal unmoved.

**Validation**: darwin/arm64. `mission_decisions.sh --check`: 54 rows. STATUS rotation: charter 463 → 464 lines (one ledger row added), archive +4 with `ITERATION 190` present (control 189 present), 3 stamps live. The stamp regex. `go test ./internal/mission/ -run Canonical`. The routing-models check. The secret scan on every staged evidence file.

**Landing**: record PR `fleet/i193-gocache-bound`, merged when its required checks are green. Then `ailang mission ticket resolve` with the merge SHA. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 87 once D-FLEET-54 is answered.
2. The D-FLEET-55 build once Mark rules A (file it as a ticket citing the row).
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`87e53fe5be565b617e307e3c5b68655ef2c455c7`@2026-12-12T06:47:34Z (Gate 4).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. The roles table's rotation (last used `claude:claude-opus-5-5`, both the state file and iteration 192) gave `codex:gpt-6.2-sol`, so I ran that under the codex recipe, probe rc 0. Create: 107,690 tok. Revision: 84,099 tok. One doc plus one protocol revision; the round-2 edits are the controller's, under the carve-out. Rotation file advanced to `codex:gpt-6.2-sol`.
- Quorum: two rounds, $0.0298 and $0.0425. Seats `claude-fable-5-2@claude-p`, `gemini-4-neon`, plus `oc-kimi-k3-1-pro` and reserve `oc-glm-5-4`, both absent (unreachable) both rounds. `codex:gpt-6.3-astra` benched as the author's vendor.
- Planner: not spawned (pin `codex:gpt-6.2-sol`). The build waits on D-FLEET-55.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). The one-off trim was an operational command the ticket authorised, run by the controller and verified by the judge.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Ran as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 88,655 tok, 12 tool calls, 92 s.
- Judge independence: sonnet is neither the codex designer nor the opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Designer and evaluator ran. Planner and executor were not reached because the build is ruling-gated. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered about $0.07 (quorum). Quota buckets: codex (designer), claude (fable quorum seat via `claude -p`).

## 194 — 2026-12-12 — NONE: the one open ticket (row 87) is ruling-gated on D-FLEET-54 and the D-FLEET-55 build waits on its ruling; directives and ledger unchanged since 193, dev green on all 19 checks (independent sonnet judge NONE 88%) [ADMIN]

**Pick**: NONE. Iteration 193's **Next** was (1) row 87 once D-FLEET-54 is answered, (2) the D-FLEET-55 build once Mark rules A, (3) the codex-lane `completed_at` fix (165), attended, and (4) otherwise idle. (1) and (2) are unanswered and (3) is attended, so the fire is (4). 193's record PR #2723 merged as `aad1821e0` before this fire, so nothing needed landing.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration194/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. `MISSION_ROUTING_NOTE`: planner and executor codex lanes over the daily ration (probe rc 75), handed to opus and `claude:claude-sonnet-5-5`. Neither role was reached.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at both the resolved symlink target and the pin's own copy.
- Directives: 0 allowlisted in 17 comments on #2670. The judge also read 0 in 38 comments on #2504.
- Self-notices: the same two #2504 crash notices, already credited (175 and 180). 0 transcript notices.
- Ledger valid. OPEN rows are D-FLEET-54 and D-FLEET-55, unchanged.
- Tickets: 1, `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (row 87). 193's disk ticket is resolved.
- Commits since 193's base `87e53fe5b`: only 193's own record.
- Died-mid-flight traces: no open `fleet/` PR. Slot `record-1` acquired clean.
- The driver took this fire's idle snapshot (`tickets=1 open=2 required=6 red=0`).
- Dev CI at `aad1821e0`: 19 check-runs, all success.

**Did**:
- Ran the independent judge on the pick before writing this record: NONE, about 88% ([judge](fleet-mission-evidence/iteration194/judge.md)).
- Checked the judge's strongest objection first-hand. Its proposed narrower cause-3 fix ("an absent required context means do not record idle") is what the driver already does. 190's addendum recorded exactly that no-record, and the ticket names it as the cost. So the objection yields no pick.
- Wrote this record from slot `record-1` at `aad1821e0` on `fleet/i194-record`.

**Ruled out**:
- Building cause 3 of row 87 alone. 192's quorum blocked it twice, D-FLEET-54 = A makes it moot, and a third attempt with no new input would be self-sourcing.
- Building the D-FLEET-55 trim. It amends ratified D3, so it waits on Mark (default C).

**Retro lane**:
- No new skill friction.
- Harness share over the last 20 log headlines, including this one: 9/20 (all 20 tagged). For the fleet that is its product work, not a breach.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 87 ruling-gated on D-FLEET-54, about 17 h since filing.
- Clause 3 MET (1 open).
- Clause 4: a NONE fire, but it does NOT record its idle fingerprint. Gate 5's IDLE RECORD rule records only a fire with no failed probe and no role fallback, and this fire's driver probed the codex lane at rc 75 (over the daily ration) and handed the planner and executor to Anthropic lanes. Neither role was reached and the verdict does not depend on them, but the rule is literal. The next fleet fire therefore runs in full once.
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: 191 moved to the archive (charter 465 → 465), 3 stamps stay live, and the `CURRENT GOAL` heading is still present.
- The secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i194-record`, merged when its own required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 87 once D-FLEET-54 is answered.
2. The D-FLEET-55 build once Mark rules A (file it as a ticket citing the row).
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`aad1821e0ec0dc64582d3cb85c6451a3b0c86284`@2026-12-12T13:38:06Z (record gate4; Gate 1 base was the same SHA @2026-12-12T13:36:09Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). No pick, so nothing to design.
- Planner: not spawned (resolver `agent-tool opus`, handed from the over-ration codex lane). Nothing to plan.
- Executor: not spawned (resolver `recipe claude:claude-sonnet-5-5`, handed from the over-ration codex lane). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 56,454 tok, 3 tool calls, about 19 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work on a no-pick fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0.

## 195 — 2026-12-12 — NONE: the one open ticket (row 87) still waits on D-FLEET-54 and the D-FLEET-55 build on its ruling; directives, ledger and tickets unchanged since 194, dev green on all 20 checks (independent sonnet judge NONE 90%) [ADMIN]

**Pick**: NONE. Iteration 194's **Next** was (1) row 87 once D-FLEET-54 is answered, (2) the D-FLEET-55 build once Mark rules A, (3) the codex-lane `completed_at` fix (165), attended, and (4) otherwise idle. (1) and (2) are unanswered and (3) is attended, so the fire is (4). 194's record PR #2724 merged as `e6307eb2b` before this fire, so nothing needed landing.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration195/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. `MISSION_ROUTING_NOTE`: planner and executor codex lanes over the daily ration (probe rc 75), handed to opus and `claude:claude-sonnet-5-5`. Neither role was reached.
- Skill: SKILL.md and every `resources/*.md` match origin/dev per file at the resolved symlink target. The pin is at origin/dev.
- Directives: 0 allowlisted in 18 comments on #2670. The judge also read 0 in 38 comments on #2504.
- Self-notices: the same two #2504 crash notices, already credited (175 and 180). 0 transcript notices.
- Ledger valid (54 rows). OPEN rows are D-FLEET-54 and D-FLEET-55, unchanged.
- Tickets: 1, `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (row 87), unchanged.
- Commits since 194's base `aad1821e0`: only 194's own record.
- Died-mid-flight traces: no open `fleet/` PR. Slot `record-1` acquired clean.
- Dev CI at `e6307eb2b`: 20 check-runs, all success (a `race` check-run is new beside 194's 19).

**Did**:
- Ran the independent judge on the pick before writing this record: NONE, 90% ([judge](fleet-mission-evidence/iteration195/judge.md)).
- Its strongest objection is 194's (part 3 of row 87 looks mechanical) and fails the same way: quorum blocked the only fix twice and D-FLEET-54 = A makes it moot.
- Wrote this record from slot `record-1` at `e6307eb2b` on `fleet/i195-record`.

**Ruled out**:
- Building part 3 of row 87 alone (as 194).
- Building the D-FLEET-55 trim. It amends ratified D3, so it waits on Mark (default C).

**Retro lane**:
- No new skill friction.
- Observation for D-FLEET-54, not a ticket: 194 predicted "the next fleet fire runs in full once". It ran in full again for the same reason. The codex probe is still rc 75 (3 "over daily ration" lines in the fleet driver log, all 12-12), so this fire cannot record an idle fingerprint either. While the codex ration stays spent, every fleet fire is a full one even with nothing changed.
- Harness share over the last 20 log headlines, including this one: 9/20 (all 20 tagged). For the fleet that is its product work, not a breach.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 87 ruling-gated on D-FLEET-54, about 23 h since filing.
- Clause 3 MET (1 open).
- Clause 4: a NONE fire that again does NOT record its idle fingerprint (failed codex probe plus role fallback, as 194).
- Clause 5 preserved: record-only, nothing in the harness changed.
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (192 moved to the archive), and the secret scan on every staged evidence file.

**Landing**: record-only PR `fleet/i195-record`, merged when its own required checks are green. The outcome is in the Gate-5 report on #2670.

**Next**:
1. Row 87 once D-FLEET-54 is answered.
2. The D-FLEET-55 build once Mark rules A (file it as a ticket citing the row).
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle.

**Routing evidence**: base=`e6307eb2bd3c47c7e01c0dbeb54eff4dd5c46f47`@2026-12-12T19:58:55Z (record gate4; Gate 1 base was the same SHA @2026-12-12T19:57:13Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). No pick, so nothing to design.
- Planner: not spawned (resolver `agent-tool opus`, handed from the over-ration codex lane). Nothing to plan.
- Executor: not spawned (resolver `recipe claude:claude-sonnet-5-5`, handed from the over-ration codex lane). Nothing to build.
- Evaluator: resolver `agent-tool sonnet`. Run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 49,308 tok, 4 tool calls, about 25 s.
- Judge independence: sonnet ≠ opus controller, and it was not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work on a no-pick fire. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0.

## 196 — 2026-12-13 — `resolver:evaluator-reroute-ignores-over-ration` LANDED + RESOLVED: #2726 → `dd8affece` makes the evaluator's generator-equals-judge reroute take the first fallback entry that is in ration and not the executor's model family, through one helper shared with the anthropic-unavailable branch (independent judge pi minimax-m3 PASS 95, 0 blocking) [HARNESS]

**Pick**: the one new ticket, `resolver:evaluator-reroute-ignores-over-ration` (world 524, 12-12 23:09Z, 1 slot, blocking none), queue row 89. Iteration 195's **Next** was re-measured first:
1. Row 87 (D-FLEET-54) and the D-FLEET-55 build: unanswered. 0 allowlisted directives in 19 comments on #2670; ledger valid (54 rows), OPEN D-FLEET-54 and D-FLEET-55.
2. The codex-lane `completed_at` fix (165): attended, no taker.
3. The fire woke on the new ticket, so it was not idle.

The ticket is in fleet Authority (`tools/launchd/**`) and is mechanical, not HD-2a. It makes the collision branch obey two rules already in force: the resolver's own 2026-09-29 ration-gate header (never spawn a lane on an over bucket) and generator ≠ judge. List order, the bucket map, thresholds and env inputs are unchanged, and the judge checked all four.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration196/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- `MISSION_ROUTING_NOTE`: planner and executor codex lanes over the daily ration (probe rc 75), handed to opus and `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex google`.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target. The pin CWD is origin/dev `285f332a5` (drift 0).
- Self-notices: the same two #2504 crash notices, already credited (175 and 180). 0 transcript notices.
- Dev at `285f332a5`: 23 check-runs, 1 red, `Build and Release / Build ubuntu-latest`. Cause: `TestRunPolicy_SupervisorProvenance` hit its 10 s `timeout_ms`.
  - Why a flake: `285f332a5` is 195's docs-only record merge. `CI` passed on the same SHA, and the previous 7 `Build and Release` runs on dev are green.
  - The failed-job re-run went green, so dev is green. The code is `cmd/ailang`, V1 territory; no hand-off was needed once the re-run passed.
- Died-mid-flight traces: none for this pick; no open `fleet/` PR.

**Reproduction** (first-party, `env -i`, at `285f332a5`):
- World's environment (`MISSION_OVER_RATION="codex openrouter google"`, executor `claude:claude-sonnet-5-5`, evaluator `sonnet`, fallback `pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus`) → `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge`. Wrong: openrouter is over ration.
- Control (openrouter in budget) → the same line, which is correct there.
- Fallback `claude:claude-sonnet-5-5,opus` → `reroute claude:claude-sonnet-5-5 generator-equals-judge`. A second defect the ticket did not name: the reroute recreates the very collision it exists to avoid.

**Did**:
- Planner (opus, Agent tool; [plan](fleet-mission-evidence/iteration196/plan.md)).
  - The controller fixed the design in the brief: same eligibility as the anthropic-unavailable walk, `claude:*` and bare aliases eligible, the existing refuse token.
  - The planner chose one shared helper, `_rs_first_eligible`, over a second loop: the defect was two copies of one walk drifting apart.
  - It prototyped on a /tmp copy: 49/49 arms. It also measured that the driver's own exported env fails 3 unrelated routing arms at HEAD (R1, the Codex-Sol planner arm, D2), so every gate runs under `env -i`.
- Executor (`claude:claude-sonnet-5-5` via `claude-sub`, exec slot; [directive](fleet-mission-evidence/iteration196/executor-directive.txt), [report](fleet-mission-evidence/iteration196/executor-report.md)).
  - No deviations. 155/0, against 146/0 at base.
  - 7 of the 9 new arms (R39–R47) fail against the base resolver; R40 and R46 are the controls.
  - Mutants: 9 of 10 diff-anchored mutants killed. The tenth (drop the equality clause) is equivalent, since `family(x) = family(x)`.
  - No new shellcheck codes. The `.agents` mirror was synced.
- Controller commit `a4b245c50`, then the controller gates ([controller gates](fleet-mission-evidence/iteration196/controller-gates.md)): routing suite 155/0; `make test-launchd-drivers` all 66 suites passed; World's repro now resolves to `reroute opus generator-equals-judge`.
- Judge (`pi:openrouter/minimax/minimax-m3` through `mission_pi_run.sh`, judge slot; [judge](fleet-mission-evidence/iteration196/judge.md)): **PASS 95, 0 blocking**.
  - Handshake acked; lane verdict `ok`, 226 s, 94 tool executions.
  - Its strongest objection: the helper's `0|1` flag is stringly typed, so a future third caller could pick the stricter mode by accident. Style, not correctness; not blocking.
  - Controller correction: its mutant table marks M3 (equality clause dropped) killed and M9 killing R40/R46. Re-measured on scratch copies with an unmutated control: M3 155/0 (equivalent); M9 8 arms, the executor's set (R24, R27, R31, R35, R39, R41, R42, R45).
- PR #2726: all 24 check-runs green on head `a4b245c50`, MERGEABLE/CLEAN; merged `dd8affece` (merge commit, head-pinned).
- Done-gate: healthy and degraded (`MISSION_EXECUTOR_MODEL=codex:bogus` → handed to `claude:claude-sonnet-5-5`) dry-runs under the idle, armed stapledon profile, pinned to `dd8affece`. Both rc 0, `DRY RUN ok`; no stapledon pidfile; stapledon state unchanged ([dry-runs](fleet-mission-evidence/iteration196/dry-runs.txt)).
- Resolved the ticket with `--sha dd8affece`; the reply went to World.

**Ruled out**:
- A second loop for the collision branch. It is a smaller diff but leaves two copies of the walk that drifted apart in the first place.
- A new refuse token for "all ineligible". The sibling branch reuses one token for empty and all-skipped (R20/R21), and a new token would need docs and consumers for no gain.
- Treating the fix as HD-2a routing policy. No order, bucket, threshold or input changes; it enforces rules already in force.
- Fixing the spawn-pin hook seam the planner found (with an executor resolved to the bare alias `sonnet`, the hook denies an `opus` evaluator spawn). It predates this diff and is unreachable with the realistic `claude:` executor id. Not a ticket.
- Making the routing suite immune to an inherited `MISSION_*` environment. CI runs clean, and only a mission fire is affected. Not a ticket.

**Retro lane**:
- Friction 1 (executor lane, not a defect): the pi probe form `mission_scoped_run.sh pi-role -- pi …` refuses with `unsupported role lane` (rc 64), and only the bare documented form works. `mission_pi_run.sh` applies pi-role itself, so the recipe is right as written. One instance; no edit.
- Friction 2: the pi judge's own mutant harness mis-scored two of its 11 rows. This is the class of rule 3n and the "verify a judge's finding" rule, which already cover it, and the controller's re-measure caught it. One instance; no edit.
- A new ticket landed mid-fire: `probe-false-green:pi-ollama-429-rc0` (stapledon 169, 12-13 03:06Z, 1 slot, blocking none). Queued as row 90 for the next fire (one item per iteration).
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: this ticket was filed 12-12 23:09Z and resolved 12-13 03:27Z (about 4.3 h). Row 87 is ruling-gated on D-FLEET-54.
- Clause 3 MET (2 open: rows 87 and 90).
- Clause 4: a woken fire, correctly not idle.
- Clause 5 preserved: the done-gate passed.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (193 moved to the archive), the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: build PR #2726 merged `dd8affece`; record-only PR `fleet/i196-record`, merged once its own required checks are green.

**Next**:
1. Row 90: `probe-false-green:pi-ollama-429-rc0`. `_mc_probe_pi` reads only pi's exit code, so a 429 quota error after auto-retry reads as usable. Check mechanical vs HD-2a first: it changes probe classification, not thresholds.
2. Row 87 once D-FLEET-54 is answered.
3. The D-FLEET-55 build once Mark rules A.
4. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`285f332a5cac4297f2a0a64b03af0013a6756ef1`@2026-12-13T02:26:06Z (Gate 1, also the exec-slot base); record gate4 base `dd8affecea376a21589ddbcf9ae814999cced84a`@2026-12-13T03:27:37Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc warranted for a one-function fix; the plan carries the design (precedent 142, 145, 176, 178, 180). Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:env-pin` (the codex lane was over its ration and handed to opus by the driver). Agent tool `model=opus`, `MISSION-ROLE: planner`, foreground, read-only: 1 spawn, 111,435 tok, 27 tool calls, 1,036 s.
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. Probe rc 0; 1 run through `mission_scoped_run.sh claude-role -- claude-sub`, 137 s, 10 turns, 613,933 tok (549,715 cache-read).
- Evaluator: resolver `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` (executor family = the `sonnet` pin; openrouter in ration this fire; the fixed resolver gives the same answer). Probe rc 0; 1 run through `mission_pi_run.sh`, own judge slot, 226 s, 95 turns, 5,080,151 tok, traced $0.42.
- Judge independence: cross-vendor (MiniMax vs the Anthropic Sonnet generator, the Opus planner and the Opus controller), and not given the controller's verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The planner ran on the Agent tool, the executor and evaluator on their provider recipes, as the resolver directs. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0.42 traced (OpenRouter judge; billed may run higher on cached pi runs) of the $5 fire budget; Anthropic subscription otherwise.

## 197 — 2026-12-13 — `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` LANDED + RESOLVED: #2729 → `a3f3d261d` builds D-FLEET-54 = A (7-day fleet idle expiry, dev required checks hashed only while a `fleet/*` PR is open, sonnet 20-min re-screen of an expired-but-unchanged record); dormant until a fleet idle record can be written again, new ask D-FLEET-56 (independent judge opus PASS 91, 0 blocking) [HARNESS]

**Pick**: queue row 87, `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (attended, 12-11 21:10Z, 1 slot). Iteration 196's **Next** was re-measured first:
1. Row 90 (`probe-false-green:pi-ollama-429-rc0`): open, workable.
2. Row 87 and the D-FLEET-55 build: **both answered**. Attended `57c5e37e2` (12-13 09:20 +0100, a direct push with no PR) resolved D-FLEET-54 = A and D-FLEET-55 = A, "the recommended option as written". Ledger valid, 54 rows, 0 OPEN at pick time.
3. The codex-lane `completed_at` fix (165): attended, no taker.
A human answer to a parked item makes that item the pick. Rows 87 and 90 tie on slots, so row 87 goes first. The ruling settles the policy part (expiry, dev-check input, re-screen routing), so the build is admissible.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration197/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: the planner and executor codex lanes are over their daily ration (probe rc 75) and were handed to opus and `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex openrouter google`.
- Skill: SKILL.md and 10 of 13 `resources/*.md` match origin/dev at the resolved symlink target. gate-2-pick, gate-3-route and gate-4-record differ in codex model names only. I followed the resolved copy; no rule this fire used depends on the difference.
- Self-notices: the same two #2504 crash notices, already credited (175 and 180). 0 transcript notices.
- Directives: 0 allowlisted in 20 comments on #2670.
- Attended rulings: `mission_ledger_provenance.sh` reads `verdict=fleet` for D-FLEET-54 and D-FLEET-55, because the commit used the bot identity rather than `mission_answer.sh --commit`.
  - I did not re-open them, as at 192: no fleet fire ran between 196's end and this fire, and the commit is a direct push with the attended stamp.
  - This is the second instance of the friction (see Retro).
- Dev at `a155525b4`: 19 check-runs, none red. No open `fleet/` PR, no orphaned work.

**Did**:
- Designer: not spawned. A design doc already existed, and its proposed D-FLEET-54/55/56 options are exactly what Mark ruled.
- Quorum-at-pick: skipped. Both blocked rounds were on cause 3, which the ruling dropped. The build scope is the ruling's own text, which a quorum cannot re-open.
- Planner (opus, Agent tool; [plan](fleet-mission-evidence/iteration197/plan.md)):
  - Split the work into M1 (7-day fleet expiry plus the open-fleet-PR gate on dev's required checks) and M2 (the sonnet re-screen).
  - Listed 17 interpretations of the ruling's words. One example: "other than the fire's own record PR" is satisfied by timing, because no call site can see that PR.
  - Prototyped both milestones as patches: the fleet idle suite went from 12 to 20 PASS, the product suite stayed unmodified, and 44 mutants were killed.
- Executor (`claude:claude-sonnet-5-5` via `claude-sub`, exec slot; [directive](fleet-mission-evidence/iteration197/executor-directive.txt), [report](fleet-mission-evidence/iteration197/executor-report.md)): applied both patches clean and made the doc, changelog and gate-5-retro edits plus the `.agents` mirror. No deviations.
- Controller checks:
  - The code is byte-identical to the prototype, and the M1 snapshot is byte-identical to the M1 prototype.
  - The fixture regenerates byte-identically from its PROVENANCE command.
  - M1 alone gives 14 PASS (product suite 3 PASS). The final tree's sha256 manifest still matched after the M1 commit.
  - `make test-launchd-drivers`: 66/66 suites. Product `--mutations`: 39 killed, 0 survived.
  - Dry runs: healthy and degraded under stapledon ([dry-runs](fleet-mission-evidence/iteration197/dry-runs.txt)). The fleet profile yields to this fire's own overlap guard.
- Commits: M1 `91bc61d15`, M2 `ace3b191f` (moves the doc to `implemented/v1_0_1`), judge follow-up `a5650c64d`.
- Evaluator: opus via the Agent tool, own judge slot, PASS 91, 0 blocking ([judge](fleet-mission-evidence/iteration197/judge.md)).
  - It found no interpretation that contradicts the ruling.
  - It ran 23 mutants of its own; 21 were killed. Survivor m6 (a future-dated `at=` falling back to the 24-h default) is now killed by a new arm, `future at= expires to a re-screen`. I verified that on a scratch copy: rc 1, that arm's FAIL line. Survivor m8 (`startswith("fleet")`) is low risk and has no arm.
  - The commit `a5650c64d` (the m6 arm plus docs) came after the judge's run; it is test- and docs-only, verified by the controller.
- **The judge's strongest objection, measured and confirmed: the code changes nothing today.**
  - Every new path starts from an existing fleet idle record.
  - Gate 5 records a fleet NONE only when no role fell back. While codex is over its daily ration, every fleet fire hands its planner and executor to Anthropic lanes. Iterations 194, 195 and this one all show it, and no record file exists now.
  - The design doc and changelog now say this. I filed **D-FLEET-56** (OPEN, recommended A: the driver's rc-75 ration hand-off stops barring a fleet NONE record; default B, no change).
- Landing: PR #2729 at `a5650c64d`, 24/24 checks green, MERGEABLE/CLEAN, merged `a3f3d261d`. Dev CI on the merge: [ci-dev](fleet-mission-evidence/iteration197/ci-dev.txt). Ticket resolved.
- D-FLEET-55 = A: the ruling said to file the build "as a new ticket". `ailang mission ticket file` refuses for the fleet mission ("the fleet mission works tickets; it does not file them"), so it is queue row 91, with the ruling as its work order.

**Ruled out**:
- Building cause 3 (the 40-commit lookback): dropped by the ruling.
- Re-opening D-FLEET-54/55 on `verdict=fleet`: same reasoning as 192. The timeline excludes every fleet fire, and the instrument cannot tell an attended bot-identity commit from the loop.
- Changing Gate 5's role-fallback bar myself: D-FLEET-45 = B kept it, so loosening it for the fleet is Mark's call (D-FLEET-56).
- Trusting the fleet-profile dry run: it yielded to this fire's own pidfile, which is an instrument failure, not a pass.

**Retro lane**:
- Friction 1: attended rulings committed with the bot identity read `verdict=fleet`, and rule 6(b) then prescribes re-opening Mark's own answers. **Second instance** (192, 197); one more makes it a skill-edit candidate. The fix is either to commit through `mission_answer.sh --commit` attended, or for rule 6(b) to accept "no loop fire in the window plus a direct push" as attended.
- Friction 2: `ailang mission ticket file` refuses for the fleet, but D-FLEET-55's text tells the fleet to file a ticket. A future ledger row should say "queued as a fleet row" instead. One instance; no edit.
- Friction 3: the prescribed fleet-profile dry run cannot pass inside a fleet fire, because the overlap guard yields first. 196 used stapledon by hand, and so did this fire; second instance. The mission-loop-change pre-flight text could name a non-running profile. No edit this fire.
- No skill edit this fire beyond the gate-5-retro IDLE RECORD text the ruling required.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 87 was filed 12-11 21:10Z and resolved 12-13 (~40 h, ruling-gated from 12-12 to 12-13). Row 90 has been open ~10 h.
- Clause 3 MET (rows 90 and 91 open).
- Clause 4: unchanged today, because the build is dormant (D-FLEET-56).
- Clause 5 preserved: the done-gate passed.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (55 rows), `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (194 moved to the archive), the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: build PR #2729 merged `a3f3d261d`; record-only PR `fleet/i197-record`, merged once its own required checks are green.

**Next**:
1. Row 90: `probe-false-green:pi-ollama-429-rc0`.
2. Row 91: the D-FLEET-55 = A cache age-trim build.
3. D-FLEET-56 once answered (one skill-text change if A).
4. The codex-lane `completed_at` fix (165), attended.
5. After the first fleet fire under the new driver, check `/tmp/ailang-mission-fleet.log` for the `required=gated` summary and expect one wake (risk R3, the old record format).

**Routing evidence**: base=`a155525b44addca35967351a03b7be195b5d3ff4`@2026-12-13T09:59:11Z (Gate 1, also the exec-slot base); record gate4 base=`a3f3d261d1479111d4eaf967eaf8e7a7d500bf78`@2026-12-13T11:58:25Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: the design doc existed and the ruling is the design. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:env-pin`; derive-planner-lane `opus fail-closed:env-pin`. Agent tool `model=opus`, `MISSION-ROLE: planner`, foreground, read-only apart from /tmp prototypes: 1 spawn, 337,047 tok, 93 tool calls, 2,540 s.
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. Probe rc 0. 1 run through `mission_scoped_run.sh claude-role -- claude-sub`: 973 s, 23 turns, 2,065,328 tok (1,955,870 cache-read), list-equivalent $0.72 (subscription, not metered).
- Evaluator: resolver `reroute opus generator-equals-judge` (executor = sonnet family). Agent tool `model=opus`, `MISSION-ROLE: evaluator`, foreground, own judge slot: 1 spawn, 198,470 tok, 53 tool calls, 1,643 s.
- Judge independence: same vendor, different model (Opus judge vs Sonnet generator). The planner and controller are also Opus, which the judge was told; it was not given the controller's verdict. openrouter was over ration this fire, so there was no cross-vendor pi lane (196's MiniMax).
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner and evaluator ran on the Agent tool and the executor on its provider recipe, as the resolver directs. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.3-astra` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0.00 of the $5 fire budget; Anthropic subscription only.

## 198 — 2026-12-13 — `probe-false-green:pi-ollama-429-rc0` LANDED + RESOLVED: #2731 → `5c12e906f` makes the pi lane probe read pi's NDJSON through the runner's own provider-error reader and return 2 when pi exits 0 behind a provider refusal; the done-gate dry runs met Ollama Cloud's live weekly-limit 429 and advanced the chain (independent judge opus PASS 91, 0 blocking) [HARNESS]

**Pick**: queue row 90, `probe-false-green:pi-ollama-429-rc0` (stapledon 169, 12-13 03:06Z, 1 slot, blocking none), the only open ticket. Iteration 197's **Next** was re-measured first:
1. Row 90: open, workable.
2. Row 91 (D-FLEET-55 = A build): no ticket; a ticket outranks it.
3. D-FLEET-56: still OPEN (default B).
4. The codex-lane `completed_at` fix (165): attended, no taker.
5. "Watch the first fleet fire under the new driver": this is that fire. No idle record exists (197's dormancy), so the precheck had nothing to compare; the fire ran in full as predicted.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration198/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: planner and executor codex lanes over daily ration (probe rc 75) → opus and `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex openrouter google`.
- Skill drift: SKILL.md and 9 of 13 `resources/*.md` match origin/dev in both copies. gate-2-pick, gate-3-route, gate-4-record and gate-5-retro differ, and here the RESOLVED copy (the main checkout, 87 behind origin with a dirty tree) is the OLDER one: it lacks #2726's evaluator-reroute sentence and #2729's re-screen paragraph. I followed the origin/dev (pin) copy. SKILL.md's rule (c) said the resolved copy wins; that contradicts `gate-1-observe.md` rule (c) whenever the resolved copy is stale (see Retro).
- Directives: 0 allowlisted in 22 comments on #2670. Self-notices: the same two #2504 crash notices (credited at 175 and 180); 0 transcript notices.
- Dev at `5f934fb1b`: 20 check-runs, none red. No open `fleet/` PR, no orphaned work (slot leftovers are untracked `.snap/` and an iteration-184 plan file).
- Reality check at HEAD: `_mc_probe_pi` (`lane-probe.sh:149-160`) ended in the bounded pi call, so it returned pi's rc only. A live probe of both Ollama Cloud models from the controller shell timed out at 120 s with 0 bytes (inconclusive).

**Did**:
- Designer: not spawned. A one-function probe fix needs no design doc; the plan carries the design (precedent 196).
- Planner (opus, Agent tool; [plan](fleet-mission-evidence/iteration198/plan.md)):
  - Found the reader already existed inline in `scripts/mission_pi_run.sh` and moved it to `tools/launchd/lib/pi-provider-error.sh`, sourced by both the runner and the probe: one parser, not two.
  - Chose rc 2 from a caller audit: every probe caller falls through on any non-zero, and only `mission-lane-check.sh:112` reads 75 (as "over ration"), so 75 would mislabel a refusal.
  - The final assistant `message_end` decides (a 401/423 never retries, so `auto_retry_end` would miss them); a recovered retry stays usable; error lines that do not parse count as a refusal; an rc-0 stream with no assistant message stays usable with a WARNING.
  - Prototyped on /tmp: new suite 13 pass / 10 FAIL unpatched, 23/23 patched; 12/12 mutants killed; `make test-launchd-drivers` 67/67.
- Executor (`claude:claude-sonnet-5-5` via `claude-sub`, exec slot; [directive](fleet-mission-evidence/iteration198/executor-directive.txt), [report](fleet-mission-evidence/iteration198/executor-report.md)): applied the patch byte-identically (the plan patch reverse-applies on the committed tree), no deviations. Base run 10 FAIL as predicted; 6 executor mutants killed; shellcheck adds only SC1091.
- Controller checks ([controller gates](fleet-mission-evidence/iteration198/controller-gates.md)): `make test-launchd-drivers` all 67 suites (rc 0, 0 FAIL lines) on `49e76ec62`; `check-referenced-paths` rc 0 after commit.
- Evaluator: opus via the Agent tool (resolver reroute generator-equals-judge), own judge slot, PASS 91, 0 blocking ([judge](fleet-mission-evidence/iteration198/judge.md)).
  - Ruled it mechanical, not HD-2a.
  - 12 own mutants, 8 killed. Survivor T (every non-zero collapsed to rc 1, losing the 124 timeout contract) was its strongest objection; `1c76f75a0` adds P11b (rc 124 passthrough and a real `_mc_bounded` expiry), and on a scratch copy mutant T now fails both arms. Survivors B, C, H (assistant-role filter, newline flattening, jq-missing WARNING) are unpinned but do not make the shipped code wrong.
- Landing: PR #2731 at `1c76f75a0`, 24/24 checks green, MERGEABLE/CLEAN, merged `5c12e906f` (head-pinned).
- **Done-gate, on the real wire** ([dry-runs](fleet-mission-evidence/iteration198/dry-runs.txt)): healthy and degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) dry runs under the idle, armed stapledon profile, pinned to `5c12e906f`, both rc 0 `DRY RUN ok`, no stapledon pidfile. Both met Ollama Cloud's live weekly-limit 429 on stapledon's planner lane `pi:ollama/kimi-k3.1-pro:cloud`; the probe logged `provider refused — lane unusable (rc=2)` and advanced to `pi:openrouter/moonshotai/kimi-k3.1-pro` (rc 75, over ration), then opus. Before this fix that lane probed usable: this is the ticket's exact shape, measured first-party.
- Dev CI on the merge: 19/19 check-runs green, CI and Build and Release success at `5c12e906f` ([ci-dev](fleet-mission-evidence/iteration198/ci-dev.txt)). Ticket resolved with `--sha 5c12e906f`; the reply went to stapledon.

**Ruled out**:
- rc 75 for a refusal: it would read as "over ration" in `mission-lane-check`, which the ration gate never said.
- `auto_retry_end success=false` as the signal: absent on non-retried refusals (401, 423).
- Marking an rc-0 stream with no assistant message unusable: a pi wire change would darken every pi lane in one fire. Kept usable with a WARNING.
- A second parser in `lane-probe.sh`: the runner's reader already existed.
- Trusting the controller's live 120 s probe: both timed out with 0 bytes; the dry runs later produced the real shape.

**Retro lane**:
- Friction 1 (skill fix, this fire's one edit): SKILL.md Repo Profile rule (c) said the resolved-symlink copy wins when skill copies disagree. 197 followed it into the stale copy; 198 measured that the resolved copy was the older vintage on all four differing files. Two instances, and it contradicted `gate-1-observe.md` rule (c). Now: the copy equal to `origin/dev` wins (same line count; `.agents` mirror synced). Caveat: the running copy is the main checkout, so the edit reaches the loop only when that checkout catches up with origin.
- Friction 2: the mission-loop-change pre-flight still names a dry run that cannot pass inside a fleet fire; 196, 197 and 198 all used stapledon by hand. The charter's done-gate already says so, so this is skill-text drift; third instance, next fire's skill-edit candidate.
- Friction 3: the Bash tool moves any call past ~120 s to the background, so a 110 s in-turn poll loop gets backgrounded too. Polls were rewritten to 85 s. One instance; no edit.
- Harness share 10/20, by charter (the fleet works harness tickets only).

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 90 filed 12-13 03:06Z, resolved 12-13 (~17.5 h).
- Clause 3 MET (no open tickets; row 91 open without a ticket).
- Clause 4: unchanged (D-FLEET-56).
- Clause 5 preserved: the done-gate passed.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (195 moved to the archive; 194 control present), the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: build PR #2731 merged `5c12e906f`; record PR `fleet/i198-record`, merged once its own required checks are green.

**Next**:
1. Row 91: the D-FLEET-55 = A cache age-trim build (GOCACHE notice reads 43 GB against the 40 GB threshold).
2. D-FLEET-56 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. The mission-loop-change pre-flight text (friction 2), as a skill edit.

**Routing evidence**: base=`5f934fb1be2e35f8c37b8b91b56e301bbf1f783e`@2026-12-13T18:47:02Z (Gate 1; exec-slot base re-read 19:16:36Z, no drift); record gate4 base=`5c12e906fb0ae4fc296ba2f57f1900037e7d08a6`@2026-12-13T20:04:17Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc warranted for a one-function fix. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:env-pin`; derive-planner-lane `opus fail-closed:env-pin`. Agent tool `model=opus`, `MISSION-ROLE: planner`, foreground, read-only apart from /tmp prototypes: 1 spawn, 171,473 tok, 66 tool calls, 1,390 s.
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. Probe rc 0 `ok`. 1 run through `mission_scoped_run.sh claude-role -- claude-sub`: 386 s, 11 turns, 673,430 tok (614,316 cache-read), list-equivalent $0.33 (subscription, not metered).
- Evaluator: resolver `reroute opus generator-equals-judge` (executor = sonnet family; `pi:openrouter/minimax/minimax-m3` skipped, openrouter over ration). Agent tool `model=opus`, `MISSION-ROLE: evaluator`, foreground, own judge slot: 1 spawn, 114,865 tok, 32 tool calls, 596 s.
- Judge independence: same vendor, different model (Opus judge vs Sonnet generator). The planner and controller are also Opus; the judge was not given the controller's verdict. No cross-vendor lane was in ration.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner and evaluator ran on the Agent tool and the executor on its provider recipe, as the resolver directs. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.3-astra` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0.00 of the $5 fire budget; Anthropic subscription only.

## 199 — 2026-12-15 — `prune:iter-state-deletes-live-plan-scratch` LANDED + RESOLVED: #2758 → `742e731f3` makes the driver's per-iteration state prune honour a `.mission-keep` marker (held 72 h from its last touch, at most 2 marked dirs per mission), so a live multi-fire plan's scratch survives and the 337 GB disk-full bound still holds (independent judge opus PASS 92, 0 blocking) [HARNESS]

**Pick**: queue row 92, `prune:iter-state-deletes-live-plan-scratch` (world 535, 12-14 19:02Z, 1 slot, blocking none), the only open ticket. Iteration 198's **Next** was re-measured first:
1. Row 91 (D-FLEET-55 = A build): no ticket; a ticket outranks it.
2. D-FLEET-56: still OPEN (default B).
3. The codex-lane `completed_at` fix (165): attended, no taker.
4. The mission-loop-change pre-flight text (198's friction 2): taken as this fire's Gate-5 skill edit.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration199/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: planner and executor codex lanes over daily ration (probe rc 75) → opus and `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex openrouter`.
- Skill drift: the pin copy matches origin/dev on all 14 files. The resolved symlink target (the main checkout, now 95 behind origin) differs on SKILL.md, gate-2-pick, gate-3-route, gate-4-record and gate-5-retro, again the OLDER vintage. I followed the origin/dev copy, per 198's rule-(c) fix. That fix is itself among the commits the running copy lacks.
- Directives: 0 allowlisted in 24 comments on #2670. Self-notices: the same two #2504 crash notices (credited at 175 and 180); 0 transcript notices.
- Dev at `9ed54dcaa`: 22 check-runs, 3 pending, none red. No open `fleet/` PR, no orphaned work.
- Weekly external-issue sweep, due as the first fleet fire after the 12-14 rotation ([table](fleet-mission-evidence/iteration199/issue-sweep.md)):
  - 157 open issues, matching the search total; 137 have zero mentions in the six fleet files.
  - The 16 filed since the 12-07 sweep are language, stdlib, verifier, CLI, package and publish reports, plus #2720 (cloud coordinator defects an attended session moved out of fleet scope) and #2686 (observatory WAL).
  - None is in fleet Authority, so 0 new queue items. The positive control fires and a fresh negative control reads 0.
- Reality check at HEAD: `_mc_prune_iter_state` (`mission-control.sh:2577-2617`) ranks by the top-level dir mtime. World's driver log shows prunes at 12-14 11:56, 19:57 and 23:56, and `world-iter528` is gone. World runs this repo's driver from its origin/dev pin, so a fix on dev reaches it.

**Did**:
- Designer: not spawned. A one-function driver fix with a bounded marker contract needs no design doc; the plan carries the design (precedent 196, 198).
- Planner (opus, Agent tool, read-only; [plan](fleet-mission-evidence/iteration199/plan.md)):
  - Measured on APFS that only adding, removing or renaming a direct entry moves a dir's mtime. Reads, deep writes and appends do not.
  - Chose a regular-file marker `<iter-dir>/.mission-keep` with two bounds: its own mtime must be within `MISSION_ITER_STATE_MARK_MAX_AGE_H` (72), and at most `MISSION_ITER_STATE_MARK_MAX` (2) marked dirs are kept per mission, newest marker first. Future-dated markers are ignored, and every kept or ignored marker gets a log line. Dirs kept by the newest-2 or 24 h rules use no slot, so nothing kept today can be pruned.
  - Rejected parsing plan run contracts (cross-repo, schema-less, unbounded), newest-mtime-in-tree (reads do not move it), and an age bound alone (a world that marks every fire would keep about 18 dirs).
  - Disk: world dirs are 278–410 MB and hold no Go cache, so the bound adds about 0.8 GB today and about 9 GB at the 12-04 incident's per-dir size.
  - Prototype: new arms 33/9 against the old driver, 42/0 patched; 12/12 mutants killed.
- Executor (`claude:claude-sonnet-5-5` via `claude-sub`, exec slot; [directive](fleet-mission-evidence/iteration199/executor-directive.txt), [report](fleet-mission-evidence/iteration199/executor-report.md)): applied the patch byte-identically, no deviations. Base run 9 FAIL as predicted, 5 mutants killed, shellcheck codes unchanged, six `make check-*` gates rc 0.
- Controller checks ([controller gates](fleet-mission-evidence/iteration199/controller-gates.md)): `make test-launchd-drivers` all 67 suites (rc 0) on `622e105b5`.
- Evaluator: opus via the Agent tool (resolver reroute generator-equals-judge), own judge slot, PASS 92, 0 blocking, 8 non-blocking ([judge](fleet-mission-evidence/iteration199/judge.md)).
  - Replayed the ticket: the old code deletes 528 even with a marker; the new code keeps it.
  - Fuzzed old against new under bash 3.2: 80 no-marker trials identical, 120 marker trials with 0 violations, and the harness caught a removed cap 2 times in 25.
  - Ruled it mechanical, not HD-2a.
- Judge follow-up `bf0607aca` closes two non-blocking findings:
  - NB-2/J13: a stderr arm on the no-marker path. With the empty-array guard dropped, bash 3.2 prints `marked[@]: unbound variable`; the new arm fails on that mutant (42/1) and passes without it (43/0).
  - NB-3: the skill text now says what counts as "modified", that lapsed, future-dated or over-cap markers do not save the dir, and that a plan paused past 72 h loses its scratch.
- Landing: PR #2758 at `bf0607aca`, 24/24 checks green, MERGEABLE/CLEAN, merged `742e731f3` (head-pinned).
- Done-gate ([dry-runs](fleet-mission-evidence/iteration199/dry-runs.txt)): healthy and degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) dry runs under the idle, armed stapledon profile, pinned to `742e731f3`, both rc 0 `DRY RUN ok`, no stapledon pidfile after. The degraded run's bogus codex probe failed and the chain advanced. These dry runs exit at `mission-control.sh:2186`, before the prune at `:2666`, so they prove the driver still pre-flights, not the prune; the suite proves the prune (judge NB-8, verified).
- Dev CI on the merge: 23/23 check-runs green at `742e731f3` ([ci-dev](fleet-mission-evidence/iteration199/ci-dev.txt); PR head [ci-pr2758](fleet-mission-evidence/iteration199/ci-pr2758.txt) 24/24). Ticket resolved with `--sha 742e731f3`; the reply went to world and names the marker, its bounds and that `world-iter528` cannot be restored.

**Ruled out**:
- Keeping dirs named in a plan's run contract: cross-repo, free prose, no bound.
- Newest mtime anywhere in the tree: reads do not move it, so the ticket's case would still be pruned.
- An age bound without a cap: a mission that marks every fire keeps every dir for 72 h.
- My first J13 mutant run, through `tools/launchd/lib/suite-env.sh`: it read 43/0 because suite-env re-execs under `env -i` and drops `MISSION_CONTROL_UNDER_TEST`, so the real driver was tested. The direct run killed the mutant. Mutation drills must not go through suite-env.

**Retro lane**:
- Friction 1 (skill fix, this fire's one edit): mission-loop-change's Gate 4 dry-run block did not say that a fleet fire cannot dry-run itself, nor that the dry run stops before the fire-env block. Fleet 196, 197, 198 and 199 each used stapledon by hand; the judge's NB-8 measured the second half. Now: one paragraph under the dry-run block (`.agents` mirror synced).
- Friction 2: the running skill is the main checkout, 95 behind origin/dev. 198's rule-(c) fix, this fire's skill edits and #2758's gate-3-route text all reach the loop only when that checkout catches up. Second fire in a row; it needs an attended reconcile (Gate 1's repair recipe), which the loop may not do.
- Friction 3: `suite-env.sh` silently drops `MISSION_CONTROL_UNDER_TEST`, so a mutation drill through it is vacuous. One instance; no edit. Watch item.
- Friction 4: the Bash tool's ~120 s move-to-background caught one 200 s wait again; 85 s polls worked. Second instance (after 198); no edit, since the gate-3b text already says the foreground ceiling.
- Harness share 11/20, by charter (the fleet works harness tickets only).

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 92 filed 12-14 19:02Z, resolved 12-15 (~5.5 h).
- Clause 3 MET (no open tickets; row 91 open without a ticket).
- Clause 4: unchanged (D-FLEET-56).
- Clause 5 preserved: the done-gate passed (with the NB-8 caveat above).
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions, the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: build PR #2758 merged `742e731f3`; record PR `fleet/i199-record`, merged once its own required checks are green.

**Next**:
1. Row 91: the D-FLEET-55 = A cache age-trim build.
2. D-FLEET-56 once answered.
3. The codex-lane `completed_at` fix (165), attended.
4. Watch World's first fire after `742e731f3`: its S2 plan can now mark `world-iter<N>/plan-scratch` (the reply names the marker).

**Routing evidence**: base=`9ed54dcaa9a4de40165e029788a565f6aaa974ed`@2026-12-14T22:58:57Z (Gate 1; exec-slot base re-read 23:13:43Z, no drift); record gate4 base=`742e731f3f5d048334b353fc1b248ab1f6405613`@2026-12-15T00:06:31Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc warranted for a one-function fix. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:env-pin`; derive-planner-lane `opus fail-closed:env-pin`. Agent tool `model=opus`, `MISSION-ROLE: planner`, foreground, read-only apart from /tmp prototypes: 1 spawn, 151,722 tok, 46 tool calls, 682 s.
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. Probe rc 0 `ok`. 1 run through `mission_scoped_run.sh claude-role -- claude-sub`: 283 s, 13 turns, 813,029 tok (752,040 cache-read), list-equivalent $0.36 (subscription, not metered).
- Evaluator: resolver `reroute opus generator-equals-judge` (executor = sonnet family; `pi:openrouter/minimax/minimax-m3` skipped, openrouter over ration). Agent tool `model=opus`, `MISSION-ROLE: evaluator`, foreground, own judge slot: 1 spawn, 127,914 tok, 30 tool calls, 1,027 s.
- Judge independence: same vendor, different model (Opus judge vs Sonnet generator). The planner and controller are also Opus; the judge was not given the controller's verdict. No cross-vendor lane was in ration.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner and evaluator ran on the Agent tool and the executor on its provider recipe, as the resolver directs. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.3-astra` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0.00 of the $5 fire budget; Anthropic subscription only.

## 200 — 2026-12-16 — RESOLVED `ci:process-descendants-limitation-probe` under D-FLEET-46 = A (`ecaa1c789`, fixed outside the fleet; the probe step green on all 10 dev heads since); PARKED `ci:pipeline-package-timeout` out of Authority and handed to V1 (`internal/pipeline` reached ≥90% of CI's 660 s budget in 4 of 25 dev runs) (independent judge sonnet RESOLVE 92% / PARK 80%, 0 blocking) [ADMIN]

**Pick**: queue row 93, `ci:process-descendants-limitation-probe` (triage 96, 12-16 07:57Z, 1 slot, blocking item). Resolving it is bookkeeping, so the fire also took row 94, `ci:pipeline-package-timeout` (triage 96, same filing). These are the two open tickets. Iteration 199's **Next** was re-measured first:
1. Row 91 (D-FLEET-55 = A build): no ticket, so both new tickets outrank it.
2. D-FLEET-56: still OPEN (default B).
3. The codex-lane `completed_at` fix (165): attended, no taker.
4. World's first fire after `742e731f3`: not observed this fire. This is a watch item, not a ticket.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration200/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: empty. Driver-resolved lanes: designer `claude:claude-opus-5-5`, planner `codex:gpt-6.3-astra`, executor `codex:gpt-6.2-sol`, evaluator `sonnet`. Nothing is over ration.
- Skill drift: all 14 files (`SKILL.md` and 13 resources) match origin/dev in both the resolved symlink target and the pin. This is the first fire since 197 with the running copy current, so 199's friction 2 has cleared.
- Directives: 0 allowlisted in 3 comments on #2759. Self-notices: 0 crash, 0 transcript (control 852:10).
- Dev at `9b24e42bc`: 24 check-runs. Every required check is green. `test-windows`, `Build windows-latest` and `Build macos-latest` are red; `test-windows` has been red on 6 of the last 10 heads since `e01c92293`. That red is V1's territory and has no ticket, so it is not a fleet pick.
- No open `fleet/` PR, no orphaned work.
- Weekly sweep not due: 199 ran it after the 12-14 rotation.

**Did**:
- Row 93 reality check, first-party:
  - `ecaa1c789` (bot, release path, "Unblocks CI checks") adds `root|Descendants that leave the process group|…` to `docs/limitation_probes/UNPROBED.txt`. It is an ancestor of origin/dev.
  - The CI step `Check limitation probes` failed at `4a1236144` and `30e3d25dc` and passed on all 10 dev heads `ecaa1c789`..`9b24e42bc` ([checks-by-head](fleet-mission-evidence/iteration200/checks-by-head.txt)).
  - Local `scripts/check_limitation_probes.sh` with a binary built from HEAD: 17 probes, 0 failures. With only that line reverted in a scratch copy (`LIMITS_ROOT`), it reproduces the ticket's exact FAIL. The same scratch copy with HEAD's file passes ([limitation-probes](fleet-mission-evidence/iteration200/limitation-probes.md)).
- Row 94 reality check, first-party:
  - Pulled the headroom report from all 25 dev `test` job logs (167–179 KB each). `internal/pipeline` is the slowest package at 333–660 s: ≥90% of the budget in 4 runs (604, 636, 660, 615 s) and 80–89% in 8 ([timing](fleet-mission-evidence/iteration200/pipeline-timing.txt), [runs](fleet-mission-evidence/iteration200/ci-runs.txt)).
  - The failing dump shows the running subtest at 0 s and a runnable goroutine in `types.FuncBuilder.Build`. That reads as a slow package, not a hang.
  - The budget is in `.github/workflows/ci.yml` and the tests are in `internal/pipeline/**`. Both are refused.
- Evaluator: sonnet via the Agent tool (resolver `agent-tool sonnet declared:alias-pin`), foreground, read-only ([judge](fleet-mission-evidence/iteration200/judge.md)).
  - It re-fetched the CI data and the failing log on its own and ran its own mutation in its own scratch dir.
  - Row 93: RESOLVE 92%. Row 94: PARK-OUT-OF-AUTHORITY 80%. 0 blocking. Neither row is HD-2a.
  - It found that the minutes-blocked `gatedReader.Read` goroutine is a fixture that `pipeline_stderr_capture_test.go:148` leaks on purpose. So it is not the cause.
  - It found that PR #2805's red `checks` is run 49533193142, from before the fix.
- Resolved row 93: `ailang mission ticket resolve ci:process-descendants-limitation-probe --sha ecaa1c789` (rc 0, replied to triage). The resolution names the judge's residuals: coverage by exemption rather than a live setsid probe, and #2805 needs a re-run.
- Handed row 94 to `mission-v1` (`inbox_1797429169606_683d567b`) with the timing table, the hang-vs-slow reading, three remedy options and UNMEASURED on the cause ([hand-off](fleet-mission-evidence/iteration200/handoff-v1.md)). The body was checked at 2,121 bytes. The JSON read marked the message read, so I set it back to unread with `messages unack` for V1. The ticket stays open.

**Ruled out**:
- Writing a fleet `UNPROBED.txt` or probe change for row 93: it is already on origin/dev, so a second edit would be a duplicate.
- A fleet fix for row 94 via `make/test.mk`: CI runs `go test` inline, not through make (the judge grepped it), so there is no in-scope lever.
- The leaked `gatedReader.Read` goroutine as the cause of row 94: the leak is intentional and was from a test that had already passed.
- Runner variance as the *established* cause of row 94: the same SHA family ran 379 s and 660 s, which suggests variance, but runner type and load were not captured. UNMEASURED.

**Retro lane**:
- Friction 1: the `messages read --peek --json` check, run as `read <id> --peek --json`, marked a SIBLING's inbox message read. The flags came after the id, so the Go parser ignored `--peek`. That is Gate 5 3(c)'s documented trap, and I recovered with `unack`. One instance this fire, aimed at a cross-mission hand-off rather than the controlplane report, so no skill edit. Watch item: a hand-off to a paused mission would sit "read" and never be seen.
- Friction 2: `jq` over `ticket open --json` must skip the CLI's stderr preamble (Observatory size warning, stale-binary notice). Cosmetic, no edit.
- No skill edit this fire: no gap had ≥2 recorded frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 93 filed 12-16 07:57Z, resolved ~7 h later; row 94 open, out of Authority.
- Clause 3 MET (row 94 open; row 91 open without a ticket).
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved (nothing shipped).
- Goal unmoved (bookkeeping).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (55 rows), `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (charter 490 → 490, 197 moved, archive +10, `ITERATION 197` in the archive 1 with control 196 1), the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: record PR `fleet/i200-record`, merged once its own required checks are green. No build PR.

**Next**:
1. Row 91: the D-FLEET-55 = A cache age-trim build. Today's "mission Go cache is 61 GB" notice is that row's trigger.
2. Row 94: re-measure `internal/pipeline` headroom each fire, and resolve under D-FLEET-46 = A when an attended or V1 fix lands.
3. D-FLEET-56 once answered.
4. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`9b24e42bc6152ea4f8a650bc9f19ba8760a87773`@2026-12-16T13:45:53Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc warranted, since nothing is built. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`. **Not spawned**: no build to plan.
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. **Not spawned**: no build. No probe run.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 66,040 tok, 11 tool calls, 79 s.
- Judge independence: different model from the controller (Sonnet judge vs Opus controller), same vendor. The judge got the proposed dispositions as claims to refute, plus the raw evidence paths. It re-fetched the GitHub data itself.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on its resolver lane. Designer, planner and executor were not needed for a fire that builds nothing. No role was unspawnable and no fallback was used.

## 201 — 2026-12-16 — LANDED row 91, D-FLEET-55 = A: the shared mission Go cache is age-trimmed at its 40 GiB cap (#2813 → `f7b2ef98c`); also fixed `test_mission_routing.sh` D2, which sourced the driver's fire-env block under the real HOME (independent judge sonnet PASS 89 / round 2 PASS 88, 0 blocking) [HARNESS]

**Pick**: queue row 91, the D-FLEET-55 = A build (Mark, attended 2026-12-13; no ticket). Iteration 200's **Next** was re-measured first:
1. Row 91: picked. The only open ticket is row 94, which is out of Authority and with V1.
2. Row 94: re-measured. `internal/pipeline` took 346–586 s in the last 6 dev `test` jobs (peak 89% of 660 s), with no new timeout ([timing](fleet-mission-evidence/iteration201/pipeline-timing.txt)).
3. D-FLEET-56: still OPEN (default B).
4. The codex-lane `completed_at` fix (165): attended, no taker.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration201/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: empty. Driver-resolved lanes: designer `claude:claude-opus-5-5`, planner `codex:gpt-6.3-astra`, executor `codex:gpt-6.2-sol`, evaluator `sonnet`. Nothing is over ration. Both codex probes returned rc 0.
- Skill drift: all 14 files match origin/dev in both the resolved symlink target and the pin.
- Directives: 0 allowlisted in 5 comments on #2759 and 0 in 25 on #2670. Self-notices: 0 crash, 0 transcript (control 852:10).
- Dev at `0113d79f8`: CI success. Of 25 check-runs, only `Build macos-latest` is red (V1 territory, no ticket). No open `fleet/` PR.
- Design quorum: the reader returned rc 0 (two artifacts, 2026-12-12). Not already landed: there was no trim code at HEAD.
- Trigger: the real cache was 73,158,356 KiB (69.8 GiB), and 61,214 of its 129,883 entries are 72 h or older.

**Did**:
- Baselines at base, outside the sandbox: `test_mission_fire_env.sh` 43/0; `make test-launchd-drivers` 67/67 rc 0 (419 s); shellcheck 82 lines.
- Planner `codex:gpt-6.3-astra` wrote a 2-milestone plan ([plan](fleet-mission-evidence/iteration201/plan.md), [directive](fleet-mission-evidence/iteration201/planner-directive.txt)).
- Executor `codex:gpt-6.2-sol`, M1 `c20013eb8`: the trim, in the driver's slot fire-env block.
  - The pass takes a non-blocking `lockf` on `~/.ailang/state/mission-gocache.lock`. A busy lock logs `skip reason=busy`.
  - The cap compare is in raw KiB with `-ge`. Before the pass it refuses a symlinked or physically wrong root, and it keeps only same-device, non-symlink hex buckets.
  - It runs `_mc_bounded 60 /usr/bin/find -P … -xdev -maxdepth 1 -type f \( -name '*-a' -o -name '*-d' \) -mmin +4320 -delete 9>&-`. `du` is bounded at 120 s and `df` at 5 s.
  - It logs `trigger=` and `result=` lines. A failure or a remaining breach sends one notice per mission, outcome and day, after the lock is released.
  - 5/5 mutations killed. Controller re-run: 58/0 ([report](fleet-mission-evidence/iteration201/executor-report-m1.md)).
- Executor M2 `4484e5eca`: 10 arms. They cover warm refresh, the BSD `-mmin` boundary, bucket scope, root refusal, a hung `find` under the real watchdog, fd closure, two missions contending, lock error, pass errors, and daily dedup through the real `_mc_notify`. 11/11 mutations killed. Controller re-run: 73/0 ([report](fleet-mission-evidence/iteration201/executor-report-m2.md)).
- `make test-launchd-drivers` at `4484e5eca`: 67/67, rc 0, 480 s.
- E2E smoke ([script](fleet-mission-evidence/iteration201/smoke.sh), [log](fleet-mission-evidence/iteration201/smoke.log)), with a disposable HOME and real `du`/`df`/`lockf`/`find` at cap 0:
  - 660 of 1,321 entries were aged to 80 h; 660 deleted, 0 left. Logs read `result=ok remaining=yes` (elapsed 9 s).
  - Two concurrent `go build -a` runs passed and a post-trim build passed. A second fire under the cap was quiet.
- Judge round 1: PASS 89, 0 blocking ([judge](fleet-mission-evidence/iteration201/judge.md)).
  - 32 mutations: 28 killed, 1 equivalent, 3 survivors (m13 same-device filter, m19 pre-find root re-check, m26 multi-line find output).
  - Its non-blocking finding 1 was the stale runbook: `docs/internal/runbooks/mission-worktree-slots.md` still said nothing trims the cache. Fixed in `81c1ee812`. The judge thought `docs/**` was outside Authority; it is in Authority.
- Done-gate dry runs ([dry-runs](fleet-mission-evidence/iteration201/dry-runs.txt)), idle armed stapledon profile, pinned `81c1ee812`:
  - Healthy: rc 0, `lanes=ok`.
  - Degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`): rc 0, `lanes=DEGRADED(1)`, with the executor handed to Claude.
- **A real-state escape, found by the controller's own safety reading.** After the dry runs, the real `~/.ailang/state/mission-gocache.lock` existed (0 bytes, 22:02:25). It had been absent at 21:58. ([bisect](fleet-mission-evidence/iteration201/real-lock-bisect.md))
  - Timing ruled out the judge's mutation drill: its files were written 8 s after the lock.
  - Moving the lock aside and running the 34 driver-referencing suites serially found exactly one culprit: `test_mission_routing.sh` D2.
  - D2's Layer-3 extraction (`# Layer 3 …` .. `unset _role _mv _rv`) has always enclosed the slot fire-env and idle-snapshot blocks. It sourced them under the caller's HOME, and `make` passes the real HOME through `suite-env.sh`.
  - `_mc_bounded` is undefined in that subshell, so `du` failed (rc 127) and `find` could not run. The real cache's old-entry count stayed 61,214 at every reading.
  - Fixed in `e318e488c`: strip both blocks, run under a scratch HOME with no mission name, and assert the extraction shape and that there are no writes. Mutants: restoring the full range KILLED (2 asserts), keeping the idle block KILLED (1), no scoped HOME equivalent.
  - The same commit checks off the design doc's three controller-gate boxes and adds a changelog `### Fixed` section.
- Judge round 2 (fresh slot, `e318e488c`): PASS 88, 0 blocking ([judge-r2](fleet-mission-evidence/iteration201/judge-r2.md)).
  - 8 mutants: 5 killed, 1 equivalent, 2 survivors. The survivors are a side effect written to an absolute path outside HOME, and the unset-role PATH case D2 never set. That case was not tested before this change either.
  - Runbook accurate. No other suite writes real state (grep audit).
  - Its finding 4 was that the full `make` predated the fix. Re-ran it at `e318e488c`: 67/67, rc 0, 412 s, and the real lock was absent before and after.
- Landing: PR #2813 at `e318e488c`. 17 checks passed and 3 skipped, 0 failed; all 6 required checks (`test`, `lint`, `build`, `docs-gate`, `checks`, `race-core`) green; the non-required `Build macos-latest` and `test-windows` were still running at merge ([ci-pr2813](fleet-mission-evidence/iteration201/ci-pr2813.txt)). Merged head-pinned as `f7b2ef98c`. Dev CI on the merge: CI run 49914894069 completed/success, 12/12 jobs ([ci-dev](fleet-mission-evidence/iteration201/ci-dev.txt)). On the PR head, the non-required `Build macos-latest` failed: `internal/pipeline` timed out at 901.5 s against the 15 min limit (row 94 package; the PR touches no Go). Base `0113d79f8` failed the same job on the flaky `TestClockSleep_RealDelay`.

**Ruled out**:
- The judge's mutation drill as the source of the real lock: its `.judge/m*.sh` files were written at 22:02:33, after the lock existed.
- The done-gate dry runs as the source: they exit before the fire-env block (199's NB-8), and they ran at 22:16.
- `test_mission_fire_env.sh` as the source: run alone with the lock moved aside, it left the real lock absent.
- D2's direct-run failure as a regression: base `0113d79f8` fails D2 the same way outside `suite-env`. It is `set -u` on the idle block's unset `STATE_DIR` when `MISSION_NAME` is set. Through `suite-env`, both pass. The fix removes the cause.
- Granting the executor sandbox `--add-dir "$GOCACHE"` as the recipe does: dropped this fire, so a sandboxed test could not write to the real cache. Only `GOMODCACHE` was granted.

**Retro lane**:
- Friction 1: a driver-slice extraction test silently widened its own blast radius when the slice gained a side-effecting block. Guard the helper, miss the call site: `test_mission_fire_env.sh` was hardened against real-HOME writes, while a sibling suite sourced the same lines without the guard. One instance; no skill edit. The suite-level cure is the judge's suggestion: `suite-env.sh` sets a scratch HOME, or `run-suites.sh` asserts real state is untouched. That is a candidate queue row, not this fire's work.
- Friction 2: the spawn-pin hook rejected `MISSION-ROLE: evaluator (fleet …)` on the first line. It wants the bare token. Cosmetic; one retry.
- No skill edit: no gap had ≥2 recorded frictions.
- Harness share 11/20 (9 ADMIN), by charter: the fleet works harness tickets only.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 94 open, out of Authority (re-measured, peak 89%).
- Clause 3 MET (row 91 landed; row 94 open).
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved: the done-gate passed (both dry runs, 67/67 at the head, CI on the PR).
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64, bash 3.2. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions, the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: build PR #2813 merged `f7b2ef98c`; record PR `fleet/i201-record`, merged once its own required checks are green.

**Next**:
1. Watch the first real fleet fire after `f7b2ef98c`: the `mission GOCACHE trim: trigger=cap` and `result=` lines (elapsed, `after_kib`, `remaining=`). The cache is ~70 GiB with ~61k entries 72 h or older.
2. Row 94: re-measure `internal/pipeline` headroom each fire. New this fire: it also timed out on macOS (901.5 s, 15 min limit) on #2813's head. That is evidence for V1, recorded in [timing](fleet-mission-evidence/iteration201/pipeline-timing.txt).
3. D-FLEET-56 once answered.
4. Follow-up candidates from the judges: survivors m13, m19 and m26; `suite-env.sh` scratch HOME or a real-state canary in `run-suites.sh`.
5. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`0113d79f889416da63e17632486b28dd2036a4a6`@2026-12-16T20:31:20Z (Gate 1); drift at Gate 3b: → `3e238d41b` (2 commits, no overlap with this branch's files, no harness paths).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: the design doc exists and is ruled (D-FLEET-55 = A, quorum reviewed). Rotation pointer unchanged.
- Planner `codex:gpt-6.3-astra` (105,311 tok): resolver `recipe codex:gpt-6.3-astra declared:planner-lane-default-pin`. 1 run, rc 0, ~5 min.
- Executor `codex:gpt-6.2-sol` (M1 118,679 tok; M2 112,206 tok): resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. 2 runs, rc 0, `--sandbox workspace-write`, `--add-dir "$GOMODCACHE"` only. The controller committed both.
- Controller-authored: `81c1ee812` (runbook) and `e318e488c` (routing-test fix and doc boxes). Both were reviewed by the round-2 judge.
- Evaluator `sonnet` via the Agent tool, resolver `agent-tool sonnet declared:alias-pin`, `MISSION-ROLE: evaluator`, foreground. Round 1: slot `judge-1`, 113,777 tok, 20 tool calls, 857 s. Round 2: slot `judge-2`, 93,457 tok, 21 tool calls, 153 s.
- Judge independence: different vendor from the generator (OpenAI codex sol vs Anthropic sonnet), and a different model from the controller (sonnet vs opus). No role was unspawnable.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner, executor and evaluator ran on their resolver lanes; the designer was not needed because the design is ruled and quorum-reviewed. No role was unspawnable and no fallback was used.

## 202 — 2026-12-17 — ADMIN: row 94 `ci:pipeline-package-timeout` escalated to Mark as D-FLEET-57 (`internal/pipeline` at 655.4 s = 99% of the required `test` job's 660 s budget on `f7b2ef98c`; its hand-off owner V1 has been disabled since 2026-09-14); first production GOCACHE trim ran clean, 69.82 → 30.34 GiB (independent judge sonnet ADMIN 72%, 0 blocking) [ADMIN]

**Pick**: no ticket is buildable this fire, so the pick is an escalation on the only open ticket (row 94). Iteration 201's **Next** was re-measured first:
1. First production GOCACHE trim: it ran on a world fire at 00:44:32. `trigger=cap before_gib=69.82`, then `result=ok rc=0 after_gib=30.34 elapsed_s=13 remaining=no` ([trim](fleet-mission-evidence/iteration202/gocache-trim.txt)). This fire's driver read 33 GB. Closed.
2. Row 94: the last 8 dev `test` jobs ran `internal/pipeline` at 361–655 s; 3 of 8 were ≥89%. The new peak is 655.367 s = 99% on `f7b2ef98c` (201's merge, no Go touched). The next head ran 428 s ([timing](fleet-mission-evidence/iteration202/pipeline-timing.txt)).
3. D-FLEET-56: still OPEN (default B).
4. Judge survivors m13/m19/m26 and a `suite-env.sh` real-state canary: not tickets; picking them would be self-sourcing. Left as candidates.
5. The codex-lane `completed_at` fix (165): attended, no taker.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration202/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing note empty; nothing over ration.
- Skill drift: all 14 files match origin/dev in both the resolved symlink target and the pin.
- Directives: 0 allowlisted in 6 comments on #2759; self-notices 0 crash, 0 transcript (control 852:10, rc 0).
- Dev at `f5c0dcb4f`: CI and Build and Release success; 19 check-runs, 0 not green. No open `fleet/*` PR. No orphaned fleet worktree (`.fleet-i200-wt` is merged as #2810).
- Weekly sweep not due (done 12-14, iteration 199); #2759 is this week's issue, so no rotation.

**Did**:
- Measured row 94's owner: V1's kill switch `mission-control.disabled` dates from 2026-09-14, and its log has 15 `kill switch present — skip` lines, the latest at 05:43:35 today ([owner](fleet-mission-evidence/iteration202/v1-owner-state.txt)). Iteration 200's hand-off to `mission-v1` therefore reaches no loop.
- Checked the precedent row 94 cited for filing no decision row (row 79, via iteration 137). Row 79 has a live owner (attended agy work) on a non-required check; iteration 137 skipped a row only because D-FLEET-48 already asked. The matching precedents for a required-check risk with V1 disabled are D-FLEET-17 and D-FLEET-48, which both asked Mark.
- Verified the lever: `.github/workflows/ci.yml:202` runs `go test -timeout 660s ./...`, and its comment documents the budget as derived (observed peak × 1.34 safety factor).
- Independent judge (sonnet, read-only): ADMIN 72%, NONE ~25%, a buildable pick <3% ([judge](fleet-mission-evidence/iteration202/judge.md)). It re-derived 2 timing rows from the job logs.
- Filed D-FLEET-57 (OPEN): A (recommended) is an attended re-derivation to `-timeout 900s` by the documented formula; B is cutting the package's time and keeping 660 s; C is no change. Default C. Row 94 now names D-FLEET-57.

**Ruled out**:
- NONE with an idle record: row 94's disposition named an owner that cannot act, and no ledger row asked Mark, so leaving it would freeze an escalation addressed to nobody.
- Building anything for row 94: `ci.yml` and `internal/pipeline/**` are outside Authority, and CI calls `go test` inline, so `make/test.mk` is no lever.
- The judge survivors and the canary as picks: not tickets (self-sourcing).
- "The 99% run means this PR slowed the package": `f7b2ef98c` touched only bash and docs, and the next head ran 428 s.

**Retro lane**:
- Friction 1: a park addressed to a disabled owner. Iteration 200's hand-off rule ("hand to the owning mission") did not check the owner's kill switch. Its own retro noted that a hand-off to a paused mission "would sit read and never be seen", but nothing turned that into a disposition. One instance; no skill edit. Candidate: when parking out of Authority, check the owning mission's kill switch and, if it is set, file a decision row instead.
- Friction 2: `git rev-parse origin/dev` fails ("Needed a single revision") in the pin worktree because the name is ambiguous there; `refs/remotes/origin/dev` works. Cosmetic; worked around.
- No skill edit: no gap had ≥2 recorded frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 94 open, out of Authority, now D-FLEET-57.
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved (nothing built).
- Goal unmoved (ADMIN).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (56 rows), `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (charter +19 −10; archive gained `ITERATION 199`, control `ITERATION 198` present), the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: record PR `fleet/i202-record`, merged once its required checks are green. No build PR.

**Next**:
1. D-FLEET-57 once answered: if A or B lands on `origin/dev`, resolve row 94 under D-FLEET-46 = A. Until then, re-measure the package each fire.
2. D-FLEET-56 once answered.
3. Follow-up candidates (not tickets): judge survivors m13, m19, m26; a `suite-env.sh` scratch HOME or real-state canary; checking an owner's kill switch before an out-of-Authority hand-off.
4. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`f5c0dcb4f05068b66b700eb45d11f9a344a9dd30`@2026-12-17T04:48:22Z (Gate 4; Gate 1 read the same SHA at 04:44:12Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer, planner, executor: not spawned. Nothing was built: the only ticket's fix is outside Authority. Rotation pointer unchanged.
- Evaluator `sonnet` via the Agent tool, resolver `agent-tool sonnet declared:alias-pin`, `MISSION-ROLE: evaluator`, foreground, read-only: 75,247 tok, 14 tool calls, ~64 s.
- Judge independence: a different model from the controller (sonnet vs opus); there was no generator this fire.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on its resolver lane. Designer, planner and executor had no work, so they were not spawned; no role was unspawnable and no fallback was used.

## 203 — 2026-12-17 — ADMIN: row 94 re-measured and D-FLEET-57 amended — the macOS `Build and Release` legs time `internal/pipeline` out at their own 900 s budget on dev (2 of the last 8 runs; 13 of 16 legs ≥89%) and `Build macos-latest` is a required release check, so option A cannot fix that half; recommendation revised to B for both, A only as a Linux stopgap (independent judge sonnet ADMIN-AMEND 55%, 0 blocking) [ADMIN]

**Pick**: no ticket is buildable, so the pick is an evidence update on the only open ticket (row 94). Iteration 202's **Next** was re-measured first:
1. D-FLEET-57: still OPEN. Row 94 re-measured (below).
2. D-FLEET-56: still OPEN (default B).
3. Follow-up candidates (judge survivors m13/m19/m26, a `suite-env.sh` canary, an owner kill-switch check before an out-of-Authority hand-off): not tickets, so picking them would be self-sourcing.
4. The codex-lane `completed_at` fix (165): attended, no taker.
- Carried from 202's report: two readings that arrived after its record commit. Both verified first-hand: PR #2815's CI `test` attempt 1 FAILED at 660.093 s (`panic: test timed out after 11m0s`; attempt 2 passed at 469.272 s), and the dev merge `fb15eacf2` took 607.095 s.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration203/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing note empty; nothing over ration (codex 19.0% used of 50.8% allowed).
- Skill drift: all 14 files match origin/dev in both the resolved symlink target and the pin.
- Directives: 0 allowlisted in 7 comments on #2759; self-notices 0 crash, 0 transcript (control 852:10, rc 0).
- Dev at `d80232125`: CI, Build and Release and Docs-Deploy success. 23 check-runs; only `SonarCloud Code Analysis` is not green (a GitHub App, not a fleet path). No open `fleet/*` PR.
- Weekly sweep not due (done 12-14, iteration 199).
- Ticket `ci:pipeline-package-timeout`: slots_lost 2. Its second filing is triage 98 (fire 08:32Z): Mac `Build and Release` on dev `fb15eacf2` failed at 900.663 s against `build.yml`'s 900 s.

**Did**:
- Re-measured `internal/pipeline` from the job logs ([timing](fleet-mission-evidence/iteration203/pipeline-timing.txt)). Controls: `f5c0dcb4f` and `f7b2ef98c` re-derived identically to iteration 202.
  - Linux `test` (required, 660 s), last 8 dev heads: 396–655 s; the newest, `d80232125`, ran 474.7 s.
  - macOS `Build macos-latest` (two legs per run, 900 s at `.github/workflows/build.yml:102`): 602–904 s. 2 of the last 8 dev runs FAILED on the timeout (`fb15eacf2` 900.663 s, `72e8dd86a` 903.742 s), and 13 of 16 legs were ≥89%.
- Checked what a Mac timeout blocks: `Build macos-latest` is listed in `tools/ci/release_required_checks.txt:25` (Mark's 2026-11-10 ruling), which `release.yml`'s `ci-gate` reads. So each Mac timeout blocks a release until a re-run. It does not block merges; `test` is the merge gate.
- Independent judge (sonnet, read-only, foreground) ([judge](fleet-mission-evidence/iteration203/judge.md)): re-derived 6 rows, all matching, and confirmed the three structural claims. ADMIN-AMEND 55%, ADMIN-EVIDENCE-ONLY 25%, NEW-DECISION 12%, buildable 5%, NONE 3%. 0 blocking. Reproduced its release-gate and timeout-line claims first-hand.
- Amended D-FLEET-57 with a dated evidence update. A/B/C and the default (C) stay as filed. The recommendation is revised and labelled: B is the only option that fixes both legs; A only as a Linux stopgap. Option A's 900 s target is the budget macOS already breaches. `build.yml:102` is named as a third lever outside Authority.
- Row 94 gained the same evidence.

**Ruled out**:
- A buildable pick: every lever (`ci.yml`, `build.yml`, `internal/pipeline/**`) is outside Authority, and the ruling-gated draft-PR guardrail needs an in-scope first step, which no option has.
- A new decision row for macOS: same ticket, same package, same owner question; a second row would split one ask. The judge put it at 12%.
- NONE: the evidence changes what Mark is choosing between (judge 3%).
- "This fire's record slowed the package": nothing here touches Go. The 660 s failure was a docs-only PR, and its re-run passed at 469 s.

**Retro lane**:
- Friction 1: the controller ran `ailang mission rotate-log fleet --stream status --keep 3` expecting it to rotate the charter's STATUS block. It rotates the STATUS *archive* instead (195 entries; 192 moved to a new `-status-archive-old.md`). The two tracked files were restored from HEAD and the new file removed before anything was staged. The charter rotation was then done by hand with a line-count assertion on both files. Gate 4 mentions `--stream status` only for rebuilding the index, so this was a controller error, not a skill gap. One instance; no skill edit.
- Friction 2 (observation, no ticket): the installed `~/go/bin/ailang` is `v1.0.2-5-g420faf56c` while origin/dev is `v1.0.2-33-gd80232125`. `std/string.ail:198` now calls the new builtin `_str_fromCharCode`, so loading an AILANG module that imports `std/string` from this checkout with the installed binary fails. The SessionStart approval-authority read already prints it. The driver ran normally. It ends when the rig's binary is rebuilt.
- No skill edit: no gap had ≥2 recorded frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 94 open, out of Authority, D-FLEET-57 amended.
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved (nothing built).
- Goal unmoved (ADMIN).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (charter 536 → 528 after the stamp; archive 1134 → 1142 and gained `ITERATION 200`, control `ITERATION 199` present), the routing-models check on this entry, and the secret scan on every staged evidence file.

**Landing**: record PR `fleet/i203-record`, merged once its required checks are green. No build PR.

**Next**:
1. D-FLEET-57 once answered: if A, B or both land on `origin/dev`, resolve row 94 under D-FLEET-46 = A only when both the Linux `test` and the Mac legs have headroom. Until then, re-measure both each fire.
2. D-FLEET-56 once answered.
3. Follow-up candidates (not tickets): judge survivors m13, m19, m26; a `suite-env.sh` scratch HOME or real-state canary; checking an owner's kill switch before an out-of-Authority hand-off.
4. The codex-lane `completed_at` fix (165), attended.

**Routing evidence**: base=`d8023212542ca1aed49d859a55ea539764875336`@2026-12-17T12:04:41Z (Gate 4; Gate 1 read the same SHA at 11:59:05Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer, planner, executor: not spawned. Nothing was built: the only ticket's levers are outside Authority. Resolver answers, for the record: designer `recipe claude:claude-opus-5-5 declared:provider-pin`, planner `agent-tool opus fail-closed:no-doc`, executor `recipe codex:gpt-6.2-sol declared:provider-pin`. Rotation pointer unchanged.
- Evaluator `sonnet` via the Agent tool, resolver `agent-tool sonnet declared:alias-pin`, `MISSION-ROLE: evaluator`, foreground, read-only: 58,812 tok, 7 tool calls, ~40 s.
- Judge independence: a different model from the controller (sonnet vs opus); there was no generator this fire.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on its resolver lane. Designer, planner and executor had no work, so they were not spawned; no role was unspawnable and no fallback was used. metered=$0.00.

## 204 — 2026-12-17 — ADMIN: row 94 re-measured on the three dev heads since iteration 203 (Linux `test` 446–615 s, and the same `110ca8211` tree ran 614.6 s then 413.8 s; macOS legs 480–875 s, 0 timeouts); a dev CI red at `110ca8211` (`internal/smt` string-axiom test, solver timeout) was diagnosed, re-run green and handed off rather than picked (independent judge sonnet ADMIN-EVIDENCE-ONLY 62%, 0 blocking) [ADMIN]

**Pick**: no ticket is buildable, so the pick is iteration 203's Next 1: re-measure row 94 on both legs.
1. D-FLEET-57: still OPEN.
2. D-FLEET-56: still OPEN (default B).
3. Follow-up candidates (judge survivors m13/m19/m26, a `suite-env.sh` canary, an owner kill-switch check before an out-of-Authority hand-off): still not tickets.
4. The codex-lane `completed_at` fix (165): attended, no taker.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration204/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing note empty; `MISSION_OVER_RATION` empty.
- Skill drift: all 14 files match origin/dev in both the resolved symlink target and the pin.
- Directives: 0 allowlisted in 8 comments on #2759; self-notices 0 crash, 0 transcript (control 852:10, rc 0).
- Weekly sweep not due (done 12-14, iteration 199).
- Dev at `110ca8211`: `CI` attempt 1 FAILED on `test`; Build and Release success; 18 check-runs, only `test` not green. No open `fleet/*` PR; no died-mid-flight trace.

**Did**:
- Diagnosed the dev red ([smt red](fleet-mission-evidence/iteration204/smt-red.md)).
  - `--- FAIL: TestStringAxioms_AlgebraicAndPointwiseVerify`: `crossIdemLowerUpperUnsound` returned `skipped` (solver timeout), want `inconclusive`.
  - The head commit touches no Go; the test arrived in `d80232125` (#2818).
  - Re-ran the failed job twice. Attempt 2 died at `go mod download all` on a proxy.golang.org stream error before any test ran. Attempt 3 passed (`ok internal/smt 35.350s`, z3 4.13.3) at 19:10:34Z.
  - Rig control on z3 4.16.0: `-count=5` twice, 10 of 10 FAIL with the same two contracts `skipped`.
  - Out of Authority, no ticket, owner V1 disabled: recorded and reported, not picked.
- Re-measured row 94 ([timing](fleet-mission-evidence/iteration204/pipeline-timing.txt)). Control: `d80232125` re-derived as 474.720 s, identical to iteration 203.
  - Linux `test`: `d988cc1d8` 512.3 s, `b2b31dab9` 446.2 s, `110ca8211` 614.6 s (attempt 1, 93%) and 413.8 s (attempt 3). That is a 1.49x spread on one tree: first evidence for runner variance. Test growth is untested.
  - macOS `Build macos-latest`: 866.5/791.0, 731.0/875.2, 848.6/479.6 s, all passing; 3 of 6 legs ≥94%. Rolling: 2 of the last 11 dev runs failed, 16 of 22 legs ≥89%.
- Independent judge (sonnet, read-only, foreground) ([judge](fleet-mission-evidence/iteration204/judge.md)): re-derived 10 readings, all MATCH. ADMIN-EVIDENCE-ONLY 62%, ADMIN-AMEND 30%, buildable 5%, pick-the-red 2%, NONE 1%. 0 blocking. Its four non-blocking points were applied, including two rewordings in smt-red.md ("soundness holds" became "the `*Unsound` contracts were not reported verified"; "deterministic on 4.16" became "10 of 10 on one rig, cause UNMEASURED").
- Post-judge reading: this fire's own docs-only record PR #2824 failed `test` on attempt 1, with `internal/pipeline` at 660.097 s (`panic: test timed out after 11m0s`, the second docs-only PR timeout after #2815) and the same `internal/smt` test (`FAIL 54.922s`). Neither comes from the PR. It was recorded in both evidence files and the record was re-pushed, which gives it a fresh check set.
- Row 94 gained the evidence. D-FLEET-57 is unchanged: the same-tree spread supports its recommendation B (speed up or shard) without changing its options.

**Ruled out**:
- A buildable pick: every lever is outside Authority, with no in-scope first step.
- Picking the smt red: "Ticket-driven only", and `internal/smt/**` is not on the allowlist.
- Amending D-FLEET-57's text: the judge put it at 30%. The new reading strengthens B without changing A/B/C or the default, so it went on the row as evidence.
- "The head commit broke dev": `110ca8211` is docs and Python only, and the same tree went green on re-run.

**Retro lane**:
- Friction 1: the dev red's hand-off has no live owner. Gate 1 says a non-owning mission hands a red to the owner (V1 for this repo), and V1 has been disabled since 2026-09-14. This is the second instance after iteration 202's row 94 hand-off. The gap is a policy question (who owns dev reds while V1 is off), which is D-FLEET-57's question for one package, not a wording fix. So it goes to the report, and there is no skill edit.
- Friction 2: the controller's first env read used a zsh-only `${(P)v}` loop, which the harness refused. It was re-run as an `env | grep` on names. Controller error; no skill gap.
- No skill edit: no wording gap had ≥2 frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 94 open, out of Authority (D-FLEET-57).
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved (nothing built).
- Goal unmoved (ADMIN).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (charter 528 → 518 lines; archive gained `ITERATION 201`, control `ITERATION 200` present), and the secret scan on every staged evidence file.

**Landing**: record PR `fleet/i204-record`, merged once its required checks are green. No build PR.

**Next**:
1. D-FLEET-57 once answered: if A, B or both land on `origin/dev`, resolve row 94 under D-FLEET-46 = A only when both the Linux `test` and the Mac legs have headroom. Until then, re-measure both each fire.
2. D-FLEET-56 once answered.
3. Watch dev CI for the `internal/smt` string-axiom test. It is not a fleet item unless a mission files a ticket.
4. Follow-up candidates (not tickets): judge survivors m13, m19, m26; a `suite-env.sh` canary; an owner kill-switch check before an out-of-Authority hand-off.

**Routing evidence**: base=`110ca821198e4f049f89ed7930ecdce09d4abf15`@2026-12-17T18:51:24Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer, planner, executor: not spawned, because nothing was built. Resolver answers, for the record: designer `recipe claude:claude-opus-5-5 declared:provider-pin`, planner `agent-tool opus fail-closed:no-doc`, executor `recipe codex:gpt-6.2-sol declared:provider-pin`. Rotation pointer unchanged.
- Evaluator `sonnet` via the Agent tool, resolver `agent-tool sonnet declared:alias-pin`, `MISSION-ROLE: evaluator`, foreground, read-only: 54,585 tok, 4 tool calls, ~68 s.
- Judge independence: a different model from the controller (sonnet vs opus); there was no generator this fire.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on its resolver lane. Designer, planner and executor had no work, so they were not spawned; no role was unspawnable and no fallback was used. metered=$0.00.

## 205 — 2026-12-18 — ADMIN: row 94 re-measured on the two dev heads since iteration 204, one Go tree (Linux `test` 632.2 s and 616.6 s; macOS 753.6–804.9 s plus a real `FAIL 900.766 s` timeout on `898853dc9`); dev's required `lint` red since `6a0f1dbec` (forbidigo, `internal/eval_harness`, triage design PR #2825) recorded and not picked (independent judge sonnet ADMIN-EVIDENCE-ONLY 58%, 0 blocking) [ADMIN]

**Pick**: no buildable item. Iteration 204's **Next** was re-measured first:
1. D-FLEET-57: still OPEN. Row 94 re-measured (below).
2. D-FLEET-56: still OPEN (default B). Screened against the ruling-gated draft-PR guardrail this fire (Ruled out).
3. `internal/smt` string-axiom test: green in both new heads' `test` jobs.
4. Follow-up candidates: not tickets.

**Preflight / observe**:
- Armed (`mission-fleet.disabled` absent); gh `sunholo-voight-kampff`; billing CLEAN.
- Skill drift: none. All 14 files (SKILL.md + 13 `resources/*.md`) byte-match origin/dev in the resolved symlink copy and the pin copy.
- Directives: 0 allowlisted in 10 comments on #2759 (watermark file absent, whole-issue read). Self-notices: 0 crash, 0 transcript (control 852:10 ok).
- Open tickets: 1, `ci:pipeline-package-timeout` (row 94), third filing triage 99 at 21:05Z reporting the Mac timeout on `898853dc9`.
- Dev at `898853dc9` (19 check-runs): `CI` red on the required `lint` only; `Build and Release` red on one `Build macos-latest` leg; SonarCloud red. `lint` was green at `110ca8211` and red from `6a0f1dbec`.
- No orphaned work: no open `fleet/` PR; `fleet/i204-record` merged as #2824.

**Did**:
- Re-measured row 94 ([timing](fleet-mission-evidence/iteration205/pipeline-timing.txt)). `898853dc9` is #2824's docs-only merge onto `6a0f1dbec`, so both heads carry one Go tree.
  - Linux `test` (660 s): 632.2 s (96%) and 616.6 s (93%).
  - macOS (900 s): 804.9/798.9 s on `6a0f1dbec`; 753.6 s and **FAIL 900.766 s** on `898853dc9` (`panic: test timed out after 15m0s`, alarm hit during `TestQualifiedTypes/std_json_qualified_simple_type` at 0s, so not attributable to it). One tree, 753.6–900.8 s. Rolling 3 of the last 13 dev Mac runs failed.
- Diagnosed the `lint` red ([lint red](fleet-mission-evidence/iteration205/lint-red.md)): two forbidigo `os.Getenv("AILANG_FORCE_AB_MICRORAG")` reads at `internal/eval_harness/agent_runner_multi_helpers.go:81` and `agent_task.go:123`, introduced in `c7141d2cf` (M-EVAL-AILANG-12B-ROTATION) and pushed straight to dev. `lint` is a required context, so every PR to dev inherits it, this record PR included. Triage 99 opened design-only PR #2825 for it.
- Independent judge (sonnet, read-only, foreground) ([judge](fleet-mission-evidence/iteration205/judge.md)): 13 readings re-derived, all MATCH. ADMIN-EVIDENCE-ONLY 58%, BUILDABLE (D-FLEET-56 A) 30%, ADMIN-AMEND 8%, pick-the-red 2%, NONE 2%. 0 blocking. All four non-blocking points applied (#2825 is design-only, not a fix; "introduced in"; rolling-count window named; record the D-FLEET-56 screen).
- Row 94 gained the evidence. D-FLEET-57's text is unchanged: the same-tree Mac spread supports its recommendation B without changing A/B/C or the default.

**Ruled out**:
- Building D-FLEET-56 A as a draft PR (judge 30%). Screened by step: A's first step is in scope (a Gate 5 skill-text change), and no diff exists. Not taken, because the guardrail's own warrant is "It is not self-sourcing: the ticket is already in the queue", and no open ticket names D-FLEET-56 (its source ticket resolved at iteration 197). Building it would be self-sourced work on a policy-class row (Gate 2 fleet branch: lane hand-off and record bars park for Mark). If Mark reads the guardrail as covering any OPEN code-recommendation row, one directive turns this into the next fire's pick.
- Picking the `lint` red: "Ticket-driven only", `internal/eval_harness/**` is not on the allowlist, and D-FLEET-17 = A (B, a standing fleet authority over dev reds, was not granted).
- Amending D-FLEET-57: the reading changes neither the options nor the default (judge 8%).
- "The head commit caused the Mac timeout": `898853dc9` is docs only, and the same tree passed 3 other legs.

**Retro lane**:
- Friction 1 (third instance after 202 and 204): a dev red with no live owner. This fire it is a required check that blocks every merge, the fleet's own record included. Mark already ruled this class at D-FLEET-17 (attended fix, no standing fleet authority), so it goes to the report, not to a skill edit or a new decision.
- Friction 2: the Gate-1 drift snippet I typed first used `ls resources/` inside the loop and compared the wrong paths (an instrument error, caught because every file read empty). Re-run correctly. Controller error; the skill's own snippet is right.
- No skill edit: no wording gap had ≥2 frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 94 open, out of Authority (D-FLEET-57).
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved (nothing built).
- Goal unmoved (ADMIN).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (56 rows valid), `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (charter 519 → 518 lines with 3 stamps kept; archive 1171 → 1190, gained `ITERATION 202`, control `ITERATION 201` present), the routing-models check, and the secret scan on every staged file.

**Landing**: record PR #2827 (`fleet/i205-record`). Observed, not predicted: on head `d4af520ec` its required `lint` failed at 02:04Z on the same two forbidigo lines (job log 54,284 B, 2 `##[error]` lines plus the exit line), while `build` and `docs-gate` passed. So the PR cannot merge in-turn. No auto-merge armed (Gate 3b). Once a `lint` fix lands on dev, the next fire rebases this branch onto it (no shared files) and merges on a fresh green check set. No build PR.

**Next**:
1. Land this record once dev's `lint` is fixed (#2825's follow-up). Until then, read the record from `fleet/i205-record` (Gate 1's blocked-PR rule).
2. D-FLEET-57 once answered: resolve row 94 under D-FLEET-46 = A only when both the Linux `test` and the Mac legs have headroom. Until then, re-measure both each fire.
3. D-FLEET-56 once answered.
4. Follow-up candidates (not tickets): judge survivors m13, m19, m26; a `suite-env.sh` canary; an owner kill-switch check before an out-of-Authority hand-off.

**Routing evidence**: base=`898853dc94477a657b6712d80dd0add049f5ac16`@2026-12-18T01:53:07Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer, planner, executor: not spawned, because nothing was built. Resolver answers, for the record: designer `recipe claude:claude-opus-5-5 declared:provider-pin`, planner `agent-tool opus fail-closed:no-doc`, executor `recipe codex:gpt-6.2-sol declared:provider-pin`. Rotation pointer unchanged.
- Evaluator `sonnet` via the Agent tool, resolver `agent-tool sonnet declared:alias-pin`, `MISSION-ROLE: evaluator`, foreground, read-only: 61,140 tok, 9 tool calls, ~54 s.
- Judge independence: a different model from the controller (sonnet vs opus); there was no generator this fire.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on its resolver lane. Designer, planner and executor had no work, so they were not spawned; no role was unspawnable and no fallback was used. metered=$0.00.

## 206 — 2026-12-18 — ADMIN: dev unchanged since iteration 205 (`898853dc9`, 0 new heads, 0 new filings); recorded for the first time that open PR #2822 already carries D-FLEET-57 option A (`ci.yml` 660 → 900 s) plus an unlisted `build.yml` 900 → 1200 s bump and is red on its own pinned-literal hygiene test; D-FLEET-57 left OPEN (independent judge sonnet ADMIN-EVIDENCE-ONLY 55%, 0 blocking) [ADMIN]

**Pick**: no buildable item. Iteration 205's **Next** was re-measured first:
1. Land the 205 record: dev's required `lint` is still red at `898853dc9`, so PR #2827 stays BLOCKED. This record stacks on `fleet/i205-record` (Gate 1's blocked-PR rule).
2. D-FLEET-57: still OPEN. No new dev head, so no new row-94 dev reading.
3. D-FLEET-56: still OPEN (default B).
4. Follow-up candidates: not tickets.

**Preflight / observe**:
- Armed (`mission-fleet.disabled` absent); gh `sunholo-voight-kampff`; billing CLEAN.
- Skill drift: none. All 14 files byte-match origin/dev in both the resolved symlink copy and the pin copy.
- Directives: 0 allowlisted in 11 comments on #2759 (watermark file absent, whole-issue read). Self-notices: 0 crash, 0 transcript (control 852:10 ok).
- Open tickets: 1, `ci:pipeline-package-timeout` (row 94), `last_seen` 2026-12-17T21:05:56Z (triage 99, already recorded by 205).
- Dev at `898853dc9` (19 check-runs): not green `lint`, `Build macos-latest`, SonarCloud. Same set as 205.
- No orphaned work: the only open `fleet/` PR is #2827 (205's record); slot worktrees hold old landed branches.

**Did**:
- Found that triage 99's ticket evidence names PR #2822 and the fleet record never had (`#2822` count 0 in the 205 charter and log). Read it ([PR #2822](fleet-mission-evidence/iteration206/pr2822-row94.md)): open, shared fleet account, branch `fix/v1.1.0-wave5-bugfixes`, head `d3cb77e14` (no commit since 12-17 10:17Z). Its `ci.yml` hunk is D-FLEET-57 option A as written (660 → 900 s, comment cites D-FLEET-57); its `build.yml` hunk raises every `Build <os>` leg 900 → 1200 s, which is not among A/B/C but does address the Mac half iteration 203 flagged.
- Read its failing jobs from the job logs (raw bodies 54 KB–6.7 MB). All six test-running jobs fail `internal/cihygiene` `TestGoTestTimeoutIsDerived` ("has no step running `go test -timeout 660s ./...`"), so the PR changed the budget without its hygiene pin. `test-windows` also fails `internal/riglock`; `lint` fails on the PR's own unused func. `internal/pipeline` passed on every leg under the PR's budgets (499.8 s to 823.8 s). These are PR-head readings and stay out of row 94's dev series.
- Independent judge (sonnet, read-only, foreground) ([judge](fleet-mission-evidence/iteration206/judge.md)): 11 readings re-derived, all MATCH. ADMIN-EVIDENCE-ONLY 55%, ADMIN-AMEND 30%, NONE 7%, NEW-DECISION 6%, BUILDABLE 2%. 0 blocking. Seven non-blocking wording points, all applied.
- Row 94 gained an iteration-206 note. D-FLEET-57's row is unchanged.

**Ruled out**:
- Amending D-FLEET-57 with the PR (judge 30%). Not taken: the PR is not a ruling, and an evidence line inside the decision row reads as a step toward resolving it from related code, which the recording contract forbids. The finding goes to Mark in the report instead, as a one-line ask.
- Touching #2822 (fixing its hygiene pin, rebasing, commenting): `ci.yml`, `build.yml` and `internal/cihygiene/**` are outside Authority, and the PR is someone else's attended work.
- Picking dev's `lint` red: unchanged from 205 (no ticket, out of Authority, D-FLEET-17 = A).
- Re-reading row 94 timing off non-dev PR runs to keep the series moving: PR heads carry different trees and budgets.

**Retro lane**:
- Friction (instance 1): a lever for an OPEN decision sat in an open PR for ~20 h, named in the ticket's own evidence, and the fleet record never mentioned it. 205 read the ticket's `latest.evidence` for the Mac reading and not for the PR. One instance, so no skill edit; if it recurs the fix is a Gate-1 step: grep open PRs' changed files for each OPEN decision's lever files.
- Friction (third consecutive fire): dev's required `lint` red blocks the fleet's own record PR. Mark already ruled the class at D-FLEET-17 (attended fix). Reported, not re-asked.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 94 open, out of Authority (D-FLEET-57).
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved (nothing built).
- Goal unmoved (ADMIN).

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (56 rows valid), the STATUS rotation assertions (charter 518 → 516 lines with 3 stamps kept; archive gained `ITERATION 203`, control `ITERATION 202` present), and the secret scan on every staged file.

**Landing**: stacked on PR #2827 (`fleet/i205-record`, retitled for 205–206). Observed, not predicted: on head `e6a54584f` the required `lint` failed at 08:19Z on the same two forbidigo lines (`agent_runner_multi_helpers.go:81`, `agent_task.go:123`; job log 54,816 B), while `build` and `docs-gate` passed. So it cannot merge in-turn. No auto-merge armed. Once a `lint` fix lands on dev, the next fire rebases this branch onto it and merges on a fresh green check set.

**Next**:
1. Land the 205 + 206 records once dev's `lint` is fixed.
2. D-FLEET-57 once answered (or once #2822 or another fix lands on `origin/dev`: then resolve row 94 under D-FLEET-46 = A only when both the Linux `test` and the Mac legs have headroom). Until then, re-measure both on each new dev head.
3. D-FLEET-56 once answered.
4. Follow-up candidates (not tickets): judge survivors m13, m19, m26; a `suite-env.sh` canary; an owner kill-switch check before an out-of-Authority hand-off; an open-PR lever check for OPEN decisions.

**Routing evidence**: base=`898853dc94477a657b6712d80dd0add049f5ac16`@2026-12-18T08:08:09Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer, planner, executor: not spawned, because nothing was built. Resolver answers, for the record: designer `recipe claude:claude-opus-5-5 declared:provider-pin`, planner `agent-tool opus fail-closed:env-pin`, executor `recipe claude:claude-sonnet-5-5 declared:provider-pin` (driver hand-off: codex `gpt-6.2-sol` probe rc 75, quota observation stale). Rotation pointer unchanged.
- Evaluator `sonnet` via the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only: 59,421 tok, 4 tool calls, ~55 s. The resolver answered `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` because the handed-off executor lane is a Claude Sonnet model; no executor ran this fire, so there was no generator to collide with and the reroute (a metered lane) was not taken.
- Judge independence: a different model from the controller (sonnet vs opus); there was no generator this fire.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. Designer, planner and executor had no work, so they were not spawned; no role was unspawnable. metered=$0.00.

## 207 — 2026-12-18 — `slow:pi-run-untracked-fingerprint:per-file-hash` BUILT, not merged: PR #2829 (`a25c7fc99` + judge follow-up `a01fe7a8d`) hashes the pi runner's untracked files in one `git hash-object --stdin-paths` batch (20,000 files: 124 s → 1.3 s); dev's required `lint` red (inherited, out of Authority) blocks the merge, so the ticket stays open (independent judge pi minimax-m3 PASS 88 / round 2 PASS 95, 0 blocking) [HARNESS]

**Pick**: row 95, `slow:pi-run-untracked-fingerprint:per-file-hash` (world 558, 12-18 14:05Z, 1 slot, blocking none). It is new since 206 and the only buildable ticket; row 94 stays with Mark (D-FLEET-57). Iteration 206's **Next** was re-measured first:
1. Land the 205 + 206 records: dev's `lint` is still red at `898853dc9`, so #2827 is still BLOCKED. This record stacks on `fleet/i205-record`.
2. D-FLEET-57: still OPEN. Dev has no new head, so there is no new row-94 reading.
3. D-FLEET-56: still OPEN (default B).
4. Follow-up candidates: not tickets.

**Preflight / observe**:
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Skill drift: none. All 14 files byte-match origin/dev in both the resolved symlink copy and the pin copy.
- Directives: 0 allowlisted in 12 comments on #2759 (no watermark file, so the whole issue was read). Self-notices: 0 crash, 0 transcript (control 852:10 ok).
- Open tickets: 2, row 94 (3 slots) and row 95 (1 slot).
- Dev at `898853dc9` (24 check-runs): not green `lint`, `Build macos-latest`, SonarCloud, the same set as 205 and 206.
- Routing note: the planner and executor codex lanes had probe rc 75 (quota observation stale) and were handed to opus and `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex`.
- Reality check at HEAD: `scripts/mission_pi_run.sh:294` piped `git ls-files -o` into a loop that runs `git hash-object` once per entry. No open PR touches the file; the PR-diff scan's control (#2822 touches `ci.yml`) fired.
- Mechanical, not HD-2a: no routing, lane order, ration threshold or billing guard is touched, and no path is excluded from the fingerprint.

**Did**:
- Designer: not spawned. A one-function fix needs no design doc, and the plan carries the design (precedent 196, 198).
- Planner (opus, Agent tool, foreground; [plan](fleet-mission-evidence/iteration207/plan.md)):
  - Moved the per-entry code unchanged into `fp_hash_entry` and added `fp_classify`, which sorts entries with builtins only. Readable non-symlink regular files go to one `--stdin-paths` batch; the rest print their per-entry line on fd 5.
  - The batch result is accepted only if git exits 0, the output is non-empty and the line count matches. Otherwise every batch entry is redone one at a time, which prints the same lines.
  - Found three `--stdin-paths` misreads the ticket did not name: a leading `"` (C-unquoted, so `"q"` silently hashed file `q`), a trailing CR (stripped) and a subdirectory workdir (paths are read from the top level). The first two now take the per-entry route; the third is handled with `--show-prefix`.
  - Measured on 20,000 files: 124.1 s before, 1.23–1.29 s after, with the same fingerprint value. The new suite on the base runner is 51/4; patched it is 55/0. 14/14 mutants killed.
- Executor (`claude:claude-sonnet-5-5` via `claude-sub`, exec slot; [directive](fleet-mission-evidence/iteration207/executor-directive.txt), [report](fleet-mission-evidence/iteration207/executor-report.md)): applied the patch byte-identically (it reverse-applies on the executed tree), with no deviations. Base run fails exactly the 4 predicted count arms. 5 own mutants killed. shellcheck histograms unchanged. `check-changelog`, `check-referenced-paths`, `check-file-sizes` and `check-tmpfile-hygiene` all rc 0.
- Controller ([gates](fleet-mission-evidence/iteration207/controller-gates.md)): `make test-launchd-drivers` rc 0 with 0 real FAIL lines; the 4 `FAIL` substrings are counts and a label.
- Evaluator round 1 (pi minimax-m3, own `judge-1` slot at `a25c7fc99`; [report](fleet-mission-evidence/iteration207/judge.md)): PASS 88, 0 blocking.
  - It re-measured every `--stdin-paths` misread itself, ran a 14-shape differential battery against the old code (all equal) and killed 13/13 of its own mutants.
  - NB-1, its strongest objection: `fp_classify` guarded the relative name while the batch reads prefix + name. So a workdir below the top level whose path contains a newline split every batch line, the fallback re-read that same list, and an in-place edit went unseen (old code: seen). No current caller passes such a workdir, but it is a missed change in the direction that matters.
- Judge follow-up `a01fe7a8d` (controller): the guard tests `"$1$f"`, plus TEST 9.11. Mutation proof: the new suite on the `a25c7fc99` runner gives 55/1 (only 9.11 fails), and at HEAD 56/0.
- Evaluator round 2 (pi minimax-m3, own `judge-2` slot at `a01fe7a8d`; [report](fleet-mission-evidence/iteration207/judge2.md)): PASS 95, 0 blocking.
  - NB-1 closed, re-measured. Fingerprints for an empty and a benign prefix are byte-identical to round 1. 3/3 mutants killed, including one that guarded only `"$1"`.
  - Its full-suite run read 38/18: its sandbox denied git commit signing and hook templates, so the runner-level arms cascaded. It attributed this to the environment and showed the function-level arms pass. The controller's clean-env 56/0 at the same content stands in for it.

**Ruled out**:
- Excluding `.judge/` (or any path) from the fingerprint, a ticket suggestion: it changes what counts as work.
- mtimes or porcelain-only fingerprints, also a ticket suggestion: they are blind to in-place same-size edits.
- Trusting the batch on rc alone: a partial answer before git's `fatal:` is real output (judge-measured).
- Merging over the inherited `lint` red, or arming auto-merge: Gate 3b rule (a), and dev's `lint` is outside Authority (D-FLEET-17 = A).

**Retro lane**:
- Friction (instance 1, fixed in-turn): the controller's first Gate-3b poller read a pending check's empty-string `conclusion` as complete and wrote `ALL COMPLETE` while `test` was still running. Caught by reading the log rather than the notification; the second poller maps `""` to PENDING. One instance, so no skill edit. The Gate-3b snippet polls `gh run list`, not `statusCheckRollup`, so the skill's own recipe does not carry this bug.
- Friction (instance 1): the pi judge sandbox cannot run `scripts/test_mission_pi_run.sh` end to end, because git commit signing and hook templates are denied, while the round-1 judge on the same lane could. The difference is unexplained, so this is only noted.
- The ticket's mechanism also hit this fire's own judge lane: the runner that wraps the judge is the pinned, unfixed copy. Both judges were told to keep scratch to one small directory and delete it, and both did (round 1 finished 1,611 s, round 2 684 s).
- Friction (fourth consecutive fire): dev's required `lint` red now blocks a built fix, not just record PRs. D-FLEET-17 = A already routes it to an attended fix. Reported, not re-asked.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 95 filed 12-18 14:05Z and built by 15:19Z (~1.2 h, final commit `a01fe7a8d`), but resolution waits on the merge, which waits on dev's `lint`. Row 94 open (D-FLEET-57).
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5 preserved: not merged, and the done-gate runs after merge.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64, /bin/bash 3.2.57. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the stamp regex, the STATUS rotation assertions (charter 517 → 526 with 3 stamps kept; archive gained `ITERATION 204`, control `ITERATION 203` present; queue rows 90 and 95 present), the routing-models check on this entry, and the secret scan on every staged file.

**Landing**: build PR [#2829](https://github.com/sunholo-data/ailang/pull/2829), head `a01fe7a8d`, BLOCKED. Required checks on that head: `test`, `checks`, `build`, `docs-gate`, `race-core` SUCCESS and `lint` FAILURE on the two inherited forbidigo lines ([ci](fleet-mission-evidence/iteration207/ci-pr2829.txt)). No auto-merge armed. This record is stacked on PR #2827 (`fleet/i205-record`, now 205–207).

**Next**:
1. Once dev's `lint` is green: rebase #2829 (a `git diff --stat` of the base against origin/dev on the three files must be empty) and merge it on a fresh green check set. Then run the done-gate dry runs (healthy + degraded, idle armed sibling profile pinned to the merge) and `ailang mission ticket resolve slow:pi-run-untracked-fingerprint:per-file-hash --sha <merge>`, which replies to world.
2. Land the 205–207 records on the same condition.
3. D-FLEET-57 once answered (or a fix lands on origin/dev), re-measuring row 94 on each new dev head.
4. D-FLEET-56 once answered.

**Routing evidence**: base=`898853dc94477a657b6712d80dd0add049f5ac16`@2026-12-18T14:22:34Z (Gate 1; exec-slot base re-read, no drift); record gate4 base=`898853dc94477a657b6712d80dd0add049f5ac16`@2026-12-18T15:32:01Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc was warranted. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:env-pin`; derive-planner-lane `opus fail-closed:env-pin`. Agent tool `model=opus`, `MISSION-ROLE: planner`, foreground, read-only apart from /tmp prototypes: 1 spawn, 123,104 tok, 40 tool calls, 1,054 s.
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. Probe rc 0 `ok`. 1 run through `mission_scoped_run.sh claude-role -- claude-sub`: 343 s API time, 21 turns, 1,277,658 tok (1,208,630 cache-read), list-equivalent $0.46 (subscription, not metered).
- Evaluator: resolver `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` (the executor is in the sonnet family; openrouter in ration). Probe rc 0, `stopReason` stop. Two runs through `mission_pi_run.sh`, each in its own judge slot:
  - Round 1: verdict `ok` rc 0, 1,611 s, 192 tool executions, 0 provider errors, 18,314,640 tok (17,842,496 cache-read), $1.28 metered.
  - Round 2 (on the controller's follow-up): verdict `ok` rc 0, 684 s, 101 tool executions, 0 provider errors, 6,855,029 tok, $0.51 metered.
- Judge independence: a different vendor (MiniMax) from the planner, executor and controller (Anthropic). The judge was not given the controller's verdict; round 2 received round 1's report as context only.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner on the Agent tool, executor and evaluator on their provider recipes, as the resolver directs. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.3-astra` unusable (probe rc=`75` — quota observation STALE) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — quota observation STALE) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $1.79 of the $5 fire budget (OpenRouter, both judge rounds); Anthropic subscription otherwise.

## 208 — 2026-12-18 — `slow:pi-run-untracked-fingerprint:per-file-hash` LANDED and resolved: PR #2829 rebased for a fresh check set, 6/6 required green, auto-merged as `6c999c282`, done-gate dry runs rc 0; `ci:pipeline-package-timeout` resolved as bookkeeping under D-FLEET-46 = A after #2822 (`566298a73`) raised the budgets; 0 open tickets (independent judge opus PASS 86, 0 blocking) [HARNESS]

**Pick**: row 95 (Next 1), the only buildable ticket. Bookkeeping second: row 94 under D-FLEET-46 = A, because a fix it did not build landed on origin/dev. Iteration 207's **Next** was re-measured:
1. Dev's `lint` was green at `d3cf6637d` (forbidigo fixed upstream), so #2829 could land.
2. The 205–207 records were already on origin/dev (the log's last entry there was 207).
3. D-FLEET-57: still OPEN. #2822 merged 19:37Z, carrying A plus a `build.yml` 1200 s bump.
4. D-FLEET-56: still OPEN (default B).

**Preflight / observe**:
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Skill drift: none. All 14 files byte-match origin/dev in both the resolved symlink copy and the pin.
- Directives: 0 allowlisted in 13 comments on #2759 (no watermark file, so the whole issue was read). Self-notices: 0 crash, 0 transcript (control 852:10 ok).
- Open tickets: 2, row 94 (3 slots) and row 95 (1 slot).
- Dev at `d3cf6637d` (22 check-runs): not green `test-windows`, `Build windows-latest` and SonarCloud, none of them required. `launchd drivers` and the macOS legs were queued behind a macOS runner backlog (the oldest from 19:37Z).
- Routing note: the planner and executor codex lanes had probe rc 75 (quota observation stale). `MISSION_OVER_RATION` = `codex openrouter`.
- PR #2829 had been changed outside any fleet fire:
  - A GitHub update-branch merge `42d2cbe37` landed at 19:14Z, and the shared account armed auto-squash at 19:29:18Z. Iteration 207 armed none.
  - The `test` job on `42d2cbe37` failed three times: `internal/pipeline` at 660.083 s (the old budget, base `99f02c011`), `internal/smt` `TestStringAxioms_AlgebraicAndPointwiseVerify` (Z3 timeout), and `tools/downstream` `TestIsolationEnvAndWriteAudit` ("child env lacks HOME").
  - No Go file references `mission_pi_run`, while the positive control (21 script hits) fired. So none of the three could come from the PR.

**Did**:
- Designer, planner and executor were not spawned: nothing new was built. The landing was Gate 3b rule (b), a rebase and force-push for a fresh check set.
- Rebase: sparse worktree, `git rebase --onto origin/dev 99f02c011` onto `d93246eac`. The new head `05561a244` has an empty diff against `42d2cbe37` and against the judged `a01fe7a8d` on all 3 PR files.
  - `scripts/test_mission_pi_run.sh`: 56/0.
  - Force-pushed with a lease on `42d2cbe37` at 21:43:40Z.
- `make test-launchd-drivers` at `05561a244` (full worktree): rc 0, `all 67 suites passed`, 0 FAIL lines.
- Gate 3b poll, pinned to `05561a244` with completeness asserted (6 of 6 required, per branch protection): GREEN at 22:06Z. The armed auto-merge squash-merged it at 22:05:43Z as `6c999c282`, which equals the PR files byte-for-byte.
- Done-gate dry runs, under the idle armed triage profile (kill switch absent, no pidfile; stapledon, world and fleet were all mid-fire), checkout and `AILANG_DRIVER_PINNED` both at `6c999c282`, under `env -i` ([dry-runs](fleet-mission-evidence/iteration208/dry-runs.txt)):
  - Both arms rc 0 `DRY RUN ok`, and no triage pidfile afterwards.
  - The unperturbed arm read `lanes=DEGRADED(5)` from real lane state: codex rc 75, and the kimi pi probes failed rc 2 / 75 / 124.
  - The `codex:bogus` arm was refused at quota admission and handed to `claude:claude-sonnet-5-5`, so it is not a distinct degradation path.
- Row 94 re-check at HEAD ([re-check](fleet-mission-evidence/iteration208/row94-recheck.md)): `internal/pipeline` Linux 371–618 s over 7 post-fix dev heads (41–69% of 900 s), macOS 609 s and 639 s (51–53% of 1200 s).
- Evaluator (opus, Agent tool, foreground, read-only; [report](fleet-mission-evidence/iteration208/judge.md)): PASS 86, 0 blocking.
  - Row 95: RESOLVE 92%. It re-ran the suite in a scratch copy of `6c999c282` (56/0) and swapped in the pre-fix runner (4 arms fail; the end-to-end arm spawned 402 hash processes, where at most 6 are allowed).
  - Row 94: RESOLVE 78%, D-FLEET-57 stays OPEN. Its must-fix was that my macOS "unmeasured" was stale (two readings existed by then). I corrected the evidence before resolving.
  - Its strongest objection: row 94 closes on a budget increase whose cause is unmeasured, and a 1.49x same-tree spread projects about 921 s. Accepted only with that caveat in the resolution and D-FLEET-57 left open.
- Resolved: `slow:pi-run-untracked-fingerprint:per-file-hash --sha 6c999c282` (1 occurrence, replied to world) and `ci:pipeline-package-timeout --sha 566298a73` (3 occurrences, replied to triage). `ticket open --count` = 0.
- D-FLEET-57: evidence update appended, still OPEN, and now a one-word ask ("A done" / "B").

**Ruled out**:
- Waiting on the armed auto-merge without a rebase: its `test` red was pinned to `42d2cbe37` (Gate 3b auto-merge rule).
- Re-running the failed job on `42d2cbe37`: that keeps the pre-#2822 660 s budget on a merge base the rebase supersedes.
- Resolving D-FLEET-57 because #2822 did A: the loop may not resolve a ledger row itself, and B is undone.

**Retro lane**:
- Friction (instance 1): auto-merge was armed on a fleet PR outside any fleet fire, so my force-push decided the merge. The done-gate dry runs ran about 4 minutes after the fix reached every loop (judge NB-3). Noted only.
- Friction (instance 1): the degraded dry run cannot degrade a codex lane while codex quota admission is already blocked. A drought-sim on a non-codex role would exercise a distinct path (judge NB-2). Noted.
- Friction (instance 1, fixed in-turn): a sparse worktree without `tools/launchd/` and `tools/pi-extensions/` failed the pi-run suite, at 20/36 then rc 15 `sandbox_unavailable`. That was an instrument failure, not a verdict.
- No skill edit: no gap has two recorded frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 95 filed 12-18 14:05Z and resolved 22:25Z (8.3 h). Row 94 (policy-parked, D-FLEET-57) took 62.5 h. 0 open tickets.
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5: row 95 passed the done-gate; row 94 shipped no fleet code.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64, /bin/bash 3.2.57. Before the record commit: `mission_decisions.sh --check` (56 rows), `go test ./internal/mission/ -run Canonical`, the stamp regex, and the STATUS rotation assertions (charter 3 stamps kept; the archive gained `ITERATION 205`, control `ITERATION 204` present; queue rows 90, 94 and 95 present). Also the routing-models check on this entry and the secret scan on every staged file.

**Landing**: build PR [#2829](https://github.com/sunholo-data/ailang/pull/2829) → `6c999c282` ([ci](fleet-mission-evidence/iteration208/ci-pr2829.md)). This record goes on `fleet/i208-record`.

**Next**:
1. No open tickets. The next fire's idle exit applies unless a ticket, directive or ruling arrives.
2. D-FLEET-57 once answered ("A done" or "B").
3. D-FLEET-56 once answered.
4. If `ci:pipeline-package-timeout` is refiled, re-measure against the new budgets before anything else.

**Routing evidence**: base=`d3cf6637d70f9e2fba7f15724dc8d92cc8795fe4`@2026-12-18T21:39:57Z (Gate 1); record gate4 base=`e1362edd3c37876d56bf94fad607187e87335b9f`@2026-12-18T22:25:23Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design was needed (a landing). Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:env-pin`. **Not spawned**: there was nothing to plan, because the change was built and judged in iteration 207.
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. **Not spawned**: the controller did the rebase and push (Gate 3b rule (b)); no code was authored.
- Evaluator: resolver `reroute opus generator-equals-judge`. The executor of record (207) is sonnet-family, and `pi:openrouter/minimax/minimax-m3` is skipped while openrouter is over ration. Agent tool `model=opus`, `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 113,958 tok, 51 tool calls, 838 s.
- Judge independence: a separate session that was not given the controller's verdict. Same model family as the controller (opus), which is what the resolver allowed; the code itself was judged by MiniMax in 207.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator was spawned as the resolver directed. The designer, planner and executor had no work, and none was unspawnable.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.3-astra` unusable (probe rc=`75` — quota observation STALE) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — quota observation STALE) → handed to `claude:claude-sonnet-5-5`
- Cost: metered $0 (no OpenRouter or pi run); Anthropic subscription only (controller and opus judge).

## 209 — 2026-12-19 — `resolver:evaluator-collision-assumes-executor-generator` LANDED and resolved: #2845 → `4327f064d` adds `resolve-role-spawn.sh evaluator --generator <designer|planner|executor>` (default executor), so a plan judge is checked against the planner; R48–R62, done-gate dry runs rc 0 (independent judge sonnet PASS 88 / round 2 PASS 92, 0 blocking) [HARNESS]

**Pick**: row 96, the only open ticket at Gate 1 (world 569, filed 16:19Z). Iteration 208's **Next** was re-measured: (1) the idle exit did not apply, because this ticket arrived; (2) D-FLEET-57 still OPEN; (3) D-FLEET-56 still OPEN (default B); (4) `ci:pipeline-package-timeout` not refiled. Classified mechanical, not policy (HD-2a): it enforces the existing generator ≠ judge rule and moves no chain, lane or ration (precedent row 89).

**Preflight / observe**:
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Skill drift: none. 14/14 files byte-match origin/dev in the resolved symlink copy and the pin.
- Directives: 0 allowlisted in 14 comments on #2759 (no watermark file, so the whole issue was read). Self-notices: 0 crash, 0 transcript (control 852:10 ok).
- Dev at `ff093335f` (19 check-runs): CI and Build-and-Release in progress at Gate 1. No open fleet PR.
- Repro at `ff093335f`: world 569's env → `reroute opus generator-equals-judge`. Control `MISSION_EXECUTOR_RESOLVED=opus` → `agent-tool sonnet declared:alias-pin`.
- Codex probes rc 0 for `gpt-6.3-astra` and `gpt-6.2-sol`; routing note empty.

**Did**:
- Planner, codex `gpt-6.3-astra` in the plan slot ([plan](fleet-mission-evidence/iteration209/plan.md)). Chose a per-call flag over an env var, one author per judgment, three new fail-closed tokens, and left the hook untouched (with a measured six-row hook table). It specified 12 arms and 9 mutants, all prototyped (169/0).
- Controller amendments before execution:
  - A: a single legacy non-option argument stays ignored. `gate-3-route.md` told controllers to run `resolve-role-spawn.sh <role> [<design-doc>]` for every role, so a strict check would turn a harmless doc argument into a `refuse`, which means a fire with no judge.
  - B: the skill text must never say "skip that judge".
- Executor, codex `gpt-6.2-sol` in the exec slot ([report](fleet-mission-evidence/iteration209/executor-report.md)): 170/0 and a 10-mutant kill matrix. The codex sandbox refused the `.agents` mirror write, so the controller ran `sync-agents-skills.sh` outside it.
- Controller re-ran every gate outside the sandbox ([gates](fleet-mission-evidence/iteration209/controller-gates.md)): routing 170/0, sync 7/0, hook 30/0, `make test-launchd-drivers` 67/67 rc 0. Then commit `c98c59e5b`.
- Judge round 1 (sonnet, judge slot; [report](fleet-mission-evidence/iteration209/judge.md)): PASS 88, RESOLVE 90%, 0 blocking. It ran a 17,280-case base-vs-head differential (no change without the flag) and 15 own mutants (12 killed, 3 equivalent or unpinned).
- Controller follow-up `69f3be00e`:
  - F1: arms R61 and R62, each killed only by its own mutant (171/1, 171/1).
  - F4: the hook keys on the evaluator pin, not the requested model, so with pin = executor it denies opus, haiku and sonnet alike (measured). The guidance now names the first provider-pinned fallback.
- Judge round 2 (sonnet, fresh judge slot; [report](fleet-mission-evidence/iteration209/judge2.md)): PASS 92, RESOLVE 92%. F1 and F4 CLOSED; F2 and F5 not defects; F3 open, non-blocking.
- PR #2845: 6/6 required green on `69f3be00e` ([ci](fleet-mission-evidence/iteration209/ci-pr2845.txt)). Squash-merged by the fleet as `4327f064d`, with an empty diff against the judged head on the 5 files.
- Dev at `4327f064d` ([ci](fleet-mission-evidence/iteration209/ci-dev-4327f06.txt)): 5/5 applicable required green. `docs-gate` is N/A (a path-filtered docs job, also absent on `6c999c282`).
- Done-gate dry runs ([dry-runs](fleet-mission-evidence/iteration209/dry-runs.txt)), idle armed triage profile, probe slot and `AILANG_DRIVER_PINNED` both at `4327f064d`:
  - Both rc 0 `DRY RUN ok`, and no triage pidfile afterwards.
  - Healthy: `lanes=ok`.
  - Degraded `codex:bogus`: a real probe failure (rc 1) handed to `claude:claude-sonnet-5-5`. This is a distinct path from 208's quota refusal.
- Resolved with `--sha 4327f064d` (1 occurrence, replied to world).

**Ruled out**:
- The judge's F5 (`test_spawn_pin_hook.sh` fb2 failing): an instrument artifact. It is 29/1 only with the parent's `MISSION_*` env and 30/0 under `env -i`, in both slots.
- Attributing dev `test-windows` (`TestFormatAilHookSinkRoundTrip`, exit `0x80000004`; not required) to this merge. The diff has 0 Go files and `internal/eval_harness` has 0 references to any changed file (control fired). The same check failed on `48a6c2931` and `6c999c282`. The failed job was re-run and passed (`completed success`), so it was a flake.
- A hook change for `--generator`: a PreToolUse hook sees only the spawn payload. Relaxing step 10 without author information would drop the executor self-judgment guard (planner §4, judge F3).

**Retro lane**:
- Friction (instance 5; earlier at iterations 35, 36, 38 and 43 in the log archive): an executor directive's gate list included `sync-agents-skills.sh`, which the codex `workspace-write` sandbox cannot perform (`.agents` write denied, escalation rejected). **Skill fix** (Gate 5, the one edit this iteration): `gate-3-route.md`'s codex recipe now names the mirror sync and its test as controller steps, [#2848](https://github.com/sunholo-data/ailang/pull/2848).
- Friction (instance 1): the planner's skill-text replacement read "record a routing failure and skip that judge", which contradicts "never land without a judge". It was caught at controller review (amendment B). Noted.
- Friction (instance 1): the record PR's first `test` run failed `TestTerminalCLIPTYLifecycle/eval/sigint` (`internal/runner`) on a docs-only diff, while the same base `4327f064d` was green. Re-run via a fresh head. Noted.
- Friction (instance 1, fixed in-turn): a zsh `$E` word-splitting failure on a gate run (rc 127). This is the class the Gate 3b note already covers; I re-ran from a `/bin/bash` file.
- No other skill edit: no other gap has two recorded frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 96 filed 16:19Z and resolved 18:05Z (1.8 h).
- Clause 3 MET: row 97 (`soft-deny:agy-executor-read_file`, stapledon 193) arrived mid-fire, in `mission-fleet`.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5: row 96 passed the done-gate.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64, /bin/bash 3.2.57. Before the record commit: `mission_decisions.sh --check` (56 rows), `go test ./internal/mission/ -run Canonical`, the stamp regex, and the STATUS rotation assertions (charter 532 → 540 = +23 stamp +3 rows −18 moved; archive gained `ITERATION 206`, control `ITERATION 205` present; queue rows 94–97 present). Also the secret scan on every staged file.

**Landing**: build PR [#2845](https://github.com/sunholo-data/ailang/pull/2845) → `4327f064d`. This record goes on `fleet/i209-record`.

**Next**:
1. Row 97 `soft-deny:agy-executor-read_file` (stapledon). Check first whether the fix is inside Authority: `internal/executor/**` is not on the allowlist.
2. D-FLEET-57 once answered ("A done" or "B").
3. D-FLEET-56 once answered.
4. Known residual (not a ticket, so not admissible): the spawn-pin hook cannot see `--generator`.

**Routing evidence**: base=`ff093335fd29280b1187c76e95b0e3652022ded7`@2026-12-19T16:49:55Z (Gate 1; exec-slot base re-read, no drift); record gate4 base=`4327f064d410020f834bbb71e3902b4429b70ef9`@2026-12-19T18:05:07Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc was warranted for a one-function resolver fix; the plan carries the design (precedent 196, 207). Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`, while the role pin is `codex:gpt-6.3-astra`. Per role-spawn-routing §2(a) it was routed to the pin under the codex recipe: probe rc 0, 1 run in the plan slot (rc 0, 85,844 tok).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. Probe rc 0; 1 run in the exec slot (rc 0, 82,013 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. The executor is codex, so there was no collision. Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, own judge slots, 2 spawns:
  - Round 1: 78,884 tok, 15 tool calls, 900 s.
  - Round 2: 57,056 tok, 9 tool calls, 45 s.
- Judge independence: cross-vendor. The judge is Anthropic sonnet; the plan came from OpenAI astra and the code from OpenAI sol. The judge was not given the controller's verdict, and round 2 got round 1's report as context only.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner and executor ran on their codex recipes and the evaluator on the Agent tool, as the resolver and the pin rule direct. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0. Codex (ChatGPT) and Anthropic subscriptions only.

## 210 — 2026-12-20 — `soft-deny:agy-executor-read_file` + `soft-deny:agy-executor-write_file` LANDED and resolved: #2850 → `546751490` adds `tools/launchd/lib/agy-directive.sh` (`lint` / `preamble`) and wires it into the Gate-3 agy recipe, so a directive can no longer send agy outside its workspace, route `$TMPDIR` and Go caches unnoticed; D01–D23, done-gate dry runs rc 0 (independent judge sonnet PASS 86 / round 2 PASS 88, 0 blocking) [HARNESS]

**Pick**: rows 97 and 98, the only open tickets at Gate 1 (stapledon 193 and 194, same lane, same cause), taken as one item. Iteration 209's **Next** was re-measured: (1) row 97 open, plus row 98 filed 21:26Z; (2) D-FLEET-57 still OPEN; (3) D-FLEET-56 still OPEN (default B); (4) the hook residual is not a ticket. Classified mechanical, not policy (HD-2a): it validates directives after lane selection and moves no chain, lane, ration or billing guard.

**Preflight / observe**:
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Skill drift: `resources/gate-3-route.md` differs between the resolved symlink target (main checkout `~/dev/sunholo-data/ailang`, 86 behind) and origin/dev. The pin copy equals origin, so this fire followed origin (rule (c)); the other 13 files match.
- Directives: 0 allowlisted in 15 comments on #2759 (no watermark file, whole issue read). Self-notices: 0 crash, 0 transcript (control 852:10 ok).
- Dev at `80447e000` (19 check-runs, none red; CI and Build-and-Release success). No open fleet PR.
- Codex probes rc 0 for `gpt-6.3-astra` and `gpt-6.2-sol`; google bucket 40% of a 71.7% pace line; routing note empty.

**Did**:
- Diagnosis from agy's own transcripts ([gates](fleet-mission-evidence/iteration210/controller-gates.md)): 193 refused `read_file` on the MAIN clone's `runtime/cache/registry/.../history.ail` (workspace `-iter193`); 194 refused `write_file` on `/private/tmp/i194-ll21/A/checkpoint.md`, which its directive had allowed.
- Five probes on the live lane ([verbatim](fleet-mission-evidence/iteration210/agy-boundary-probes.md), $0.26 subscription): a shell read of `~/.ailang/cache/registry` and a shell `ls` of the stapledon `runtime/bin` both fail `Operation not permitted`; file write and read in `$TMPDIR` both work; a file read of the registry cache is soft-denied (control). So the shell is no workaround.
- Planner, codex `gpt-6.3-astra` in the plan slot ([plan](fleet-mission-evidence/iteration210/plan.md)): lint + preamble, an exit-code contract (0/3/2), `--allow-exec` for exact execute-only spellings, recipe text, 19 arms, 20 mutants. Its "7 base failures" were sandbox artifacts: outside the sandbox the base was 67/67.
- Executor, codex `gpt-6.2-sol` in the exec slot ([report](fleet-mission-evidence/iteration210/executor-report.md)): test-first witnesses (0/19 → 19/19; lane arm 6 red before the recipe edit), 20/20 mutants killed. The sandbox refused the `.agents` write, so the controller synced the mirror.
- Controller gates outside the sandbox: suites 19/0 and 7/7, sync 7/0, `make test-launchd-drivers` 67/68. The one failure, `test_mission_kill_tree.sh`, is a deadline arm: 3/3 alone. Lint replay on both real directives: rc 3 with the exact offending paths. Commit `c1ce6e963`, PR #2850.
- Judge round 1 (sonnet, judge slot; [report](fleet-mission-evidence/iteration210/judge.md)): PASS 86, RESOLVE 60%, 0 blocking. Of 18 mutants of its own, M9 and M12 survived. F1 (`../` escapes) and F5 (`go env` download noise) also raised.
- Follow-up, codex `gpt-6.2-sol` ([report](fleet-mission-evidence/iteration210/executor-report-2.md)): D20 (M12), D21 (M9), D22/D23 (`../` resolved from the workspace) and `GOTOOLCHAIN=local`. Each new arm was mutation-proven. Commit `46f91e973`; suites 23/0.
- Judge round 2 (sonnet, fresh judge slot; [report](fleet-mission-evidence/iteration210/judge2.md)): PASS 88, RESOLVE 78%. F1, F3 and F5 CLOSED; F2, F4 and F6 open-acceptable; new N-A–N-D non-blocking.
- PR #2850: 6/6 required green on `46f91e973` ([ci](fleet-mission-evidence/iteration210/ci-pr2850.txt)); CI `launchd drivers (bash 3.2)` green. Squash-merged as `546751490`, with an empty diff against the judged head.
- Done-gate dry runs ([dry-runs](fleet-mission-evidence/iteration210/dry-runs.txt)): both rc 0 `DRY RUN ok`, under `MISSION_PROFILE=fleet` with a synthetic HOME, pinned to `546751490`. Degraded `codex:bogus` → `claude:claude-sonnet-5-5`.
- Resolved both tickets with `--sha 546751490` (1 occurrence each, reply to stapledon).
- Dev at `546751490` ([ci](fleet-mission-evidence/iteration210/ci-dev-5467514.txt)): 6/6 green (test, lint, build, checks, race-core, launchd drivers bash 3.2).

**Ruled out**:
- "Use the shell for outside reads", the controller's first draft of the preamble: probes A and E refute it, so the preamble says the shell is sandboxed too.
- The planner's "7 inherited base failures": all were sandbox artifacts; outside the sandbox the base was `run-suites: all 67 suites passed`.
- Attributing `test_mission_kill_tree.sh` (both full runs) and `test_motoko_connection_probe.sh` (second run) to this change. No changed file touches either. kill_tree passed 5/5 alone, and the motoko probe reports itself "host too slow … instrument failure, not a verdict" under load. CI's launchd job ran all 68 suites green.
- Triage and symbiosis as dry-run profiles this fire: triage idle-exited at its digest check before the dry-run point, and symbiosis has no profile (it fell to V1's kill switch). The charter's synthetic-HOME fleet form was used instead.

**Retro lane**:
- Friction (instance 1): the agy recipe's soft-deny diagnosis ("refused a shell command its allowlist lacks") was wrong, and stale since the D3 posture change. It is fixed in this landing, not as a separate skill edit.
- Friction (instance 2; instance 1 was iteration 209's codex `.agents` refusal): a codex role's in-sandbox `make test-launchd-drivers` reports socket/ps-dependent suites as failures. The planner turned that into "7 base failures" and wrote an expectation from it. The directive already says in-sandbox gate verdicts are not evidence; the cost was a wrong number in the plan, caught by the controller's out-of-sandbox base run. Noted; no skill gap (the rule exists).
- Friction (instance 1): no idle armed sibling had a usable dry-run path (triage idle-exit, symbiosis unprofiled), so the synthetic-HOME fallback ran. It is documented in the charter. Noted.
- Friction (instance 1): `mission_routing_models_check.sh --entry 210` flagged the word "ChatGPT" in the cost line as an unlisted OpenAI model. It is a substring false positive, and entry 209 trips it identically. I reworded the line; noted, no fix this fire.
- No skill edit this iteration: no other gap has two recorded frictions.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: row 97 filed 12-19 17:51Z and resolved 12-20 03:18Z (9.5 h); row 98 filed 21:26Z (5.9 h).
- Clause 3 MET.
- Clause 4 unchanged (D-FLEET-56).
- Clause 5: both passed the done-gate.
- Goal unmoved (harness work by charter).

**Validation**: darwin/arm64, /bin/bash 3.2.57. Before the record commit: `mission_decisions.sh --check` (56 rows), `go test ./internal/mission/ -run Canonical`, the stamp regex, and the STATUS rotation assertions (charter 540 → 537 = +22 stamp +1 row −26 moved; archive gained `ITERATION 207`, control `ITERATION 206` present; queue rows 95–98 present). Also the secret scan on every staged file.

**Landing**: build PR [#2850](https://github.com/sunholo-data/ailang/pull/2850) → `546751490`. This record goes on `fleet/i210-record`.

**Next**:
1. 0 open tickets. With no new filing, the next fire exits idle.
2. D-FLEET-57 once answered ("A done" or "B").
3. D-FLEET-56 once answered.
4. Known residuals (not tickets, so not admissible): the agy lint is a recipe step, not a driver gate, and the executor-side read grant is outside Authority. The spawn-pin hook cannot see `--generator` (from 209).

**Routing evidence**: base=`80447e0003ab98f0b0ca08c92b6c7e94e7245746`@2026-12-20T01:59:11Z (Gate 1; exec-slot base re-read, no drift); record gate4 base=`546751490f8bd2b6b3047cfd9fae2ba427dd4c88`@2026-12-20T03:20:28Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc was warranted for a recipe + helper fix, and the plan carries the design (precedent 196, 207, 209). Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`, while the role pin is `codex:gpt-6.3-astra`. Per role-spawn-routing §2(a) it was routed to the pin under the codex recipe: probe rc 0, 1 run in the plan slot (rc 0, 143,031 tok).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`. Probe rc 0; 2 runs in the exec slot (rc 0, 100,081 tok; follow-up rc 0, 46,934 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. The executor is codex, so there was no collision. Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, own judge slots, 2 spawns:
  - Round 1: 71,326 tok, 10 tool calls, 146 s.
  - Round 2: 54,524 tok, 5 tool calls, 93 s.
- Measurement probes: `agy:gemini-4-neon-high`, 5 runs, $0.26 list-price-equivalent (google subscription bucket). These are not a role.
- Judge independence: cross-vendor. The judge is Anthropic sonnet; the plan came from OpenAI astra and the code from OpenAI sol. The judge was not given the controller's verdict, and round 2 got round 1's report as context only.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner and executor ran on their codex recipes and the evaluator on the Agent tool, as the resolver and the pin rule direct. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0. Codex (OpenAI subscription), Anthropic and Google subscriptions only.

## 212 — 2026-12-21 — Recovered iteration 211 and landed row 99 in #2857 [HARNESS]

**Pick** — Stapledon 198 filed `stall:gate-3:agy-executor-no-output-watchdog` at 18:55 UTC. It was the older of two one-slot tickets. The [previous fire](https://github.com/sunholo-data/ailang/issues/2759#issuecomment-7895978858) stopped at Gate 3b on 2026-12-20 at 22:39:40Z, rc 1. Its exec slot matched open PR #2857. Gate 2 calls for verification and landing of that work. There is no separate 211 record.

**Preflight / observe**

- Armed, billing clean, GitHub identity sunholo-voight-kampff. Read the current and previous thread (18 and 25 comments). No allowlisted replies or watermarks. Read the fleet notices, including the crash notice. No transcript established the crash cause.
- The shared clone was dirty, four ahead and 118 behind. Left that work, the unrelated sprint and triage PR #2858 alone. The driver pin matched all 14 resources. The shared skill matched 13. Used Gate 3 routing from the pin.
- Both tickets reached the queue. Sent the claim to controlplane and two reports to V1 on the core watchdog option and intermittent test failures. Verified delivery of `inbox_1797828280021_0044d79d` and `inbox_1797829225485_4820dcbf`.

**Did**

- Recovered the [plan](fleet-mission-evidence/iteration212/plan.md), [executor report](fleet-mission-evidence/iteration212/executor-report.md) and [Sonnet review](fleet-mission-evidence/iteration212/judge.md). Requested a fresh [independent review](fleet-mission-evidence/iteration212/review.md) of the same head. Neither the controller nor the evaluator changed the implementation.
- The preamble and both copies of Gate 3 tell agy to keep each shell call including chains under seven minutes. The controller runs longer checks. Three new cases protect the instruction and its relationship to the ten-minute watchdog. The fifth file is the changelog fragment.
- Resolved row 99 at 05:24 UTC with the full merge SHA. Verified the reply to Stapledon (`inbox_1797830650442_405dee85`) including the handoff for `make play-quick`. Only the Sonar ticket remains.

**Ruled out**

- Child heartbeats do not reach the agy stdout watchdog. The guidance reduces risk but cannot predict runtime or guarantee progress. Controllers still need to identify long checks. Changing the Go watchdog belongs with V1.
- The nonrequired Build failures moved between unrelated Go tests on unchanged trees. The Dependabot startup failure produced no jobs across five runs. The two merge CI failures passed in Build on the same SHA and on CI retry. [Job evidence](fleet-mission-evidence/iteration212/verification.md) includes skipped steps and timings. Green Sonar here cannot explain the earlier coverage readings.

**Retro lane**

The evaluator sandbox blocked mktemp. Rechecked the lane outside that sandbox. Refreshed stale indexes from the record slot. No new workflow change. The last three recorded landings (209, 210 and 212) advanced ticket turnaround and the done gate. No new operator decision.

**Progress** — goal unmoved · 2 tickets → 1. Row 99 closed in 10 h 28 min. Product share and median unmeasured.

Clause 1 lacks a 14-day cross-mission measure. Row 99 meets clause 2's 48-hour target. Clauses 3 and 5 met for intake and this landing. Clause 4 unchanged pending D-FLEET-56.

**Validation** — [Full verification](fleet-mission-evidence/iteration212/verification.md). The combined tree matched the squash. On Darwin arm64, Bash 3.2, all 68 driver suites passed. Directive cases went from 23 to 26, mirror checks passed 7/7 and the old pair failed four cases under the new tests. The evaluator caught 11 mutations. Both driver dry runs passed on the squash with temporary lane overrides after the default pair both showed ration refusal. No reload. Six required checks passed before merge and 19 checks passed on the merge after retry.

**Landing** — [PR #2857](https://github.com/sunholo-data/ailang/pull/2857) at `452588225` → [d59fb4db2](https://github.com/sunholo-data/ailang/commit/d59fb4db2fcfeb245f905586af96839ebec5fb01). Record branch `fleet/i212-record`.

**Next** — Row 100, triage 105, `ci:sonar-new-code-coverage-dev`. Separate report ingestion from missing tests on the affected commits. D-FLEET-56 and D-FLEET-57 stay parked.

**Routing evidence** — Gate 1 base=6b4639ef1b1348d57c7146b44d46c85cf777cc59@2026-12-21T04:42:03Z · Gate 3b base=d59fb4db2fcfeb245f905586af96839ebec5fb01@2026-12-21T04:51:55Z · Gate 4 base=d59fb4db2fcfeb245f905586af96839ebec5fb01@2026-12-21T05:24:22Z

- Controller `codex:gpt-6.3-astra` (tok: not reported) on subscription.
- Designer resolved to `recipe codex:gpt-6.2-sol declared:provider-pin`. No design or quorum needed for this mechanical preamble, recipe and test change. No designer invocation or rotation.
- Planner resolved to `recipe codex:gpt-6.3-astra anthropic-fallback:fail-closed:no-doc` and executor to `recipe codex:gpt-6.2-sol declared:provider-pin`. Gate 2 recovery preserved the completed 211 recipe runs (Astra 56,732 tokens and Sol 70,155 tokens, both rc 0). Neither was repeated. The original independent Sonnet Agent tool review passed at 88 (73,180 tokens).
- Evaluator resolved to `recipe pi:openrouter/minimax/minimax-m3 declared:provider-pin`. Spawned the evaluator via Agent tool to run that pinned recipe in judge-1 on `452588225`. CLAUDE acknowledged, rc 0, fenced ok, 143 s, zero provider errors. MiniMax M3 reported PASS 90/100, zero blockers, RESOLVE estimate 70%. Its subtotals sum to 91. Retained the lower reported score. F1–F6 cover the handoff, output visibility, repeated budget and diagnostics. The judge is independent of both OpenAI generators.
- OpenRouter reported $0.22096476 for evaluation and $0.00060018 for its probe, metered=$0.22156494 of $5. Input 86,125 tokens, output 24,303, cache reads 2,776,064. Agent wrapper (tok: not reported). Dry-run probe charges unavailable. No 211 costs counted again.
- Driver routing note verbatim: controller claude:claude-opus-5-5 → codex:gpt-6.3-astra (probe ok); lanes degraded: ; `designer`: **anthropic** lane `claude-opus-5-5` unusable (probe rc=`1` — quota-limited) → handed to `codex:gpt-6.2-sol`; `evaluator`: **anthropic** lane `sonnet` unusable (probe rc=`1` — quota-limited) → handed to `pi:openrouter/minimax/minimax-m3`

## 213 — 2026-12-21 — `ci:sonar-new-code-coverage-dev` RESOLVED as a measured diagnosis: real uncovered new code (`internal/ast/test_body_hygiene.go`, 0/203 per-package) cleared by the v1.2.0 window roll, not tests; product gap filed as #2867 (independent judge opus PASS 84 / round 2 PASS 90, 0 blocking) [HARNESS]

**Pick** — Row 100, the only open ticket (triage 105). The ticket asked whether report ingestion or missing tests explain SonarCloud's dev new-code reds on `801fd4265` (77.8%) and `e0c33572a` (78.3% vs 80%). The fix would sit in `internal/**` product code or `ci.yml`, both outside Authority. So the deliverable is a judged diagnosis plus a hand-off, and the ticket closes under D-FLEET-53 = A with this record's merge SHA. That ruling names row 79, the earlier window-roll Sonar ticket, as the same shape.

**Preflight / observe**

- Armed (`mission-fleet.disabled` absent). Billing CLEAN. GitHub identity sunholo-voight-kampff. 0 allowlisted directives on #2863 (2 comments, no watermark file yet).
- Self-notices: 1 crash notice, on #2759 (12-20 22:40Z). Iteration 212 already credited it, so it is not counted again. 0 transcript notices. Control 852:10 ok.
- Skill drift: the pin equals origin/dev on all 14 files. The resolved symlink (main checkout, 127 behind) differs on `gate-3-route.md`, so this fire followed the pin. Pin = origin/dev = `5fade6d04`.
- No open fleet PRs. The open PR #2864 belongs to triage.
- Dev at `5fade6d04` (v1.3.0 release prep), 23 check-runs. Not green: `test-windows` (`TestProcessStreamSource_LowLatencyAndExit`) and `Build macos-latest` (`TestMemprobeDeepTraceIsBoundedOnConsRecursion`). Both are non-required product tests owned by V1. The six required checks passed and Sonar passed.
- First fire after the 12-21 rotation, so the weekly external-issue sweep ran. 24 open issues, matching the search total of 24; down from 157 on 12-14 after a bulk close. 21 have zero mentions. None is in fleet Authority, so 0 new queue items. Positive control: #2759 reads 12 in the log. A fresh negative literal reads 0. [table](fleet-mission-evidence/iteration213/issue-sweep.md).

**Did**

- Controller measured from public SonarCloud and GitHub APIs ([measurements](fleet-mission-evidence/iteration213/controller-measurements.md)):
  - The new-code period is `previous_version` (`ci.yml` sets `sonar.projectVersion` from `git describe --tags`).
  - PR analyses: #2855 at 68.6% (322 of 1,025 new lines uncovered), #2856 at 83.1%.
  - The #2855 file tree puts 220 of the 322 uncovered lines in `internal/ast/test_body_hygiene.go`.
  - No commit has touched `internal/ast/` since `801fd4265`, and the file still reads 0% on dev.
- Executor (`claude:claude-sonnet-5-5`, read-only, [report](fleet-mission-evidence/iteration213/executor-report.md)):
  - Per-package profile: 0/203 statements.
  - With `-coverpkg=./internal/ast` across `internal/ast`, `internal/testing` and `internal/elaborate`: 121/203.
  - Positive control: `test_body_fold.go` 96.5% from the same profile.
  - CI has no `-coverpkg` anywhere.
- Judge (opus, [report](fleet-mission-evidence/iteration213/judge.md)) re-measured independently:
  - V1–V4 CONFIRMED. Its own awk, with negative control 0/57 when no tests run.
  - Proved ingestion first-hand from the red commits' CI `test` job logs: `Load coverage report`, `ANALYSIS SUCCESSFUL`.
  - Closed the arithmetic: a 78.2% prediction at `e0c33572a` against Sonar's 78.3%. Covering the hygiene file alone would have kept dev at about 82.7%.
  - Found a third red, `4d26ca1c8`: the v1.2.0 release commit, analysed as v1.1.0 because CI checked it out before the tag was pushed. Same cause.
  - Round 1 BLOCKING: the hand-off targeted V1, disabled since 2026-09-14. Fixed by filing #2867 on the product repo (body secret-scanned, `verdict=clean hits=0 control=ok`). Round 2 closed it.
- Ticket resolved with `--sha` set to this record's merge, after confirming the evidence directory is on origin/dev (judge round-2 N1). Triage replied.

**Ruled out**

- Report ingestion: the logs show the coverage report loading. A report-less analysis would carry no coverage measure.
- Tests added after the red: `git log 801fd4265..5fade6d04 -- internal/ast/` is empty.
- A gate-condition change: the condition is still `new_coverage < 80`, and dev reads 84.4%.
- Switching CI to `-coverpkg` is a repo-wide decision outside Authority. It is not proposed in #2867.

**Progress** — goal unmoved · 1 ticket → 0. Row 100 resolved about 14 h after filing.

Clause 1 UNMEASURED. Clause 2: row 100 within 48 h. Clause 3 MET. Clause 4 unchanged pending D-FLEET-56. Clause 5 MET: no code shipped, and the measurement was judged.

**Validation** — [Judge report](fleet-mission-evidence/iteration213/judge.md): round 1 PASS 84 (RESOLVE 75%), round 2 PASS 90 (RESOLVE 90%), 0 blocking. Open non-blocking items:
- N2: #2867 has no assignee or label. The repo has only `bug` and `enhancement`.
- N3: `ai_host_encode.go` is now 17/94 uncovered on dev, against 20/94 at PR time.

No done-gate dry run was needed: no harness surface changed.

**Landing** — Record PR from `fleet/i213-record` (record slot) on base `5fade6d04`.

**Next** — No open tickets. The driver idles until a ticket arrives. D-FLEET-56 and D-FLEET-57 stay parked.

**Routing evidence** — Gate 1 base=5fade6d04ff42a0e2058635d2369507913cd11bf@2026-12-21T12:10:50Z · Gate 4 base=5fade6d04ff42a0e2058635d2369507913cd11bf@2026-12-21T12:21:51Z

- **Controller** `claude:claude-opus-5-5` (tok: not reported), on subscription. The driver moved it from `codex:gpt-6.3-astra` (probe ok, codex over ration).
- **Designer** resolved to `recipe claude:claude-opus-5-5 declared:provider-pin`. Not spawned: no design for a measurement-only diagnosis. No rotation advance.
- **Planner** resolved to `agent-tool opus fail-closed:env-pin`. Not spawned: no doc and no build to plan. Precedent: iteration 181's bookkeeping resolve.
- **Executor** resolved to `recipe claude:claude-sonnet-5-5 declared:provider-pin`:
  - Scoped `claude-role` wrapper, `claude-sub`, probe rc 0.
  - One bounded run: rc 0, 5 turns, 54 s, 214,197 tok (3,936 output). The list-price equivalent of $0.23 is on subscription, not billed.
- **Evaluator** resolved to `reroute opus generator-equals-judge` (Sonnet judge over a Sonnet executor):
  - Agent tool, `model=opus`, `MISSION-ROLE: evaluator`, foreground.
  - Round 1: 106,105 tok, 42 tool calls, 285 s. Round 2 via SendMessage: 111,411 tok (cumulative), 3 tool calls, 33 s.
  - Judge independence: the judge is Opus, the executor Sonnet, and the controller's verdict went to the judge as the claim under test.
- **Operator request for this fire** (spawn roles per the routing table, evaluator required): the executor and evaluator were spawned per the resolver. The designer and planner were not needed. No role was unspawnable and no fallback was used.
- **Cost:** metered $0. Anthropic subscription only.
- **Driver routing note verbatim:** controller codex:gpt-6.3-astra → claude:claude-opus-5-5 (probe ok); lanes degraded: ; `planner`: **codex** lane `gpt-6.3-astra` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`

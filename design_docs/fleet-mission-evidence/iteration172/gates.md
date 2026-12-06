# Fleet iteration 172 — gates

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Running skill: `SKILL.md` plus 13 resources match origin/dev per file, at both the resolved symlink target and the pin's CWD copy (they are different inodes; both match).
- `mission_directives.sh --issue 2504`: 0 allowlisted directives of 27 comments. No watermark file, so the whole issue was read.
- Self-notices: rc 0, 0 crash notices. Two transcript-scan notices on #2445: fires `fleet-1795741616-87106` and `fleet-1795874975-65601`, the same two as 156–171. Control 852:10 ok.
- Weekly sweep: not due (Friday; #2504 already has 27 comments, so this is not the first fire after the Monday rotation).

## Gate 1
- `git rev-parse HEAD origin/dev`: both `f8537f354a82a05e1612820ed615a532bdf94b40`. Gate-1 base `f8537f354…`@2026-12-04T20:55:54Z.
- Dev `f8537f354`: `CI`, `Build and Release` and Docs Deploy all success; 22 check-runs, none non-green, including `lint`, `checks` and SonarCloud. **Dev's two required reds from 167–171 have cleared** (attended `adf344ada`/`ce175c94d`, "pass a real context in the empty-code runner test; move the let-chain doc to implemented").
- Open fleet PR #2632 (`fleet/i167-record`, head `36a1f1bad`) carried 167–171. Its reds were the old dev reds on its old base `7d3dd7a9f`.
- Harness paths changed since 171's base `64e5e4ee8`: none (7 commits, 12 files: finetune, docs, one CI test fix).

## Gate 2
- Tickets: 12 open ([tickets.json](tickets.json)). Newest `last_seen` is 2026-11-30T07:56:53Z; nothing new since iteration 156.
- Row 78 predicate: `sprint_M-MISSION-WORKTREE-SLOTS.json` on origin/dev is `status=in_progress`, updated 2026-11-30T09:10:48Z. Not resolvable.
- Died-mid-flight: no i172 branch, worktree or PR before this fire (`MISSION_ATTEMPT=1`).
- Re-screen (171's Next item 4) of every RESOLVED ruling whose ticket is still open, measured first-party:
  - `reporting:daneel-reports-not-declared-triage` (D-FLEET-22 = A): `ailang messages inboxes` (registry `gs://ailang-multivac-ailang-config/config.yaml`) lists `daneel-reports` as `TRIAGE … filed for a human, on purpose`. The attended action is live. No commit exists to cite.
  - `messaging:pubsub-notify-wrong-project` (D-FLEET-19 = A): the rig ADC `quota_project_id` is `ailang-multivac`; the file's mtime is Oct 16 10:55 local, about 6 h after the ticket's last occurrence (10-16 04:03Z), with no recurrence since. No commit exists to cite.
  - `ci:sonar-new-code-coverage-agy` (no ruling; row 79): SonarCloud on dev `f8537f354` is "Quality Gate passed"; `api/measures/component … metricKeys=new_coverage` gives 90.94 (the ticket measured 26.2). Nothing touched the named files; the new-code window most likely rolled (unconfirmed). No commit exists to cite.
  - `crash:sprint-executor:sigbus-ram-tmp-full-make-test` (D-FLEET-23 = A): part (3) landed attended as #2346 → `4b1ff6ce764487bae6972647c52820040c093a47` (ancestor of origin/dev; `cmd/ailang/coordinator_cloud_task.go:428` uses `ls-remote`). That SHA appeared nowhere in the charter or log. Asks (1) scratch volume and (2) failure marking are still unbuilt, so not resolvable.
  - The codex trio (D-FLEET-39/46), `coordinator:cloud-lane-capped-by-local-worktree-limit` (D-FLEET-37/40), `ci:distinct-build-test-failures` (D-FLEET-17), `disk-full:rig-data-volume` (row 78): unchanged, not resolvable.
  - D-FLEET-44 and D-FLEET-45: OPEN, no flip.
- The independent judge (sonnet, briefed with the question and inputs, not the controller's draft) returned **PICK (d) 60%**: file one new decision row for the three met-but-commitless tickets ([judge](judge.md)). The controller's own draft reached the same action. Its load-bearing claims were re-checked first-party (above).

## Gate 3
- Bookkeeping: rebased #2632 onto dev (patch-ids identical for all five commits; force-with-lease from `36a1f1bad`), and filed D-FLEET-53. No designer, planner or executor: nothing to design, plan or build.

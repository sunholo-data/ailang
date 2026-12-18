# Fleet iteration 201: gates (2026-12-16, unattended)

Fire `fleet-1797452998-41700`. Controller `claude:claude-opus-5-5`. Pin `0113d79f8` (origin/dev at Gate 1).

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled` is absent, so the mission is armed. gh account is `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Skill drift check, all 14 files: `SKILL.md` and the 13 `resources/*.md` match `origin/dev` in both the resolved symlink target (main checkout) and the pin.
- Directives: 0 allowlisted in 5 comments on #2759 and 0 in 25 on #2670. The watermark files are absent, so whole-issue reads (DEGRADED, as before).
- Self-notices: rc 0, 0 crash, 0 transcript (control 852:10 ok).
- Pending decision: only D-FLEET-56 is OPEN (default B).

## Gate 1
- `origin/dev` = HEAD = `0113d79f8`. Gate 1 base: `0113d79f889416da63e17632486b28dd2036a4a6` at 2026-12-16T20:31:20Z.
- Dev CI success at `0113d79f8`. Of 25 check-runs, only `Build macos-latest` is red, which is V1 territory and not a ticket.
- Open tickets: only `ci:pipeline-package-timeout` (row 94), out of Authority and handed to V1 at 200. No open `fleet/*` PR.

## Gate 2: pick and reality check
- Pick: queue row 91, the D-FLEET-55 = A build (Mark, attended 2026-12-13). It has no ticket and was iteration 200's Next 1. Row 94 is the only ticket and is out of Authority.
- The quorum reader returned rc 0, so the design doc `design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md` is reviewed (two artifacts, 2026-12-12).
- Not already landed: there was no trim code at HEAD.
- Trigger measured: the real cache was 73,158,356 KiB (69.8 GiB), and driver logs read 60–67 GB today. 61,214 of 129,883 entries are 72 h or older.
- Row 94 re-measured: `internal/pipeline` took 346–586 s in the last 6 dev `test` jobs (peak 89% of 660 s), with no new timeout ([pipeline-timing.txt](pipeline-timing.txt)).
- Clause map: 1 UNMEASURED; 2 row 94 open (out of Authority); 3 MET; 4 unchanged (D-FLEET-56); 5 preserved, which the done-gate below must prove.

## Gate 3
- Baselines at base, run outside the sandbox: `test_mission_fire_env.sh` 43/0 (39 s); `make test-launchd-drivers` 67/67 rc 0 (419 s); shellcheck 82 diagnostic lines.
- Planner `codex:gpt-6.3-astra`: rc 0, 105,311 tok, ~5 min. Wrote [plan.md](plan.md) (2 milestones; [directive](planner-directive.txt)).
- Executor `codex:gpt-6.2-sol`. `--add-dir "$GOCACHE"` was dropped from the recipe so the sandbox cannot write to the real cache.
  - M1, `c20013eb8`: rc 0, 118,679 tok, 5/5 mutations killed. Controller re-run outside the sandbox: 58/0.
  - M2, `4484e5eca`: rc 0, 112,206 tok, 11/11 mutations killed. Controller re-run: 73/0 (19 s).
  - [Reports](executor-report-m1.md), [M2 report](executor-report-m2.md), [M1 directive](executor-directive-m1.txt), [M2 directive](executor-directive-m2.txt).
  - The in-sandbox suite failures were caused by the `/bin/ps` denial and are marked UNINFORMATIVE.
- `make test-launchd-drivers` at `4484e5eca`: 67/67 rc 0 (480 s).
- E2E smoke ([smoke.sh](smoke.sh), [log](smoke.log)), with a disposable HOME, the real block, the real lane-probe `_mc_bounded`, and real `du`/`df`/`lockf`/`find` at cap 0:
  - 660 of 1,321 entries were aged to 80 h; 660 deleted, 0 left. Logs read `result=ok remaining=yes`, and one notice was sent.
  - Two concurrent `go build -a` runs passed and the post-trim build passed. A second fire under the cap was quiet.
- Evaluator round 1: sonnet (Agent tool, slot `judge-1` at `4484e5eca`). PASS 89/100, 0 blocking; 32 mutations, 28 killed, 1 equivalent, 3 survivors (m13, m19, m26) ([judge.md](judge.md)). Its finding 1, the stale runbook, was fixed in `81c1ee812`.
- Done-gate dry runs ([dry-runs.txt](dry-runs.txt)), idle armed stapledon profile, pinned `81c1ee812`: healthy rc 0 `lanes=ok`; degraded rc 0 `lanes=DEGRADED(1)`, with the executor handed to Claude.
- **Real-state escape found by the controller.** The real `~/.ailang/state/mission-gocache.lock` appeared at 22:02:25 during the controller's own `make` run. A bisect over 34 suites found only `test_mission_routing.sh` D2 ([real-lock-bisect.md](real-lock-bisect.md)). Nothing was deleted: the old-entry count stayed 61,214. Fixed in `e318e488c`.
- Evaluator round 2: sonnet (slot `judge-2` at `e318e488c`). PASS 88/100, 0 blocking ([judge-r2.md](judge-r2.md)).
- `make test-launchd-drivers` re-run at `e318e488c`: 67/67, rc 0, wall 412 s; the real lock was absent before and after.

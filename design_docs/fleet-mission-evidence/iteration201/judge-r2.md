# Judge round 2, fleet iteration 201 (judge-2, detached e318e488c)

Score: 88/100. Verdict: PASS (threshold 70). No blocking findings.

## Q1. Does D2 still test its claim?
Yes. The Layer-3 range runs mission-control.sh:2522 to 2849. The only content stripped is the SLOT FIRE ENV block (2538-2810) and the IDLE SNAPSHOT block (2812-2834).
What remains: MISSION_CONTROL_ACTIVE, MISSION_FIRE_ID, MISSION_DRIVER_ROOT, `_mc_export_mission_registry` (undefined in the slice, command-not-found, no `set -e`, harmless and pre-existing), MISSION_OVER_RATION, and the DESIGNER/PLANNER/EXECUTOR/EVALUATOR RESOLVED/PATH export loop (2837-2849).
Nothing in the stripped blocks feeds the exports: they set GOCACHE, the slot trap, iteration-state prune and the idle snapshot. The sentinel control still reaches `/usr/bin/env`, and the asserted line is the exact RESOLVED/PATH set.
Mutation m6 (drop the PATH export) kills the arm, so the arm is live.

## Q2. Extraction robustness (measured, mutations on driver copies)
- START exists but END is missing (fire-env END removed): the awk skip stays on until the next END marker. That is the idle END, directly after the fire-env block, so the result is identical to the original. Survives, equivalent.
- START exists but END is missing (idle END removed): skip stays on until `unset`. The unset line is not printed and the loop is lost. Killed by both D2 asserts: the guard shows the loop missing, and the want shows only the sentinel.
- Marker renamed (fire-env START): the block is not stripped. Killed by the guard ("4 side-effect lines") and by the scratch-HOME writes assert (lock and cache dir were created in the scratch HOME only).
- Layer-3 marker renamed: layer3.sh is empty. Killed by both the guard and the want.
- New side-effecting block inside the range that writes under $HOME: killed by the "writes nothing" assert. The guard regex does not name it, so the assert is the backstop.
- New block that writes outside $HOME (an absolute path such as /tmp): SURVIVES. The probe file was created and then removed by me. The scratch HOME does not isolate absolute paths. The guard regexes are specific to the current side effects (lock name, prune fn, idle-fingerprint, mission-worktree.sh) and are not general.
- Guard vacuity: the `for _role in` positive check fails when the slice is empty or over-stripped, so the guard cannot pass on an empty file. The negative regexes can only pass vacuously on a future rename of those literals. The marker-based strip is then still primary and the writes assert is the backstop.

## Q3. Mutation table
Copies were placed as tools/launchd/zz_mut_*.sh. Each pointed `driver=` at a mutated driver copy in $TMPDIR. Run directly with /bin/bash. All copies deleted (git status shows only .judge2/). Each full run was 157 asserts.

| id | mutation | result |
|----|----------|--------|
| m2 | fire-env START renamed | KILLED (guard + writes assert; 155/2) |
| m3 | idle END removed | KILLED (guard + want; 155/2) |
| m4 | new `touch "$HOME/newblock"` in range | KILLED (writes assert; 156/1) |
| m4b | new `touch /tmp/...` in range | SURVIVED (outside HOME, as expected) |
| m6 | drop `export ..._PATH` | KILLED (want; 156/1) |
| m7 | Layer-3 marker renamed | KILLED (guard + want; 155/2) |
| m8 | fire-env END removed | SURVIVED, equivalent (the adjacent idle END resets skip; only a blank line is lost between blocks) |
| m9 | break the `""` case PATH=unset | SURVIVED. The arm only sets EXECUTOR and EVALUATOR, so the unset case is untested (pre-existing gap) |

Not run: renaming the `unset _role _mv _rv` line. Static reading shows awk then runs to EOF and the slice sources the driver tail (controller launch) under the scratch HOME. The guard records a `bad` but does not abort. That is a pre-existing hazard, and the scratch HOME bounds it only for HOME-relative paths.

## Q4. Other suites
Grep for SLOT FIRE ENV, mission-gocache, ailang-mission-go, _mc_gocache, _mc_prune_iter and IDLE SNAPSHOT finds these tests: test_mission_fire_env.sh, test_mission_idle_fingerprint.sh, test_mission_fleet_idle.sh, test_mission_routing.sh.
- fire_env, idle_fingerprint and fleet_idle all set a scratch HOME (`export HOME="$T/home"`, or `env -i HOME=`).
- Suites that execute or copy the full driver (test_mission_iteration.sh:35/47 and test_skill_sync.sh:54) set HOME to a scratch dir.
- The suites that reference $HOME/.ailang with no HOME override are test_mission_triage_idle.sh (a grep on the helper text only) and test_pi_probe_provider_error.sh (a comment only). Neither writes.
- Suites that slice the driver via awk (pin_root, quorum_artifacts, routing arms at :373/:493) do not include the fire-env block.
- The controller's filter ("text names mission-control.sh") could miss a suite that reaches the driver through a variable or lib. Of the suites that don't name it, none touch the driver slice or real state in this grep audit. It is a grep-level audit, not an exhaustive runtime check (UNMEASURED: a runtime canary for all 67 suites). A cheap hardening would be to make suite-env.sh set HOME to a scratch dir, or to have run-suites.sh assert the lock stays absent.
- Residual: routing was the only slice-sourcer under the real HOME. I found no other.

## Q5. Full runs
- Before: ~/.ailang/state/mission-gocache.lock ABSENT. Real ~/.cache/ailang-mission-go mtime was 1796372821 before and after.
- `cd judge-2 && /bin/bash tools/launchd/test_mission_routing.sh`: rc 0, 157 passed, 0 failed. The lock was ABSENT after.
- `/bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_routing.sh`: rc 0, 157 passed, 0 failed. The lock was ABSENT after, and the real cache mtime was unchanged.
- All three D2 asserts PASS in both runs. My runs did not create the lock. The m2 mutated run created it only in the scratch HOME.

## Q6. Changelog, docs, evidence
- Runbook vs code, accurate:
  - 72 h = `-mmin +4320` (:2657), buckets only, files named `*-a` and `*-d`.
  - Cap = `MISSION_GOCACHE_NOTICE_GB` (default 40), compared in KiB.
  - Lock path ~/.ailang/state/mission-gocache.lock (:2611). Busy skip logs `mission GOCACHE trim: skip reason=busy` (:2618, :2696), so the runbook grep matches.
  - Pass lines carry `trigger=`, `result=` and `remaining=` (:2662, :2699).
  - Notice only on `result=failed` or `remaining=yes` (:2705-2707), deduped per mission and outcome per day via _mc_notify.
- Runbook nits (non-blocking):
  - It does not say the lock is also taken on every fire, including under the cap.
  - It does not say the trim only touches `*-a`/`*-d` files, so "entries" is loose.
  - It does not say the notice also goes to the messages channel.
- Changelog: accurate, with no private names or paths beyond repo-relative and ~ paths. Statement of cause matches the bisect, and I re-verified it (m2 reproduces lock creation when the block is not stripped).
- Design-doc boxes vs /tmp/fleet_i201:
  - full_launchd.log: "run-suites: all 67 suites passed", rc 0, wall 480s. This matches the claim.
  - dry_healthy.log: `lanes=ok`. dry_degraded.log: `lanes=DEGRADED(1)`, with the executor handed to claude:claude-sonnet-5-5. This matches.
  - smoke.log: entries total=1321 aged=660, aged after=0, 2 builds failed=0, post-trim build rc 0, fire2 rc 0 with no trim lines. This matches.
- Caveat (non-blocking): the full make run pre-dates e318e488c, as the doc states ("at 4484e5eca"). That run is also the one that wrote the real lock. The post-fix evidence is only the routing suite (157/0, re-run by me). The other 66 suites were not re-run at HEAD (UNMEASURED).
- Smoke log: with cap 0 the pass ended `remaining=yes` and sent the "still at or above cap" notice (fixture residue is expected). The design box wording is consistent.

## Non-blocking findings
1. tools/launchd/test_mission_routing.sh:~710-716 and 722: the guard only records `bad`. It does not abort before sourcing, so a failed strip still runs the slice. The scratch HOME limits the damage only to HOME-relative paths.
2. Absolute-path side effects in a future block in the range are invisible (m4b).
3. m9: the D2 arm does not cover the unset-role PATH case.
4. Evidence log for `make test-launchd-drivers` is from the parent commit.
5. No runtime canary guards against real-state writes across the whole make run.

## Commands run (summary)
git diff 4484e5eca..e318e488c; sed -n on mission-control.sh 2518-2850; 8 mutation copies run with /bin/bash (results above); grep audit of tools/launchd and make/test.mk; two full runs of test_mission_routing.sh (157/0 each); `test -e` on the lock before/after (ABSENT every time); evidence logs in /tmp/fleet_i201 read. Scratch under judge-2/.judge2 (untracked).

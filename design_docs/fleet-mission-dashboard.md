# Fleet mission dashboard — iteration 182

Updated 2026-12-08; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: LANDED + RESOLVED** `recipe:codex-role-gocache-not-forwarded` (world 494): [#2679](https://github.com/sunholo-data/ailang/pull/2679) → `f07a5b5b2`.
  - Codex roles and the codex controller now receive `GOCACHE`/`GOMODCACHE`; the Gate-3 recipe exports both.
  - Go inside a codex role now builds against `~/.cache/ailang-mission-go`, not the sandbox-denied default.
  - Independent sonnet judge: PASS 92, 0 blocking. The base helper turns 3 of the 6 new arms red.
- **Next ticket (row 85):** `skill:weekly-report-lookup-picks-copy-without-mission` (stapledon 153), in Authority, not yet reproduced.
- **Row 78:** `disk-full:rig-data-volume`. Waits on M-MISSION-WORKTREE-SLOTS closing; still `in_progress`.
- **Dev:** `f07a5b5b2`. A non-required macOS leg flaked on `TestRuntimeNestedStopUsesRemainingDeadline` on the PR (its twin leg passed); re-run fired. `Build and Release` on `376c6b7b0` hit a provider `startup_failure` (0 jobs); V1 owns it.
- **Open tickets: 13.** Apart from row 85, every one is ruling-gated, out of Authority, or waiting on a sprint.
- **Latest release:** v1.0.0-rc.5.
- **Routing:** as configured. Controller: opus. Planner and executor: codex `gpt-6.2-sol` (119k + 61k tok). Judge: sonnet (61k tok). Designer not needed.
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red? (Overtaken; recommend marking it superseded.)
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 85 (weekly-report lookup).
  - Row 78 once its sprint closes; D-FLEET-53 once answered; the codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration182/](fleet-mission-evidence/iteration182/).

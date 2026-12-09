# Fleet mission dashboard — iteration 186

Updated 2026-12-09; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: LANDED + RESOLVED.** Row 85, `skill:weekly-report-lookup-picks-copy-without-mission`: #2689 rebased and merged as `92bde8879`. The independent judge (sonnet) gave PASS 90 with 0 blocking. Ticket resolved, stapledon replied.
  - Gate 5's weekly opener now tries the driver pin's report script first, and accepts a copy only if it produces a non-empty report for this mission.
  - It reaches the running skill when the main checkout syncs to origin/dev.
- **Dev red (required `checks`)**: `check-planned-status` fails on `design_docs/planned/m-diag-12b-round7-fixes.md` (`Status: Implemented` in `planned/`), from attended `2be61ef62`.
  - It is inherited by the merge, and it blocks this fire's record PR.
  - This is D-FLEET-52's class, second instance. The fleet holds under default B.
- **Next fire:** merge the 186 record PR once dev's `checks` is green.
- **Row 78:** `disk-full:rig-data-volume`. Waits on M-MISSION-WORKTREE-SLOTS closing (still `in_progress`).
- **Open tickets: 12.** Every one is ruling-gated, out of Authority, or waiting on a sprint.
- **Latest release:** v1.0.0.
- **Routing:** as configured.
  - Controller: opus.
  - Judge: sonnet (52k tok).
  - Designer, planner, executor: not needed (patch-identical rebase of work built at 184).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: required dev reds inside fleet write scope. Live again; recommendation revised to A-general.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Evidence:** [log](fleet-mission-log.md), [iteration186/](fleet-mission-evidence/iteration186/).

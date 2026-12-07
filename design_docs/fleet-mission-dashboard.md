# Fleet mission dashboard — iteration 181

Updated 2026-12-07; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: RESOLVED (bookkeeping, D-FLEET-46 = A)** `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77), cited `acaf9a301`.
  - All three shapes are green at `5219f456d`. The Windows walk test passes on all 10 dev heads since `acaf9a301` and failed on the two before it.
  - Correction: iteration 180 credited `109f11983`, which fixed a different Windows test.
  - Independent sonnet judge: RESOLVE 90%, same SHA, same correction.
- **Weekly issue sweep:** 145 open, 70 new since 11-30, none in fleet Authority. 0 new queue items.
- **Row 78:** `disk-full:rig-data-volume`. Waits on M-MISSION-WORKTREE-SLOTS closing; still `in_progress`.
- **Dev:** `5219f456d`, all 26 check-runs green.
- **Open tickets: 12.** Every remaining one is ruling-gated, out of Authority, or waiting on a sprint.
- **Latest release:** v1.0.0-rc.5.
- **Routing:** as configured. Controller: opus. Designer, planner and executor were not needed. Judge: sonnet (67k tok).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red? (Overtaken; recommend marking it superseded.)
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 78 once its sprint closes.
  - D-FLEET-53 once answered; the codex-lane `completed_at` fix, attended.
  - Otherwise idle (NONE fire, judged, then the idle fingerprint).
- **Evidence:** [log](fleet-mission-log.md), [iteration181/](fleet-mission-evidence/iteration181/).

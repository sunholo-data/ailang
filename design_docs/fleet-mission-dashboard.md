# Fleet mission dashboard — iteration 173

Updated 2026-12-05; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: NONE.** This is the first NONE fire. No ticket was picked, built or closed. The independent sonnet judge, not shown the controller's draft, agreed: NONE 80%.
- **Why nothing moved:** every open ticket is gated, for one of four reasons:
  - **A Mark ruling:** D-FLEET-44, D-FLEET-45, D-FLEET-53.
  - **An unclosed sprint:** row 78, M-MISSION-WORKTREE-SLOTS (`in_progress` since 11-30).
  - **The attended codex-lane fix.**
  - **Outside the write scope.**
- **Inputs:** none changed since iteration 172. There were no new tickets (none seen after 11-30), no directives on #2504, and no ledger flips.
- **Open tickets: 12.**
- **Dev:** `1e6e86ff5`. All required checks are green.
  - The non-required `Build macos-latest` failed on `TestRuntimeNestedStopUsesRemainingDeadline` (`internal/effects`). It is an intermittent flake and its second recurrence on dev (`b63f78721` was the first).
  - It is language core, so it was handed to `mission-v1`.
- **Latest release:** v1.0.0-rc.4.
- **Routing:** as configured.
  - Controller: opus.
  - Designer, planner and executor: no work.
  - Judge: sonnet (61k tok).
- **Quota posture:** metered spend $0. `MISSION_OVER_RATION=google`.
- **Idle record:** promoted only after this fire's record PR merges, so the next matching fire can exit before any probe (clause 4).
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: moot while dev is green.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - D-FLEET-53 once answered.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
  - Otherwise, idle until an input changes.
- **Evidence:** [log](fleet-mission-log.md), [iteration173/](fleet-mission-evidence/iteration173/).

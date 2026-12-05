# Fleet mission dashboard — iteration 175

Updated 2026-12-06; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: NONE.** The independent sonnet judge agreed: NONE 90%.
  - The only changed input was dev's `docs-gate` going green.
  - Attended `69a8bf1ca` fixed 174's `<dep>` MDX red, which was D-FLEET-52's second live instance.
- **Row 80:** `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77).
  - `TestContentHashToleratesConcurrentAtomicWrites` still fails on Windows at `6ed1a1589`.
  - It resolves under D-FLEET-46 = A once `test-windows` passes the named tests.
  - The Windows reds are already with `mission-v1`.
- **Iteration 174's fire** was killed rc=143 by the stall watchdog after it had completed (a descendant was alive ≥2400 s). Nothing was lost. This is the first such kill.
- **Dev:** `6ed1a1589`. All required contexts are green.
  - Non-required reds: `test-windows`, `Build windows-latest` and SonarCloud.
- **Open tickets: 13.**
- **Latest release:** v1.0.0-rc.4.
- **Routing:** as configured.
  - Controller: opus.
  - Designer, planner and executor: no work.
  - Judge: sonnet (58k tok).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red? Its second instance was cleared attended.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 80 once the Windows tests pass.
  - D-FLEET-53 once answered.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration175/](fleet-mission-evidence/iteration175/).

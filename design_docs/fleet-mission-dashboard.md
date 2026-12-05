# Fleet mission dashboard — iteration 174

Updated 2026-12-05; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: NONE.** A new ticket woke the fire, but it is not resolvable yet. The independent sonnet judge agreed: NONE 85%.
- **New ticket, queue row 80:** `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77).
  - Attended `438904551` fixed 2 of its 3 failures.
  - `TestContentHashToleratesConcurrentAtomicWrites` still fails on Windows.
  - It resolves under D-FLEET-46 = A once `test-windows` passes the named tests.
- **Dev:** `636440ce7`. The required `docs-gate` is RED: `docs/docs/guides/package-publishing.md:40` has a bare `<dep>` (MDX), from attended `e4bc2d4fd`.
  - The path is inside fleet scope, but clearing it is the OPEN D-FLEET-52 (default B).
  - The non-required `test-windows` is red: the walk test above, plus two new lease tests from `669c489f0`.
  - Both reds were handed to `mission-v1`.
- **Open tickets: 13.**
- **Latest release:** v1.0.0-rc.4.
- **Routing:** as configured.
  - Controller: opus.
  - Designer, planner and executor: no work.
  - Judge: sonnet (59k tok).
- **Quota posture:** metered spend $0. `MISSION_OVER_RATION=google`.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red? This is its second live instance, today's `<dep>` MDX.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 80 once the Windows tests pass.
  - D-FLEET-53 once answered.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration174/](fleet-mission-evidence/iteration174/).

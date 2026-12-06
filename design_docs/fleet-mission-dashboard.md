# Fleet mission dashboard — iteration 176

Updated 2026-12-06; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: LANDED + RESOLVED** `idle-fingerprint:own-record-merge-rewakes-nightly` (stapledon 149).
  - #2647 → `48c8b60fc`. Independent sonnet judge PASS 86, 0 blocking; 34/34 mutants killed.
  - The idle fingerprint now hashes a nightly report's failing target set per report kind, not its comment id.
  - Stapledon's record-only merges no longer re-wake it through an unchanged nightly red.
  - One-time effect: stapledon fires once on the hash-format change.
- **Row 80:** `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77).
  - The Windows walk test still fails; it resolves under D-FLEET-46 = A once `test-windows` passes.
  - The Windows reds are already with `mission-v1`.
- **Dev:** `48c8b60fc`. Required contexts green.
  - Non-required reds: `test-windows`, `Build windows-latest` and SonarCloud.
- **Open tickets: 13.**
- **Latest release:** v1.0.0-rc.4.
- **Routing:** as configured.
  - Controller: opus. Designer: not needed.
  - Planner and executor: codex `gpt-6.2-sol` (81k + 88k tok).
  - Judge: sonnet (75k tok).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red?
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 80 once the Windows tests pass.
  - D-FLEET-53 once answered.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration176/](fleet-mission-evidence/iteration176/).

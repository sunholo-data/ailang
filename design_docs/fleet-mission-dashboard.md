# Fleet mission dashboard — iteration 178

Updated 2026-12-06; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: LANDED + RESOLVED** `idle-fingerprint:controller-inbox-ack-rewakes-next-fire` (stapledon 151).
  - #2661 → `98162eb3d`: `--record` keeps only the snapshot's inbox ids that are still unread, so a message the controller acknowledged no longer wakes the next fire. Mid-fire arrivals and other changes still wake.
  - Independent sonnet judge: PASS 91, 0 blocking; 39/39 mutants killed.
  - No mission wakes from the deploy: the bare read is byte-identical before and after on stapledon's live inputs.
- **Row 80:** `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77).
  - The Windows walk test still fails at `2b344adf6` (46 of 1326 hashes). It resolves under D-FLEET-46 = A once `test-windows` passes.
- **Row 78:** `disk-full:rig-data-volume`. D-FLEET-46 gates it on M-MISSION-WORKTREE-SLOTS closing; still `in_progress`.
- **Dev:** `98162eb3d` (this merge). Required checks green on the merge.
  - Non-required reds: `test-windows`, `Build windows-latest` and SonarCloud.
- **Open tickets: 13.**
- **Latest release:** v1.0.0-rc.4.
- **Routing:** as configured.
  - Controller: opus. Planner and executor: codex `gpt-6.2-sol` (99k and 122k tok). Designer not needed.
  - Judge: sonnet (78k tok).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red? (Overtaken; recommend marking it superseded.)
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 80 once the Windows tests pass.
  - D-FLEET-53 once answered.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration178/](fleet-mission-evidence/iteration178/).

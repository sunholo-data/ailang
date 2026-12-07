# Fleet mission dashboard — iteration 180

Updated 2026-12-07; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (rotated this fire; #2504 was last week's).

- **Outcome: LANDED + RESOLVED** `driver:late-kill-misreads-ff-pulled-record-as-landed` (world 490).
  - #2669 → `127f315dd`: a late-kill notice now needs the new log heading to be written by this fire (git blame), so a fast-forward that pulls an older record no longer hides a crash.
  - Independent sonnet judge: PASS 82, then PASS 90 after round 2 pinned the fail-closed branches. 0 blocking.
- **Iteration 179 orphan:** died at Gate 3b on the Anthropic weekly limit; its record lands with this one through #2664.
- **Row 80:** `ci:pkg-docs-home-and-pkg-walk-windows-fixtures`. `test-windows` is green at `109f11983`; resolve next fire under D-FLEET-46 = A after a `--- PASS:` proof.
- **Row 78:** `disk-full:rig-data-volume`. Waits on M-MISSION-WORKTREE-SLOTS closing; still `in_progress`.
- **Dev:** `127f315dd`, required checks green.
- **Open tickets: 13.**
- **Latest release:** v1.0.0-rc.5.
- **Routing:** as configured.
  - Controller: opus. Planner and executor: codex `gpt-6.2-sol` (150k; 105k + 269k tok). Designer not needed.
  - Judge: sonnet, two rounds (81k + 64k tok).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: may the fleet clear an in-scope required dev red? (Overtaken; recommend marking it superseded.)
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:**
  - Row 80 (bookkeeping, D-FLEET-46 = A).
  - The weekly external-issue sweep.
  - D-FLEET-53 once answered; row 78 once its sprint closes; the codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration180/](fleet-mission-evidence/iteration180/).

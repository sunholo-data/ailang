# Fleet mission dashboard — iteration 184

Updated 2026-12-08; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: BUILT, not merged** — `skill:weekly-report-lookup-picks-copy-without-mission` (row 85) as PR #2689.
  - Gate 5's weekly opener now tries the driver pin's `mission-weekly-report.py` first, and accepts a copy only if it generates a non-empty report for this mission. New suite `scripts/test_mission_weekly_opener.sh` (8 arms) runs the exact snippet.
  - Judge sonnet PASS 90, 0 blocking; 66/66 launchd suites; healthy and degraded dry-runs.
- **Blocker (not the fleet's to fix):** dev's required `lint` has been red since attended `ac80fdb45` (17:52 CET): `os.Getenv` in `internal/executor/pi/args.go:103` (forbidigo). #2689 inherits it. Handed off on controlplane.
- **Next fire:** rebase #2689 once dev `lint` is green, merge, resolve the ticket citing the fix commit.
- **Open, attended, rig-only (row 86):** the installed `~/.pi/agent/models.json` has no entry for the two new OpenRouter rungs.
- **Row 78:** `disk-full:rig-data-volume`. It waits on M-MISSION-WORKTREE-SLOTS closing.
- **Dev:** `ac80fdb45`, `lint` red (above). The earlier `b79857dc7` reds were flakes (both re-runs green).
- **Open tickets: 13.** Apart from row 85, every one is ruling-gated, out of Authority, or waiting on a sprint.
- **Latest release:** v1.0.0-rc.5.
- **Routing:** as configured.
  - Controller: opus.
  - Planner and executor: codex `gpt-6.2-sol` (73k + 68k tok).
  - Judge: sonnet (58k tok).
  - Designer: not needed.
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: overtaken; recommend marking it superseded.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:** merge #2689 and resolve row 85; row 78 once its sprint closes; D-FLEET-53 once answered; the codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration184/](fleet-mission-evidence/iteration184/).

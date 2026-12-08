# Fleet mission dashboard — iteration 183

Updated 2026-12-08; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: SUPERSEDED** (no ticket). This was the Gate-1 dev red from attended `4a0668a1e`.
  - The fleet built the in-scope half: `test_codex_quota_admission.sh` still pinned the old haiku executor rung. That became #2682 (judge sonnet PASS 92, 65/65 launchd suites).
  - Attended `edea2df77` then fixed both halves: the test, plus registry rows and caps for the new `glm-5.4` / `kimi-k3.1-pro` OpenRouter rungs. #2682 was closed unmerged.
- **Open, attended, rig-only (row 86):** the installed `~/.pi/agent/models.json` has no entry for the two new rungs. The pi preflight refuses them rather than sending uncapped requests.
- **Next ticket (row 85):** `skill:weekly-report-lookup-picks-copy-without-mission` (stapledon 153). It is in Authority and not yet reproduced.
- **Row 78:** `disk-full:rig-data-volume`. It waits on M-MISSION-WORKTREE-SLOTS closing.
- **Dev:** `edea2df77`. `launchd drivers`, `lint` and `build` are green; `test` and the Build legs were still running at record time.
- **Open tickets: 13.** Apart from row 85, every one is ruling-gated, out of Authority, or waiting on a sprint.
- **Latest release:** v1.0.0-rc.5.
- **Routing:** as configured.
  - Controller: opus.
  - Planner and executor: codex `gpt-6.2-sol` (117k + 109k tok).
  - Judge: sonnet (62k tok).
  - Designer: not needed.
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: overtaken; recommend marking it superseded.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Next:** row 85; row 78 once its sprint closes; D-FLEET-53 once answered; the codex-lane `completed_at` fix, attended.
- **Evidence:** [log](fleet-mission-log.md), [iteration183/](fleet-mission-evidence/iteration183/).

# Fleet mission dashboard — iteration 190

Updated 2026-12-11; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: NONE, record only.** Nothing has changed since 189: the 12 open tickets, the four OPEN rows and the directives (0 on #2670) are the same. 189's record PR #2701 merged as `19863f735`.
- **Independent judge (sonnet): NONE, about 85%.** None of the 12 tickets is workable. Its strongest objection (`ci:distinct-build-test-failures` might hide a fleet-owned file) was checked first-hand: its tests sit in `cmd/ailang`, `internal/daemon` and `internal/run`, outside Authority.
- **Dev CI:** required contexts green at `62f080718`. **New non-required red:** `govulncheck`, since `0b83b0a5d`. 5 reachable advisories (GO-2026-7037/7039/7049/7051/7052); the fix is Go 1.26.12 + `golang.org/x/net` v0.64.0, outside fleet Authority. Handed to Mark (`user` inbox); V1, the owner, is disabled.
- **Row 78:** `disk-full:rig-data-volume`. Waits on M-MISSION-WORKTREE-SLOTS closing (still `in_progress`; M4 `passes` null until one real fire per mission is observed).
- **Open tickets: 12.** Every one is ruling-gated, out of Authority, attended-fixed, or waiting on a sprint.
- **Latest release:** v1.0.0.
- **Routing:** as configured.
  - Controller: opus.
  - Judge: sonnet (62k tok).
  - Designer, planner, executor: not needed (no pick).
- **Quota posture:** metered spend $0.
- **Harness share (last 20 log headlines):** 7/20. For the fleet, harness work is its product work.
- **Parked on Mark:**
  - D-FLEET-44: HOME-search design.
  - D-FLEET-45: the idle-record degraded bar.
  - D-FLEET-52: required dev reds inside fleet write scope. Its case has cleared attended; the row stays OPEN.
  - D-FLEET-53: resolving live-but-commitless tickets. Default B.
- **Idle record:** NOT recorded this fire. The driver could not resolve required context `docs-gate` over its 8-commit dev lookback (docs-gate runs only on docs-path pushes), so fleet fires run in full until one lands. Reported to Mark; the fleet cannot file its own ticket.
- **Next fire:** row 78 once its sprint closes, or any of D-FLEET-44/45/52/53 once answered. Otherwise idle.
- **Evidence:** [log](fleet-mission-log.md), [iteration190/](fleet-mission-evidence/iteration190/).

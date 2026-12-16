# Fleet mission dashboard — iteration 201

Updated 2026-12-16; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (the week of 2026-12-14).

- **Outcome: HARNESS, row 91 LANDED.** D-FLEET-55 = A is built (PR #2813).
  - When the shared mission Go cache is at or above 40 GiB, one fire trims regular cache entries older than 72 h, under a non-blocking cache-wide lock. Every pass logs `mission GOCACHE trim:` lines, and a failure or a remaining breach notifies once per day.
  - The real cache is ~70 GiB with ~61k entries 72 h or older, so the first post-merge fleet fire should trim.
- **Found and fixed on the way:** `test_mission_routing.sh` D2 was sourcing the driver's fire-env block under the real HOME. Every `make test-launchd-drivers` on the rig therefore opened the real `~/.ailang/state/mission-gocache.lock` and measured the real cache. Nothing was deleted. Fixed in the same PR.
- **Independent judges (sonnet; the generator was codex sol):** round 1 PASS 89, round 2 PASS 88, 0 blocking.
- **Open:** 1 ticket (`ci:pipeline-package-timeout`, out of Authority, with V1). Re-measured: `internal/pipeline` peaked at 89% of the 660 s budget in the last 6 dev runs, with no timeout.
- **Watch:**
  - The first real fire's `mission GOCACHE trim: trigger=cap …` and `result=` lines in the fleet driver log: elapsed time, how much was freed, and whether `remaining=yes`.
  - Judge survivors m13 (same-device filter), m19 (pre-find root re-check) and m26 (multi-line find output) are follow-up candidates.
- **Skill drift:** none. The running mission-control skill matches origin/dev on all 14 files.
- **Latest release:** v1.0.2.
- **Routing:** as configured. Planner astra, executor sol (2 runs), evaluator sonnet (2 rounds). The designer was not needed because the doc was already ruled.
- **Quota posture:** metered $0. Buckets: codex (3 runs, ~336k tok) and claude.
- **Parked on Mark:**
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now. B, the default, makes no change.
- **Next fire:** watch the first trim; row 94 re-measure; D-FLEET-56.
- **Evidence:** [log](fleet-mission-log.md), [iteration201/](fleet-mission-evidence/iteration201/).

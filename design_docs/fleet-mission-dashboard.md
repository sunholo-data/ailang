# Fleet mission dashboard — iteration 193

Updated 2026-12-12; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: DELIVERED.** Ticket `disk:rig-data-volume-94pct-mission-gocache-at-cap`:
  - One-off clean (needs no ruling): a 72-hour age trim of the mission Go cache, 39.8 → 11.6 GiB. Volume 94.8 → 123.1 GiB free.
  - The bounded policy went to Mark as **D-FLEET-55** ([doc](planned/v1_0_1/m-fleet-mission-gocache-bound.md)).
  - The ticket is resolved once the record PR merges.
- **New ask, D-FLEET-55:** may the driver age-trim the mission Go cache, amending D3's "never auto-cleaned"?
  - A (recommended): delete files 72 h or older when the cache reaches 40 GiB, under a cache-wide lock, bounded and logged. Cap only, no free-space floor.
  - B: `go clean -cache` at the cap.
  - C: D3 as ratified. This is the default.
  - Note: A bounds the cache, not the volume. It would not have fired at the ticket's own 39.8 GiB reading.
- **Quorum:** BLOCKED r1 and r2 at N-1 (kimi and glm unreachable). The round-2 fixes were applied under the narrow-refinement carve-out.
- **Independent judge (sonnet): PASS 82.** Its five non-blocking fixes were applied.
- **Open tickets:** 2, which drops to 1 after the resolve.
  - Row 87 (idle pre-check): PARKED on D-FLEET-54.
- **Dev CI:** 19 checks green at `87e53fe5b`.
- **Latest release:** v1.0.0.
- **Routing:** as configured.
  - Controller: opus.
  - Designer: `codex:gpt-6.2-sol` (rotation), one doc plus one revision.
  - Quorum: fable (`claude -p`) and gemini-4-neon.
  - Judge: sonnet.
  - Planner and executor: not reached, because the build is ruling-gated.
- **Quota posture:** metered about $0.07 (quorum). Buckets: codex, claude.
- **Routing flag:** the routing-models check names `gpt-6.3-astra`, the benched author-vendor seat. It did not run.
- **Harness share (last 20 log headlines):** 9/20.
- **Parked on Mark:** D-FLEET-54 and D-FLEET-55.
- **Next fire:** row 87 once D-FLEET-54 is answered. The D-FLEET-55 build once A is ruled. Otherwise idle.
- **Evidence:** [log](fleet-mission-log.md), [iteration193/](fleet-mission-evidence/iteration193/).

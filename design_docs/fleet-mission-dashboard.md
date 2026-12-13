# Fleet mission dashboard — iteration 198

Updated 2026-12-13; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: LANDED.** `probe-false-green:pi-ollama-429-rc0` (stapledon 169) → [#2731](https://github.com/sunholo-data/ailang/pull/2731) `5c12e906f`. Ticket resolved.
  - pi exits 0 when the provider refuses (429 usage limit, 401 key, 423 rig lease); the lane probe used to read that as usable.
  - The probe now reads pi's output through the runner's own reader (one shared `lib/pi-provider-error.sh`) and returns 2 (unusable). Rc 75 stays the ration gate's.
  - Verified on the real wire: the done-gate dry runs hit Ollama Cloud's live weekly-limit 429 and advanced the chain.
- **Independent judge (opus): PASS 91**, 0 blocking. Its strongest surviving mutant (the 124 timeout contract) is now killed by a new arm.
- **Open:** no tickets. Row 91 (D-FLEET-55 = A cache age-trim build, no ticket) is next. The mission GOCACHE notice reads 43 GB (threshold 40).
- **Expect:** 401/423 refusals behind rc 0 now appear as dead lanes in driver notices.
- **Latest release:** v1.0.0.
- **Routing:** degraded. Codex lanes over daily ration (rc 75) → planner opus, executor `claude:claude-sonnet-5-5`; judge opus (resolver reroute; openrouter also over ration, so no cross-vendor judge).
- **Quota posture:** metered $0. Bucket: claude only. codex, openrouter and google over ration; Ollama Cloud at its weekly limit (measured live).
- **Parked on Mark:**
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now; B, the default, makes no change.
- **Next fire:** row 91.
- **Evidence:** [log](fleet-mission-log.md), [iteration198/](fleet-mission-evidence/iteration198/).

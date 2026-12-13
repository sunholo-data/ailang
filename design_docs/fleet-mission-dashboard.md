# Fleet mission dashboard — iteration 197

Updated 2026-12-13; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2670 this week).

- **Outcome: LANDED.** `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (Mark's 12-11 ask) → [#2729](https://github.com/sunholo-data/ailang/pull/2729) `a3f3d261d`, building Mark's ruling D-FLEET-54 = A. Ticket resolved.
  - The fleet idle record now lasts 7 days; product missions keep 24 h.
  - dev's required checks are hashed only while a `fleet/*` PR is open.
  - An expired record whose inputs are unchanged runs a 20-minute sonnet re-screen instead of a full opus fire.
- **But it does nothing yet.** Gate 5 records a fleet NONE only when no role fell back. With codex over its daily ration, every fleet fire falls back, so no record exists to idle on. New ask **D-FLEET-56**.
- **Independent judge (opus): PASS 91**, 0 blocking. Its surviving mutant m6 is now killed by a new arm.
- **Open:** row 90 `probe-false-green:pi-ollama-429-rc0` (stapledon 169) is NEXT; row 91 is the D-FLEET-55 = A cache age-trim build.
- **Dev CI:** green at `a155525b4`. PR #2729 had 24/24 checks green; the merge's run is in the log.
- **Latest release:** v1.0.0.
- **Routing:** degraded. The codex lanes are over their daily ration (rc 75), so the planner went to opus and the executor to `claude:claude-sonnet-5-5`. The judge was opus (resolver reroute); openrouter is also over ration, so no cross-vendor judge was available.
- **Quota posture:** metered $0. Bucket: claude only. codex, openrouter and google are over ration.
- **Parked on Mark:**
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now; B, the default, makes no change.
- **Acknowledged:** D-FLEET-54 = A and D-FLEET-55 = A (attended 12-13).
- **Next fire:** row 90, then row 91.
- **Evidence:** [log](fleet-mission-log.md), [iteration197/](fleet-mission-evidence/iteration197/).

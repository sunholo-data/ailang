# Fleet mission dashboard — iteration 199

Updated 2026-12-15; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (rotated this fire; the week of 2026-12-14).

- **Outcome: LANDED.** `prune:iter-state-deletes-live-plan-scratch` (world 535) → [#2758](https://github.com/sunholo-data/ailang/pull/2758) `742e731f3`. Ticket resolved.
  - The driver deletes old `~/.ailang/state/<mission>-iter<N>/` dirs at each fire's start. It judged age by the dir's own mtime, which reading the dir never moves, so world's live S2 plan lost its scratch.
  - A mission can now `touch <iter-dir>/.mission-keep`. That holds the dir for 72 h from the last touch, for at most 2 marked dirs per mission. Both bounds keep the 12-04 disk-full failure from coming back.
- **Independent judge (opus): PASS 92**, 0 blocking. It fuzzed old against new: 0 violations in 200 trials. Two of its non-blocking findings are closed in `bf0607aca`.
- **Skill edit:** mission-loop-change now says a fleet fire must dry-run an idle sibling, and that the dry run stops before the fire-env block.
- **Open:** no tickets. Row 91 (D-FLEET-55 = A cache age-trim build, no ticket) is next.
- **Watch:** the running mission-control skill (main checkout) is 95 commits behind origin/dev, so the last two fires' skill fixes are not live there yet. That needs an attended reconcile.
- **Latest release:** v1.0.0.
- **Routing:** degraded. Codex lanes over daily ration (rc 75) → planner opus, executor `claude:claude-sonnet-5-5`; judge opus (resolver reroute; openrouter over ration, so no cross-vendor judge).
- **Quota posture:** metered $0. Bucket: claude only. codex and openrouter over ration at fire start.
- **Parked on Mark:**
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now; B, the default, makes no change.
- **Next fire:** row 91.
- **Evidence:** [log](fleet-mission-log.md), [iteration199/](fleet-mission-evidence/iteration199/).

# Fleet mission dashboard — iteration 156

Updated 2026-11-30; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: pick NONE [ADMIN].** Nothing was routable for a build this fire.
  - `disk-full:rig-data-volume` (155's Next) was fixed **attended**. Worktree slots M3 `74c1768e5` gives missions their own Go cache with a 40 GB notice, and M4 `ecc81d3c4` reuses slot paths. An attended `go clean -cache` ran at 08:58.
    - The disk now has 201 GiB free; the shared go-build cache is 25 G (was 219 G), and the mission cache is 14 G.
    - The ticket joins the D-FLEET-46 class (row 78).
  - New ticket `ci:sonar-new-code-coverage-agy` (triage 66): 28 of its 31 uncovered lines belong to the attended agy keychain work, outside fleet Authority. Parked as row 79.
- **Weekly sweep:** 0 harness-scope orphans of 89 open issues.
- **Independent judge (sonnet):** NONE, 70%. Strongest objection: D-FLEET-50's test fix could be built as a draft.
- **Latest release: v1.0.0-rc.1 (`58f045ba6`).**
- **Dev `5e4f111f5`:** required checks green; launchd and macOS builds were still queued at record time. SonarCloud (not required) is red.
- **Open tickets: 21.** 12 sit in the D-FLEET-46 class, 1 waits on D-FLEET-45 and 1 on D-FLEET-44. The rest are outside fleet Authority or held.
- **Routing:**
  - Controller: opus.
  - Judge: sonnet on the Agent tool (65.8k tok).
  - Designer, planner and executor: not spawned (no build). Undegraded fire.
- **Cost:** metered $0.
- **Parked on Mark:**
  - **D-FLEET-51:** now overtaken. The cache was cleared attended, and D3 rules out loop auto-clean. Recommend marking it superseded.
  - **D-FLEET-50:** may the fleet fix the self-found `test_mission_base.sh` leak without a ticket? Recommendation A.
  - **D-FLEET-46:** resolve the attended-fix tickets (A); now 9 named plus 3 by analogy.
  - D-FLEET-49 (fleet idle fingerprint), D-FLEET-45 (A-lite) and D-FLEET-44 are unchanged. D-FLEET-48 is moot.
- **Next:** pick NONE unless a ruling or a new in-scope ticket arrives.
- **Evidence:** [log](fleet-mission-log.md), [iteration156/](fleet-mission-evidence/iteration156/).

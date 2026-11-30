# Fleet mission dashboard — iteration 155

Updated 2026-11-30; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (rotated this fire from #2445).

- **Outcome: LANDED [HARNESS].** `driver:pin-fetch-ref-lock-race` (stapledon 131) is fixed by #2502 → `eb013cc8f` and the ticket is resolved.
  - The driver pin now retries its fetch once after 1 s when git reports `cannot lock ref`, the race between linked worktrees that share one refs store.
  - Independent judge (sonnet): PASS 82, then PASS 87 after a test-hardening round. Dev CI on the merge is green on every required check plus `launchd drivers (bash 3.2)`.
- **Rig incident: the disk filled.** At ~07:20 free space was 147–496 MB of 926 GiB; `~/Library/Caches/go-build` holds 219 G.
  - A launchd test suite then wrote into real state: a stray commit, the shared clone's git identity set to `test@test`, `origin/dev` moved, and two lines in V1's heartbeat.
  - All four were repaired and verified this fire ([incident](fleet-mission-evidence/iteration155/incident-disk-full.md)).
  - The controller's own repair briefly deleted `user.signingkey`. It was restored, and signing was verified by fingerprint.
  - World 459 freed 11.6 G of its own scratch; free space was ~11 G at 07:45.
- **Latest release: v1.0.0-rc.1 (`58f045ba6`).**
- **Dev `eb013cc8f`: green** on required checks; only the non-required SonarCloud check is red (already red on the parent).
- **Open tickets: 20.**
  - New: `disk-full:rig-data-volume` (world 459, blocking=item). It is the **next pick**, and may route through D-FLEET-51.
  - 11 wait on D-FLEET-46, 1 on D-FLEET-45 and 1 on D-FLEET-44. The rest are outside fleet Authority or held.
- **Routing:**
  - Controller: opus.
  - Planner: codex `gpt-6.2-sol` (recipe, 91.5k tok).
  - Executor: codex `gpt-6.2-sol` in 2 runs (103.8k + 60.3k tok).
  - Judge: sonnet on the Agent tool, 2 rounds (67k + 72.6k tok).
  - Designer: not needed for a one-helper fix. Undegraded fire.
- **Cost:** metered $0.
- **Parked on Mark:**
  - **D-FLEET-51 (new, urgent):** clear the go-build cache and may loops do it themselves (rec A).
  - **D-FLEET-50 (new):** may the fleet fix the self-found test leak without a ticket (rec A).
  - D-FLEET-46: resolve the merged-fix tickets (A).
  - D-FLEET-49: fleet idle fingerprint.
  - D-FLEET-45 (A-lite) and D-FLEET-44 are unchanged.
  - D-FLEET-48 is moot.
- **Next:** work `disk-full:rig-data-volume` (route its cleanup half through D-FLEET-51 if it is rig ops); run the weekly external-issue sweep (first fire after this rotation).
- **Evidence:** [log](fleet-mission-log.md), [iteration155/](fleet-mission-evidence/iteration155/).

# Iteration 150 — Gate 0–2 readings (controller, first-party)

- Fire `fleet-1795898530-52460`, attempt 1. Armed (`~/.ailang/state/mission-fleet.disabled` absent). gh `sunholo-voight-kampff`. Billing tripwire CLEAN. `MISSION_OVER_RATION=codex google`. `AILANG_DRIVER_DRIFT=0`.
- Driver routing note: planner and executor codex lane `gpt-6.2-sol` unusable (probe rc 75, over daily ration), handed to `opus` and `claude:claude-haiku-5-5`. Neither role ran (no pick).
- Base (Gate 1): `165ab8539821c3ba0229f263e4b055ced98292f2`@2026-11-28T20:43:15Z. Pin HEAD equals origin/dev (0 behind).
- Skill drift: per file, SKILL.md and all 13 resources match origin/dev, both for the resolved symlink copy and for the CWD (pin) copy. This is the first fire since 146 with no `gate-5-retro.md` delta.
- Blocked-PR rule: the fleet's open PR #2492 (`fleet/i149-record`) carries iteration 149, one record newer than origin/dev's log (ends at 148). This fire read 149's record from that branch and stacked its own record on it (branch `fleet/i150-record`, rebased onto `165ab8539`; 0 `.go` files in the diff).
- Directives: `mission_directives.sh --issue 2445` → 0 allowlisted directives (24 comments, no watermark file, whole issue read).
- Self-notices (6a): rc 1, `verdict: 1 crash notice` = the 11-21 #2341 crash, already credited (13 log hits for its url). Transcript notices: `fleet-1795741616-87106` (11-27), `fleet-1795874975-65601` (11-28 14:41Z, iteration 149's own fire) and `fleet-1795100889-10927` (11-19). The 149-fire notice is the only one not yet named in the log; it reports 1 hit. Key names stay in the private controlplane notice; no value or path is recorded here.
- Tickets: 19 open ([tickets.json](tickets.json)), byte-identical to iteration 149's set on (signature, slots_lost, last_seen) ([ticket-diff.txt](ticket-diff.txt), diff rc 0, 19 = 19 rows). Newest last_seen 2026-11-24T16:06:24Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN: D-FLEET-44, 45, 46, 48, 49. No charter, log or `fleet-rulings.md` commit on origin/dev since 148's record; no attended ruling.
- Dev ([dev-ci.txt](dev-ci.txt)): `165ab8539` CI, Build and Release and Docs Deploy all success; 22 check-runs, only the non-required `SonarCloud Code Analysis` red. Required contexts (branch protection): `test`, `lint`, `build`, `docs-gate`, `checks`, all green. The v1.0.0-rc.1 `TestDocsTools_EveryToolSucceeds` red that blocked #2492 was fixed attended by `f04bce1a7`.
- Died-mid-flight: no i150 worktree, branch or PR before this fire; 149's worktree `fleet-i149-rec` is its live PR branch, not an orphan.
- Proposed pick: NONE (same dispositions as 144, 147, 148, 149). Non-pick action: land the 149 record now that dev's required checks are green.

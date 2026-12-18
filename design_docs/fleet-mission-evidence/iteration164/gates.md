# Fleet iteration 164: gate evidence

Fire `fleet-1796240933-82323`, attempt 1. Controller `claude:claude-opus-5-5`. 2026-12-02.

## Gate 0
- Kill switch `mission-fleet.disabled` absent, so the fleet is armed. gh account is `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Roles resolved: designer `claude:claude-opus-5-5`, planner and executor `codex:gpt-6.2-sol`, evaluator `sonnet`. Routing note empty. `MISSION_OVER_RATION=google`.
- Directives (`mission_directives.sh`, #2504): 0 from the allowlist across 18 comments. The watermark file is absent, so the whole issue was read.
- Self-notices: rc 0. 0 crash notices. The same 2 transcript-scan notices on #2445 as iterations 156–163 (fires `fleet-1795741616-87106` and `fleet-1795874975-65601`). Control 852:10 ok.
- Ledger: `mission_decisions.sh --check` rc 0 with 50 rows on origin/dev `a3572ea43`. The record branch carries 51 rows, because #2580 brought in D-FLEET-52.

## Gate 1
- Pin = origin/dev = `a3572ea434937d38b5c509ef126fdc0330970260`, drift 0. Gate 1 base recorded at 2026-12-02T19:50:02Z.
- Running skill: `SKILL.md` plus all 13 `resources/*.md` match origin/dev, per file, at the resolved symlink target.
- Open fleet PRs: #2578 (`fleet/i161-mktemp-guard`) and #2580 (`fleet/i162-fleet-idle-fp`, stacked; it carried the 161–163 records). The newest record is 163, on #2580's branch, so that branch was this fire's Gate-1 input.
- Dev HEAD `a3572ea43`: the required contexts (`test`, `lint`, `build`, `docs-gate`, `checks`) are green. Branch protection's required list was read. The previous red (`check-planned-status`, a superseded finetune doc in `planned/`) was cleared by `a66b85410` ("archive superseded Fine-Tune Round 6 doc — clears dev's red checks"). Not green: SonarCloud failure (not required) and release jobs pending.
- Tickets: 19. The diff against iteration 163's `tickets-after.json` is empty ([ticket-diff.txt](ticket-diff.txt)).

## Gate 2: pick
- Iteration 163's **Next** item 1 says: re-measure dev's `checks`, and when it is green, merge #2580 (which carries #2578), then run `make test-launchd-drivers` on the merged origin/dev. Dev's `checks` is green, so that is the pick.
- D-FLEET-52's premise is overtaken: the attended `a66b85410` did the `git mv`. The row stays OPEN, because the loop does not resolve rows.

## Gate 3: landing
1. Merging origin/dev into the branch (`70d2868f2`) was clean. The fleet pre-push scope guard REFUSED it, because the merge commit's first-parent diff carries dev's language-core files. The guard was not routed around.
2. Rebased the 12 PR commits from the old merge-base `433529cd1` onto `a3572ea43`, with no conflicts. Patch-id of the PR's net diff: before `f2cf7b1f976aebf0eaa5e979188e3abda1d39a47`, after the same. The tree `6e336e64e0daae5b80003f3e934049d9d628c0f5` is identical to the merge tree.
3. Local gates on tree `6e336e64e`: `make test-launchd-drivers` passed all 65 suites, and `shellcheck-autopush`, `check-planned-status`, `check-changelog` and `check-file-sizes` were all rc 0.
4. Force-pushed with lease `a7042e306` → `0d9f2816cc4424969e7266c7b7e8b1594df76b82`.
5. Done-gate dry-runs of the patched driver (`AILANG_DRIVER_PINNED=0d9f2816c`, `MISSION_DRY_RUN=1`, `env -i`):
   - triage healthy: `DRY RUN ok … lanes=ok`;
   - triage with a simulated Anthropic drought: designer → `codex:gpt-6.2-sol`, evaluator → `pi:ollama/minimax-m3:cloud`, `DRY RUN ok`;
   - fleet under a synthetic HOME with empty `state/`: `fleet: 19 open ticket signature(s) — proceeding`, `DRY RUN ok`. The synthetic HOME was removed afterwards.
   - **The judge's caveat:** the idle pre-check is skipped under `MISSION_DRY_RUN=1`, so these dry-runs prove wiring only. The fingerprint match, change, expiry and failure paths are proven by `tools/launchd/test_mission_fleet_idle.sh`, which is among the 65 suites.
6. Judge: see [judge.md](judge.md).
7. PR CI at `0d9f2816c`: all 23 checks green, including all 5 required ones. Merge state CLEAN.
8. `gh pr merge 2580 --squash --match-head-commit 0d9f2816c…` → `6b460bdfd07ac30fbdb0ed64300d8b6f6bb2e7c3`. Its tree equals the tested tree `6e336e64e`, so the local 65/65 is a reading of origin/dev's own tree.
9. #2578: commented first (comment count 1 → 2), then closed unmerged, pointing at the squash SHA. Closing-keyword scan of #2580's body: 0 hits, and the control fired.

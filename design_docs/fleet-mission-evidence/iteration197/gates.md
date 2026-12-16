# Iteration 197 — controller gates (fleet, unattended, 2026-12-13)

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled`: armed. gh `sunholo-voight-kampff`. Billing tripwire: CLEAN.
- Directives: `mission_directives.sh --issue 2670` → 0 allowlisted in 20 comments (watermark file absent → whole-issue read).
- Self-notices (`mission_gate0_self_notices.sh`, control 852:10 ok): the same two #2504 crash notices (rc 143 at 12-05T17:29Z, rc 1 at 12-07T04:21Z), already credited at 175 and 180. 0 transcript notices.
- Ledger: `mission_decisions.sh --check` valid, 54 rows, 0 OPEN. Attended `57c5e37e2` (2026-12-13 09:20 +0100, direct push, no PR) resolved D-FLEET-54 = A and D-FLEET-55 = A. `mission_ledger_provenance.sh` reads `verdict=fleet` for both (bot identity, not `mission_answer.sh --commit`). Treated as attended, as at iteration 192: no fleet fire ran between 196's end (~04:56 local) and this fire; the commit carries the attended stamp and has no PR.

## Gate 1
- Skill drift (resolved symlink target vs origin/dev, per file): SKILL.md same; 10 of 13 resources same; DIFF gate-2-pick.md, gate-3-route.md, gate-4-record.md. All three deltas are codex model names only (running copy names gpt-6.2-astra/gpt-6.2-sol where origin names gpt-6.3-astra). Followed the resolved copy; no rule this fire depended on differs. Main checkout drift: 80 commits behind origin/dev (driver-reported).
- Pin CWD = origin/dev `a155525b4`; Gate 1 base `a155525b44addca35967351a03b7be195b5d3ff4`@2026-12-13T09:59:11Z.
- Dev check-runs at `a155525b4`: 19, none red. No open `fleet/` PR.
- Open tickets: 2 — `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (row 87) and `probe-false-green:pi-ollama-429-rc0` (row 90).

## Gate 2
- Pick: row 87, unparked by the attended D-FLEET-54 = A ruling (a human answer to a parked item makes it the pick). Policy class now ruled, so the build is admissible.
- Quorum-at-pick skipped: the doc's quorum rounds (r1, r2 BLOCKED) were on cause 3, which the ruling dropped; the build scope IS the ruling's text, which a quorum cannot re-litigate.

## Gate 3
- Resolver: designer `recipe claude:claude-opus-5-5 declared:provider-pin` (not spawned); planner `agent-tool opus fail-closed:env-pin`; executor `recipe claude:claude-sonnet-5-5 declared:provider-pin`; evaluator `reroute opus generator-equals-judge`.
- Executor probe `mission_scoped_run.sh claude-role -- claude-sub -p --model claude-sonnet-5-5` → rc 0 `ok`.
- Controller checks: worktree code byte-identical to the planner's prototype; `.snap/M1` byte-identical to the M1 prototype; the PROVENANCE fixture command regenerates `prs-fleet.json` byte-identically; M1 alone: fleet suite 14 PASS, product 3 PASS; final tree sha256 manifest restored OK after the M1 commit.
- `make test-launchd-drivers` on `ace3b191f`: rc 0, `run-suites: all 66 suites passed`, 0 `--- FAIL`.
- `test_mission_idle_fingerprint.sh --mutations`: rc 0, 39 KILLED, 0 SURVIVED.
- Dry runs: the fleet profile yields to this fire's own overlap guard (`previous iteration still running` — instrument failure, not a verdict). Under the stapledon profile: healthy `DRY RUN ok … lanes=DEGRADED(2)` (codex over ration), degraded (`codex:bogus`) `DRY RUN ok … lanes=DEGRADED(4)`.
- Judge follow-up: survivor m6 (future `at=` → 86401) killed by the new arm `future at= expires to a re-screen` on a scratch copy (rc 1, that arm's FAIL line); real tree 20 PASS.
- Secret scan of all 15 published files: `verdict=clean hits=0 control=ok`; PR body likewise.

## Gate 3b
- PR #2729 at `a5650c64d`: 24 check-runs, 0 failing, MERGEABLE/CLEAN → merged `a3f3d261d1479111d4eaf967eaf8e7a7d500bf78`.
- Dev CI on the merge commit: see `ci-dev.txt`.

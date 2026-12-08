# Iteration 182 — gates (2026-12-08)

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled`: armed. gh `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Skill: SKILL.md + 13 `resources/*.md` byte-identical to origin/dev at the resolved symlink target; pin = origin/dev `376c6b7b0` (drift 0).
- Directives: #2670 0 allowlisted of 4 comments; #2504 (prev) 0 allowlisted of 38. No watermark files (absent = whole-issue read).
- Self-notices: rc 1, the same two crash notices on #2504, both already credited (12-05 17:29Z rc=143 → iteration 174, at 175; 12-07 04:21Z rc=1 → iteration 179, at 180). Control 852:10 ok. 0 transcript notices.

## Gate 1
- Gate 1 base `376c6b7b0cc815b3047a08945419e88603f136fc` @ 2026-12-08T02:23:06Z.
- Open fleet PRs: none.
- Dev `376c6b7b0`: 14 check-runs, none not-green. `CI` success. `Build and Release` on the dev push: run 47900353333 `queued` since 19:23Z (about 7 h, 0 jobs), and run 47905775641 `startup_failure` with 0 jobs at 19:57Z. No step ran, so this is the provider, not code. The CI push run also sat queued, and a 20:20Z `workflow_dispatch` CI run passed. Dependabot auto-merge `startup_failure` on every PR is a standing pattern. V1 owns repo reds; recorded, not picked.
- Ledger valid; OPEN D-FLEET-44, 45, 52, 53, unchanged.
- Tickets: 14 open (12 after 181, plus 2 new): `skill:weekly-report-lookup-picks-copy-without-mission` (stapledon 153, 12-07 22:40Z) and `recipe:codex-role-gocache-not-forwarded` (world 494, 12-07 23:30Z).

## Gate 2
- Pick: `recipe:codex-role-gocache-not-forwarded`. Tied with the other new ticket at 1 slot lost. Tie-break: this one cost a measured judge FAIL 67 in World 494 and hits the fleet's own codex planner and executor. The weekly-report ticket had a working workaround.
- Admissible: `tools/launchd/**` and `.claude/skills/mission-*/**`. Mechanical env forwarding: not routing, lane order, quota or billing, so not HD-2a.
- Reproduced first-party at `376c6b7b0`: `mc_codex_env_args` with GOCACHE and GOMODCACHE exported gives `forwarded=51` and neither name in argv. Inside `codex sandbox` with those args, `GOCACHE=UNSET GOMODCACHE=UNSET`, and `go env GOCACHE` = `~/Library/Caches/go-build`; outside it is `~/.cache/ailang-mission-go`.

## Gate 3 — baselines on pristine `376c6b7b0`
- `test_codex_controller_env.sh` rc 0, `passed=18 failed=0 skipped=0` (5 s).
- `bash -n` and `shellcheck -x` rc 0 on both shell files, so the gate is rc 0.
- `make check-changelog` rc 0. `test_secrets_scope_dry_run.sh` rc 0.

## Gate 3 — controller re-verification outside the sandbox, commit `993b21ae5`
- `.agents/skills/mission-control/resources/gate-3-route.md` synced from `.claude/`; `cmp` clean.
- `test_codex_controller_env.sh` rc 0, `passed=24 failed=0 skipped=0` (8 s). Codex off PATH: rc 0, `passed=18 failed=0 skipped=4`.
- `bash -n` and `shellcheck -x` rc 0 on both shell files.
- Mutation: a scratch copy of `tools/` with the helper at base. The new suite is rc 1, `passed=21 failed=3`: argv, go-cache-e2e forwarding, mutation-drop-gocache.
- Ticket end to end: with the fixed helper, inside `codex sandbox`, `go env GOCACHE` = `~/.cache/ailang-mission-go` and `go env GOMODCACHE` = `~/go/pkg/mod`, rc 0.
- `make test-launchd-drivers` rc 0, `run-suites: all 65 suites passed` (470 s).
- Done-gate dry-runs (driver at `993b21ae5`, `AILANG_DRIVER_PINNED` set, `MISSION_PROFILE=stapledon`, idle and armed: no kill switch, no pidfile):
  - healthy rc 0, `lanes=ok`, `DRY RUN ok` (45 s)
  - degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) rc 0, `lanes=DEGRADED(1)`, executor handed to `claude:claude-haiku-5-5`, `DRY RUN ok` (50 s)
  - no stapledon pidfile written; idle fingerprint sha1 `2330c789…` unchanged.
- Executor in-sandbox: the 6 real-codex arms were UNINFORMATIVE UNDER SANDBOX (`sandbox-exec: sandbox_apply: Operation not permitted`, a nested sandbox). The executor labelled them as such and did not alter them.

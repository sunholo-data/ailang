# Iteration 184 — controller gates (outside any sandbox)

Base `b79857dc7ad33172c375375493e694341f006c74` (Gate 1, 2026-12-08T16:33:49Z). Branch `fleet/i184-weekly-opener`, commit `c82331f8a`. PR #2689.

## Preflight / observe
- Kill switch armed; gh `sunholo-voight-kampff`; billing tripwire CLEAN.
- Skill: SKILL.md and all 13 `resources/*.md` match origin/dev per file, at the resolved symlink target and the CWD copy.
- Directives: 0 allowlisted on #2670 (6 comments); watermark file absent (no directive ever marked).
- Self-notices rc 1 on the two crash notices already credited at iterations 175 and 180; 0 transcript notices.
- Dev `b79857dc7` (docs-only commit; parent `d4b923dfa` green): `test` failed `TestIsolationEnvAndWriteAudit` (`tools/downstream`), `Build macos-latest` failed `TestRuntimeNestedStopUsesRemainingDeadline` (`internal/effects`). Local `go test ./tools/downstream -run TestIsolationEnvAndWriteAudit -count=20` rc 0. Failed jobs re-run: both runs `success` on attempt 2. Flakes; neither path in fleet Authority.

## Reproduction (real rig copies, `python3 <copy> --mission <m>`)
| copy | `--help` has `--mission` | stapledon | fleet | v1 |
|---|---|---|---|---|
| driver pin | yes | rc 0, 2953 B | rc 0, 2083 B | rc 0, 2166 B |
| `ailang-motoko` checkout | yes | rc 1, 0 B | rc 1, 0 B | rc 0, 2128 B |
| `ailang` checkout | yes | rc 0, 2953 B | rc 0, 2083 B | rc 0, 2166 B |

End to end, snippet extracted from the skill file, CWD without `tools/`, real `$HOME`, stub `gh`, `MISSION_NAME=stapledon`, `MISSION_DRIVER_ROOT`=pin:
- base snippet: rc 0, NOT POSTED ("weekly report generated but did not post (non-fatal)").
- new snippet: rc 0, POSTED 2938 B, first line `# Mission \`stapledon\` — weekly report`.

## Baselines on pristine `b79857dc7`
- `make check-changelog` rc 0; `test_agents_skills_sync.sh` 7/0; shellcheck present.
- `make test-launchd-drivers`: 64/65; the one red is `tools/eval/test_motoko_connection_probe.sh` "bound derivation: fork rate 90/s … instrument failure, not a verdict" (ran concurrently with the codex executor; known load-sensitive arm). It passed in the post-fix run below.

## Post-fix, commit `c82331f8a`
- `.agents` mirror: `cmp` rc 0.
- `/bin/bash scripts/test_mission_weekly_opener.sh`: rc 0, `8 passed, 0 failed`, `MUTANT RED b`.
- `bash -n` rc 0; `shellcheck -x` rc 0; `make check-changelog` rc 0; `test_agents_skills_sync.sh` 7/0.
- Controller mutation (judge slot, restored by `cp`): drop the `MISSION_DRIVER_ROOT` candidate → `FAIL a: expected body from pinned reporter`, rc 1.
- `make test-launchd-drivers`: `run-suites: all 66 suites passed` (wall 524 s; new suite 5 s).
- Dry-runs under the idle, armed stapledon profile, `AILANG_DRIVER_PINNED=c82331f8a…`: healthy rc 0 `lanes=ok`, `DRY RUN ok: mission=stapledon`; degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) rc 0 `lanes=DEGRADED(1)`, executor handed to `claude:claude-sonnet-5-5`. No stapledon pidfile; stapledon state listing unchanged.

## Gate 3b — PR #2689 at head `c82331f8a`
- Bounded poll (60 min cap): `REQUIRED COMPLETE … n=5 failed=[lint]`. Passing: `build`, `checks`, `test`, `docs-gate`, `launchd drivers (bash 3.2)`, `Build ubuntu/macos/windows-latest`, `test-windows`, `govulncheck`, CodeQL, SonarCloud. `mergeable` MERGEABLE, state BLOCKED.
- `lint` job 147641165487: `internal/executor/pi/args.go:103:32: use of os.Getenv forbidden … (forbidigo)`. Not in this diff. Introduced by attended `ac80fdb45` (dev head from 17:52 CET, after this branch's base `b79857dc7`). Dev's own check-runs at `ac80fdb45`: `lint` completed `failure`. Inherited through the PR merge ref, so a rebase cannot clear it.
- Handed off: controlplane `inbox_1796749745713_78ad8bc7` (payload verified by `read --peek --json`).
- Bounded dev watcher (45 min, fetch every 60 s, exits on a dev head without the `os.Getenv`): `TIMEOUT 45m: dev head ac80fdb45… still carries the os.Getenv`.
- Outcome: PR left open, blocked only on dev's required red; this record is stacked on its branch. Ticket NOT resolved (no fix commit on origin/dev yet).

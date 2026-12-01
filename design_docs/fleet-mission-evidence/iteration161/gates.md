# Fleet iteration 161 — gates

## Preflight / observe
- Kill switch `~/.ailang/state/mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing tripwire CLEAN. `MISSION_ROUTING_NOTE` empty; `MISSION_OVER_RATION=google`.
- Skill drift: `SKILL.md` and all 13 `resources/*.md` at the resolved symlink target (`~/dev/sunholo-data/ailang/.claude/skills/mission-control`) match `origin/dev` file by file. Rules read from the resolved target.
- Pin HEAD = origin/dev = `433529cd1` (Gate 1 base `433529cd1d3a6d3176410d87a0228899d4530967`@2026-12-01T21:29:56Z). No open fleet PR.
- Directives: `mission_directives.sh` on #2504 → 0 allowlisted (13 comments; no watermark file, read whole).
- Self-notices rc 0: 0 crash notices on #2504 / `-prev` #2445; control 852 got 10; the same two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`) as 156–160.
- Ledger: `mission_decisions.sh --check` rc 0, 50 rows. D-FLEET-50 RESOLVED = A (attended `9f49bbf73`), D-FLEET-49 RESOLVED = A.
- Tickets: 21 open, `ticket-diff.txt` against iteration 160 empty.
- Disk: `/System/Volumes/Data` 157 GiB free.

## Reality check at HEAD (Gate 2)
- `/bin/bash` 3.2.57: `cd /tmp; x=$(cd "" && pwd -P)` → `rc=0 x=[/private/tmp]`. So `T=$(cd "$(mktemp -d)" && pwd -P)` yields the CALLER's directory on a mktemp failure.
- Three suites paired that with an EXIT `rm -rf "$T"`: `test_mission_worktree.sh:12`, `test_mission_slots.sh:12` (+`finish()` :15), `test_mission_fire_env.sh:15` (+trap :16). `${T:?}` does not help (T non-empty).
- `test_mission_base.sh:16` `tmpdir()` unguarded (iteration 155's incident).
- Inventory ([mktemp-inventory.txt](mktemp-inventory.txt)): 63 LAUNCHD_SUITES files, 49 with `mktemp`, 99 lines, 75 with no `||`.
- Production launchd scripts already guarded except `install_coordinator.sh:228` (under `set -euo pipefail`).

## Base (`433529cd1`, exec slot, outside sandbox)
- `make test-launchd-drivers`: rc 0, 64 PASS, 0 FAIL, 555 s.
- `make check-changelog`: rc 0. ShellCheck 0.11.0.

## Candidate (outside sandbox)
- After M1 `3730b16c3`: guard suite `passed=7 failed=0`; `test_mission_base` 37 arms, `test_mission_worktree` 194/0, `test_mission_slots` 49/0, `test_mission_fire_env` 19/0 — identical to base. Real checkout's HEAD, local email (rc 1, unset) and `origin/dev` unchanged.
- After M2+M3 (tree of `57d8ebc2f`): `make test-launchd-drivers` rc 0, **65 PASS, 0 FAIL**, 414 s. Every suite that prints a count (36 of them) prints the same count as base; the only addition is `test_mktemp_guard.sh passed=11 failed=0`. Observation of the slot AND the shared clone `~/dev/sunholo-data/ailang` (HEAD, local email, origin/dev) unchanged.
- `/bin/bash -n` on 61 changed/new shell files: 0 bad. `shellcheck -S error`: rc 0. Executor's all-severity multiset comparison: 511 base → 510 candidate, 0 added.
- `make check-changelog` rc 0.
- After judge-round-1 fix `2c6f6f871`: guard suite `passed=11 failed=0`, LINT-LIVE 69 files clean; `bash -n` + `shellcheck -S error` clean on the file. Mutation drill: [controller-lint-drill.txt](controller-lint-drill.txt).
- Closing-keyword scan of both commit messages and the PR body: 0 hits (control `this fixes #1` → 1). PR body secret scan: `verdict=clean hits=0 control=ok`.

## Mutation drills (executor, run on disposable copies; judge re-ran a, b, d)
| Drill | Arm that reds |
|---|---|
| (a) raw mktemp in `test_mission_base.sh` `tmpdir` | BASE-E2E (+ LINT-LIVE) |
| (b) `T=$(cd "$(mktemp -d)" && pwd -P)` back in fire-env | FIRE-E2E ("sentinel disappeared, suite exited 0") |
| (c) helper empty-output check removed | GUARD-EMPTY |
| (d) helper caller-CWD check removed | GUARD-CWD |
| (e) empty lint file list | LINT-LIST |
| (f) raw allocation in `scripts/hooks/test_pre_push.sh` | LINT-LIVE |
| (g, controller) helper rule reverted to "any `||`" | LINT-BAD |
| (h, controller) `|| true` after the helper in `test_mission_slots.sh` | LINT-LIVE |

## Sandbox-limited (executor; UNINFORMATIVE UNDER SANDBOX, re-run outside: all PASS)
`test_mission_worktree`, `test_mission_slots`, `test_mission_fire_env`, `test_mission_pi_run_orphan_reap`, `test_mission_kill_tree`, `test_rig_watchdog_kill_tree`, `test_codex_controller_env` (`ps` / nested sandbox denied).

## Out of fleet scope, reported only
`tools/attended/test_codex_oauth_profiles.sh:5` (raw `mktemp -d` under `set -e`, then `rm -rf` trap), `tools/ci/test_require_checks.sh:9` and `scripts/test_worktree_sweep.sh:6` (status checked, output not validated), `tools/eval/test_motoko_connection_probe.sh:6`.

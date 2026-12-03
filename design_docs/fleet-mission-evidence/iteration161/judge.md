# Fleet iteration 161 — independent judge

Judge: sonnet via the Agent tool, `MISSION-ROLE: evaluator`, foreground, own worktree slot `judge-1` (detached at the sprint tip). Generator: codex `gpt-6.2-sol` (planner + two executor runs). Controller: `claude-opus-5-5`.

## Round 1 — `57d8ebc2f` — VERDICT: PASS, SCORE 88/100 (80,209 tok, 22 tool calls)

| Area | Score |
|---|---|
| Requirement fit (fail loudly, assert dir before cd, audit) | 28/30 |
| Correctness and safety of the guard | 19/20 |
| Test and lint quality | 14/20 |
| Behaviour preserved, scope, changelog | 18/20 |
| Verification | 9/10 |

Findings:
- **non-blocking (most important)**: the lint accepted any `||` after `$(mc_test_mktemp_d …)`. `|| true`, `|| :`, `|| exit 0` and `|| echo hi` all passed. Planting `T=$(mc_test_mktemp_d mission-slots) || true` in a copy of `test_mission_slots.sh` left LINT-LIVE green.
- non-blocking: end-to-end failure injection covers `test_mission_base.sh` and `test_mission_fire_env.sh` only. `test_mission_worktree.sh` and `test_mission_slots.sh` rely on the lint.
- non-blocking, out of scope: `tools/attended/test_codex_oauth_profiles.sh:5` has a raw `mktemp -d` under `set -e`, which is low risk.
- nit: `test_driver_notify.sh` gains about 25 `|| exit 1` on `run` captures, which is a tightening.
- nit: removing the guard's `[ ! -d ]` check leaves GUARD-MISSING green, because the `cd` check catches the same case. The check is redundant, so this is not a gap.

Drills re-run by the judge on a non-git scratch copy, through the harness:
- (a): BASE-E2E and LINT-LIVE red.
- (b): FIRE-E2E red with "sentinel disappeared, suite exited 0", which reproduces the incident inside the sentinel.
- (d): GUARD-CWD red.
- Own raw `|| exit 0` probe: caught.
- Own helper `|| true` probe: **survived**.

Audit re-run: the only raw `mktemp` left is in 3 out-of-scope files. All 121 helper call sites carry `|| exit N` or `|| return 1`. Behaviour spot-check of `test_driver_notify.sh`, `test_mission_heartbeat.sh` and `test_mission_base.sh` found allocation-only changes. `make test-launchd-drivers` in the judge slot: all 65 suites passed. Shared clone readings, before and after: local `user.email` rc=1 with no output both times, and `origin/dev` `433529cd1` both times.

Strongest objection: the helper-form lint hole could let a later edit silently disarm exit-before-trap in the two suites that have no injection arm.

## Controller fix — `2c6f6f871`

`has_helper_guard` now requires the same terminal `|| exit N` / `|| return N` (N 1–255) as the raw form, or a `|| { …; exit|return N; }` block. Four new LINT-BAD fixtures and one LINT-GOOD fixture. Controller drill on a scratch copy ([controller-lint-drill.txt](controller-lint-drill.txt)):
- Reverting the rule: LINT-BAD rc 1 ("bad fixture 9/10/11/12 passed").
- Planting `|| true`: LINT-LIVE rc 1 naming `test_mission_slots.sh:14`.
- Pristine copy: both arms PASS.

## Round 2 — `2c6f6f871` — VERDICT: PASS, SCORE 92/100 (85,619 tok)

- The diff touches only the guard suite (+9/−3) and matches the description.
- The round-1 survivor now dies: LINT-LIVE FAIL at `test_mission_slots.sh:14`.
- 10 further evasions were caught: `|| { true; }`, `|| exit 1 && rm x`, `|| exit 1; foo`, `|| exit $rc`, `|| exit 1 || true`, `|| { exit 1; } || true`, `|| { exit 1; true; }`, `exit 256`, a trailing `&`, and a block ending in `true`.
- Legitimate forms still pass.
- Shared clone readings: unchanged.

Residue (non-blocking): the lint is line-based, so a multi-line guard fails loudly. Injection covers 2 of the 4 priority suites.

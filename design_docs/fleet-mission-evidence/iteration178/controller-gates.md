# Iteration 178 — controller gates, all outside any sandbox

## Baseline at `92569f680` (pin worktree, pristine), before any directive went out
- `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh` rc 0 (3 PASS)
- `--mutations` rc 0, 34 KILLED, 0 survived
- `shellcheck -x -s bash` helper + idle test rc 0
- `/bin/bash tools/launchd/test_mission_fleet_idle.sh` rc 0 (3 PASS sections)
- `shellcheck -x -s bash tools/launchd/test_mission_fleet_idle.sh` **rc 1 at base** (info-level SC2030/2031/2015/2016; 27 lines, 12 distinct messages). The executor directive had listed it in the rc-0 gate — false-green 4 caught after the directive was sent; judged by comparison with base instead.
- `make check-changelog` rc 0

## On the build commit `5179f651a` (exec slot; `.agents` mirror applied by the controller)
- `.agents/…/gate-5-retro.md` hunk = `.claude` hunk (`cmp` equal); `test_agents_skills_sync.sh` 7 passed, 0 failed
- plain rc 0 (3 PASS); `--mutations` rc 0, **39 KILLED**, 0 survived (5 new: promote-unchanged, inbox-union, drop-non-inbox, keep-inbox-count, skip-row-check)
- `test_mission_fleet_idle.sh` rc 0 (12 PASS); its shellcheck findings identical to base (`diff` of sorted message counts empty)
- `shellcheck -x -s bash` helper + idle test rc 0; `make check-changelog` rc 0
- `make test-launchd-drivers`: `run-suites: all 65 suites passed`, rc 0
- Real `~/.ailang/state/mission-*-idle-fingerprint*` sha1s identical before and after

## Done-gate dry-runs (pinned `AILANG_DRIVER_PINNED=5179f651a…`, `MISSION_PROFILE=stapledon`, idle + armed: no kill switch, no pidfile)
- healthy rc 0 `lanes=ok`, `DRY RUN ok`
- degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) rc 0 `lanes=DEGRADED(1) - executor: codex lane bogus unusable (probe rc=1) → claude:claude-haiku-5-5`, `DRY RUN ok`
- no pidfile written; stapledon's record sha1 unchanged

## Bare read on stapledon's live inputs (IDLE_STATE_DIR = temp copy of its gh-issue files)
- pristine helper (pin, `92569f680`) rc 0: `3ba48fc57f1d…` head=7d3b689 inbox=0
- patched helper (`5179f651a`) rc 0: `3ba48fc57f1d…` — byte-identical, and equal to stapledon's current record, so this change causes no one-time wake.

## PR #2661 required checks on `5179f651a`
SETTLED: build, checks, docs-gate, lint, test all completed/success. Merged (merge commit, `--match-head-commit`) → `98162eb3d757b2aeffaca43e805c25594eaf06c7`.

## Dev required checks on the merge `98162eb3d`
SETTLED: build, checks, lint, test all completed/success (`docs-gate` is path-filtered on dev pushes; 176's merge `48c8b60fc` carried the same 4). A first poller required 5 contexts and was stopped and replaced (fresh verdict path) before it could time out.

## Ticket
`ailang mission ticket resolve idle-fingerprint:controller-inbox-ack-rewakes-next-fire --sha 98162eb3d…` → `resolved …: 1 occurrence(s), replied to stapledon`; open tickets 14 → 13.

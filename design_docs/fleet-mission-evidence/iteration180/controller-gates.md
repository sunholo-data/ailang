# Fleet iteration 180 — controller gates (outside the sandbox)

## Baselines on pristine `109f11983` (before any directive)
- `/bin/bash tools/launchd/test_driver_notify.sh` rc 0, `==== 115 passed, 0 failed ====` (191 s).
- `shellcheck -x` findings at base: `mission-control.sh` 26, `test_driver_notify.sh` 23 (rc 1 on both; the gate is "no new finding").
- `make check-changelog` rc 0.
- Premises checked before the executor directive: `MC_NOTIFY_DRIVER` override exists (`test_driver_notify.sh:10-11`); `_mc_bounded` is in `tools/launchd/lib/lane-probe.sh`, sets `MC_BOUNDED_OUT` and merges stderr (a git warning therefore fails the parse closed); both suites are in `LAUNCHD_SUITES` (`make/test.mk:78`, `:113`) and CI runs them only on the macOS `launchd drivers (bash 3.2)` job.

## Round 1 commit `37398143c`
- `make test-launchd-drivers` rc 0, `run-suites: all 65 suites passed` (399 s).

## Round 2 commit `ca309c91d` — the eight reachable round-1 survivors, stock timing (the judge table lists nine; M13, the unusable-epoch guard, is unreachable)
Each mutant was a line-addressed `sed` of the committed driver in a scratch tree that keeps `tools/pi-extensions/` beside `tools/launchd/`, run with `MC_NOTIFY_DRIVER`. Unmutated scratch control: rc 0, `==== 131 passed, 0 failed ====`.

| mutant | change | result |
|---|---|---|
| M03a | l.410 invalid-header `return 1` → 0 | rc 1, 127/4: RU-1, RU-2, RU-3, RU-4 |
| M03c | l.391 heading-unavailable `return 1` → 0 | rc 1, 130/1: RU-7 |
| M03e | l.417 committer-time `return 1` → 0 | rc 1, 130/1: RU-5 |
| M04 | l.419 zero-sha test never matches | rc 1, 130/1: RU-6 |
| M06 | l.408 last-line heading test inverted | rc 1, 118/13 (E2, E5, E7b, RA-a/b/c/e/g, RU-4/5/6/8/9) |
| M07 | l.413 `committer-time` → `author-time` | rc 1, 128/3: RA-g, RU-5, RU-8 |
| M08 | l.407 `span != 1` check removed | rc 1, 130/1: RU-3 |
| M09 | l.407 `blamed_line != line` check removed | rc 1, 130/1: RU-2 |

## Done-gate dry-runs (patched driver at `37398143c`, `AILANG_DRIVER_PINNED` set, `MISSION_PROFILE=stapledon`, idle and armed: no kill switch, no pidfile)
- healthy rc 0, `lanes=ok`, `DRY RUN ok` (50 s)
- degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) rc 0, `lanes=DEGRADED(1) - executor: codex lane bogus unusable (probe rc=1) → handed to claude:claude-haiku-5-5`, `DRY RUN ok` (63 s)
- no pidfile written; stapledon's idle record sha1 `bfcfc30b…` unchanged. Round 2 changed tests and the changelog only, so the driver dry-run stands.

## PR #2669 on `ca309c91d`
- Required `build`, `checks`, `docs-gate`, `lint`, `test`: all completed/success (bounded poll). Full set: 22 check-runs, all green after both `Build macos-latest` legs finished, including `launchd drivers (bash 3.2)` and `test-windows`.
- Merged (merge commit, `--match-head-commit ca309c91d`) → `127f315ddf994c15be55f4acbe6cc29347b9f313`.

## Judge correction
- Round-2 judge wrote "Neither suite is referenced from the Makefile or .github, so there is no CI exposure." False: both are in `LAUNCHD_SUITES` (`make/test.mk:78`, `:113`) and the PR's `launchd drivers (bash 3.2)` job ran and passed them. The error understated exposure; it does not change the verdict.

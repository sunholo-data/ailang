# Iteration 176 — controller gates outside the sandbox

Build commit `e83605d21` (exec slot), then PR #2647 merged as `48c8b60fc`.

## --mutations (rc 0)
```
KILLED count: 34
MUTATION nightly-targets-use-id KILLED: FAIL repeated nightly target set moved hash
MUTATION nightly-targets-omit-set KILLED: FAIL changed nightly target set did not move hash
MUTATION nightly-targets-omit-kind KILLED: FAIL different nightly kind with same targets did not move hash
MUTATION nightly-targets-ignore-count KILLED: FAIL mismatched nightly target count did not move hash
MUTATION nightly-targets-unsorted KILLED: FAIL reordered nightly target set moved hash
```

## make test-launchd-drivers (rc 0)
```
run-suites: all 65 suites passed
launchd drivers: tests + bash 3.2 syntax OK
```

## plain test (rc 0)
```
PASS driver arms, slot layout, stdin EOF, state seam and placement
PASS fire-start snapshot: argv, stdin EOF, stale cleared, failures leave none, exclusions, placement
PASS helper sections, exclusions, failed reads, branch choice, atomic record and refusals
```

## dry-runs (pinned AILANG_DRIVER_PINNED=e83605d21, MISSION_PROFILE=stapledon, idle + armed, no pidfile written)
```
healthy rc=0 lanes=ok
degraded rc=0 lanes=DEGRADED(1) - `executor`: **codex** lane `bogus` unusable
```

## bare helper on stapledon's live inputs (IDLE_STATE_DIR = temp copy of the gh-issue file; nothing under ~/.ailang/state written)

- pristine helper rc 0: `cdb0be65411a…` head=7d3b689 (stapledon's 03:32 record: `c2eccb552bc3…` head=7d3b689 — the 05:13 nightly report alone would wake it)
- patched helper rc 0: `3ba48fc57f1d…` head=7d3b689 (one-time format change)

## PR #2647 required checks on e83605d21

```
GREEN for e83605d21afdab9848f4fbb20ab0cc10e034d596: docs-gate=completed/success build=completed/success test=completed/success checks=completed/success lint=completed/success
```

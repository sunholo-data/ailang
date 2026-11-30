# Fleet iteration 155 executor report

Ticket `driver:pin-fetch-ref-lock-race` on base `40f2fc8c0`. Tests ran on macOS Bash 3.2.57.

## Files changed

- `tools/launchd/lib/pin-root.sh` retries a failed fetch once after one second when Git reports `cannot lock ref` and the attempt did not time out. Each attempt has the full fetch budget. Successful retries go to stderr, and terminal retry failures carry the attempt count and cause.
- `tools/launchd/test_pin_root.sh` adds the 11 assertions in §17. The §4 byte comparison with `cmp "$T/section4-base" "$T/section4-final"` returned rc 0.
- `changelogs/unreleased/2026-11-30-pin-fetch-ref-lock-retry.md` contains the planned release note.

## Gates

| Gate | Command | rc | Key output |
| --- | --- | --- | --- |
| 1, base | `/bin/bash tools/launchd/test_pin_root.sh` | 0 | `117 passed, 0 failed` |
| 1, implemented | `/bin/bash tools/launchd/test_pin_root.sh` | 0 | `128 passed, 0 failed` (117 + 11, as planned) |
| 2, mutants | `TMPDIR="$T" /bin/bash tools/launchd/test_pin_root.sh` from each scratch tree | 1 each | All four KILLED by their designated assertions |
| 2, pristine after mutants | `/bin/bash tools/launchd/test_pin_root.sh` | 0 | `128 passed, 0 failed` |
| 3, errors | `shellcheck -S error tools/launchd/lib/pin-root.sh tools/launchd/test_pin_root.sh` | 0 | No output |
| 3, full | `shellcheck -f gcc tools/launchd/lib/pin-root.sh tools/launchd/test_pin_root.sh` | 1 | Same 10 baseline findings, verified by code and source text |
| 4, helper | `/bin/bash -n tools/launchd/lib/pin-root.sh` | 0 | No output |
| 4, suite | `/bin/bash -n tools/launchd/test_pin_root.sh` | 0 | No output |
| 5 | `make check-changelog VERSION=40f2fc8c0` | 0 | `8 changelog fragment(s) valid` and `CHANGELOG.md is index-only and links changelogs/v0.32-current.md` |

The full ShellCheck gate also returned rc 1 at base. Helper findings were SC2034 ×2 and SC1090 ×1. Suite findings were SC2034 ×2, SC2164 ×2, SC1090 ×1, and SC2016 ×2. The sorted code-and-source comparison returned rc 0 with no differences.

## Mutation results

Each planned `sed` command returned rc 0 and wrote a new scratch helper. `diff -U 0 "$H" "$mutant"` returned rc 1 with exactly one removed and one added line every time. `/bin/bash -n "$mutant"` returned rc 0 for all four.

- Cap fetch at one attempt. **KILLED**, suite rc 1, `123 passed, 5 failed`.
  - **`FAIL: 17a: recovered ref-lock race pins`**
  - `FAIL: 17a: recovered race uses exactly two fetches`
  - `FAIL: 17a: successful retry is visible`
  - `FAIL: 17b: reason names retry and lock error`
  - `FAIL: 17b: persistent race uses exactly two fetches`
- Replace the ref-lock predicate with `:`. **KILLED**, suite rc 1, `124 passed, 4 failed`.
  - **`FAIL: 17c: non-lock failure uses exactly one fetch`**
  - `FAIL: 17c: non-lock failure is STALE`
  - `FAIL: 17c: original failure reason is retained`
  - `FAIL: 17c: non-lock failure has no retry trace`
- Raise the cap to three attempts. **KILLED**, suite rc 1, `126 passed, 2 failed`.
  - **`FAIL: 17b: persistent race uses exactly two fetches`**
  - `FAIL: 17b: reason names retry and lock error`
- Replace the success trace with `:`. **KILLED**, suite rc 1, `127 passed, 1 failed`.
  - **`FAIL: 17a: successful retry is visible`**

## Plan and execution notes

- The first run of the planned §17 text returned rc 1 with `127 passed, 1 failed`. The fetch recovered in §17a, but the driver reported `STATUS=STALE` because the preseeded refresh marker leaves the source clone's legacy-only onboarding predicate active. §17 now sets `hasCompletedProjectOnboarding` for that clone in the existing fake HOME.
- The general harness hardening was excluded per the scope cut. For gate invocations, `TMPDIR` pointed at the outer disposable lab that held the scratch copies and logs. The test processes cleared the inherited `GIT_CONFIG_COUNT` hook override and its key/value to keep Git from invoking hooks in another clone.
- The `VERSION` argument skips Make's `git describe --dirty` expansion against the worktree index. The changelog check recipe ran as defined.

# Fleet iteration 155 executor report, round 2

Base `77baf3230`, macOS Bash 3.2.57. Arm 17a verifies the retry trace on stderr and its absence from stdout. Arm 17d verifies that a clean first fetch pins with one fetch call and no retry trace. The changelog records when the shared source clone begins protecting the initial fetch.

| Gate | Command | rc | Result |
| --- | --- | --- | --- |
| 1 | `/bin/bash tools/launchd/test_pin_root.sh` | 0 | 132 passed, 0 failed (128 + 4) |
| 2 | `TMPDIR="$T" /bin/bash tools/launchd/test_pin_root.sh` in each scratch copy | 1 each | All six mutants killed |
| 3 | `shellcheck -S error tools/launchd/test_pin_root.sh` | 0 | No diagnostics |
| 3 | `shellcheck -f gcc` on the base and edited test | 1 each | Both reported SC2034 ×2, SC2164 ×2, SC1090 ×1, SC2016 ×2 |
| 3 | `cmp "$T/base.findings" "$T/test.findings"` | 0 | Sorted diagnostics and source expressions match |
| 4 | `/bin/bash -n tools/launchd/test_pin_root.sh` | 0 | Valid syntax |
| 4 | `git diff --quiet HEAD -- tools/launchd/lib/pin-root.sh` | 0 | Helper matches HEAD |
| 4 | `git show HEAD:tools/launchd/lib/pin-root.sh \| cmp - tools/launchd/lib/pin-root.sh` | 0 | Byte comparison matches |
| 5 | `make check-changelog VERSION=77baf3230` | 0 | Eight fragments valid |

## Mutation failures

For each scratch helper, `sed` returned 0, `diff -U 0 "$H" "$mutant"` returned 1 with one changed line, and `/bin/bash -n "$mutant"` returned 0.

- m7, trace on first success, killed (131/1).
  - `FAIL: 17d: first-try success has no retry trace`
- m5, trace on stdout, killed (130/2).
  - `FAIL: 17a: successful retry is visible on stderr`
  - `FAIL: 17a: successful retry has no trace on stdout`
- Round 1, cap at one attempt, killed (127/5).
  - `FAIL: 17a: recovered ref-lock race pins`
  - `FAIL: 17a: recovered race uses exactly two fetches`
  - `FAIL: 17a: successful retry is visible on stderr`
  - `FAIL: 17b: reason names retry and lock error`
  - `FAIL: 17b: persistent race uses exactly two fetches`
- Round 1, retry any error, killed (128/4).
  - `FAIL: 17c: non-lock failure is STALE`
  - `FAIL: 17c: original failure reason is retained`
  - `FAIL: 17c: non-lock failure uses exactly one fetch`
  - `FAIL: 17c: non-lock failure has no retry trace`
- Round 1, cap at three attempts, killed (130/2).
  - `FAIL: 17b: reason names retry and lock error`
  - `FAIL: 17b: persistent race uses exactly two fetches`
- Round 1, suppress the trace, killed (131/1).
  - `FAIL: 17a: successful retry is visible on stderr`

The first pristine run returned rc 1 (131/1) because Git discovered the enclosing worktree from the deliberately bare fixture directory. The first mutant runs had the same extra failure. All recorded gate results above use `GIT_CEILING_DIRECTORIES="$T"` for the suites to isolate discovery. Suite runs also cleared the inherited hook override and directed `TMPDIR` to the disposable scratch directory. Scratch directories were removed.

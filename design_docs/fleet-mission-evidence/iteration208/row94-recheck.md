# Row 94 `ci:pipeline-package-timeout` — re-check at HEAD under D-FLEET-46 = A (fleet iteration 208)

Fix on origin/dev: PR #2822 (`fix/v1.1.0-wave5-bugfixes`) merged 2026-12-18T19:37:09Z as `566298a73`.
- `.github/workflows/ci.yml`: `go test -timeout 900s ./...` (was 660 s). The derivation comment names D-FLEET-57: 655 s observed x 1.34 ≈ 880 s, rounded to 900 s.
- `.github/workflows/build.yml:102`: `go test -v -timeout 1200s` (was 900 s), the macOS half (observed peak 903.7 s).
- `internal/cihygiene/workflow_go_test_timeout_test.go` updated in the same merge (the pinned-literal test that kept #2822 red at iteration 206).

The ticket's own repro: `internal/pipeline` reaching the package timeout (Linux 660 s; macOS 900 s).

## Linux CI `test` job, `internal/pipeline`, every dev head since the fix (HEADROOM line, budget 900 s)

| dev head | pipeline | share of budget |
|---|---|---|
| 566298a73 (the merge) | 397.246 s | 44% |
| 8f8e1f2c7 | 532.576 s | 59% |
| 256d40693 | 541.087 s | 60% |
| 9387347de | 550.186 s | 61% |
| 707e55488 | 618.333 s | 69% |
| d3cf6637d | 371.239 s | 41% |

Max 618.3 s, the same range as the pre-fix 333–660 s, so the package did not get faster: the budget moved. Against 660 s, 707e55488 would have been 94%.
Not read: 479afa0b9 and 5c8ff2101. Their `test` jobs failed early (14 KB logs, no package lines).

## `Build and Release` ubuntu leg (budget now 1200 s)
566298a73 629.278 s · 8f8e1f2c7 378.896 s · 256d40693 577.009 s · 9387347de 542.408 s · 707e55488 629.184 s · d3cf6637d 549.572 s.

## macOS legs (budget now 1200 s)
At 21:49Z every post-fix `Build macos-latest` job was still `queued` (a macOS runner backlog). The judge later read two that had completed:
- dev `566298a73`, job 155405413888: 608.865 s (51%)
- PR #2829 head `05561a244`, job 155481097425: 639.342 s (53%)
The pre-fix peak was 903.742 s, 75% of the new budget.

## Verdict
The merged fix covers the repro by raising the budget. On Linux the measured worst case is now 69%, against 93–100% before. On macOS the two post-fix readings are 51% and 53%. The cause (runner variance against test growth) is still unmeasured; D-FLEET-57's option B (speed up or shard) was not done.

A recurrence is plausible. A run on the same tree has been measured at 1.49x another (iteration 204), and 618 s x 1.49 is about 921 s, over 900 s. So the resolution says only that headroom moved, and that a recurrence refiles. D-FLEET-57 stays OPEN for option B.

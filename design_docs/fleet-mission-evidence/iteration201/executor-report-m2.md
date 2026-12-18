M2 is implemented and snapshotted. All 16 new assertions passed, and all 11 driver mutations triggered their expected failures. Production defects found: none.

| File | Added / removed |
|---|---:|
| [test_mission_fire_env.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/test_mission_fire_env.sh) | +310 / −21 |
| [Design doc](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md) | +52 / −26 |
| [Changelog fragment](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/changelogs/unreleased/2026-12-16-fleet-mission-gocache-trim.md) | +5 / −0 |

**Gates.** Both Bash 3.2.57 syntax checks returned 0. The focused suite returned 1 with 70 passes and four legacy slot failures. Those four are **UNINFORMATIVE UNDER SANDBOX** because `/bin/ps` was denied. ShellCheck returned 1 with the same 82 baseline diagnostics and zero new messages or codes. Changelog validation returned 0 with nine valid fragments.

**Mutation drill.** Each change ran on its own driver copy under `.snap/mut2/`. The table excludes the four legacy sandbox failures.

| Mutation | Red arms | Suite rc |
|---|---|---:|
| Use `-mmin +4319` | `warm_refresh`, `bsd_boundary`, `bucket_scope`, `cap_equal`, `fd_closed`, `hung_find`, `two_missions`, all `pass_errors` cases, `daily_hot` | 1 |
| Use `-mmin +4321` | `bsd_boundary`, `warm_refresh`, `bucket_scope`, `cap_equal`, `fd_closed`, `hung_find`, `two_missions`, all `pass_errors` cases, `daily_hot` | 1 |
| Admit symlinked buckets | `bucket_scope` | 1 |
| Remove explicit root-link refusal | `root_refusal` (root and dangling) | 1 |
| Send failure notices only for remaining breaches | `hung_find`, `pass_errors` (find rc, find output, post-du) | 1 |
| Leave fd 9 open for find | `fd_closed`, `cap_equal`, `warm_refresh`, `bsd_boundary`, `bucket_scope`, `hung_find`, `two_missions`, all `pass_errors` cases, `daily_hot` | 1 |
| Drop lock acquisition | `two_missions` | 1 |
| Ignore lock errors | `lock_error` | 1 |
| Discard find output | `pass_errors` (find rc and output), `hung_find` | 1 |
| Bypass duplicate suppression | `daily_hot` | 1 |
| Hold the cache lock while notifying | `hung_find`, `daily_hot`, `empty_buckets`, both `bad_cap` decimal controls, `pass_errors` (find rc, find output, post-du) | 1 |

**Deviation.** The focused suite grew to 586 lines, above the plan’s under-500 target.

**Controller gate, pending.** Outside-sandbox rerun, healthy and degraded dry runs, full `make test-launchd-drivers`, real-probe fixture smoke, and concurrent Go build smoke.

All three files in `.snap/M2/` match their worktree copies byte for byte. No worktree Git writes.
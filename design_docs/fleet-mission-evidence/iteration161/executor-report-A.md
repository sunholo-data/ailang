Implemented fleet iteration 161, run A, on `fleet/i161-mktemp-guard` at `433529cd1`. All seven guard arms passed, and all four mutation drills failed in their designated arms. Three priority-suite gates were **UNINFORMATIVE UNDER SANDBOX** because process inspection was denied. The patch is uncommitted.

### Files changed

```text
 M make/test.mk
 M tools/launchd/install_coordinator.sh
 M tools/launchd/test_mission_base.sh
 M tools/launchd/test_mission_fire_env.sh
 M tools/launchd/test_mission_slots.sh
 M tools/launchd/test_mission_worktree.sh
?? tools/launchd/lib/test-tmp.sh
?? tools/launchd/test_mktemp_guard.sh
```

`git diff --stat` reported 6 tracked files changed, with 72 insertions and 44 deletions. The new helper and suite add 46 and 206 lines respectively. `git diff --check` returned 0.

### Helper contract

1. `mc_test_mktemp_d <label> [parent]` and `mc_test_mktemp_f <label> [parent]` call PATH-resolved `mktemp` with `<parent>/<label>.XXXXXX`, defaulting to `${TMPDIR:-/tmp}`.
2. Success prints a validated path and returns 0. Directory results are physical paths and must differ from the caller’s physical directory.
3. Failure returns nonzero with empty stdout and one reason-specific `FATAL:` line on stderr. Callers must check the assignment status with `|| exit 1` or `|| return 1`.

### Regression arms

| Arm | Observation |
|---|---|
| `GUARD-STATUS` | Exit-1 shim yields nonzero status, empty stdout, and the exact `mktemp failed (rc=1)` diagnostic. |
| `GUARD-EMPTY` | Newline-only success yields the distinct `empty mktemp output` diagnostic. |
| `GUARD-MISSING` | A nonexistent path yields `not an existing directory`. |
| `GUARD-CWD` | The sentinel spelled with `/.` yields `resolves to the caller directory`. |
| `GUARD-OK` | Real allocation returns a physical directory through a symlinked parent and an existing regular file. The file entry point also rejects exit-1 and directory output. |
| `BASE-E2E` | The real base suite reaches the shim through `scratch_clone`, emits the expected helper diagnostic, and exits nonzero. |
| `FIRE-E2E` | The real fire-env suite reaches the shim, emits the expected helper diagnostic, exits nonzero, and leaves its sentinel present. |

Every injected run in the suite compares the sentinel’s existence and sorted recursive listing, including dotfiles, plus the real checkout’s HEAD, local Git email, and `origin/dev` values and exit codes. The E2E arms also require a recorded shim invocation outside the sentinel.

### Mutation drills

Each drill used a disposable copy. The same arm was then run on a separate unmutated copy.

| Drill | Exact change | Mutant | Unmutated |
|---|---|---|---|
| (a) | Replaced `tmpdir`’s helper call with `mktemp -d "${TMPDIR:-/tmp}/mission-base.XXXXXX"`. | `BASE-E2E`, rc 1 | `PASS: BASE-E2E`, rc 0 |
| (b) | Restored `T=$(cd "$(mktemp -d)" && pwd -P)` in fire-env. | `FIRE-E2E`, rc 1 | `PASS: FIRE-E2E`, rc 0 |
| (c) | Removed the `elif [ -z "$path" ]` branch and its `empty mktemp output` assignment. | `GUARD-EMPTY`, rc 1 | `PASS: GUARD-EMPTY`, rc 0 |
| (d) | Removed the `elif [ "$physical" = "$caller" ]` branch and its caller-directory diagnostic assignment. | `GUARD-CWD`, rc 1 | `PASS: GUARD-CWD`, rc 0 |

```text
FAIL: BASE-E2E: missing helper diagnostic 'FATAL: mc_test_mktemp_d mission-base: mktemp failed (rc=1)'
FAIL: FIRE-E2E: sentinel disappeared, suite exited 0, missing helper diagnostic 'FATAL: mc_test_mktemp_d mission-fire-env: mktemp failed (rc=1)'
FAIL: GUARD-EMPTY: expected 'FATAL: mc_test_mktemp_d guard-dir: empty mktemp output', got 'FATAL: mc_test_mktemp_d guard-dir: not an existing directory: '
FAIL: GUARD-CWD: allocator accepted cwd output, allocator printed to stdout, expected 'FATAL: mc_test_mktemp_d guard-dir: resolves to the caller directory: /private/tmp/mktemp-guard.3dfrg9/injection.skcY8S/sentinel.OvxRJv/.', got ''
```

### Gates

Bash 3.2.57 and ShellCheck 0.11.0 were used. The static commands used these path lists.

```bash
tracked=(tools/launchd/{install_coordinator,test_mission_base,test_mission_worktree,test_mission_slots,test_mission_fire_env}.sh)
added=(tools/launchd/lib/test-tmp.sh tools/launchd/test_mktemp_guard.sh)
```

| Command | rc | Key output |
|---|---:|---|
| `/bin/bash -n "$file"` for each file in `tracked` and `added` | 0 each | All seven parsed with no diagnostics. |
| `shellcheck -S error "${tracked[@]}" "${added[@]}"` | 0 | No error-severity diagnostics. |
| `shellcheck -f gcc "${tracked[@]}"` in the base layout, materialized with `git show 433529cd1:<path>` | 1 | 74 existing findings. New files had empty baselines. |
| `shellcheck -f gcc "${tracked[@]}" "${added[@]}"` in the candidate layout | 1 | `base_findings=74 candidate_findings=74 new_findings=0`. The multiset comparison returned 0. |
| `/bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mktemp_guard.sh` with `TMPDIR` unset | 0 | `passed=7 failed=0` |
| `/bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_base.sh` | 0 | `PASS: 37 mission-base arms ran` |
| `/bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_worktree.sh` | 0 | **UNINFORMATIVE UNDER SANDBOX**. `==== 85 passed, 0 failed, 11 UNINFORMATIVE UNDER SANDBOX ====` |
| `/bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_slots.sh` | 1 | **UNINFORMATIVE UNDER SANDBOX**. `==== 14 passed, 46 failed ====` with `failed:fire_owner_not_running`. |
| `/bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_fire_env.sh` | 1 | **UNINFORMATIVE UNDER SANDBOX**. `mission fire env: 16 passed, 4 failed` |
| `make -n test-launchd-drivers \| grep test_mktemp_guard` | 0 | Both commands returned 0. The dry run included `tools/launchd/test_mktemp_guard.sh`. |

A single-file `shellcheck -f gcc "$file"` probe emitted `SC1091` once each for `test_mission_base.sh`, `test_mission_worktree.sh`, `test_mission_slots.sh`, and `test_mission_fire_env.sh`, and twice for `test_mktemp_guard.sh`. ShellCheck followed the helper when it was supplied as an input in the batch comparison, which yielded zero added findings.

### Base findings and deviations

- The pinned base reproduced all three sandbox-limited suite results with the same statuses and counts. `/bin/ps` returned 126 with `Operation not permitted`. The controller’s outside-sandbox base measurements were `make test-launchd-drivers` rc 0 with 64 suites passing and `make check-changelog` rc 0.
- The behavioral suite and Make entry are included in run A per your explicit M1 scope. The written plan places them in M2. Installer validation was limited to Bash syntax and ShellCheck.
- One extra helper-only multiline diagnostic probe ran from the checkout with a shell function that returned a nonexistent path. That probe missed the sentinel requirement and performed no writes. The regression suite and all four mutation drills used the guarded sentinel harness.
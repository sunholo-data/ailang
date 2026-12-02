Run B migrated all 49 remaining allocation-bearing suites in the plan, annotated the tool lookup in `test_pin_root.sh`, added the four lint arms, and wrote the [changelog fragment](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/changelogs/unreleased/2026-12-01-launchd-suites-mktemp-guard.md). The changes are uncommitted at `3730b16c3`.

**The controller still needs to sync four `.agents` files.** The sandbox makes that directory read-only. The checkout’s two mirror-sensitive suites returned rc 1 because three skill mirrors were stale. Both returned rc 0 on the pinned base and on a disposable candidate copy after synchronization. The [verified four-file mirror patch]((executor scratch, not retained)) is ready for the controller.

[Full `git status --porcelain`]((executor scratch, not retained)) · [Full `git diff --stat`]((executor scratch, not retained)). The diff has 51 tracked shell files changed, with 669 insertions and 301 deletions, plus the untracked changelog fragment.

### Lint and coverage

The lint reads both Make suite lists, adds `tools/launchd/test_*.sh`, filters the excluded paths, and deduplicates readable regular files. It refuses empty enumeration. It skips annotated lines and comment-only lines, then removes text starting at the first literal ` #`. It accepts a raw `mktemp` token only in a direct assignment with an optional quoted substitution, no nested parentheses, and a same-line `|| exit` or `|| return` with a literal status from 1 through 255. Helper substitutions require `||` after their closing parenthesis. Inline `local` allocation assignments are rejected.

The guard suite scans itself. Its fixtures assemble `mktemp` from `mk` and `temp` at runtime and emit the fixture lines with `printf`. Existing shim filenames and expected diagnostic text carry the annotation. The live scan covered **69 files**, above the estimated 55–60. The final [literal inventory]((executor scratch, not retained)) has 139 hits. The 12 standalone `mktemp` word hits are three comment-only lines and nine annotated references.

The secrets-scope parent invokes its two child suites beside itself. Both children source `lib/test-tmp.sh` relative to their own location, and both passed from a disposable copy with that layout. Every listed migration site was addressed. The five **REPORT** rows retained their existing code.

### Mutation drills

Each mutant ran on a disposable copy. Every unmutated control returned rc 0 and printed `PASS` for the same arm. [Full drill output]((executor scratch, not retained))

| Drill | Mutant rc | Failing assertion |
|---|---:|---|
| a · Raw allocator in mission base | 1 | `FAIL: BASE-E2E` — missing helper diagnostic |
| b · Nested `cd` allocation in fire-env | 1 | `FAIL: FIRE-E2E` — sentinel disappeared and the child exited 0 |
| c · Removed empty-output check | 1 | `FAIL: GUARD-EMPTY` — reported a nonexistent directory instead of empty output |
| d · Removed physical caller-directory check | 1 | `FAIL: GUARD-CWD` — accepted the caller alias and printed it |
| e · Empty enumeration | 1 | `FAIL: LINT-LIST: empty in-scope suite file list` |
| f · Unchecked raw allocation in pre-push | 1 | `FAIL: LINT-LIVE` — `scripts/hooks/test_pre_push.sh:10` named the unchecked assignment |

### Gate results

| Command | rc | Result |
|---|---:|---|
| `/bin/bash -n <file>` | 0 | All 57 shell files in the patch against `433529cd1`, including M1 |
| `shellcheck -S error <file>` | 0 | All 57 shell files |
| `shellcheck -f gcc <shell files>` against `433529cd1` | 1 base, 1 candidate | 511 base diagnostics, 510 candidate diagnostics, **zero additions** after comparing the multisets by path, SC code, and message |
| `make check-changelog` | 0 | 14 valid fragments and an index-only `CHANGELOG.md` |
| `make -n test-launchd-drivers` | 0 | The recipe includes the guard suite |
| `git diff --check` | 0 | No whitespace errors |
| `make test-launchd-drivers` | 137 at the verification deadline | All requested suites returned before the aggregate timed out in the serial Motoko suite, which reported loopback bind denial |

The aggregate log includes an intermediate BSD awk parse error in the guard suite. I corrected the pattern and reran the final guard with `TMPDIR` set and unset. Both runs returned rc 0 with `passed=11 failed=0`.

The command for the per-suite gate was `/bin/bash tools/launchd/lib/suite-env.sh <suite>`, invoked by the Make runner or directly for standalone suites and the final guard rerun. The [complete 55-suite receipt]((executor scratch, not retained)) records each path, rc, and key output line. It contains 46 passes, two stale-mirror failures, and these seven sandbox-limited results:

| Suite under `tools/launchd/` | Raw rc | UNINFORMATIVE UNDER SANDBOX |
|---|---:|---|
| `test_mission_worktree.sh` | 0 | 85 passed, 11 process-inspection arms uninformative |
| `test_mission_slots.sh` | 1 | `fire_owner_not_running` with `ps` denied |
| `test_mission_fire_env.sh` | 1 | Slot acquisition unavailable with `ps` denied |
| `test_mission_pi_run_orphan_reap.sh` | 1 | 2 passed, 16 process-identity arms failed under the `ps` restriction |
| `test_mission_kill_tree.sh` | 2 | `ps cannot inspect fixture processes` |
| `test_rig_watchdog_kill_tree.sh` | 1 | `/bin/ps: Operation not permitted` |
| `test_codex_controller_env.sh` | 1 | Nested `sandbox_apply` denied. Pinned base reproduced the same 14 passed and four failed arms. |

The controller’s outside-sandbox base measurement remains rc 0 with **64 suites passed**. Its M1 measurement was **7 guard arms passed**, with all four priority suites matching base counts. The remaining outside-sandbox gate is the full candidate run after applying the mirror patch.
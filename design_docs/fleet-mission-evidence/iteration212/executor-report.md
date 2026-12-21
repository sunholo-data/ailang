# Fleet i211 executor report

Ticket `stall:gate-3:agy-executor-no-output-watchdog` · branch `fleet/i211-agy-idle-ceiling` · base `530b763f0`.

M1 and M2 are complete. All six prescribed gates returned zero in the sandbox. All ten required mutation variants were killed, as was an additional mutation that changes the helper and its golden together.

## Files changed

| File | Summary |
|---|---|
| `tools/launchd/lib/agy-directive.sh` | Adds the shared preamble instructions for the 10-minute idle watchdog, under-7-minute calls, shell heartbeats and deferred gates. |
| `tools/launchd/test_agy_directive.sh` | Extends D08 and adds D24–D26, including the independent, fail-closed Go default reader and route placement checks. |
| `.claude/skills/mission-control/resources/gate-3-route.md` | Updates the agy item 2 prelaunch budget and postlaunch idle-kill disposition, including optional result fields. |
| `changelogs/unreleased/2026-12-20-agy-idle-ceiling.md` | Adds the planned fix fragment. |

This report and the disposable fixture trees under `.fleet_i211/mut/` are the requested execution evidence.

## Test-first witness

| Stage | Command | rc | Reading |
|---|---|---:|---|
| M1, tests only | `/bin/bash tools/launchd/test_agy_directive.sh` | 1 | `agy directive: 22 passed, 4 failed` — D08, D24, D25, D26 |
| M2, implementation complete | `/bin/bash tools/launchd/test_agy_directive.sh` | 0 | `agy directive: 26 passed, 0 failed` |
| Final test assertions against base helper and recipe, copied from HEAD | `cd .fleet_i211/mut/final-tests-base && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | `agy directive: 22 passed, 4 failed` — D08, D24, D25, D26 |
| Final real-worktree suite | `/bin/bash tools/launchd/test_agy_directive.sh` | 0 | `agy directive: 26 passed, 0 failed` |

## Mutation checks

Each command was run in the foreground from a separate disposable tree populated with the relevant files, Go fixture and testdata. Each tree starts from the final unmutated inputs. No Go source in the real worktree was edited.

| Mutation | Command (from repo root) | rc | Killing arms |
|---|---|---:|---|
| Remove the first added prompt line | `cd .fleet_i211/mut/remove-ceiling && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D08, D24, D25 |
| Set helper `idle_minutes=11` | `cd .fleet_i211/mut/helper-11 && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D08, D24, D25 |
| Set only the Go fixture default to 11 minutes | `cd .fleet_i211/mut/fixture-11 && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D08, D24, D25, D26 |
| Rename the Go fixture default assignment to `renamedTimeout` | `cd .fleet_i211/mut/rename-go && /bin/bash tools/launchd/test_agy_directive.sh` | 2 | D24 instrument failure before D08 |
| Duplicate the Go fixture default assignment | `cd .fleet_i211/mut/duplicate-go && /bin/bash tools/launchd/test_agy_directive.sh` | 2 | D24 instrument failure before D08 |
| Express Go fixture default as `600 * time.Second` | `cd .fleet_i211/mut/seconds-go && /bin/bash tools/launchd/test_agy_directive.sh` | 2 | D24 instrument failure before D08 |
| Remove only the shell heartbeat warning from the helper | `cd .fleet_i211/mut/remove-heartbeat && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D08, D25 |
| Remove the final handoff line | `cd .fleet_i211/mut/remove-handoff && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D08, D25 |
| Remove the prelaunch exclusion sentence from the route | `cd .fleet_i211/mut/remove-exclusion && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D26 |
| Remove the idle error-string criterion from the route | `cd .fleet_i211/mut/remove-error-string && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D26 |
| Set helper to 11 and edit only D08's golden to agree (additional) | `cd .fleet_i211/mut/helper-11-golden-agrees && /bin/bash tools/launchd/test_agy_directive.sh` | 1 | D24, D25 (D08 passed) |

All three malformed Go assignment variants produced exactly
`INSTRUMENT FAILURE D24: cannot read unique agy idle default` on stderr.
A separate foreground rerun capturing stdout and stderr independently confirmed rc 2 and stdout ending at `PASS D07` for each variant. No mutation survived.

## Gate table

Commands ran separately in the foreground from the repository root.

| Command | rc | Last line | Result |
|---|---:|---|---|
| `/bin/bash -n tools/launchd/lib/agy-directive.sh` | 0 | (silent) | PASS |
| `/bin/bash -n tools/launchd/test_agy_directive.sh` | 0 | (silent) | PASS |
| `/bin/bash tools/launchd/test_agy_directive.sh` | 0 | `agy directive: 26 passed, 0 failed` | PASS |
| `/bin/bash tools/launchd/test_agy_lane.sh` | 0 | `ALL PASS test_agy_lane.sh` | PASS |
| `/bin/bash scripts/check_changelog.sh` | 0 | `✓ CHANGELOG.md is index-only and links changelogs/v0.32-current.md` | PASS |
| `git --no-optional-locks diff --check` | 0 | (silent) | PASS |

The changelog gate also reported ten valid fragments. No gate was uninformative under the sandbox. The controller's outside-sandbox rerun remains the acceptance gate.

## Deviations and findings

- Production changes follow the plan verbatim. After the initial green run, test diagnostics were tightened to identify individual failed checks, and D26 was tightened to reject repeated item headings and duplicate guidance. The final tests reproduced the expected red result against copied base files and stayed green against the implementation.
- The helper-plus-golden mutation is additional evidence that D24 reads the independent Go default.
- The generated skills mirror and core files are untouched. The controller owns mirror synchronization and committing the four changes. The remaining watchdog implementation limitation is the language-core follow-up described in the plan.

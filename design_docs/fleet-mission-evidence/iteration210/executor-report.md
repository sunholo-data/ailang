## Iteration 210 — implementation complete

Implemented M1 and M2 for both agy soft-denial tickets. All focused tests, fixture replays, offline launch proofs and mutation tests passed. The full driver gate remains red in the sandbox.

### Files changed

| File | Added | Removed | Total lines |
|---|---:|---:|---:|
| `tools/launchd/lib/agy-directive.sh` | 84 | 0 | 84 |
| `tools/launchd/test_agy_directive.sh` | 101 | 0 | 101 |
| `testdata/agy-directive/agy_directive_iter193_runA.txt` | 25 | 0 | 25 |
| `testdata/agy-directive/agy_directive_iter194_runA.txt` | 31 | 0 | 31 |
| `tools/launchd/test_agy_lane.sh` | 17 | 0 | 137 |
| `make/test.mk` | 1 | 0 | 504 |
| `.claude/skills/mission-control/resources/gate-3-route.md` | 44 | 8 | 1,027 |
| `changelogs/unreleased/2026-12-20-agy-directive-boundary.md` | 7 | 0 | 7 |
| **Total** | **310** | **8** | |

Both fixture SHA-256 hashes match the plan.

### Test-first witnesses

| Milestone | Witness | RC | Result | Wall |
|---|---|---:|---|---:|
| M1 | Helper absent | 1 | 0 passed, 19 failed | 1s |
| M1 | Helper implemented | 0 | 19 passed, 0 failed | 1s |
| M2 | Before recipe edit | 1 | 6 passed, new arm failed as specified | 7s |
| M2 | After recipe edit | 0 | 7 PASS, ALL PASS | 7s |

Added directive arms D01–D19 and lane arm 6.

### Gate results

| Command | RC | Result | Wall |
|---|---:|---|---:|
| `/bin/bash -n tools/launchd/lib/agy-directive.sh` | 0 | Syntax passed | <1s |
| `/bin/bash -n tools/launchd/test_agy_directive.sh` | 0 | Syntax passed | <1s |
| `/bin/bash -n tools/launchd/test_agy_lane.sh` | 0 | Syntax passed | <1s |
| `env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_agy_directive.sh` | 0 | 19/19 | 1s |
| `env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_agy_lane.sh` | 0 | 7 PASS, ALL PASS | 7s |
| `/bin/bash .fleet_i210/fixture-replay.sh` | 0 | Both fixtures produced exact expected findings, individual lint RC 3 | <1s |
| `/bin/bash .fleet_i210/recipe-proof.sh` | 0 | Dirty rejected before spawn, clean exact prompt | <1s |
| `/bin/bash .fleet_i210/mutations.sh` | 0 | 20 killed, 0 survived | 31s |
| `make test-launchd-drivers > .fleet_i210/after.log 2>&1; echo rc=$?` | 2 | 58 passed, 10 failed | 539s |

The full gate ran twice. The initial result was 57 passed and 11 failed in 478s. The final rerun confirms the allocator lint fix.

### Mutation proofs

All mutations ran against copies under `.fleet_i210/`.

| Arm | Mutation | Result |
|---|---|---|
| D01 | Remove assignment boundary | Killed |
| D02 | Swallow `:$PATH` | Killed |
| D03 | Flag URLs | Killed |
| D04 | Remove Go cache roots | Killed |
| D05 | Exempt `/private/tmp/` | Killed |
| D06 | Wrong API route | Killed |
| D07 | Ignore custom agy home root | Killed |
| D08 | Remove unsandboxed-execution instruction | Killed |
| D09 | Prefix acknowledgement | Killed |
| D10 | Ignore acknowledgement | Killed |
| D11 | Miss home forms | Killed |
| D12 | Accept sibling prefix | Killed |
| D13 | Skip Go discovery | Killed |
| D14 | Fail open on Go error | Killed |
| D15 | Omit model check | Killed |
| D16 | Remove file guard | Killed |
| D17 | Dispatch on source | Killed |
| D18 | Blanket acknowledgement bypass | Killed |
| D19 | Exempt registry paths | Killed |
| Lane 6 | Send raw body | Killed |

Both real-file suites passed again after mutation testing. [Mutation log](.fleet_i210/mutations-guard.log)

### Full driver gate failures

All seven baseline failures recurred.

| Suite | RC | Diagnostic |
|---|---:|---|
| `test_mission_pi_run_orphan_reap.sh` | 1 | 2 passed, 16 failed. Process identity and reap controls failed. |
| `test_mission_slots.sh` | 1 | 14 passed, 46 failed. `fire_owner_not_running`. |
| `test_mission_fire_env.sh` | 1 | 70 passed, 4 failed. Slot acquisition and release controls failed. |
| `test_mission_stall.sh` | 1 | 49 passed, 1 failed. Live snapshot missed descendant CPU growth. |
| `test_mission_kill_tree.sh` | 2 | Explicitly uninformative under sandbox, `ps` denied. |
| `test_codex_controller_env.sh` | 1 | 18 passed, 6 failed. Environment forwarding, resolver and Go-cache E2E failures. |
| `test_stage_isolation.sh` | 1 | Positive control silent without marker. |

Two suites reported skill mirror drift.

| Suite | RC | Diagnostic |
|---|---:|---|
| `test_agents_skills_sync.sh` | 1 | Canonical/generated mission-control drift. |
| `test_quorum_artifacts.sh` | 1 | `generated_docs_and_mirror` failed its sync check. |

One additional failure recurred during both full runs.

| Suite | RC | Diagnostic |
|---|---:|---|
| `test_check_acceptance_criteria.sh` | 1 | Criterion 3, `TST-DEMO-04: TestBody FAILED`. Isolated rerun passed, RC 0, 3s. |

Process-inspection and sandbox-dependent E2E results are uninformative for host verification. The worktree suite also reported 11 uninformative arms, and the motoko probe reported a denied loopback bind.

[Final driver log](.fleet_i210/after.log) · [Initial driver log](.fleet_i210/after-before-guard.log)

### Deviations and findings

- Added `|| exit 1` to the new test's temporary-directory allocation. The initial full gate exposed this required allocator guard. `test_mktemp_guard.sh` passed 11/11 after correction.
- The plan predicted one mirror-dependent failure. Two suites invoke the sync check.
- The acceptance-criteria failure requires host verification. Its cause remains unestablished.

**Handoff ready.** The plan copy was deleted, scratch evidence remains under `.fleet_i210/`, and all eight deliverable files are within scope. The controller retains responsibility for skill synchronization, the unrestricted driver gate and committing.
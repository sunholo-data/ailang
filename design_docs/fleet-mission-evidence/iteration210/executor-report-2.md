Iteration 210 follow-up complete. **All four findings addressed and all gates passed.**

### Diff summary

- [agy-directive.sh](tools/launchd/lib/agy-directive.sh) physically resolves `../` paths against the workspace and sets `GOTOOLCHAIN=local` for both Go cache queries.
- [test_agy_directive.sh](tools/launchd/test_agy_directive.sh) adds D20–D23.
- [gate-3-route.md](.claude/skills/mission-control/resources/gate-3-route.md) documents relative path resolution.

### Mutation proofs

| Arm | Mutation killed | Mutant result |
|---|---|---|
| D20 | M12 — remove colon delimiter | Missing second PATH finding |
| D21 | M9 — remove acknowledgement traversal guard | rc 0 instead of 3 |
| D22 | Remove relative token recognition | rc 0 instead of 3 |
| D22 | Normalize before resolving symlinks | Missing escape finding |
| D23 | Reject all parent-relative paths | rc 3 instead of 0 |

Each post-fix mutant exited 1 with **22 passed, 1 failed**, failing only its intended arm.

The test-first baseline produced 22 passed and 1 failed, with D22 red. D20, D21 and D23 had green baseline behavior and were independently proven by mutation.

### Gates

| Command | rc | Result |
|---|---:|---|
| `/bin/bash -n tools/launchd/lib/agy-directive.sh` | 0 | PASS |
| `/bin/bash -n tools/launchd/test_agy_directive.sh` | 0 | PASS |
| Clean-environment `test_agy_directive.sh` | 0 | 23 passed, 0 failed |
| Clean-environment `test_agy_lane.sh` | 0 | 7 passed, 0 failed |
| Direct fixture lint comparison | 0 | 4/4 cases identical |
| `git diff --check` | 0 | PASS |

Both suites used the prescribed `env -i` invocation, with `TMPDIR` rooted under `.fleet_i210b/`. Bash version was 3.2.57. D13/D14 remained green.

**Deviations:** None. No existing arm expectations changed. Mutation evidence remains under `.fleet_i210b/`. No git write operations or messaging commands were performed.
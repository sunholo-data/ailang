Iteration 162 M1 is implemented on `fleet/i162-fleet-idle-fp` at `8c2e0e59a`. The fleet helper hashes tickets, ledger decisions, directives, unread inbox IDs, and required-check verdicts. Fleet remains excluded from the driver’s shared pre-check and snapshot blocks until M2.

The three files match their copies in [.snap/M1/](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-2/.snap/M1) byte-for-byte after the mutation drills. `git diff --check` returned 0, and the checkout’s Git state was untouched.

| File | Final lines | `/bin/bash -n` rc | `shellcheck -S error` rc | `shellcheck` rc |
|---|---:|---:|---:|---:|
| [idle-fingerprint.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-2/tools/launchd/lib/idle-fingerprint.sh) | 321 | 0 | 0 | 0 |
| [test_mission_fleet_idle.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-2/tools/launchd/test_mission_fleet_idle.sh) | 426 | 0 | 0 | 0 |
| [test_mission_idle_fingerprint.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-2/tools/launchd/test_mission_idle_fingerprint.sh) | 562 | 0 | 0 | 1 |

Default ShellCheck already failed on the untouched base for both suites. The fleet suite’s SC2034 and SC2329 findings were addressed. The product suite’s inherited SC1091 at line 10 remains because its only authorized edit was removing the stale fleet refusal assertion.

### Gates

| Command | rc | `PASS` / `ok` lines |
|---|---:|---:|
| `/bin/bash tools/launchd/test_mission_fleet_idle.sh` | 0 | 9 / 0 |
| `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh` | 0 | 3 / 0 |
| `/bin/bash tools/launchd/test_mission_triage_idle.sh` | 0 | 5 / 0 |
| `/bin/bash tools/launchd/test_mktemp_guard.sh` | 0 | 11 / 0 |
| `make test-launchd-drivers` | 2 | 1,346 / 719 |
| `make check-file-sizes` | 0 | 0 / 0 |
| `make shellcheck-autopush` | 0 | 0 / 0 |
| `make fmt-check` | 0 | 0 / 0 |
| `make test-fmt-check` | 0 | 3 / 0 |
| `make test-shellcheck-autopush` | 0 | 5 / 0 |
| `make check-referenced-paths` | 0 | 0 / 0 |
| `make test-check-referenced-paths` | 0 | 10 / 0 |

**`make test-launchd-drivers` — UNINFORMATIVE UNDER SANDBOX.** 59 of 65 suites passed, including all idle suites and the temp guard. The six failures were `mission_slots`, `mission_fire_env`, `mission_pi_run_orphan_reap`, `mission_kill_tree`, `mission_stall`, and `codex_controller_env`. Direct probes confirmed that the sandbox denied `ps` with rc 126 and nested `sandbox-exec` with rc 71. The controller’s supplied base result was 65 of 65.

### Mutation drills

| Mutation | Failing arm and message | Mutant rc | Restored rc | `cmp` rc |
|---|---|---:|---:|---:|
| Omit ticket rows from the hash | `ticket_rows` — ticket add did not move the digest | 1 | 0 | 0 |
| Omit `slots_lost` from ticket rows | `ticket_rows` — ticket slots did not move the digest | 1 | 0 | 0 |
| Emit green for a pending context | `busy_tip` — busy tip with standing red changed the fingerprint, with `red=0` | 1 | 0 | 0 |
| Accept `contexts: []` | `read_refusals` — invalid protection `{"contexts":[]}` was accepted, with `required=0` | 1 | 0 | 0 |
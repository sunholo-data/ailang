Implemented Fleet 201 M1. The driver now runs one bounded age-based trim at the cache cap, holds the cache-wide lock through the final measurements, and sends notices after releasing it.

- [mission-control.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/mission-control.sh) `+158 / −15`
- [test_mission_fire_env.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/test_mission_fire_env.sh) `+137 / −14`

| Gate | RC | Result |
|---|---:|---|
| `/bin/bash -n` driver | 0 | Passed |
| `/bin/bash -n` suite | 0 | Passed |
| Fire-env suite | 1 | Raw tally 55 passed, 4 failed. All 15 M1 assertions passed. |
| ShellCheck | 1 | 82 baseline diagnostics, zero new codes or messages |

**UNINFORMATIVE UNDER SANDBOX** applies to the full-suite verdict. The sandbox denied `/bin/ps`, which the legacy slot checks use to identify their owner. The untouched baseline reproduced the same four failures.

| Mutation | Assertions that turned red | Suite RC |
|---|---|---:|
| Require strictly above cap | `cap_equal`, `empty_buckets`, decimal `0008` control, legacy zero-cap notice | 1 |
| Lower the trigger by 1 KiB | `below_low_space` | 1 |
| Suppress the no-op log | `empty_buckets` | 1 |
| Substitute zero for invalid cap | All six invalid `bad_cap` cases | 1 |
| Ignore `du` exit status | `bad_du` numeric-output rc 1 and timeout rc 124 | 1 |

The implementation exceeded the 245-addition estimate by 50 lines, including fixture path checks and probe tracing. M2 remains untouched. Both final files match their `.snap/M1/` copies byte for byte. All mutation edits stayed in `.snap/mut/`, and no Git writes occurred in the mission checkout.
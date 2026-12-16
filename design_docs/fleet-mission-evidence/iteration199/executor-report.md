# Executor report — fleet i199 (prune keep-marker)
Patch sha256 verified (f40bd3c8…33cbb0f1); `git apply` clean. `git status --porcelain` = exactly the 5 plan files
(.agents + .claude gate-3-route.md, mission-control.sh, test_mission_fire_env.sh, new changelog fragment). No git writes.

## Commands (all under env -i, TMPDIR=$HOME/.ailang/state/tmp-fleet-i199)
- `/bin/bash -n` mission-control.sh, test_mission_fire_env.sh: rc 0 both.
- suite-env.sh test_mission_fire_env.sh: rc 0, `mission fire env: 42 passed, 0 failed` (no SKIP).
- sync-agents-skills.sh --check: rc 0 (in sync); `diff -q` of the two gate-3-route.md: silent; test_agents_skills_sync.sh: `7 passed, 0 failed`.
- Base check (patched tests + HEAD driver via MISSION_CONTROL_UNDER_TEST): rc 1, `33 passed, 9 failed`; failing arms: marked m-iter300 pruned, held log, lapsed log, future log, prune log, a marked dir under the cap was pruned, cap log, m-iter400 pruned, cap-1 log (identical to planner).
- shellcheck code multiset base vs patched mission-control.sh: identical (diff empty).
- make check-changelog 0, check-skills 0, check-context-docs 0, check-referenced-paths 0, check-file-sizes 0, check-tmpfile-hygiene 0 (all targets exist; run separately, unpiped).

## Mutants (driver copies via MISSION_CONTROL_UNDER_TEST)
| mutant | killed | failing arms |
|---|---|---|
| M1 ignore marker | yes | all 9 base arms |
| M2 drop age bound | yes | lapsed marker kept m-iter301; lapsed log; prune log |
| M3 drop cap | yes | m-iter502 kept over default cap; cap log; m-iter401 kept over cap; cap-1 log |
| M4 rank by dir mtime | yes | held log; under-cap pruned; m-iter502 kept; cap log; m-iter400 pruned; m-iter401 kept; cap-1 log |
| M5 drop future check | yes | future marker kept m-iter303; future log; prune log |

## Code review
set -uo pipefail is on (no -e). New code: `marked` is declared `local -a marked=()` and `${marked[@]}` is expanded only inside a `${#marked[@]} -gt 0` guard, so no empty-array/set -u hit; `idx`, `sorted`, `line`, `kept`, `pruned` are declared earlier in the function and reused; no assoc arrays/mapfile/${v,,}; `10#` guards leading zeros. Minor observation (not a defect): `_mc_prune_iter_state` returns early at `${#pairs[@]} -le keep`, so markers are never examined in that case — correct, nothing would be pruned.
No disagreements with the plan.

Scratch $HOME/.ailang/state/tmp-fleet-i199 left in place (holds base_check/ and mut/ evidence); helper scripts /tmp/fleet_i199/{ci,cu}.sh.

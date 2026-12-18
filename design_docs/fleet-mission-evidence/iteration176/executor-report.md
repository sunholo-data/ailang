Iteration 176 now fingerprints the latest nightly failure per report kind by its sorted, deduplicated target set. Missing or invalid target lists fall back to report identity. All six executor gates behaved as expected.

**Plan deviation** — The sandbox rejected the phrase replacement in the [.agents mirror](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/.agents/skills/mission-control/resources/gate-5-retro.md:32) as a write outside the project. The `.claude` copy has the requested wording. This is the only outstanding plan item.

### Files changed

| File | Lines |
|---|---:|
| [tools/launchd/lib/idle-fingerprint.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/lib/idle-fingerprint.sh) | +24 / −5 |
| [tools/launchd/test_mission_idle_fingerprint.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/test_mission_idle_fingerprint.sh) | +117 / −1 |
| [.claude/skills/mission-control/resources/gate-5-retro.md](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/.claude/skills/mission-control/resources/gate-5-retro.md:32) | +2 / −1 |
| [tools/launchd/idle-fingerprint-nightly-392.json](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/idle-fingerprint-nightly-392.json) | 22 new, untracked |
| [changelogs/unreleased/2026-12-06-idle-fingerprint-nightly-target-set.md](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/changelogs/unreleased/2026-12-06-idle-fingerprint-nightly-target-set.md) | 5 new, untracked |

### Executor gates

| Command | rc | Result |
|---|---:|---|
| `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh` | 0 | Three PASS lines below |
| `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh --mutations` | 0 | 34 KILLED |
| `IDLE_TEST_HELPER="$scratch" /bin/bash tools/launchd/test_mission_idle_fingerprint.sh` | 1 | Expected `FAIL repeated nightly target set moved hash` |
| `shellcheck -x -s bash tools/launchd/lib/idle-fingerprint.sh tools/launchd/test_mission_idle_fingerprint.sh` | 0 | No output |
| `make check-changelog` | 0 | 29 valid fragments. `CHANGELOG.md` is index-only and links the current changelog. |
| `jq -e 'length == 5' tools/launchd/idle-fingerprint-nightly-392.json` | 0 | `true` |

```text
PASS driver arms, slot layout, stdin EOF, state seam and placement
PASS fire-start snapshot: argv, stdin EOF, stale cleared, failures leave none, exclusions, placement
PASS helper sections, exclusions, failed reads, branch choice, atomic record and refusals
```

For the sole-killer check, I applied `nightly-targets-use-id` to a scratch helper and verified that its only change forced the identity fallback. The plain test reached arm a and failed at the expected assertion. Each of the five new mutations returned `cmp` rc 1 against the original helper. The 29 existing kills matched the controller baseline after normalizing the generated timestamp and fixture hashes. A separate jq comparison verified all five planned fixture IDs and byte-identical bodies from the API capture.

```text
MUTATION nightly-targets-use-id KILLED: FAIL repeated nightly target set moved hash
MUTATION nightly-targets-omit-set KILLED: FAIL changed nightly target set did not move hash
MUTATION nightly-targets-omit-kind KILLED: FAIL different nightly kind with same targets did not move hash
MUTATION nightly-targets-ignore-count KILLED: FAIL mismatched nightly target count did not move hash
MUTATION nightly-targets-unsorted KILLED: FAIL reordered nightly target set moved hash
```
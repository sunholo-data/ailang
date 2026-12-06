Implemented fleet iteration 178 with no plan deviations. Record promotion now drops acknowledged inbox IDs while preserving the original snapshot inputs that allow new unread messages and other mid-fire changes to wake the next fire.

| Gate | Exit code | Result |
|---|---:|---|
| Idle fingerprint suite | 0 | 3 PASS |
| Mutation suite | 0 | 39 KILLED, 0 survived. All 24 configured first-failure expectations matched. |
| Fleet idle suite | 0 | 12 PASS |
| Three-file ShellCheck | 1 | Same 27 fleet-test diagnostics at `92569f680` and in the final tree. The plan’s two-file ShellCheck passed. |
| `make check-changelog` | 0 | 37 fragments validated |

All five new and both re-anchored mutation edits returned `cmp` rc 1, confirming that each changed the helper. Bare stdout was byte-identical between the base and updated helpers on the same fleet fixture, with digest `5846bd90cb8cfb007a5fd1da5bae23484280bca751fb15e706d12e064f0ddb7c`.

**Files changed**

- [idle-fingerprint.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/lib/idle-fingerprint.sh)
- [test_mission_idle_fingerprint.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/test_mission_idle_fingerprint.sh)
- [test_mission_fleet_idle.sh](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/tools/launchd/test_mission_fleet_idle.sh)
- [gate-5-retro.md](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/.claude/skills/mission-control/resources/gate-5-retro.md)
- [Changelog fragment](/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1/changelogs/unreleased/2026-12-06-idle-fingerprint-record-drops-acked-inbox.md)
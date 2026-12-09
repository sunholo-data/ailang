# Fleet iteration 184 executor report

Implemented on `fleet/i184-weekly-opener` at base `b79857dc7`.

## Files changed

- `.claude/skills/mission-control/resources/gate-5-retro.md` updates rotation step 2 and properties (b) and (d). The marked snippet tries the pin, repo-local reporter, AILANG checkout, and motoko checkout in that order. The first successful, nonempty digest is posted once.
- `scripts/test_mission_weekly_opener.sh` is executable and exercises eight Bash 3.2 arms with disposable fixtures.
- `make/test.mk` adds the suite immediately after `scripts/test_mission_gate0_self_notices.sh` in `LAUNCHD_SUITES`.
- `changelogs/unreleased/2026-12-08-weekly-opener-per-mission-capability.md` records the fix.
- `executor_report_iter184.md` records the executor handoff.

## Executor gates

| Command | Exit code | Last relevant output |
| --- | ---: | --- |
| `/bin/bash scripts/test_mission_weekly_opener.sh` | 0 | `8 passed, 0 failed`. The mutant comparison returned 1 and the replay printed `MUTANT RED b: expected REPORT-FROM-LOCAL, got empty body`. |
| `bash -n scripts/test_mission_weekly_opener.sh` | 0 | No output. |
| `shellcheck -x scripts/test_mission_weekly_opener.sh` | 0 | No output. The initial SC1007 finding was resolved with `CDPATH=''`. |
| `make check-changelog` | 0 | `✓ CHANGELOG.md is index-only and links changelogs/v0.32-current.md` |
| `/bin/bash tools/launchd/test_agents_skills_sync.sh` | 1 (expected) | `==== 6 passed, 1 failed ====`. The failure is the `mission-control` mirror. |
| `/bin/bash -n "$S/opener.sh"` after independent `awk` extraction into worktree scratch | 0 | No output. The hand-run harness printed `Extracted snippet bash -n rc=0`. |
| `/usr/bin/env -i HOME="$S/home" TMPDIR="$S/t" PATH="$S/bin:$PATH" MISSION_NAME=stapledon MISSION_DRIVER_ROOT="$S/pin" /bin/bash -e -u -o pipefail "$S/opener.sh"` from `$S/repo` | 0 | `Bash 3.2.57 hand run rc=0, one default-repo post: REPORT-FROM-HAND-FIXTURE`. Exact stub arguments and body matched, and stderr was empty. The pinned fixture emitted bytes and returned 1, so the repo-local fixture supplied the posted body. |

The mirror gate printed:

```text
  FAIL: synced .agents copies equal .claude (STALE: .agents/skills/mission-control differs from .claude/skills/mission-control — run tools/launchd/sync-agents-skills.sh)
  PASS: sync list is exactly the 23 named skills
  PASS: design-doc-creator searches use [0-9], not \d
  PASS: Gate-5 rule 3(c) preserves unread status with flags before id
  PASS: mission-control prescribed message commands are store-scoped
  PASS: negative control: a drifted copy is detected
  PASS: no skill description is an unquoted scalar containing ': '

==== 6 passed, 1 failed ====
```

Additional disposable checks returned 1 with the required stderr failure line for missing START, missing END, duplicate START, duplicate END, reversed markers, whitespace-only content, and adjacent markers. Removing `rm -f` in a scratch copy left arms (a)–(e) green and returned 1 at `FAIL f: exhaustion diagnostic differs from the expected line`.

## Plan and handoff

The Gate 5 snippet, replacement properties, Make entry, and changelog match the supplied text. The witness fixture uses status 3 for filesystem errors so a fixture failure cannot satisfy the expected status 1. No plan deviations or sandbox denials occurred.

The controller owns the `.agents` mirror sync, full `make test-launchd-drivers` run, driver dry-runs for `stapledon`, `fleet`, and `v1`, and Git writes. Those checks and actions remain pending at handoff.

# Fleet iteration 180 executor report

Implemented `driver:late-kill-misreads-ff-pulled-record-as-landed` on `fleet/i180-late-kill-ff-attribution` at `26d3ed274`. A read-only diff from planning base `109f11983` to that HEAD showed zero changes to the three shell files.

## Changes

- `tools/launchd/mission-control.sh` now blames the last exact matching heading line with a five-second Git bound. It accepts an uncommitted line or a commit whose committer epoch is at least `START_EPOCH`. An older commit or attribution failure logs one reason before the existing pause or crash handling. A verified landed record still takes precedence over pause.
- `tools/launchd/test_driver_notify.sh` extracts and runs the attribution helper with the production bound. Six arms cover an older fast-forward, the cutoff equality, uncommitted work, a log outside Git, literal duplicate headings, and an unchanged heading. The late-kill timeout and store-scoping arms now check the notice label.
- `tools/launchd/test_controller_capacity.sh` extracts and guards the attribution helper and the production bound. The existing landed-record-precedence case seeds a tracked log in its disposable lab so the fake controller’s uncommitted append exercises Git attribution.
- `changelogs/unreleased/2026-12-07-late-kill-ff-pulled-record.md` records the fix in the requested fragment format.

Each fixture commit used a disposable repo, a synthetic HOME and TMPDIR, cleared inherited Git variables, isolated Git config and discovery, explicit test identity and dates, disabled signing, and an empty fixture hooks directory. The working tree stayed on the executor branch with its Git index untouched.

## Plan application

The implementation follows the approved plan and controller corrections. The controller owns the aggregate launchd suite and dry-runs. The executor gates used `/bin/bash` 3.2.57. The ShellCheck comparison used `109f11983`, including for the capacity suite.

## Executor gates

| Gate | Exact rc | Summary |
|---|---:|---|
| `/bin/bash tools/launchd/test_driver_notify.sh` | 0 | `==== 121 passed, 0 failed ====` |
| `/bin/bash tools/launchd/test_controller_capacity.sh` | 0 | `controller-capacity: 21 cases passed, fail=0` |
| `/bin/bash -n tools/launchd/mission-control.sh` | 0 | No output |
| `/bin/bash -n tools/launchd/test_driver_notify.sh` | 0 | No output |
| `/bin/bash -n tools/launchd/test_controller_capacity.sh` | 0 | No output |
| `make check-changelog` | 0 | `✓ CHANGELOG.md is index-only and links changelogs/v0.32-current.md` |

The changelog gate also printed `✓ 1 changelog fragment(s) valid; changelogs/v0.32-current.md has '## [Unreleased]'`.

| ShellCheck multiset | Base rc and findings | Candidate rc and findings | `comm -13` rc and output |
|---|---|---|---|
| `mission-control.sh` | 1, 26 | 1, 26 | 0, empty |
| `test_driver_notify.sh` | 1, 23 | 1, 23 | 0, empty |
| `test_controller_capacity.sh` | 1, 80 | 1, 79 | 0, empty |

The ShellCheck comparison gate returned 0. The capacity fixture now uses `START_EPOCH`, removing its existing SC2034 finding.

## Mutation gates

Each exact plan substitution ran with BSD `/usr/bin/sed` in a fresh `mktemp -d` directory. Every `diff -U0` showed one removed line and one added line. The required RA failures reached the stub sends with controller rc 1 or 143 after fixture setup.

| Mutant | sed rc | cmp rc | diff rc | Bash syntax rc | Notice suite rc | Exact summary |
|---|---:|---:|---:|---:|---:|---|
| m1 | 0 | 1 | 1 | 0 | 1 | `==== 118 passed, 3 failed ====` |
| m2 | 0 | 1 | 1 | 0 | 1 | `==== 117 passed, 4 failed ====` |
| m3 | 0 | 1 | 1 | 0 | 1 | `==== 119 passed, 2 failed ====` |
| m4 | 0 | 1 | 1 | 0 | 1 | `==== 116 passed, 5 failed ====` |

The existing controller wiring assertion resolves the extension relative to the selected driver. It passed with the repository driver and failed in all four scratch runs because `../pi-extensions/controller-bash-cap.ts` was absent from the scratch layout. All four failure traces still showed the expected extension argument. The prescribed scratch layout and assertion were retained. All executor gates produced conclusive results under the sandbox.

### m1

```text
  FAIL: wiring: pi controller loads controller-bash-cap.ts, and the file exists
  FAIL: RA-a: fast-forwarded older record sends the crash notice
  FAIL: RA-d: heading outside Git sends the crash notice
```

### m2

```text
  FAIL: wiring: pi controller loads controller-bash-cap.ts, and the file exists
  FAIL: RA-a: fast-forwarded older record sends the crash notice
  FAIL: RA-b: record committed at fire start sends the late-kill notice
  FAIL: RA-e: last literal heading is blamed without shell evaluation
```

### m3

```text
  FAIL: wiring: pi controller loads controller-bash-cap.ts, and the file exists
  FAIL: RA-d: heading outside Git sends the crash notice
```

### m4

```text
  FAIL: wiring: pi controller loads controller-bash-cap.ts, and the file exists
  FAIL: E2: late-kill path returns inside the bound with both channels hung
  FAIL: E5: late-kill title + GH body, exit 143, rc-fail episode cleared
  FAIL: E7b: late-kill send is store-scoped to gcp and its failure reason is logged
  FAIL: RA-c: uncommitted record sends the late-kill notice
```

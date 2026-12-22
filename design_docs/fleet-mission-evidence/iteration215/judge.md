# Iteration 215 independent judge: `ci:sonar-new-code-coverage-dev`
**Score: 58 / 100. FAIL** (70 passes). Closing without a code change is right. The diagnosis and hand-off are not yet fit to publish.
## Own answer to the ticket
Red from d63b0e52f (52.6): code extracted by #2872 entered the `previous_version` window. About 69.6 after #2874 relocated packages, 68.0 after #2883, 68.2 at the release commit. Green from 1ab502f94: first analysis as v1.4.0, so the window holds 0 coverable lines. It is an empty pass. Ingestion ran in every red run checked, but the profile sent to Sonar is missing tested packages (B1).
## Blocking findings
**B1. Missed measurement defect.** `make/coverage.mk` builds the package list with `{{if .TestGoFiles}}`. A package whose tests are all external (`package x_test`) has only `XTestGoFiles`, so `coverage-from-profile` removes it from `coverage.out`. Sonar then shows it as 0%.

| package | `go test` in CI log (job 157509618076) | SonarCloud dev |
|---|---|---|
| internal/ops/eval_harness/langreg | 82.9% | 0 of 107 |
| internal/httpjson | 100% | 0 of 5 |
| internal/mapval | 100% | 0 of 30 |
| internal/repo | 91.7% | 0 of 9 |
| internal/simhash | 100% | 0 of 36 |
| internal/statedir | 92.9% | 0 of 12 |

- langreg put 86 uncovered lines into the red window (86 of 86), although its tests run. No report or the draft mentions it.
- It does not flip the result (roughly +0.3 points), but the ticket asked to diagnose measurement.
- `make/coverage.mk` is not in Authority (only `make/test.mk` is), so it belongs in the public issue. No code change is still correct.

**B2. "No tests were added" is false.** `git diff -M --diff-filter=A 5b21bd406 2e9e27acb -- '*_test.go'` lists 6 new test files; 15 `func Test` lines were added, 0 removed. Say instead that green did not come from added tests.

**B3. `internal/policy/credentials.go` is listed under "New packages with no tests of their own". False.** `internal/policy` existed at 5b21bd406 with 4 test files and reads 80.8% in CI. Only the file is new and untested.
## Non-blocking
- "52.6% to 69.8%" reads as start and end. The last red value was 68.2%.
- "restores the policy from e1a5b3541": that commit also gave the reason (CLI is checked end to end). Worth one line for the maintainer. Excluding `internal/ops/cli/**` also hides the CLI's existing 21.5% coverage.
- `attribute.py` reads `/tmp/fleet215.1GAP`, which is not banked, so the evidence cannot be rerun later.
- The issue cites an evidence folder that is still untracked; land it before filing.
- #2867 is related (also a Sonar coverage gap) and is correctly kept separate.
## Confirmation table
| claim | verdict | how |
|---|---|---|
| Red then green per commit | CONFIRMED | `gh api .../commits/<sha>/check-runs` |
| 23,134 / 7,372 / 68.13 | CONFIRMED | own `agg.py` over the line data (their data) |
| Line data matches live API | CONFIRMED | `api/sources/lines`, 9 files, 0 diffs |
| Most counted lines are old moved code | CONFIRMED | own method: line text found in any 5b21bd406 Go file: 22,966/23,134; uncovered 7,271/7,372 |
| #2874 6,604, of which 6,598 old | CONFIRMED | same script |
| #2872 452, #2883 315 (229 clikit) | CONFIRMED | same script |
| clikit 229, pkgmsg 165, credentials 18 at 0% | CONFIRMED | script; CI log shows 0.0% for clikit and pkgmsg |
| Those are "new packages" | REFUTED for credentials.go | `git ls-tree 5b21bd406 internal/policy` |
| Tests stayed in origin packages | PARTLY CONFIRMED | `envpolicy_test.go` is in executor; not traced for every file |
| cmd/ailang excluded, ops/cli not | CONFIRMED | `git diff 5b21bd406 2e9e27acb -- sonar-project.properties` |
| About 27,000 lines moved | CONFIRMED | `api/measures`: 27,153 now; total rose 27,355 |
| 73.1 to 66.7 due to the CLI | CONFIRMED | removing ops/cli from current totals gives 72.98 |
| 69.0 counterfactual | CONFIRMED | 68.95; also excluding clikit, pkgmsg, credentials gives 70.22 |
| Later bulk moves will turn it red | UNMEASURED | inference; worded "likely", acceptable |
| v1.4.0 window moved the gate | CONFIRMED | `api/project_analyses/search`, `qualitygates/project_status` |
| "No tests were added" | REFUTED | B2 |
| Ingestion healthy | PARTLY REFUTED | logs: report loaded, ANALYSIS SUCCESSFUL; but B1 |
## Controls
Positive: the CI log shows langreg tests passing at 82.9% (red and pre-red runs), and Sonar shows the same package at 0%. Negative: the same log shows 0.0% for clikit and pkgmsg, so a truly untested package reads differently. #2876 returns "not found" from the PR API.
## Closing decision
Right under D-FLEET-53 = A, same shape as iteration 213. No clean in-scope fix found. The resolution text should say the pass is empty and that B1 remains open.
## To pass
Add B1 to the issue as a third item (file, condition, six packages), fix B2 and B3.
## Not checked
Line data only spot-checked (9 files); the missing `cmd/smoke-motoko/main.go`. Historical per-line hits at each red commit; per-PR analyses were not used for attribution. The effect of fixing B1 was estimated, not run. CI logs read for d63b0e52f, 5e680b770, e5adbb44a, 2e9e27acb and 5b21bd406, not every red commit.
## Round 2
**Score: 89 / 100. PASS.** All three round 1 blocking findings are closed. No new blocking finding.

| round 1 finding | state | check |
|---|---|---|
| B1 coverage filter defect missed | CLOSED | draft section 1; six-package table matches the CI log and `api/measures` (199 lines) |
| B2 "No tests were added" | CLOSED | claim removed; replacement is accurate |
| B3 `credentials.go` as a new package | CLOSED | now "a new, untested file" in an existing package |

New text checked:
- Suggested fix `{{if or .TestGoFiles .XTestGoFiles}}`: valid. `go list` with the coverage.mk filters goes from 167 to 180 packages. The additions are the six, plus `internal/stdlib`, two `tests/golden`, two `tools/internal/spike-listrep` and two `tools/symbiosis_*`. `tools/**` is excluded by Sonar. CI already runs `go test ./...`. Not run through CI, as the draft says.
- 0.3 points: holds. 71 to 86 of 23,134 lines is 0.31 to 0.37 points, so the window stays red.
- First and last red values, and the two consequences of the CLI option: accurate.

Non-blocking:
- "a package that is otherwise about 81% covered" is wrong in detail. SonarCloud's 80.6% includes `credentials.go`; without it the package reads about 86% (37 of 266 uncovered). Say "a package that reads about 81% overall".
- `fetch-lines.sh` fails unless `OUTDIR/lines` already exists (reproduced). With it, the output is byte-identical to the executor's input for the file tried.
- `attribute.py` also needs `namestatus.txt` in the data folder; neither file says how to make it (presumably `git diff --name-status 5b21bd406 2e9e27acb`). Rerunning the evidence still takes some reconstruction.
- "ops CLI changes then need unit tests to pass the gate" is a little strong: the 80% is over the whole window, not each change.
- The issue's evidence path resolves only once the PR is on dev. File it after the merge if possible.

Publishing safety: a case-insensitive search of the folder for token, secret, api_key, bearer and e-mail patterns, run before this section was added, found no match. The scripts and reports carry local `/Users/...` and `/tmp` paths.

Not checked: the fix run through `make coverage-from-profile` or CI; the refetch of all 926 files.

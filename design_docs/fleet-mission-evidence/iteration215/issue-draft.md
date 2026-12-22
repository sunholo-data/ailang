## Summary

SonarCloud's new-code coverage gate was red on dev from `d63b0e52f` to `2e9e27acb`. It read 52.6% first and 68.2% last, against a required 80%. It passes again only because the v1.4.0 tag moved the new-code window, which left no coverable lines to judge. The tests added in the meantime did not turn it green.

The main cause was the platform split (#2872, #2874, #2883): most of the counted lines were old code that had moved. Three things are left over, listed below.

This follows the fleet mission ticket `ci:sonar-new-code-coverage-dev` (iteration 215). It is separate from #2867, which covers `internal/ast/test_body_hygiene.go`.

## What was measured (2026-12-22)

Rebuilding the window from SonarCloud's per-line data gives 23,134 coverable lines, 7,372 uncovered, 68.1%. SonarCloud published 68.2%.

| PR | uncovered new lines | what they are |
|---|---|---|
| #2874, 30 packages moved to `internal/ops/` | 6,604 | 6,598 are unchanged old lines that SonarCloud dates to the move |
| #2872, seams extracted | 452 | code extracted into new files and packages |
| #2883, ops CLI moved | 315 | 229 are in the new `internal/clikit` |

The coverage report itself loaded and the analysis succeeded in the red commits' CI logs that were checked.

## 1. Bug: packages with only external tests count as 0% covered

`COVERAGE_PKGS_CMD` in `make/coverage.mk` keeps a package only `{{if .TestGoFiles}}`. Go lists tests written as `package x_test` under `.XTestGoFiles`, so a package whose tests are all external is dropped from `coverage.out`. SonarCloud then shows it as 0%.

| package | `go test -cover` | SonarCloud dev |
|---|---|---|
| `internal/ops/eval_harness/langreg` | 82.9% | 0 of 107 lines |
| `internal/simhash` | 100% | 0 of 36 |
| `internal/mapval` | 100% | 0 of 30 |
| `internal/statedir` | 92.9% | 0 of 12 |
| `internal/repo` | 91.7% | 0 of 9 |
| `internal/httpjson` | 100% | 0 of 5 |

Suggested fix: `{{if or .TestGoFiles .XTestGoFiles}}`. This has not been run through CI. It would not have turned the red window green: `langreg` had 86 uncovered lines in it, about 0.3 points.

## 2. Moved code that lost its tests

CI counts coverage per package, so tests left in the old package do not count for the new one.

- `internal/clikit` (229 lines) and `internal/pkgmsg` (165 lines) are new packages with no test files, and read 0%.
- `internal/policy/credentials.go` (18 lines) is a new, untested file in a package that reads about 81% overall.

## 3. Decision: should `internal/ops/cli` count toward coverage?

`sonar-project.properties` still excludes `cmd/ailang/**`. #2883 moved about 27,000 coverable lines from there to `internal/ops/cli`, which is not excluded. That took overall dev coverage from 73.1% to 66.7%, and new lines in ops CLI files now count toward the gate.

- **Exclude `internal/ops/cli/**`:** restores the policy from `e1a5b3541`, which excluded the CLI because it is checked end to end. It also hides the 21.5% unit coverage that the package has today.
- **Keep counting it:** large ops CLI changes without unit tests can then turn the gate red.

Excluding it would not have turned this window green on its own: the figure would have been 69.0%.

Any later bulk move of packages is likely to turn this gate red in the same way until the next version tag.

Evidence: `design_docs/fleet-mission-evidence/iteration215/`.

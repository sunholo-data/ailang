# Fleet 213 — ci:sonar-new-code-coverage-dev (read-only measurement, HEAD 5fade6d04)

| # | Step | Command | rc | Result |
|---|------|---------|----|--------|
| 1 | per-package profile | `go test -count=1 -covermode=set -coverprofile=/tmp/fleet213/exec/ast_only.out ./internal/ast/` then `python3 /tmp/fleet213/exec/cov.py ast_only.out test_body_hygiene` | 0 | test_body_hygiene.go **0 / 203 stmts = 0.0%** (package total 35.3%) |
| 2 | cross-package | `go test -count=1 -covermode=set -coverpkg=./internal/ast -coverprofile=.../cross.out ./internal/ast/ ./internal/testing/ ./internal/elaborate/` | 0 | test_body_hygiene.go **121 / 203 = 59.6%** (blocks unioned across the 3 runs, max count). Per-pkg: ast 35.3%, testing 52.5%, elaborate 32.2% of internal/ast |
| 3 | positive control (same ast_only.out) | same script, whole dir | – | test_body_fold.go 55/57 = 96.5%; test_body_nested.go 194/259 = 74.9%; print.go 67/231 = 29.0%. The instrument sees positives, so the 0% is real |
| 4 | CI path | grep coverpkg in make/coverage.mk, ci.yml, Makefile, make/, .github/ | 0 | **No `-coverpkg` anywhere.** ci.yml:205 `go test -timeout 900s ./... -coverprofile=coverage/raw.out -covermode=set`; make/coverage.mk:24 `$(GOTEST) -v -coverprofile=$(COVERAGE_FILE) -covermode=set ...` and `coverage-from-profile` keeps only blocks whose package is in COVERAGE_PKGS_CMD. sonar-project.properties:38 `sonar.go.coverage.reportPaths=coverage/coverage.out` |
| 5 | ingestion sanity | reasoning | – | see below |

## Ingestion sanity
The reds reported 77.8% and 78.3%, which are numeric new-code coverage values. SonarCloud only computes new-code coverage when a coverage report has been ingested; with Automatic Analysis and no report it shows no coverage at all. A number therefore means the Go profile was ingested, and the reds are not an ingestion failure. I took the check-run text from the task statement and did not fetch it myself.

## Verdict: CONFIRMED (mechanism), with caveats
`internal/ast/test_body_hygiene.go` has 0.0% coverage under CI's per-package profile and 59.6% when cross-package exercise is counted. Other files in the same package show normal coverage, so the zero is not an instrument failure. CI has no `-coverpkg`, so tests in `internal/testing` and `internal/elaborate` do not count toward it. The reds come from missing in-package tests, not from ingestion. The file has 203 statements. That matches the controller's 220 lines to the extent that statements and lines differ.

Caveats:
- 59.6% cross-package is not full coverage: 82 statements stay uncovered even with every test counted.
- I did not reproduce the gate arithmetic (322 uncovered new lines, 77.8%). I only measured the file.
- The passing from d59fb4db2 onward is not explained by this measurement. I did not check whether it was an in-package test added there or the gate's new-code window moving. That is worth a `git log` on `internal/ast/test_body_hygiene*_test.go`.
- Fix direction: add in-package tests in `internal/ast` for test_body_hygiene.go. Changing CI to `-coverpkg=./...` would inflate numbers broadly and is a different decision.

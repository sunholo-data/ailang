# Iteration 213 — controller measurements for `ci:sonar-new-code-coverage-dev` (row 100)

All reads are public SonarCloud API (anonymous) or GitHub check-runs, taken 2026-12-21 ~12:15–13:20Z at origin/dev `5fade6d04`.

## 1. SonarCloud check-run on each dev commit named by the ticket (GitHub check-runs API, `check_name=SonarCloud Code Analysis`)

| commit | conclusion | title | completed |
|---|---|---|---|
| 23c95727c | success | Quality Gate passed | 2026-12-20T21:31:22Z |
| 801fd4265 | failure | Quality Gate failed (77.8% new-code coverage, per triage 105) | 2026-12-20T21:43:34Z |
| b32c99c46 | cancelled | SonarQube Cloud analysis failed | 2026-12-20T22:24:22Z |
| e0c33572a | failure | Quality Gate failed — "78.3% Coverage on New Code (required ≥ 80%)" | 2026-12-20T22:24:17Z |
| d59fb4db2 | success | Quality Gate passed | 2026-12-21T05:23:14Z |
| 5fade6d04 | success | Quality Gate passed | 2026-12-21T12:00:26Z |

## 2. Ingestion: overall coverage was reported on every dev analysis

`api/measures/search_history?component=sunholo-data_ailang&branch=dev&metrics=coverage,lines_to_cover&from=2026-12-19`:
coverage 72.8 (12-19 12:24) → 73.1 (12-20 23:45) → 73.0–73.2 on every 12-21 analysis; lines_to_cover 187,953 → 193,795.
A report-less (Automatic Analysis) run has no coverage measure at all. Coverage was ingested throughout.

## 3. New-code period is `previous_version`, keyed to the git tag

- `.github/workflows/ci.yml` ("Compute Sonar projectVersion from git tag"): `sonar.projectVersion = git describe --tags --abbrev=0`.
- `git describe --tags --abbrev=0`: 801fd4265 → v1.1.0; e0c33572a → v1.1.0; d59fb4db2 → v1.2.0. Tag v1.2.0 committed 2026-12-20T23:30:05Z.
- `api/project_analyses/search?branch=dev`: 2026-12-20T23:45:50 `4d26ca1c8` v1.1.0, events `VERSION:v1.1.0`, `QUALITY_GATE:Red (was Green)`; 2026-12-21T05:19:46 `d59fb4db2` is the first v1.2.0 analysis. (The 801fd4265 / e0c33572a branch analyses are no longer listed, most likely removed by SonarCloud housekeeping. The check-run titles in §1 are their surviving record.)
- `api/measures/component?branch=dev&metricKeys=new_coverage,…&additionalFields=periods` now: period `mode=previous_version`, `date=2026-12-20T23:45:50`, `parameter=v1.1.0`; new_coverage 84.36%, 201 uncovered of 1,285 new lines.

So the red window was "new code since the v1.0.2 analysis, under projectVersion v1.1.0", and the v1.2.0 tag moved the baseline to 2026-12-20T23:45:50.

## 4. Where the uncovered new lines came from (PR analyses still on SonarCloud)

`api/measures/component?pullRequest=<n>&metricKeys=new_coverage,new_uncovered_lines,new_lines_to_cover`:

| PR | merge | new_coverage | new_uncovered / new_lines_to_cover |
|---|---|---|---|
| #2855 (Wave 7) | 801fd4265 | 68.59% | 322 / 1,025 |
| #2856 (Wave 8) | b32c99c46 | 83.08% | 56 / 331 |
| #2828 (symbiosis mission doc) | e0c33572a | (no measures: no code) | — |

`api/measures/component_tree?pullRequest=2855&qualifiers=FIL`: 29 files carry new lines; uncovered sum 322 (matches). Top: `internal/ast/test_body_hygiene.go` 220/220, `internal/effects/ai_host_encode.go` 20/94, `internal/effects/ai_stub_fixtures.go` 11/11, `internal/ast/test_body_nested.go` 9/12, `internal/types/ambiguous_ctor_cause.go` 8/11; the remaining 24 files ≤ 7 each.

## 5. The green from d59fb4db2 is the window reset, not a fix

- `git log 801fd4265..5fade6d04 -- internal/ast/` → empty (no commit touched the package, tests included).
- dev, file level now: `test_body_hygiene.go` coverage 0.0%, 220/220 uncovered overall; `new_lines_to_cover=0` in the v1.1.0-baseline period.

## 6. Executor's cross-package measurement

See [executor-report.md](executor-report.md): per-package profile 0/203 statements (0.0%); with `-coverpkg=./internal/ast` across `internal/ast`, `internal/testing`, `internal/elaborate` 121/203 (59.6%); positive control `test_body_fold.go` 96.5% from the same per-package profile. CI uses no `-coverpkg` (`ci.yml` test step, `make/coverage.mk`).

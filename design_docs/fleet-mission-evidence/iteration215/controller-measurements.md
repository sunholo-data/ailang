# Iteration 215: controller measurements for `ci:sonar-new-code-coverage-dev` (row 102)

Read 2026-12-22, 14:40–15:00Z, from the public SonarCloud API and GitHub check-runs. No credentials used.

## 1. The series

GitHub check-run `SonarCloud Code Analysis` per dev commit, new-code coverage from its summary (gate: at least 80%):

| commit | what | result |
|---|---|---|
| 5b21bd406 | iteration 213 record | pass, 84.4 (v1.2.0 window) |
| 99833dff0 | fine-tune tooling | pass, no new coverable lines |
| d63b0e52f, 409d88b39 | #2872 platform split, sprint 1 | fail, 52.6 |
| 5e680b770 to 5d2ff4644 | #2874 moves 30 packages under `internal/ops/` | fail, 69.6 to 69.8 |
| e5adbb44a, 63fcf394b | #2883 moves the ops CLI to `internal/ops/cli` | fail, 68.0 |
| 5e92cf2a1 to 2e9e27acb | #2886, docs, v1.4.0 release | fail, 68.1 to 68.2 |
| 1ab502f94, 1a74db34f, 92f2f8125 | after the v1.4.0 tag | pass, 0 new coverable lines |

Period mode is `previous_version`. Baselines: v1.2.0 analysis 2026-12-21T12:51:32Z, then v1.3.0 analysis 2026-12-22T09:22:35Z.

## 2. Overall dev coverage

| analysis | coverage | lines to cover | uncovered |
|---|---|---|---|
| 12-21 12:51 (`5b21bd406`) | 73.1% | 193,795 | 52,052 |
| 12-22 07:52 (`e5adbb44a`) | 66.7% | 221,150 | 73,739 |
| 12-22 14:34 (`92f2f8125`) | 66.7% | 221,192 | 73,715 |

Now on dev, `internal/ops/cli` is 21.5% covered: 27,153 lines to cover, 21,319 uncovered.
`sonar.coverage.exclusions` lists `cmd/ailang/**`. #2874 updated the moved exclusion paths. #2883 did not touch the file.

## 3. Pull-request analyses

| PR | new-code coverage | uncovered / new lines |
|---|---|---|
| #2872 | 51.1% | 398 / 814 |
| #2874 | 68.8% | 18,409 / 58,929 |
| #2883 | 21.3% | 21,574 / 27,408 |
| #2886 | 100% | 0 / 42 |

A PR analysis counts every line of a moved file. The dev branch counts far fewer, so these figures must not be added up to explain dev.
The line-level attribution on dev is the executor's.

## 4. Raw data for the executor

`api/sources/lines` on dev for 926 changed non-test Go files. 925 returned 200; `cmd/smoke-motoko/main.go` returned 404.

## 5. A controller hypothesis that failed

The controller first suspected the missing `internal/ops/cli` exclusion. The executor's counterfactual refutes it as the main cause: with that path excluded the window reads 68.95%, still red.

## 6. Judge round 1 findings, reproduced by the controller

- `go list` finds six production packages whose tests are all external: `httpjson`, `mapval`, `ops/eval_harness/langreg`, `repo`, `simhash`, `statedir`. Control: 168 packages have in-package tests. `make/coverage.mk` drops the six from the profile.
- `go test -cover` on them locally: 100, 100, 82.9, 91.7, 100 and 92.9%. SonarCloud dev: 0% on all six, 199 lines in total.
- `langreg` has 86 coverable lines in the red window, all with 0 hits.
- `internal/policy` existed at `5b21bd406` with four test files and reads 80.6% on SonarCloud. Only `credentials.go` is new.
- Six `_test.go` files were added in the window, so the first draft's "No tests were added" was wrong.

The executor's input data is not committed. `fetch-lines.sh` refetches one file from the public API. `attribute.py` reads the results from the `/tmp` paths named in it, and a refetch reflects the then-current analysis.
`attribute.py` also needs `namestatus.txt` in the data folder: `git diff --name-status -M50% 5b21bd406 2e9e27acb -- internal prompts cmd`.

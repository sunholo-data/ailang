# Iteration 181 — Windows evidence for `ci:pkg-docs-home-and-pkg-walk-windows-fixtures`

Controller, first-party. Logs from `gh api --allow-escape-sequences repos/sunholo-data/ailang/actions/jobs/<id>/logs`, ANSI stripped.
Every `Build windows-latest` log is 6.38–6.40 MB with 26,265 `=== RUN` lines (positive control). The `test-windows` job in `CI` is non-verbose (64 KB, 4 `=== RUN`), so `--- PASS:` lines exist only in `Build windows-latest` (workflow "Build and Release").

| Build and Release run | head | Build windows-latest job | job | walk test (`TestContentHashToleratesConcurrentAtomicWrites`) |
|---|---|---|---|---|
| 47782861377 | 3c4ab6c10 | 146505797150 | failure | FAIL |
| 47782926464 | 5fe619975 | 146506012436 | failure | FAIL |
| 47789440224 | acaf9a301 | 146527730503 | success | PASS |
| 47794546734 | fb69af5e3 | 146544903511 | failure (TestCheckpointResolutionDuringPublishes) | PASS |
| 47799023488 | 109f11983 | 146560004380 | success | PASS |
| 47800304652 | 26d3ed274 | 146564328446 | success | PASS |
| 47812009025 | 6b246a8d9 | 146604539560 | success | PASS |
| 47814360067 | 127f315dd | 146612606938 | success | PASS |
| 47823467728 | 3eb6fd8b6 | 146643618896 | success | PASS |
| 47844992810 | 619b0e451 | 146718304411 | success | PASS |
| 47849936779 | 67250abcf | 146735622264 | success | PASS |
| 47850431150 | 5219f456d | 146737365766 | success | PASS |

`TestPkgDocsModuleFromCache`: `--- PASS` in every log above. `checks` (HOME isolation): success on `5219f456d` (job 146737366785).

Attribution: `3c4ab6c10` (delete-pending access-denied as contention) left the walk test failing; `acaf9a301` (`isWindowsTransient` also accepts Errno 32, ERROR_SHARING_VIOLATION) is the first head where it passes, and it has passed on every dev head since. `109f11983`, which iteration 180 credited, fixed `TestCheckpointResolutionDuringPublishes` (fb69af5e3's failure), not this ticket.

Resolved: `ailang mission ticket resolve ci:pkg-docs-home-and-pkg-walk-windows-fixtures --sha acaf9a301981381411f20ed21500d54a78339354` → "1 occurrence(s), replied to triage". Open tickets 13 → 12.

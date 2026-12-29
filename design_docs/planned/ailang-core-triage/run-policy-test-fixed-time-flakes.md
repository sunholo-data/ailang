# `TestRunPolicy_*` tests fail now and then under load

- **Date**: 2026-12-29
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `grep -rn "TestRunPolicy" --include="*.go" -l .`; `grep -n "44\." design_docs/fleet-mission.md`; `grep -n "TestRunPolicy|flak" design_docs/planned/ailang-core-backlog.md`; `grep -n "time.After|time.Sleep|WithTimeout" cmd/ailang/run_policy*_test.go`; `ls design_docs/planned/ailang-core-triage/` (no existing row for this report — nearest are `run-policy-worker-survives-cancellation.md` and `run-policy-result-line-forgeable.md`, which cover different mechanisms)
- **Estimate**: ~4 fixed-time sites across ≥3 test files in `cmd/ailang/`

## Why

The report is confirmed and the mechanism is visible in the test sources. Most `TestRunPolicy_*`
tests already poll for events with a deadline (the pattern in `run_policy_lifetime_test.go`,
`run_policy_nested_test.go`, `run_policy_hardening_test.go`), but three files still key
assertions off wall-clock allowances that a busy machine can blow past:

- `cmd/ailang/run_policy_owned_test.go` (`TestRunPolicy_OwnedCancellation`, the CI-failing case
  `managed/sigterm`): the *entire* shutdown — SIGTERM delivery, group kill, process exit, wait —
  must finish inside `time.After(2500 * time.Millisecond)` (:198) or the test dies with
  "shared shutdown exceeded 2s + observation allowance". A fixed 2.5s cap on a multi-process
  teardown is exactly what load breaks. The 20s `context.WithTimeout` (:131) is fine; the 2.5s
  shutdown cap is the flake.
- `cmd/ailang/run_policy_deadline_test.go` (`TestRunPolicy_DeadlineStopsExecutionWithoutProtocolGrace`):
  `time.Sleep(remaining)` where `remaining` is a fixed alignment to `timerObserved + 9000ms` (:82)
  before arming the worker — assumes <1s of scheduling delay between observation and arm;
  `time.Sleep(500 * time.Millisecond)` (:96) then asserts a *negative* (file `after_limit` absent)
  after one fixed window. `TestRunPolicy_OutputStopsExecutionWithoutProtocolGrace` repeats the same
  fixed-500ms negative-observation window (:127).
- `cmd/ailang/run_policy_supervise_test.go` (`TestDrainOutput_KeepsOutputWrittenBeforeExit`):
  `time.Sleep(50 * time.Millisecond) // the worker exits before we read` (:29) — a race by
  construction; the event to wait for is the writer's `w.Close()` (pipe write end), not 50ms.

Why not `direct-fix`: the change spans 3 files and the right event differs per site (process-exit
channel vs filesystem-absence poll vs pipe-EOF), so each site needs a small design decision — which
event, and what outer deadline stays as a hang guard. That is row 5 (> `DIRECT_FIX_MAX_FILES` = 1),
and the per-site event choice is row 3 territory too. The `TestRunPolicy_OwnedCancellation` 2.5s cap
alone would be direct-fix, but fixing only that site leaves the CI signature half-treated.

Item 44 of [fleet-mission.md](../../fleet-mission.md) already logs the CI symptom
(`TestRunPolicy_OwnedCancellation/managed/sigterm`, commit `07ce4a8dc`); this is the mechanism-level
triage behind it. Backlog row (2026-12-29, `ailang-core-backlog.md`) updated from `direct-fix` to
`design-doc` with these sites named.

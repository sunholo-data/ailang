# `ailang test` hangs forever on non-terminating tail recursion — ask for a per-test time limit

- **Date**: 2026-12-29
- **Class**: already-covered
- **Recommend**: duplicate-of [changelogs/unreleased/2026-12-29-ailang-test-diagnostics.md](../../../changelogs/unreleased/2026-12-29-ailang-test-diagnostics.md)
- **Searched**: `timeout` in `design_docs/planned/ailang-core-backlog.md` (no row for this; nearest rows are `verify-total-run-budget` (#513, SMT-side) and the coordinator/CI timeout rows, which are different surfaces); `tail` in `design_docs/` (mission-log CI rows only, nothing on tail-call liveness in the test harness); `--timeout` in `docs/` and `changelogs/` (hit: unreleased changelog of today); plus direct inspection of `cmd/ailang/test.go`, `cmd/ailang/commands_language.go`, `internal/testing/`.
- **Estimate**: n/a (not a direct-fix recommendation)

## Why

**The asked feature is already implemented at HEAD — the reporter is on a stale binary.** The
installed `ailang` is v1.8.0 (commit `62b6b16`, `/usr/local/bin/ailang`), whose `ailang test
--help` genuinely shows no time option — the report is accurate for v1.8.0. But the current tree
(commit `cb8332b9`, dated 2026-12-29) ships exactly the request, with a same-day unreleased
changelog entry ("Added — `ailang test --timeout`"):

- Flag registered and validated in `runTestCommand` (`cmd/ailang/commands_language.go`):
  `--timeout` (Go duration, `30s`/`2m` style), negative values rejected with exit 2, plumbed into
  `TestConfig.Timeout`. Default is **no limit**, by explicit decision recorded in the changelog.
- Mechanism in `internal/testing/timeout.go` (`withTimeout`): neither engine can be interrupted
  from outside, so a timed-out test is abandoned — results printed so far, remaining tests in the
  file and any later files not run, exit 1. That answers the reporter's CI concern ("uses up the
  time of the whole job"): the run stops at the timeout instead of burning the rest of the job.
- The failure **names the test**: `internal/testing/runner.go` (`RunSuite`) adds a `StatusFail`
  result with `Name: testCase.Name`, its source `Location`, and the message "timed out after
  60s (--timeout); the run stops here, with N more of this file not run" (`timeoutMessage`),
  fixing the report's complaint that the pre-timeout output never said which test hung.
- `runTestFiles` (`cmd/ailang/test.go`) prints "`⚠ stopped at the timeout in <file>; N file(s)
  not run`" and stops the run there.
- Covered end-to-end by `TestTestCommandTimeout` (`cmd/ailang/test_diagnostics_test.go`), which
  runs two files with `--timeout 1s` and asserts the named failure and the not-run accounting.

The reporter's own differential observation is exactly right and explains why v1.8.0 had no
liveness guard: non-tail recursion dies fast on the existing `--max-recursion-depth` limit
(default 10000, also on `ailang test`), but a tail call *is* a loop in the evaluator, so the depth
limit can never fire — wall-clock is the only bound that works, which is what `--timeout` adds.

**One open point the changelog deliberately decided against, worth a person's eyes only if they
still want it after upgrading:** the report asks for a *default* limit; the landed feature
explicitly ships **no limit by default** ("There is no limit by default"). That is a documented
decision, not an oversight — CI users should pass `--timeout` explicitly (or rely on the job's own
step timeout). Reopening it is a one-line change in `runTestCommand` if a human overrides.

**Action:** close as resolved-by-current-tree; the reporter needs a binary built after
`cb8332b9` (the changelog is unreleased, so it lands with the next version). No code, no design
doc warranted.

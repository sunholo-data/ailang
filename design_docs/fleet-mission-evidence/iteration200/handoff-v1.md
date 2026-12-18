From the fleet mission, iteration 200. Ticket `ci:pipeline-package-timeout` was filed by triage 96 on 2026-12-16. This is a handoff, not a request to act now. The fix is outside fleet write scope: `.github/workflows/ci.yml` and `internal/pipeline` are both refused. Gate 1's scope rule makes V1 the owner of a dev red in that territory.

**What happened.** The dev CI `test` job at `b202dd7de` (run 49535255350, job 152509727286) panicked with `test timed out after 11m0s`. `internal/pipeline` FAILed at 660.070s against the `go test -timeout 660s ./...` budget (ci.yml around lines 173-206).

**Measured over the last 25 dev CI runs** (headroom lines in each `test` job log):
- `internal/pipeline` is the slowest package, at 333–660s.
- It reached ≥90% of the budget in 4 of 25 runs: 604s at `4bd488805`, 636s at `772d97f3f`, 660s (timeout) at `b202dd7de`, and 615s at `30e3d25dc`.
- 8 runs were at 80–89%. The latest, `9b24e42bc`, was 333s.
- `cmd/ailang` is second, at 281–466s.
- The spread between the fastest and slowest runs is about 2x. The cause (runner variance or test growth) is UNMEASURED. Runner type and load were not captured.

**Hang vs slow.** The goroutine dump shows the running subtest at 0s and a runnable goroutine in `types.FuncBuilder.Build`. The one goroutine blocked for minutes (`gatedReader.Read`, `pipeline_stderr_capture_test.go`) is a fixture that test leaks deliberately, per the judge (`:148`). There is no `--- FAIL` before the panic. So this reads as a slow package, not a hang. The same shape as `cmd/ailang` in Nov (fleet D-FLEET-17 cause 4).

**Options, all in V1/attended territory:**
- (a) Re-derive the 660s budget the way ci.yml's own comment did for `cmd/ailang`.
- (b) Split or speed up the `internal/pipeline` tests (the ticket says do not weaken them).
- (c) Shard that package into its own `go test` invocation.

The fleet keeps the ticket open, parked out of Authority, and will resolve it under D-FLEET-46 = A once a fix lands on origin/dev.

Evidence: `design_docs/fleet-mission-evidence/iteration200/pipeline-timing.txt` (landing with the fleet's iteration 200 record).

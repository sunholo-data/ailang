# `execWith` timeout of a nested `ailang run` child force-fails the parent with a bogus cleanup error and exit 1

- **Date**: 2026-12-19
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `cleanup receipt`, `lifetime frame`, `runlife`, `timeoutMs`, `Timeout( receipt`, `killed receipt EOF` across `design_docs/`; read `planned/ailang-core-triage/` index. Closest hits: [m-process-exec-parent-lifetime](../../implemented/v1_1_0/m-process-exec-parent-lifetime.md) (its D3/D5 decisions *produce* this behavior but do not rule on it — see Why) and [m-triage29-nested-stop-nil-join](../v0_57_4/m-triage29-nested-stop-nil-join.md) (opposite failure mode: nil Join where error required). No existing doc decides what a valid terminal state is when **the parent's own timeout** kills the child. none found.
- **Reproduced**: yes, this session, on the workspace binary (`v1.6.3`, commit `50b5a24` — same commit the reporter cites). `execWith({cmd:"ailang", args:["run",…,"inner.ail"], timeoutMs:1500})` where inner sleeps 60 s prints `Err(Timeout(1507,…))` then `still here`, then `worker cleanup: worker 1 natural completion: runtime cleanup receipt: lifetime frame: EOF` and **exit 1**. Both reporter controls hold: `sleep 20` under the same timeout exits 0; routing the nested call through `sh -c 'exec "$0" "$@"'` exits 0.

## Why

The parent's per-call timeout is a hard group kill, not a cooperative stop — by design ([m-process-exec-parent-lifetime](../../implemented/v1_1_0/m-process-exec-parent-lifetime.md), decision D3: "the per-call timeout stays a hard group kill"). But that same design (decision D5) routes failed/missing lifetime receipts through `WorkerCleanupFailure` as host telemetry. The two decisions compose badly for same-runtime children: a killed child **can never** send a receipt, so every `execWith` timeout of a nested `ailang run` is guaranteed to produce a cleanup failure after the `Err(Timeout)` the caller correctly handled. Mechanism, confirmed by code reading:

1. `runExecCommand` (`internal/effects/process.go`) uses `exec.CommandContext` — the deadline fires, Go's default `cmd.Cancel` kills the process group (`proctree.ConfigureContained`). `syncExecWorker.RequestStopContext` (which would send the cooperative stop frame) is **never invoked** on this path, unlike the managed/stream paths.
2. The child dies without writing its terminal receipt, so the reader goroutine started by `runlife.Child.AfterStart` (`internal/runlife/child.go`) reads EOF and records `runtime cleanup receipt: lifetime frame: EOF` into `Child.err`.
3. `syncExecWorker.Join` (`internal/effects/process_exec_worker.go`) returns that `receiptErr`; `WorkerOwner.releaseWorker` (`internal/effects/worker_owner.go`) wraps it as `WorkerCleanupFailure{id, "natural completion", …}` — the misleading "natural completion" label — which is joined into the run's final error and exits 1.

Impact: harnesses that launch AILANG tools or `ailang verify` sub-runs with `timeoutMs` get exit 1 and a scary stderr line for jobs whose AILANG-level result was a correctly-handled `Err(Timeout)`. The `sh -c` workaround works only because `runlife.Prepare`'s same-binary gate (`os.SameFile`) stops matching, silently disabling the lifetime protocol — i.e. the workaround also removes cooperative-stop-on-host-shutdown for that child, which is a real loss.

## What a design doc must decide

There is more than one acceptable remedy, and the choice revisits D3/D5:

- **(a)** Classify EOF-after-own-kill as an expected terminal state: when the parent's own deadline/force-kill caused the death (waitErr shows `DeadlineExceeded`-driven kill, or a stop was requested), suppress the receipt error — likely in `syncExecWorker` and mirrored in the managed/stream force-kill paths.
- **(b)** Route the per-call timeout through `lifetime.RequestStop` so the nested child gets a cooperative stop, cleans up, and sends a real receipt — but D3 explicitly rejected cooperative timeout for `Err(Timeout)` latency semantics, so this is a documented reversal, not a patch.
- **(c)** Extend the runlife protocol so a killed child's EOF is distinguishable from an abandoned child (e.g. parent-side terminal frame), keeping the receipt contract strict for genuinely misbehaving children.

It also must settle the same question for the managed (`process_managed.go`) and stream (`stream_process.go`) paths, whose force-kill fallback after an ignored stop request hits the identical EOF-on-receipt condition today. A fix should come with a regression test at the `runlife`/`effects` boundary (timeout-kill of a same-runtime child ⇒ `Err(Timeout)` handled ⇒ exit 0, no `worker cleanup` line).

**Estimate**: not a ≤2-line single-file fix; touches the cleanup-receipt contract across `internal/runlife/child.go` and at least `internal/effects/process_exec_worker.go` (+ tests), with a semantics decision owed to D3/D5 — design-doc.

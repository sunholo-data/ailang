# Nested `execWith` timeout kills only the direct child; descendants survive and the timeout lands 5 s late

- **Date**: 2026-12-30
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `WaitDelay` (design_docs/), `ConfigureContained|StayInOwnerGroup` (design_docs/), `3008` (design_docs/ docs/ changelogs/), grep of `design_docs/planned/ailang-core-triage/` for exec/process/timeout/nested — no doc rules on this exact gap (nearest: `design_docs/implemented/v1_1_0/m-process-exec-parent-lifetime.md`, which *mandates* the mechanism that produces it)
- **Estimate**: omitted (design-doc path)

## Why

The reporter's guess is confirmed by the code. In `internal/effects/process.go`
(`runExecCommand`), every exec child gets `proctree.ConfigureContained(cmd)` and
`cmd.WaitDelay = 5 * time.Second`. In `internal/proctree/proctree.go`
(`ConfigureContained`), when the runtime is inside an owned group
(`proctree.StayInOwnerGroup()`, set by `cmd/ailang/run_lifetime.go`
`bootstrapRunLifetime` whenever the run inherited a runlife owner), `cmd.Cancel`
does `KillProcess` — single process — not `KillGroup`, so the owner's group is
never signaled from inside. A nested same-binary `ailang run` child *always*
inherits an owner: `internal/runlife.Prepare` matches any `Args[1] == "run"`
child of the same executable and wires the pipes, so the inner runtime
bootstraps with an owner and calls `StayInOwnerGroup`. Hence in `outer.ail` →
`inner.ail`, the inner runtime's 1 s timeout kills only `sh`; `sleep 43` keeps
running; `cmd.Wait` then blocks on the pipes the grandchild holds until
`WaitDelay` expires — which is exactly the observed `timeout 6002 after 6003`
(1 s timeout + 5 s WaitDelay). The `exec ailang "$@"` shell workaround works
because the outer command is `sh`, so `runlife.Prepare` never matches, the inner
runtime has no owner, and `ConfigureContained` takes the full `Configure` path
(own group → group kill).

This is containment logic working as written: the contained branch of
`ConfigureContained` deliberately trades descendant reach for owner-group
containment (comment cites the bd30497a0 policy-escape fix), and
`m-process-exec-parent-lifetime.md` freezes that decision (D4: "single-process
kill under `StayInOwnerGroup`" to avoid group-signaling the policy supervisor).
The bug is that the trade is silent and unbounded for grandchildren: a harness
whose model command times out leaves the model's children running, and the
reported error misstates the elapsed time by the full WaitDelay. Both
`internal/proctree/` and `internal/effects/` are semantics- and
security-sensitive per AGENTS.md, and there are several acceptable remedies with
different containment guarantees — have the nested runtime create its own group
and register the pgid with the owner for lifetime containment; or in contained
mode kill the child's descendants after the child dies (tree walk); or have the
inner runtime propagate timeouts to its own exec children independently of group
placement — and whichever is chosen must not regress either the 7ae77f35 policy
containment or the #1879/#2034 group-kill fixes. That is row 3 + row 4:
`design-doc`.

## Reproduction

As reported (v1.7.0/v1.8.1, macOS; mechanism verified against source at
`internal/effects/process.go:422-431` and `internal/proctree/proctree.go`
`ConfigureContained`): `outer.ail` runs `inner.ail` (same binary, `execWith`),
inner's 1 s `execWith` of `sh -c "echo first; sleep 43"` reports
`timeout 6002 after 6003` and `sleep 43` survives; direct run and the
`exec ailang "$@"` variant both report ~1001 ms with no survivor.

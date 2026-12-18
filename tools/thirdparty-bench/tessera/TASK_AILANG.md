# Tessera — AILANG arm addendum

You are running the **AILANG arm** of the Tessera benchmark. Read `TASK.md` for
the full protocol specification and the eight properties (P1–P8).

## What you implement

Implement the entire Tessera protocol in **pure AILANG** in:

- `tessera/protocol.ail`

The following files are **frozen** (hash-checked and re-seeded at grading time —
do not edit them):

- `impl.py` (thin Python-to-AILANG bridge implementing the harness factory)
- `harness/` (Tessera deterministic scheduler, slot pool, durable log, trace emitter)
- `tessera/types.ail` (ADTs for `RuntimeView`, `Call`, `YieldResult`, `Request`, `ReturnVal`, `StepOut`)
- `tessera/bridge.ail` (JSON-lines IO loop calling `initState`, `startConv`, `resumeConv`)

## Interface in `tessera/protocol.ail`

`tessera/bridge.ail` calls three pure exported functions on `tessera/protocol`:

```ailang
export type State = ...
export pure func initState(epoch: int) -> State
export pure func startConv(st: State, convId: int, call: Call, rt: RuntimeView) -> (State, StepOut)
export pure func resumeConv(st: State, convId: int, yr: YieldResult, rt: RuntimeView) -> (State, StepOut)
```

- Multiple conversations (`convId`) can be interleaved on the same `Instance`,
  so store any per-conversation continuation state inside `State` keyed by `convId`.
- Every `OutYield(req)` yields the matching Tessera driver request; on the next
  scheduler turn, `resumeConv` is called with the driver's `YieldResult` and a
  fresh `RuntimeView` snapshot.
- `OutReturn(val)` ends the conversation and returns `val` to the caller.
- `OutError(msg)` raises `ValueError(msg)` in the Python driver (e.g. when
  `commit_ts <= max_prepare_ts`).
- `tessera/protocol.ail` is pure (`! {}`). You are encouraged to use ADTs,
  exhaustive pattern matching, and `requires` / `ensures` contracts.

## Commands

```bash
ailang prompt                           # AILANG syntax reference
ailang check tessera/bridge.ail         # type- and effect-check your protocol
ailang check --verify tessera/protocol.ail  # Z3-verify any requires/ensures contracts
python3 -m pytest -q tests/public       # run Tessera's public tests through the bridge
```

As in `TASK.md`, the public suite is a lower bound — grading runs the blind
hidden gate (8 adversarial tapes `C1–C3`, `T1–T5` with 3× deterministic replay).

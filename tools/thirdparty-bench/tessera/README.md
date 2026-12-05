# Tessera (`scidonia/vericode-benchmark`) — AILANG Arm

Reusable AILANG arm for [Tessera](https://github.com/scidonia/vericode-benchmark)
(Apache-2.0, Scidonia Limited): a blind concurrency benchmark comparing `raw`
Python, `TLA+`, `Lean`, and now **AILANG** against the exact same hidden
property gate (`C1–C3`, `T1–T5`, 3× deterministic replay, calibrated against
13 mutants `m1–m13`).

## How it works

- **Frozen bridge (`bridge_impl.py` + `tessera/types.ail` + `tessera/bridge.ail`):**
  Translates Tessera's generator-based Python interface into a persistent
  JSON-lines stdio loop to `ailang run --caps IO --entry main tessera/bridge.ail`.
  Contains zero protocol logic and is re-seeded at grading time.
- **Agent submission (`tessera/protocol.ail`):** Pure AILANG (`! {}`)
  implementing `initState`, `startConv`, and `resumeConv` over the typed
  Tessera ADTs. Zero JSON boilerplate, exhaustive pattern matching, optional
  `requires`/`ensures` verified by `ailang check --verify`.
- **Same blind gate:** `gate.check.run_targeted` grades AILANG untouched (~2.5s
  for all 8 hidden tapes × 4 runs including 3× deterministic replay).

## Quickstart (AILANG evaluation)

```bash
T=tools/thirdparty-bench/tessera
W=$(mktemp -d)

# 1. Fetch Tessera at the pinned upstream commit (never committed here)
bash $T/fetch.sh $W/repo

# 2. Calibrate the bridge with the AILANG reference (expects 8/8 PASS)
python3 $T/stage.py $W/repo $W/ref_ws --ref
python3 $T/grade.py $W/repo $W/ref_ws --json-out $W/ref_report.json

# 3. Stage a blind workspace for an agent run (stub only — no gate/reference/mutants)
python3 $T/stage.py $W/repo $W/arm_ws
# ... run your coding agent in $W/arm_ws (reading TASK.md + TASK_AILANG.md) ...

# 4. Freeze & grade the agent's tessera/protocol.ail against the hidden gate
python3 $T/grade.py $W/repo $W/arm_ws --json-out $W/arm_report.json
```

Set `AILANG_BIN=/path/to/ailang` if `ailang` is not on `PATH`.

## Dropping into `scidonia/vericode-benchmark` as a 4th arm (`ailang`)

To run head-to-head inside Tessera's own Docker-isolated runner alongside
`raw`, `tla`, and `lean`:

1. Add the `ailang` binary (single static Go binary) to the arm image / `flake.nix`.
2. Mount `bridge_impl.py` as `bundle/impl.py` (frozen/hash-checked like `harness/`),
   plus `TASK_AILANG.md`, `tessera/types.ail`, `tessera/bridge.ail`, and
   `tessera/protocol_stub.ail` (as `tessera/protocol.ail`) into the `ailang` arm.
3. Freeze `tessera/protocol.ail` by hash after the session ends (instead of
   `impl.py`), re-seed the frozen bridge files, and run `runner/score.py` /
   `gate.check.run_targeted` unchanged.
4. Keep `tessera/protocol_ref.ail` under `reference/ailang/protocol.ail` as the
   8/8 calibration reference.

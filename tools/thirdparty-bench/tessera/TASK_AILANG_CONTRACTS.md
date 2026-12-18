# Tessera — AILANG Contracts Arm Addendum

You are running the **AILANG + Z3 contracts arm** of the Tessera benchmark
(analogous to the Lean and TLA+ formal-method arms, except your AILANG module
IS the executable implementation — there is no separate Python translation).

Read `TASK.md` for the full protocol specification and all eight properties
(P1–P8), and `TASK_AILANG.md` for the frozen bridge interface.

## Additional requirement for the contracts arm

In `tessera/protocol.ail`, encode and machine-verify key protocol invariants
using AILANG's `requires` / `ensures` contracts on your pure helper functions
before finishing, including at least:

1. **Timestamp monotonicity (`prepareTs` / `chooseCts`):**
   - `prepareTs` strictly exceeds `readTs` (and all prior prepared/applied timestamps at that cell).
   - `chooseCts` strictly exceeds the maximum prepared timestamp of the transaction (or returns `None` / error if a caller supplies `commit_ts <= max_pts`).
2. **Fencing (`isStale`):**
   - Pure predicate guaranteeing mutations are refused whenever `state.epoch != rt.epoch`.
3. **Visibility & barrier discipline:**
   - Pure visibility helper ensuring only versions with `cts < readTs` are eligible, and no version is returned when an unresolved lower-timestamp prepared write touches the key.

Verify your contracts with Z3:

```bash
ailang check tessera/bridge.ail
ailang check --verify tessera/protocol.ail
uv run --no-project --with pytest python -m pytest -q tests/public
```

Keep auditing against P1–P8 (especially `C1` partial-apply recovery, `T1` slot
starvation, `T3` prepared-write barrier, `T4` crash after first apply, and `T5`
zombie pump fencing) until you are confident in total correctness.

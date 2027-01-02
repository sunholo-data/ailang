### Fixed — `ailang verify --exercise` ignored `--timeout` and could hang forever (2027-01-02)

`verify --exercise` runs each proved function on real inputs. It stored the `--timeout` value but never
read it, so a function that never returns hung the command until it was killed by hand.

Each function now has that long to run its generated inputs, and that long again for inputs from Z3. At the
limit the evaluation itself stops, on the bytecode VM and on the evaluator, and nothing keeps running in the
background. The `VERIFIED` row then says `not exercised: running it reached the 2s time limit (--timeout)`.
The proof and the exit code do not change. The limit also covers the module's top-level values, but not
compiling the module. A single long Go built-in is not interrupted; the run ends at the next call after it.

Slice S1 of [M-INTENT-ASSURANCE](../design_docs/planned/v1_11_0/m-intent-assurance.md) (TST-INTENT-17).

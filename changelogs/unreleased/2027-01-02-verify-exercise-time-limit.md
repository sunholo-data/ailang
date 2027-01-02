### Fixed — `ailang verify --exercise` ignored its time limit (2027-01-02)

A `VERIFIED` contract says nothing about whether the function returns, and `--exercise` runs the function.
`verify --timeout 2s --exercise` therefore hung on a function that loops: the limit was stored and never read.

- `--timeout` now also limits running a function's inputs. At the limit the evaluation itself is stopped, on the
  bytecode VM and on the evaluator, and nothing goes on in the background. The row says
  `not exercised: time limit of 2s reached (--timeout)`, and the functions after it are still exercised.
- The same limit covers the module's top-level values, which are computed first.
- Exit codes are unchanged. A function that is slow but does return may now need a longer `--timeout` to be exercised.
- New internal `eval.StopSignal`, which both engines look at on every call. A built-in that is already running
  finishes first.

Slice S1 (`m-verify-exercise-time-limit`) of `design_docs/planned/v1_11_0/m-intent-assurance.md`.

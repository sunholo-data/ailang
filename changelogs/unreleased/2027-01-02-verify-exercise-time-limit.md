### Fixed — `ailang verify --exercise` stops at its time limit

`ailang verify --exercise` ignored `--timeout` when it ran a function, so a
verified function that never returns made the command hang. Each function may now
run for at most `--timeout` (default `5s`). At the limit the evaluation itself is
stopped, on the bytecode VM and on the evaluator, and the row says so and names
the input that was running:
`VERIFIED (not exercised: time limit of 2s reached after 0 completed inputs)`.
The functions after it are still exercised, and the exit code does not change.
(M-INTENT-ASSURANCE S1)

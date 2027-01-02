### Fixed

- **`ailang verify --exercise` stops at `--timeout`.** The limit was stored and never read, so a verified function that never returns hung the command. Each run now has the limit. When it is reached the evaluation itself is stopped, on the bytecode VM and on the evaluator, the row says `not exercised: time limit of 2s reached on input …`, and the next function is checked. Exit codes are unchanged. Evaluation stops at the next function call, so a single long-running built-in finishes first. (M-INTENT-ASSURANCE S1)

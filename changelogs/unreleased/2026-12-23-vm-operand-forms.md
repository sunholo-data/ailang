### Changed — Bytecode VM: fewer, cheaper instructions

- `fib(25)` and a 1M-step tail loop take about half the time; Game of Life on arrays takes 30% less. Map-heavy programs are unchanged.
- New instructions hold small constants (`SUB_I r3, r0, 1`) and call known functions without building a closure (`CALL_DIRECT`). Integer comparisons take the branch that follows in the same step.
- Results and error causes are the same. A VM error can now name the new instruction, for example `DIV_I` instead of `DIV`.

### Fixed — the documentation and `RT_REC_003` no longer say that `::` copies the list

`x :: xs` is O(1) on average on the bytecode VM, the default engine, so consing onto an accumulator and reversing it is
O(n). `ailang docs std/list` and the recursion-limit error still gave the old advice against it. Appending with `++` copies, as before.

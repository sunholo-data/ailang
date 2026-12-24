### Changed — one function on the evaluator no longer takes `main` with it

A few functions cannot run on the default engine, the bytecode VM, and run on
the evaluator instead. Until now their callers had to move to the evaluator too
when a value of your own data type, a function, a map or a record passed between
them, and often that reached `main`. The whole program then ran at the old speed.

- Values of your own data types, named records (also from another module), maps
  and functions now pass between the two engines in both directions. Only the
  functions that need the evaluator run there.
- The recursion limit counts the calls on both engines together, a tail-call
  loop across them still runs in constant space, and errors, `exit()`, `@limit`
  budgets and capability checks work as they do on one engine.
- A callback that performs effects inside an effect built-in is charged to the
  caller's budget, for every such built-in and not only `withTerminal`.
- The reason `--verbose` gives for a function on the evaluator names the cause
  once. It used to repeat the reason of every function in the chain.

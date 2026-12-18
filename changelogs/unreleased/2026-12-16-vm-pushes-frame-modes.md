### Fixed — `--bytecode`: `@limit`/`@min`, `Rand[mode=…]` and `Net[scope=public]` functions run on the VM; their callers no longer fall back to the evaluator (#2797)

- A function whose signature declares a dynamic frame (`! {IO @limit=1}`, `@min`,
  `Rand[mode=seeded|crypto]`, `Net[scope=public]`) used to compile as an evaluator-only stub
  because the VM could not push the frame. Any caller passing it an ADT then became
  evaluator-only too, because a VM ADT cannot cross the bridge, and so did every caller up to the
  entry. All their pure work ran on the tree-walking evaluator, about 20x slower, with only a
  warning. `--strict-bytecode` refused the program (BC001). Reported from Stapledon's Voyage:
  terminal_ui's `adapter.choose`/`readInput`/`writeFrame` carry `IO @limit` budgets, so the
  loop lab's kernel ran on the evaluator (opening took about 55 s, against 9–13 s on the VM).
- The VM now pushes the frame onto the effect context it shares with the evaluator when the
  function is entered, and pops it on every exit: on `RETURN` (where `@min` is checked) and on an
  error, by unwinding the frames the error abandons, including frames re-entered through HOF
  callbacks. A framed function compiles its tail calls as `CALL` + `RETURN`, so its frame stays
  active for the callee's whole extent, as on the evaluator. A tail call *into* a framed function
  pushes the frame on the reused VM frame. `ailang disasm` shows `[frame: IO @limit=1]`.
- Measured with the issue's repro: `limitedMain` went from 2.8 s to 0.15 s, the same as
  `plainMain`. It prints no warning and `--strict-bytecode` accepts it.
- Budget semantics are unchanged. The budget-scoping e2e matrix (`budget_scoping_e2e_test.go`)
  now runs every cell on the evaluator and on the strict VM and requires the same exit code,
  stdout and budget error from both. New VM unit tests cover enforcement, `@min` on return, tail
  calls in both directions, unwinding through `CallClosure`, and a loud failure when there is no
  effect context. Each test was checked by reverting the code it guards.
- Not covered yet: a *nested* lambda that declares a frame mode still sends its enclosing
  function to the evaluator.

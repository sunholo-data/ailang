### Changed — `ailang run` loads programs on the bytecode VM (2026-12-25)

- **Top-level values are computed once, on the VM.** Until now the evaluator computed them at load and the VM
  computed them again. A program with `let table = map(fib, [20, 21, 22, 23, 24, 25])` takes 31 ms instead of
  353 ms. Start-up without such values is unchanged. A `--batch` run computes them once for all inputs.
- A run on the VM no longer makes an evaluator (TST-ONEENG-04 in
  `design_docs/planned/v1_7_0/m-vm-single-engine.md`). `--evaluator` loads programs as before.
- `--strict-bytecode` now also refuses a program if only a top-level value needs the evaluator. No known
  program does.
- For Go code in this repository: `ModuleRuntime.SetEffContext`, `SetMaxRecursionDepth` and
  `SetDictionaryRegistry` configure a run. `GetEvaluator` makes the evaluator when it is first called.

### Fixed — Debug output of a top-level value appeared twice (2026-12-25)

- `let table = { log("loading"); [1, 2] }` logged "loading" twice on the VM if the program read `table`.
- A top-level value that ends in a call, such as `let d = f(10000)`, has the same recursion limit on the VM as on
  the evaluator. The VM allowed one call more.

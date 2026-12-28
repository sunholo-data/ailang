### Changed — a file without a `module` line runs on the bytecode VM

- `ailang run` computed such a script (`1 + 41`) on the evaluator, `--bytecode` warned about it and `--strict-bytecode`
  refused it. It now runs on the VM like any program, with the same output and errors. `--evaluator` still works.
- `--max-recursion-depth` and `--emit-trace` now work for a script. They were ignored.

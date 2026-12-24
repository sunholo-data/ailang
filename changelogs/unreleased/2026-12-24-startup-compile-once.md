### Fixed — large programs start faster again, and `--batch` compiles once

v1.6.0 and v1.6.1 run programs on the bytecode VM by default. They compiled the
whole program to bytecode on every start, and `--batch` did it again for every
file. A large package therefore started more slowly than on v1.5.

Measured on `ailang_parse` (145 modules, warm cache, CPU time):

| | before | now | `--evaluator`, before | `--evaluator`, now |
|---|---|---|---|---|
| start | 974 ms | 605 ms | 565 ms | 493 ms |
| each further `--batch` file | 436 ms | 5 ms | 7 ms | 7 ms |

- A run compiles only the functions its entry function can reach.
- All files of a `--batch` run share one compiled program. Each file still gets
  its own VM, capabilities, budgets, random state and top-level values.
- Compiling long lists and programs with many constants no longer takes time
  that grows with the square of their size.
- The evaluator starts faster too: `ailang.toml` is read once and not once per
  import, and the cache index no longer holds a second copy of every interface.
- `--no-mono` was ignored when an earlier run had filled the cache. It now works
  on a warm cache.
- The cache index is replaced in one step, so a program that starts at the same
  time never reads half of it.
- Functions inside a function are numbered per function: `main$lambda1`, not
  `main$lambda92`. Error messages and `ailang disasm` show the new number.

The default engine still needs about 110 ms more than `--evaluator` to start
`ailang_parse`. Storing the compiled program is planned
(`design_docs/planned/v1_7_0/m-startup-time.md`).

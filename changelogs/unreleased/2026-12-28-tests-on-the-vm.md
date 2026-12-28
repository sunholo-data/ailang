### Changed — `ailang test` runs on the bytecode VM (2026-12-28)

Tests now run on the engine that `ailang run` uses: `test` blocks, inline rows, properties, contract properties, and the
replay of counterexamples in `ailang verify`. Reports, seeds and counterexamples are the same as before. Tests that
compute a lot are much faster: a file with `fib(23)` and loops of 5,000 steps went from 1.7 s to 0.05 s.

`--evaluator` runs tests on the evaluator, as in `ailang run`. `--bytecode` now only names the default and reports
which engine ran the tests. A test that the VM cannot run goes to the evaluator, which is reported on stderr; with
`--strict-bytecode` it fails. An error while a test runs is its result: it no longer runs again on the evaluator.

`make vm-parity-tests` compares both engines on every file with tests in the repository.

### Fixed — contracts and rows see the module as other tests do (2026-12-28)

- Contract properties failed with `module not found` or `no ailang.toml was found` if a file was tested from another
  directory than the root of its package. They now find the same modules as `test` blocks.
- Inline rows have the same names in scope as `test` blocks.
- A module that does not compile is reported once, also if it only has contracts.

The rows, properties and contracts of a file share one compile with its `test` blocks. If one row does not type-check,
each test is compiled alone, and a notice says so.

### Fixed — A plain `ailang run` no longer warns that `main` runs on the evaluator

- Since 1.6.0, a program whose entry function the bytecode VM cannot run started with a long warning on every run, though its result was right. The engine is now named only with `--verbose` or when you ask for `--bytecode`. The trace still records it.

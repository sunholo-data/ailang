### Fixed

- `ailang run` now evaluates every expression in a script without a module header, in order, and prints the final value. Both the VM and evaluator report errors in later expressions (#3109).

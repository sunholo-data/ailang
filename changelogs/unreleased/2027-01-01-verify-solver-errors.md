### Fixed

- `ailang verify` now exits nonzero and reports Z3 encoding errors that follow a solver answer. Previously, an initial `unsat` could hide the error and count as a proof (#2942).

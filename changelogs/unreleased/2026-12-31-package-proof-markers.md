### Fixed

- `ailang verify --package` and `ailang pkg quality` now show a green check only when at least one contract was checked and all obligations were proved. Skipped or inconclusive obligations show a warning, errors and counterexamples show a cross, and empty reports show a dot.

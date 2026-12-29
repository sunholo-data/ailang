### Added — `ailang test --timeout` (2026-12-29)

`ailang test --timeout 30s` fails a test or property that runs longer than the limit. A test that
never ended used to run until somebody stopped it. A running test cannot be interrupted, so the run
stops there: the results so far are printed, the message says how many tests and files did not run,
and the exit code is 1. There is no limit by default.

### Added — property tests for `Option` and `Result` parameters and fields (2026-12-29)

`ailang test` and `ailang verify --exercise` generate `Option[a]` and `Result[a, e]` values wherever
they generate `a` and `e`, also inside records and ADTs. Contracts on such functions were skipped
with `no generator`, and that made `ailang test` exit 1. They now run, so a contract that is false
for `None` can start to fail.

### Fixed — `ailang test` says why a file or a contract could not be tested (2026-12-29)

- A file that does not parse shows the parse error with file, line and source, as `ailang check`
  does, instead of only `✗ parse`.
- `no generator for parameter e: E` also names the field type that has none:
  `(because of Map[string, int])`.
- A file whose tests cannot be run at all counts as a failure. It was a line on stderr and exit 0.

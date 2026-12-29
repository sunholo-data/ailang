### Fixed — `ailang verify` could report a VIOLATION for a contract that holds (2026-12-29)

Z3 sometimes answers `sat` with a model that does not satisfy the query. `verify` and `ai-check` printed
that model as a counterexample. The known case is `drop(length(before) + length(new), result) == after`
on `(before ++ new) ++ after` over `[string]`: the reported inputs satisfy the contract, so an agent
acting on the report would change correct code.

Z3 now checks each model before it is reported (`model_validate=true`). When it rejects its own model:

- The result is `inconclusive`, with the new `reason_code` `solver_invalid_model`. Witness replay still
  runs the function on those inputs, and a contract that fails there is a VIOLATION as before.
- A call whose callee's `requires` was being checked is reported as undecided, not as broken.
- The default int64 overflow note becomes `int_overflow_undecided` and shows no input.

The exit code is still 1 unless `--allow-inconclusive` is set. Mission row
`m-verify-validate-counterexample`; analysis in
`design_docs/planned/ailang-core-triage/verify-invalid-model-false-violation.md`.

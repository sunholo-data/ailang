### Fixed — `ailang verify` reported a violation for a contract that holds (2026-12-29)

On some queries over `[string]`, Z3 answers `sat` with a model that does not break the contract, and
`ailang verify` printed it as a counterexample. For example,
`ensures { drop(length(before) + length(new), result) == after }` on `(before ++ new) ++ after` was a
`VIOLATION` with inputs that satisfy it. An agent that trusts such a result changes correct code.

Z3 now checks each model against the query. If it finds its own model invalid, the result is
`INCONCLUSIVE` (`reason_code: solver_unknown`), unless running the function on those inputs breaks the
contract, which is still a `VIOLATION`. The same holds for call-site `requires` and for the int64 overflow
note, which no longer shows such a model as an input that overflows. As for every inconclusive result, the
exit code is 1, or 0 with `--allow-inconclusive`.
Triage: `design_docs/planned/ailang-core-triage/verify-invalid-model-false-violation.md`.

### Added — `vacuous` caveat on proofs whose `requires` cover no inputs (M-INTENT-ASSURANCE S2)

`ailang verify` now attaches a `vacuous` caveat (`caveats: [{"kind": "vacuous", ...}]` in `--json`, `note: vacuous proof: ...` in human output) to verified functions whose `requires` clauses have no satisfying input in the solver's model, while leaving `status: "verified"` and all exit codes unchanged (`--strict` failing on such proofs is a separate change, slice S4).

- Extracted `smt.SearchRequiresInputs` with typed outcomes (`InputSearchFound`, `InputSearchUnsat`, `InputSearchUndecided`, `InputSearchError`) and an `ExtraAssertions` hook in `internal/smt/exercise_inputs.go`, keeping `smt.SatisfyingInputs` backwards compatible.
- `smt.Verify` attaches the caveat and `ailang verify --exercise` starts from its results, so both commands report the same thing. The check goes through the verify cache, so warm re-runs spawn zero Z3 processes.
- Caveat wording scopes the claim to the solver's model ("the solver's model has no input that satisfies requires, so this proof covers no inputs") and explicitly notes that runtime inputs may still satisfy `requires` due to float rounding or int64 wraparound.
- Design doc: `design_docs/planned/v1_11_0/m-intent-assurance.md` (slice S2).

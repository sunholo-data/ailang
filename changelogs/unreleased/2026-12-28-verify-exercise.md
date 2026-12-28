### Added — `ailang verify --exercise` runtime agreement check (2026-12-28)

Implemented M3 of `M-VERIFY-RUNTIME-AGREEMENT` ([design_docs/planned/v1_7_0/m-verify-runtime-agreement.md](design_docs/planned/v1_7_0/m-verify-runtime-agreement.md)): `ailang verify --exercise` checks every `VERIFIED` function's `ensures` contracts against concrete runtime executions on the bytecode VM (falling back to the evaluator when needed, and naming the engine in both human and `--json` output).

- Reuses `ailang test`'s per-type generators and derived seeds via `internal/testing.ContractExerciser`.
- When narrow `requires` clauses reject random inputs, synthesizes up to 10 distinct int64-bounded satisfying inputs with Z3 (`internal/smt.SatisfyingInputs`) and evaluates them at runtime.
- Reports three distinct outcomes: `VERIFIED (exercised: N inputs)` (exit 0), `VERIFIED (not exercised: <reason>)` (exit 0), and `CONTRADICTED` with the failing input and bug-report guidance (exit 1, JSON `outcome: "contradicted"` via `internal/verification.OutcomeContradicted`).
- Refuses unsupported flag combinations (`--exercise --package`, `--exercise --mutants`) loudly with exit code 2.

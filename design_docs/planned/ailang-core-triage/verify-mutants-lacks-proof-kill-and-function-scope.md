# cmd/ailang: `ailang verify --mutants` passes vacuous `ensures { true }` when tests kill mutants (`killed_by_proof == 0`) and lacks per-function target scoping

- **Date**: 2027-01-02
- **Class**: enhancement / contract-referee gap
- **Recommend**: design-doc
- **Searched**: `verifyMutantsCommand`, `runOneMutantManifest`, `evaluateOneMutant`, `UncoveredVerifiedFunctions`, `KilledByProof`, `KilledByTest`, `MutantManifest` across `cmd/ailang/verify_mutants*.go` and `cmd/ailang/verify.go`
- **Estimate**: ~45–65 lines across `cmd/ailang/verify.go`, `cmd/ailang/verify_mutants.go`, and `cmd/ailang/verify_mutants_test.go`

## Why

Found while auditing the Z3 body-mutation non-vacuity referee join (`Language ↔ Semantic Contract Linter ↔ Clause 2 Self-Training Flywheel`) for **Symbiosis Mission Queue Items 9 & 9(e)** (`tools/pkgpar_swarm/clause2_contract_flywheel*.ail`).

`ailang verify --mutants <manifest> [--json]` (`M-VERIFY-MUTATION-GATE`, schema `ailang.verify.mutants/v1`) applies body-only mutations (strictly excluding `requires`/`ensures` contract spans via `funcBodyByteSpan`, `cmd/ailang/verify_mutants.go:533`) and checks whether Z3 proof or `ailang test` kills each mutant. When used as an automated non-vacuity referee for LLM-synthesized `requires`/`ensures` proposals on uncontracted exported pure functions, two concrete gaps surface:

1. **Vacuous `ensures { true }` passes `ailang verify --mutants` (`exit 0`) whenever tests kill the mutant (`cmd/ailang/verify_mutants.go:263-266, 375-384`)**:
   - In `evaluateOneMutant` (`verify_mutants.go:354-384`), if Z3 fails to refute the mutated body (`r.Status != "counterexample"` — for example because the proposed contract is tautological `ensures { true }` or `ensures { result == result }`), execution falls through to `runMutantTests` (`verify_mutants.go:371`) and marks the mutant `Status: "KILLED", KilledBy: "test"`.
   - `runOneMutantManifest` (`verify_mutants.go:263-266`) then computes:
     ```go
     mr.RawPassed = mr.Summary.Invalid == 0 &&
         mr.Summary.Survived == 0 &&
         mr.Summary.EquivalentKilled == 0 &&
         len(mr.UncoveredVerifiedFunctions) == 0
     ```
     which evaluates to `true` (`exit 0`, `"passed": true`) even when **`mr.Summary.KilledByProof == 0`** (documented by `TestVerifyMutants_KilledByTest`, `cmd/ailang/verify_mutants_test.go:90-131`).
   - For human test+proof CI gates, crediting either `proof` or `test` is intentional; for contract non-vacuity linting (`ai_contract_linter` / Symbiosis Clause 2), a proposer that emits `ensures { true }` alongside one passing inline `tests [...]` case passes both `ailang verify` (`verified: 1`) and `ailang verify --mutants` (`passed: true`), teaching downstream SFT rounds to emit vacuous postconditions unless the caller inspects `ailang.verify.mutants/v1` JSON for `killed_by == "proof"`.

2. **Whole-module `uncovered_verified_functions` false-fails single-function proposals in partially-contracted modules (`cmd/ailang/verify_mutants.go:215-221, 257-266`)**:
   - `runOneMutantManifest` collects `mr.BaselineVerified` over **every** verified function in `sourcePath` (`verify_mutants.go:215-221`) and fails the manifest whenever `len(mr.UncoveredVerifiedFunctions) > 0` (`verify_mutants.go:257-266`).
   - When a contract linter proposes a new contract on one previously-uncontracted function `f_new` inside a multi-function module where `f_existing` already carries a verified contract, a per-function mutant manifest targeting only `f_new` exits `1` (`passed: false`, `uncovered_verified_functions: ["f_existing"]`) even when `f_new`'s new `ensures` contract killed `100%` of `f_new`'s body mutants by Z3 proof.

## Suggested fix

1. **Add per-function scoping (`--function <name>` CLI flag and/or optional `"functions": ["..."]` in `MutantManifest`)**:
   - When set, restrict `mr.BaselineVerified` / `mr.UncoveredVerifiedFunctions` coverage checks to the listed target function(s) rather than failing on untouched sibling functions in the same `.ail` module.
2. **Add opt-in `--require-proof-kill` to `ailang verify --mutants`**:
   - Require every covered `BaselineVerified` function (or every targeted function) to record at least one non-equivalent mutant with `KilledBy == "proof"` (`r.Status == "counterexample"`), failing vacuous `ensures { true }` contracts whose mutants are killed solely by `tests [...]`.

*(Workaround landed in `tools/pkgpar_swarm/clause2_contract_flywheel.ail::parseMutantsReportForFunction`, which parses `ailang.verify.mutants/v1` `manifests[].mutants[]` scoped to `targetFunction` and enforces Z3-proved `killedByProof >= 1` via `clause2_contract_flywheel_rules.ail::passesNonVacuousContractReferee`.)*

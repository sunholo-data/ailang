# M-VERIFY-MUTATION-GATE: Built-in Mutation Gate for Contracts (`ailang verify --mutants <manifest>`)

**Status**: Implemented (v1.1.0, [#2811](https://github.com/sunholo-data/ailang/pull/2811), 2026-12-16). Unreadable test inputs were made to fail loudly in [#2822](https://github.com/sunholo-data/ailang/pull/2822): see [m-verify-mutants-unreadable-test-inputs.md](m-verify-mutants-unreadable-test-inputs.md). User guide: [Contracts & Verification](../../../docs/docs/guides/contracts.mdx)
**Target**: v1.1.0
**Priority**: P1 (High — closes the "verified but vacuous contract" trust gap)
**Estimated**: ~8 hours (1 milestone)
**Source**: `inbox_1797286398676_786cc808` (2026-12-14, cli)
**Dependencies**:
- `cmd/ailang/verify.go` (`verifyCommand`, `witnessReplayer`, `verifyModulesFromPipeline`)
- `cmd/ailang/test.go` (`runTestFile`, `ailangTesting.TestConfig`)
- `internal/smt/verify.go` (`smt.Verify`)

> The sections below describe the state before the feature landed.

## Problem

A contract that verifies can still be too weak to catch the bug it was written to prevent. Measured on v1.0.0: a date validator whose contract verified *also* verified after a mutation that gave February 31 days, because the contract only constrained the result's range. `"verified"` proves the code satisfies the contract; nothing in the toolchain checks whether the contract (or test suite) would actually reject a buggy implementation.

## Current Code & Gaps

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`):

- **`cmd/ailang/verify.go`**: supports single-file verification and `--package <dir>`, but has no `--mutants` flag or mutation runner.
- **`internal/ast/ast_decl.go`**: `FuncDecl` records `Name`, `Pos`, and `Body` (`Expr` with `Position()`), which gives an exact lexical boundary after `requires`/`ensures` clauses so mutations can be strictly confined to the function body and never touch contract text.
- **`cmd/ailang/test.go:157`**: `runTestFile(filename, cfg)` runs inline and named tests in a `.ail` file in-process via `ailangTesting.RunTestsFromFileWithConfig`.

## Exact CLI & Manifest Design

### CLI Interface

```bash
ailang verify --mutants <manifest.json> [more-manifests.json...] [--json] [--timeout 5s] [--verify-recursive-depth 2] [--int-model unbounded|int64] [--strict]
```

Because `parseInterspersed` parses `--mutants` and leaves any extra shell-expanded glob arguments in `fs.Args()`, `ailang verify --mutants mutants/*.json --json` works directly in POSIX shells.

### Manifest JSON Schema

One manifest per module:

```json
{
  "source": "date_validator.ail",
  "tests": ["date_validator_test.ail"],
  "expect": "pass",
  "mutants": [
    {
      "id": "feb-31",
      "function": "daysInMonth",
      "find": "28",
      "replace": "31",
      "bug": "allows February 31"
    },
    {
      "id": "equiv-order",
      "function": "daysInMonth",
      "find": "a + b",
      "replace": "b + a",
      "bug": "commutative addition",
      "equivalent": true,
      "reason": "integer addition is commutative"
    }
  ]
}
```

- `source` (required): path to the `.ail` module (resolved relative to the manifest's directory if relative, with fallback to CWD).
- `tests` (optional): additional test `.ail` files to run against the mutated module when Z3 does not kill the mutant by proof. (Any inline/named tests inside `source` itself are always run when proof does not kill.)
- `expect` (optional): `"pass"` (default) or `"fail"`. A manifest with `"expect": "fail"` is a self-test: it passes the CLI gate iff the raw mutation gate **fails**, proving the gate can fail.
- `mutants`: list of mutant entries `{id, function, find, replace, bug, equivalent?, reason?}`.

### Evaluation Semantics

1. **Baseline verification**: Compile and `smt.Verify` the unmutated `source` (respecting `--timeout`, `--verify-recursive-depth`, `--int-model`, `--strict`, and `witnessReplayer`). Record all functions whose baseline status is `"verified"`.
2. **Body-only scoping & `INVALID` check**:
   - Parse `source` via `internal/lexer` + `internal/parser` to find `m.Function`'s `ast.FuncDecl` and extract the exact byte span of `fd.Body` (strictly after `requires`/`ensures` clauses).
   - `find` must be non-empty and occur **exactly once** inside `fd.Body`. Zero or multiple occurrences mark the mutant `INVALID` (contract text is never mutated).
   - If `equivalent: true` with empty `reason` and empty `bug`, mark `INVALID`.
3. **Scratch copy & compilation**:
   - Replace the single occurrence of `find` with `replace` inside `fd.Body` and write the mutated file into a temporary scratch directory (preserving the source filename, and copying any `tests` files into the scratch dir if needed).
   - Compile the mutated file with `pipeline.Run`. A compile/type error marks the mutant `INVALID` (so a broken replacement cannot masquerade as a contract kill).
4. **Kill by proof**:
   - Run `smt.Verify` on the mutated file.
   - If `m.Function`'s result has `status == "counterexample"`: status is **`KILLED`**, `killed_by: "proof"`, with `counterexample` (model bindings + reason) recorded in the report.
5. **Kill by tests**:
   - Otherwise, run tests (`runTestFile` on the mutated scratch file and any manifest `tests` files).
   - If any test fails: status is **`KILLED`**, `killed_by: "test"`, with `failed_tests` (names of failing tests/properties) recorded in the report.
6. **Survivor**:
   - Otherwise: status is **`SURVIVED`** (recording the verifier's status for `m.Function`, e.g. `"verified"` or `"inconclusive"`, so readers can distinguish weak contracts from Z3 inconclusiveness).
7. **Gate decision**:
   - **Coverage check**: Every baseline `"verified"` function must have at least one non-equivalent mutant in the manifest. Any missing function is listed in `uncovered_verified_functions` and fails the gate.
   - **Equivalent check**: A mutant with `equivalent: true` **must** survive. If it is killed, it is flagged (`equivalent_killed`) and fails the gate.
   - **Raw gate pass**: `invalid == 0 && survived_non_equivalent == 0 && equivalent_killed == 0 && len(uncovered_verified_functions) == 0`.
   - **`expect: "fail"`**: Manifest passes iff raw gate failed.
   - **Exit code**: `0` if every manifest passes; `1` otherwise.

### JSON Report Shape (`--json`)

```json
{
  "schema": "ailang.verify.mutants/v1",
  "passed": true,
  "manifests": [
    {
      "manifest": "mutants/date.json",
      "source": "date_validator.ail",
      "expect": "pass",
      "raw_passed": true,
      "passed": true,
      "baseline_verified": ["daysInMonth"],
      "uncovered_verified_functions": [],
      "summary": {
        "total": 1,
        "killed_by_proof": 1,
        "killed_by_test": 0,
        "survived": 0,
        "equivalent_survived": 0,
        "equivalent_killed": 0,
        "invalid": 0
      },
      "mutants": [
        {
          "id": "feb-31",
          "function": "daysInMonth",
          "bug": "allows February 31",
          "status": "KILLED",
          "killed_by": "proof",
          "verify_status": "counterexample",
          "counterexample": ["month = 2", "day = 31"]
        }
      ]
    }
  ]
}
```

## Implementation Plan

- `cmd/ailang/verify.go`: add `--mutants` flag and dispatch to `verifyMutantsCommand`.
- `cmd/ailang/verify_mutants.go`: manifest loading, AST+lexer function-body span extraction, scratch-dir mutation application, baseline + per-mutant `smt.Verify` & `runTestFile` execution, coverage/equivalent/expect-fail gate logic, human & JSON output.
- `cmd/ailang/verify_mutants_test.go`: unit + E2E tests covering:
  - Mutant killed by Z3 proof (`killed_by: "proof"`, counterexample populated)
  - Mutant killed by tests (`killed_by: "test"`, failed test names populated)
  - Weak contract survivor fails gate (exit non-zero)
  - `expect: "fail"` self-test manifest passes when survivor exists
  - `INVALID` when `find` is missing, appears twice, or only appears in `requires`/`ensures` (proving contract text is never mutated)
  - `equivalent: true` passes when survived, fails when killed
  - Uncovered baseline-verified function fails gate

## Acceptance Criteria

- `ailang verify --mutants <manifest> [--json]` runs end-to-end with zero changes to `internal/smt/` soundness.
- Contract text (`requires`/`ensures`) is never mutated.
- `go test ./cmd/ailang -run TestVerify`, `make check-file-sizes`, `make check-boundaries`, and `gofmt` all pass.

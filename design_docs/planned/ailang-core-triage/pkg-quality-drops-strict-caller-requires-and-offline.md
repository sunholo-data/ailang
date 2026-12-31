# cmd/ailang: `ailang pkg quality --strict` fails to forward `Strict` (`EnforceCallerRequires`) to `verifyPackage`, drops `requires_violation` caveats, and lacks `--offline`

- **Date**: 2026-12-31
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `pkgQualityCommand`, `measurePackageQuality`, `qualityMeasureOptions`, `verifyPackage`, `verifyOneModule`, `EnforceCallerRequires`, `CaveatRequiresViolation`, `FetchIndex` across `cmd/ailang/` and `internal/{pkg,smt}/`
- **Estimate**: ~35–55 lines across `cmd/ailang/pkg_quality.go`, `cmd/ailang/verify_package.go`, `internal/pkg/verify_report.go`, and `cmd/ailang/pkg_quality_test.go`

## Why

Found while auditing the package-level compiler/Z3 referee join (`Language ↔ Package Swarm ↔ Self-Training`) for **Symbiosis Mission Clauses 2 & 4** (`tools/pkgpar_swarm/pilot.sh` and Queue Items 5, 6, and 9b).

Every single-file verification command in `cmd/ailang/` (`verify.go:199`, `ai_check.go:255`, `verify_mutants.go:416`) and package-level `ailang verify --package --strict` (`verify.go:81` → `verify_package.go:119`) wires `--strict` to `smt.VerifyOptions{EnforceCallerRequires: true}` so an uncontracted exported function whose body calls a local or imported function in violation of the callee's `requires` precondition is refuted by Z3 with `reason_code: "requires_violation"` (`internal/smt/verify_caller_requires.go:115-128`).

`ailang pkg quality` has two verification blind spots plus one offline-referee hazard:

1. **`ailang pkg quality --strict` silently ignores `--strict` during Z3 contract verification (`cmd/ailang/pkg_quality.go:37, 65, 87-90, 155`)**:
   - `pkgQualityCommand` defines `strict := fs.Bool("strict", false, "Promote warn-level badges to gates (exit 2)")` (`pkg_quality.go:37`),
   - Calls `measurePackageQuality(dir, qualityMeasureOptions{RunAttested: !*noRun, Z3Timeout: *timeout})` (`pkg_quality.go:65`) — `qualityMeasureOptions` (`pkg_quality.go:87-90`) has **no `Strict` field**,
   - And `measurePackageQuality` (`pkg_quality.go:155`) calls:
     ```go
     verifyPackage(absDir, verifyPackageOptions{Timeout: opts.Z3Timeout, RecursiveDepth: 2, WallCap: 120 * time.Second})
     ```
     leaving `verifyPackageOptions.Strict` permanently `false` (`EnforceCallerRequires: false`) even when `--strict` was passed on the command line.
   - Consequence: a package where an uncontracted export calls `board.coordToSq(-1, 0)` (violating `requires { file >= 0 && file < 8 && rank >= 0 && rank < 8 }`) is rejected by `ailang verify --package . --strict` (`counterexample: 1`, `requires_violation`), **but passes `ailang pkg quality --strict --json .` with `counterexample: 0` and exit `0`**.

2. **Non-strict `verifyPackage` drops `CaveatRequiresViolation` advisories (`cmd/ailang/verify_package.go:121-128, 188-198`)**:
   - When `EnforceCallerRequires == false`, `callerRequires` (`internal/smt/verify_caller_requires.go:130-132`) records `Caveat{Kind: "requires_violation", ...}` on the uncontracted function's row rather than turning it into a `counterexample`.
   - Unlike `cmd/ailang/ai_check.go:46-52` (which surfaces `uncontracted_requires_violations` in `--json`), `verifyOneModule` (`verify_package.go:121-128`) and `packageVerifyItem` (`verify_package.go:188-198`) drop `r.Caveats` and `UncontractedRequires`, leaving zero trace in `ailang verify --package --json` or `ailang pkg quality --json`.

3. **Unconditional live registry HTTP fetch on every `ailang pkg quality` call (`cmd/ailang/pkg_quality.go:177-183`)**:
   - `measurePackageQuality` unconditionally calls `pkg.NewRegistryClient().FetchIndex()` (`30 s` HTTP timeout in `internal/pkg/registry.go:53`) with no `--offline` flag, adding external network dependency/timeout risk when `pkg quality` is used as a fast local inner-loop referee in swarm/eval harnesses (`tools/pkgpar_swarm/pilot.sh:583`).

## Suggested fix

1. **Forward `Strict: *strict` into `qualityMeasureOptions` and `verifyPackageOptions`** in `cmd/ailang/pkg_quality.go:65, 87, 155` so `ailang pkg quality --strict` enforces `EnforceCallerRequires: true` (`PUB006` on cross-package/local `requires_violation`), matching `ailang verify --package --strict`.
2. **Preserve `CaveatRequiresViolation` counts/items in `ModuleVerifyReport` / `PackageVerifyReport`** (`internal/pkg/verify_report.go` + `cmd/ailang/verify_package.go`) so non-strict `ailang pkg quality --json` and `ailang verify --package --json` report advisory caller-`requires` violations (paralleling `ai_check.go`'s `uncontracted_requires_violations`).
3. **Add `--offline` to `ailang pkg quality`** to skip `client.FetchIndex()` / `measureAgainstPrevious` cleanly during local offline verification and self-training referee loops.

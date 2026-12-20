# Unified `--package-dir` Flag Across `run`, `check`, `test`, and `verify`

**Status**: Planned
**Target**: v1.2.0
**Priority**: P2 (Medium) — inconsistent flag shape causes repeated CLI usage errors for humans and AI agents
**Estimated**: 2 days
**Dependencies**: None
**Change class**: **CLI flag surface (backwards-compatible additive)** (`cmd/ailang/main_run.go`, `cmd/ailang/commands_language.go`, `cmd/ailang/verify.go`, `cmd/ailang/output_flags.go`, `cmd/ailang/test.go`; preserves all Stable command flags under the 1.x stability promise)

**Source**: GitHub issue `#2612` (`sunholo-data/ailang`).

## Problem Statement

Four core commands accept a package directory whose `ailang.toml` governs the invocation, using **three incompatible flag shapes**:

| Command | Stability Tier | Current Flag | Type | Default | Source |
|---|---|---|---|---|---|
| `ailang run` | Stable (`stability.md:189`) | `--package-dir <dir>` | `string` | `""` (find upward from file) | `cmd/ailang/main_run.go:97` |
| `ailang check` | Stable (`stability.md:183`) | `--package` (+ optional positional `[dir]`) | `bool` | `false` (`dir` defaults to `"."`) | `cmd/ailang/commands_language.go:401,480-483` |
| `ailang test` | Stable (`stability.md:190`) | `--package` (+ optional positional `[dir]`) | `bool` | `false` (`dir` defaults to `"."`) | `cmd/ailang/commands_language.go:253,313-315` |
| `ailang verify` | Experimental (`stability.md:213`) | `--package <dir>` | `string` | `""` | `cmd/ailang/verify.go:28` |

**Current State (verified)**:
- **`ailang run`** registers `--package-dir` (`fs.String`, `cmd/ailang/main_run.go:97`), passes it as `runner.Options.PackageDir` (`cmd/ailang/main_run_exec.go:121`, `internal/runner/run.go:57,244`), runs `checkPackageDirFloor` for `VER003` (`cmd/ailang/main_run_exec.go:190-195`), treats it as an unchosen grant for `E_CAPS_MISSING` (`internal/runner/run.go:300`), refuses it under `--policy` (`cmd/ailang/run_policy.go:86`), emits it in generated `[bin]` shims (`internal/pkg/bin.go:262`), and forbids setting it inside `[bin].run_flags` (`internal/pkg/manifest.go:471`).
- **`ailang check`** registers `--package` as a **boolean** (`checkFS.Bool`, `cmd/ailang/commands_language.go:401`), expects 0 or 1 positional dir (defaults to `"."`, lines 480-483), rejects `NArg() > 1` with exit 2 (lines 471-475), rejects `--fix` (lines 476-479), rejects `--strict-bytecode` (lines 446-449), and calls `checkPackageWithContext` (`cmd/ailang/check_package.go:22`).
- **`ailang test`** registers `--package` as a **boolean** (`testFlags.Bool`, `cmd/ailang/commands_language.go:253`), expects 0 or 1 positional dir (defaults to `"."`, lines 313-315), rejects `len(paths) > 1` with exit 2 (lines 316-320), records `cfg.ReplayTarget = "--package " + quoted[0]` (line 330), and calls `runPackageTests` (`cmd/ailang/test.go:239`). Crucially, live callers invoke `ailang test --package --format json <dir>` (`cmd/ailang/pkg_quality.go:205`, `cmd/ailang/test_json_output_test.go:148`, V3).
- **`ailang verify`** registers `--package` as a **string** (`fs.String`, `cmd/ailang/verify.go:28`), calls `verifyPackageCommand` (`cmd/ailang/verify.go:51-61,217`) → `verifyPackage` (`cmd/ailang/verify_package.go:39`), and pairs it with `--wall-cap` (line 30).
- **Existing aliasing helper**: `cmd/ailang/output_flags.go:75-77` already defines `aliasStringFlag(fs, target, alias, usage)` and documents the repository convention for **not** emitting noisy per-invocation deprecation warnings for widely-taught spellings (lines 16-26, V4).
- **Stability gate coverage**: `docs/docs/reference/stability.md:177` notes that CLI command existence/tiers are gated by `make check-stable-surface`, while individual flags are **not** yet machine-gated and rely on review — so backwards compatibility must be designed and tested directly.

**Impact**: Calling `ailang check --package-dir .`, `ailang test --package-dir .`, or `ailang verify --package-dir .` fails with `flag provided but not defined`; calling `ailang run --package . main.ail` fails identically; calling `ailang verify --package` without an argument fails differently from `ailang check --package`. Both humans and AI agents repeatedly hit avoidable exit-2 flag errors.

## Goals

1. Provide **one consistent flag** — `--package-dir <dir>` — that accepts a package root directory on all four commands: `run`, `check`, `test`, and `verify`.
2. Preserve **100% backwards compatibility** with every existing invocation under the 1.x stability promise:
   - `ailang run --package-dir <dir> <file.ail>`
   - `ailang check --package [dir]` (including `ailang check --package` and `ailang check --package --json <dir>`)
   - `ailang test --package [dir]` (including `ailang test --package --format json <dir>` from `pkg_quality.go:205`)
   - `ailang verify --package <dir>`
3. Fail loudly (exit 2) on contradictory combinations (e.g. passing both `--package` and `--package-dir` with different directories, or `--package-dir <dir>` plus extra positional paths on `check`/`test`).
4. Align `--help` usage strings, replay output, and `docs/docs/reference/cli.md` around `--package-dir <dir>` while clearly marking legacy `--package` spellings as accepted aliases.

## Non-Goals

- No removal or breaking type change of `--package` on `check`, `test`, or `verify` in 1.x.
- No change to `ailang run`'s runtime semantics for `--package-dir` (`VER003`, `E_CAPS_MISSING`, `MOD010` relaxation, `--policy` refusal, `[bin]` shim generation).
- No mass sweep of internal callers (`pkg_quality.go`, `pkg_checkpoint.go`, `coordinator_cloud_cascade.go`, `cmd/registry-validator/validate.go`) — they continue working unchanged (optional follow-up).
- No per-invocation stderr deprecation spam for `--package` (matching the established `cmd/ailang/output_flags.go:16-26` precedent for `--format json`).
- No change to unrelated package subcommands (`ailang pkg *`), which already operate on the current directory.

## Design Options

### Option A — Unify on `--package <dir>` (string) everywhere

Convert `check` and `test`'s boolean `--package` to `fs.String`, and add `--package` as an alias for `--package-dir` on `run`.

- **Why rejected (verified breakage)**: Go's `flag` package requires a string flag's next token to be its value. Live invocations `ailang test --package --format json .` (`cmd/ailang/pkg_quality.go:205`, `cmd/ailang/test_json_output_test.go:148`, V3) would silently parse `"--format"` as the package directory and fail! Bare `ailang check --package` / `ailang test --package` (defaulting to `.`) would also break. Implementing optional-arg parsing outside `flag.FlagSet` fights Go's stdlib parser and creates fragile edge cases with interspersed flags (`parseInterspersed`, `parseTestArgs`).

### Option B — Unify on boolean `--package` + positional `[dir]` everywhere

- **Why rejected**: Impossible for `ailang run`, whose positional argument is `<file.ail>` followed by program arguments (`ailang run --package-dir <dir> <file.ail> -- <args>`).

### Option C — **Unify on `--package-dir <dir>` (string) as the canonical flag across all four commands (recommended)**

Keep `--package-dir <dir>` as the canonical spelling (already live on `run`, already embedded in every installed `[bin]` shim at `internal/pkg/bin.go:262`, already referenced by `internal/pkg/manifest.go:471` and `cmd/ailang/run_policy.go:86`), and add it cleanly to `check`, `test`, and `verify`:

| Command | Canonical Flag (new/kept) | Existing Alias (kept unchanged) | Conflict Rule (exit 2) |
|---|---|---|---|
| `ailang run` | `--package-dir <dir>` (unchanged) | *(none; optional: see Open Q1)* | Existing `--policy` refusal unchanged |
| `ailang check` | `--package-dir <dir>` (new `fs.String`) | `--package` (`bool`, unchanged) | Refuse both set + positional conflict; refuse `--package-dir` with positional args, `--verify`, `--fix`, or `--strict-bytecode` |
| `ailang test` | `--package-dir <dir>` (new `fs.String`) | `--package` (`bool`, unchanged) | Refuse both set + positional conflict; refuse `--package-dir` with positional args |
| `ailang verify` | `--package-dir <dir>` (new via `aliasStringFlag`) | `--package <dir>` (`string`, unchanged) | Last-wins via `aliasStringFlag`, matching `output_flags.go:69-77` (or explicit conflict check if both passed with different values) |

**Why this wins**:
1. Zero breaking changes to any existing command, script, shim, test, or frozen teaching prompt.
2. Reuses the repository's existing `aliasStringFlag` helper (`cmd/ailang/output_flags.go:75-77`) and follows the exact `output_flags.go` precedent for canonical-spelling unification without stderr noise.
3. Matches the unambiguous semantics of a directory-valued flag on commands that take positional files (`run`, and multi-path `check`/`test`).
4. Leaves `[bin]` shims, `[bin].run_flags`, and `--policy` completely untouched.

| Criterion | A (`--package <dir>`) | B (bool `--package`) | **C (`--package-dir <dir>`)** |
|---|---|---|---|
| Works uniformly on `run`, `check`, `test`, `verify` | ✓ | ✗ (`run` needs `<file>`) | **✓** |
| Preserves `test --package --format json .` | ✗ (breaks V3!) | ✓ | **✓** |
| Preserves bare `check --package` / `test --package` | ✗ | ✓ | **✓** |
| Preserves `[bin]` shims & `--policy` unchanged | ✗ (needs alias) | ✗ | **✓** |
| Pure stdlib `flag` parsing (no custom hack) | ✗ | ✓ | **✓** |
| Reuses `aliasStringFlag` (`output_flags.go`) | ✗ | ✗ | **✓** |

## Detailed Design (Option C)

### 1. Shared Flag-Resolution Helper

Add a small helper in `cmd/ailang/output_flags.go` (or a new sibling `cmd/ailang/package_flags.go` — ~45 LOC):

```go
// resolvePackageDirFlag reconciles the canonical --package-dir <dir> flag
// with the legacy boolean --package [dir] mode on check and test.
// Returns (dir, isPackageMode, err).
func resolvePackageDirFlag(cmdName, packageDir string, packageBool bool, packageDirSet bool, paths []string) (string, bool, error) {
    if packageDirSet && packageDir == "" {
        return "", false, fmt.Errorf("--package-dir requires a non-empty directory path")
    }
    if packageDirSet && packageBool {
        if len(paths) > 0 && filepath.Clean(paths[0]) != filepath.Clean(packageDir) {
            return "", false, fmt.Errorf("%s: --package-dir %q conflicts with positional path %q", cmdName, packageDir, paths[0])
        }
        if len(paths) > 1 {
            return "", false, fmt.Errorf("%s: --package-dir takes one package directory, got extra paths: %s", cmdName, strings.Join(paths, " "))
        }
        return packageDir, true, nil
    }
    if packageDirSet {
        if len(paths) > 0 {
            return "", false, fmt.Errorf("%s: --package-dir %q cannot be combined with positional path(s): %s (pass the directory to --package-dir only)", cmdName, packageDir, strings.Join(paths, " "))
        }
        return packageDir, true, nil
    }
    if packageBool {
        if len(paths) > 1 {
            return "", false, fmt.Errorf("%s: --package takes one package directory, got %d paths: %s", cmdName, len(paths), strings.Join(paths, " "))
        }
        dir := "."
        if len(paths) == 1 {
            dir = paths[0]
        }
        return dir, true, nil
    }
    return "", false, nil
}
```

Checking `packageDirSet` via `fs.Visit` mirrors the exact presence-detection pattern already used for `--seed` / `--random-seed` in `cmd/ailang/commands_language.go:280-288`!

### 2. Per-Command Changes

1. **`cmd/ailang/main_run.go`** (line 97):
   - Keep `--package-dir` unchanged. Update usage string only if needed to note it is the canonical package flag shared with `check`, `test`, and `verify`. (Keep `--policy` refusal at `cmd/ailang/run_policy.go:86` and `VER003` check at `cmd/ailang/main_run_exec.go:190-195` untouched.)
2. **`cmd/ailang/commands_language.go` — `runCheckCommand`** (lines 387-518):
   - Register `packageDirCheck := checkFS.String("package-dir", "", "Check entire package at this directory (reads ailang.toml; canonical form of --package [dir])")`.
   - Keep `packageCheck := checkFS.Bool("package", false, "Alias for --package-dir using optional positional [dir] (default: .)")`.
   - Detect `packageDirSet` via `checkFS.Visit`, call `resolvePackageDirFlag("check", *packageDirCheck, *packageCheck, packageDirSet, checkFS.Args())`, exit 2 on error.
   - Pass `isPackageMode` into the existing `--strict-bytecode` (line 446), `--verify` (reject combining `--package-dir` with `--verify`, matching the single-file check), and `--fix` (line 476) guards, and call `checkPackageWithContext(pkgDir, ...)`.
   - Update `--help` lines (`cmd/ailang/commands_language.go:500`) to list `--package-dir <dir>` first and `--package [dir]` directly beneath as the accepted alias.
3. **`cmd/ailang/commands_language.go` — `runTestCommand`** (lines 244-342) and **`cmd/ailang/test.go`** (lines 244, 397-428):
   - Register `packageDirFlag := testFlags.String("package-dir", "", "Run tests in package at this directory (reads ailang.toml; canonical form of --package [dir])")`.
   - Keep `packageFlag := testFlags.Bool("package", false, "Alias for --package-dir using optional positional [dir] (default: .)")`.
   - Detect `packageDirSet` via `testFlags.Visit`, call `resolvePackageDirFlag("test", *packageDirFlag, *packageFlag, packageDirSet, paths)`, exit 2 on error.
   - Update `cfg.ReplayTarget`:
     - When `packageDirSet`: `"--package-dir " + replayTargetArg(pkgDir)`.
     - When legacy `packageFlag` only: keep `"--package " + quoted[0]` (preserving exact existing replay bytes for legacy invocations).
   - Update `printTestHelp()` (`cmd/ailang/test.go:406,421-422`) to document `--package-dir <dir>` as canonical and `--package [dir]` as an accepted alias.
   - Update the hint line in `runPackageTests` (`cmd/ailang/test.go:244`) to mention `--package-dir`.
4. **`cmd/ailang/verify.go`** (lines 28-80):
   - Register `packageFlag := fs.String("package-dir", "", "Verify every exported module of the package at this directory")` and immediately call `aliasStringFlag(fs, packageFlag, "package", "Alias for --package-dir")` (reusing `cmd/ailang/output_flags.go:75-77`).
   - Update the missing-argument usage block (`cmd/ailang/verify.go:75,77`) to list `--package-dir <dir>` and note `--package <dir>` as an accepted alias; update `--wall-cap` usage line to `"With --package-dir / --package: ..."`.
   - Note: `verify.go` keeps its existing `if *packageFlag != ""` branch (`cmd/ailang/verify.go:51-61`), plus an explicit check if `--package-dir` or `--package` was passed with an empty string `""` (exit 2 with a clear error instead of falling through to "missing file argument").
5. **Docs**:
   - `docs/docs/reference/cli.md`: document `--package-dir <dir>` consistently on `run`, `check`, `test`, and `verify`, noting `--package` as an accepted alias on `check`, `test`, and `verify`.
   - `docs/docs/guides/packages.md`: show `--package-dir .` alongside or replacing `--package .` examples (both remain valid).

### 3. Error Diagnostics

No new `XXXnnn` error codes are required — CLI usage errors follow the existing `Error: <cmd>: ...` stderr format with exit code 2 (matching `cmd/ailang/commands_language.go:290-291,317-319,431-432,472-478`):

- `Error: check: --package-dir "../lib" cannot be combined with positional path(s): src/main.ail (pass the directory to --package-dir only)`
- `Error: test: --package-dir "../lib" conflicts with positional path "../other"`
- `Error: --package-dir requires a non-empty directory path`

### 4. Implementation Plan & Files to Modify

- **Phase 1 — Shared helper & command wiring** (1 day):
  - `cmd/ailang/package_flags.go` (new, ~50 LOC): `resolvePackageDirFlag`.
  - `cmd/ailang/commands_language.go` (+35 / −15 LOC): wire `--package-dir` on `check` and `test`.
  - `cmd/ailang/verify.go` (+10 / −5 LOC): wire `--package-dir` via `aliasStringFlag` and update usage text.
  - `cmd/ailang/test.go` (+6 / −4 LOC): update `printTestHelp()` and `runPackageTests` hint.
  - `cmd/ailang/main_run.go` (+1 / −1 LOC): clarify usage string if desired (behavior unchanged).
- **Phase 2 — Tests & docs** (1 day):
  - `cmd/ailang/package_flags_test.go` (new, ~160 LOC): unit tests for `resolvePackageDirFlag` + end-to-end binary tests confirming `--package-dir <dir>` succeeds on `run`, `check`, `test`, and `verify`, conflicting flags exit 2, and legacy `--package` forms keep identical behavior.
  - Update `docs/docs/reference/cli.md` and `docs/docs/guides/packages.md`.
  - Run `make check-cli-docs` and `make check-stable-surface`.

## Examples

### Before (`v1.1.0`)

```bash
ailang run --package-dir . src/main.ail
ailang check --package .
ailang test --package .
ailang verify --package .
# Calling --package-dir on check/test/verify fails: flag provided but not defined
```

### After (`v1.2.0` — one consistent flag, all legacy flags still work)

```bash
ailang run    --package-dir . src/main.ail
ailang check  --package-dir .
ailang test   --package-dir .
ailang verify --package-dir .

# All existing spellings continue to work identically:
ailang check  --package .
ailang test   --package --format json .
ailang verify --package .
```

## Conflict Surface

Touches CLI flag parsing in `cmd/ailang/` only; does **not** touch `internal/parser/`, `internal/types/`, `internal/eval/`, `internal/vm/`, or `internal/pkg/`.

1. **Positions extended**: CLI flag sets for `check`, `test`, and `verify` (adding `--package-dir`).
2. **Existing flags in those positions**:
   - `check`: `--package` (`bool`), `--verify`, `--fix`, `--strict-bytecode`, `--format`, `--json`.
   - `test`: `--package` (`bool`), `--format`, `--json`, `--seed`, `--random-seed`.
   - `verify`: `--package` (`string`), `--wall-cap`, `--mutants`, `--json`, `--strict`.
3. **Disambiguation**: `--package-dir` is a distinct flag name with zero collisions on `check`, `test`, or `verify` (verified via grep, V5).
4. **Tests / callers that MUST still work** (verified to exist, V3 & V6):
   - `cmd/ailang/pkg_quality.go:205` (`test --package --format json .`)
   - `cmd/ailang/test_json_output_test.go:148` (`test --package --format json dir`)
   - `cmd/ailang/test_multi_path_test.go:100` (`test --package dir dir` exits non-zero naming `--package`)
   - `cmd/ailang/check_package_strict_fallbacks_test.go` (`check --package dir`)
   - `cmd/ailang/pkg_relative_private_test.go` (`check --package` and `test --package`)
   - `cmd/ailang/verify_package_test.go` (`verify --package`)
   - `cmd/ailang/run_policy_hardening_test.go:133` (`run --policy` refuses `--package-dir`)
   - `internal/pkg/bin.go:262` and `internal/pkg/bin_test.go:73,145,240` (`[bin]` shims pass `--package-dir`)
5. **Intentional incompatibilities**: none. Passing `--package-dir` with empty string `""` exits 2 loudly (instead of silently ignoring the flag).

## Testing Strategy

- **Unit tests (`cmd/ailang/package_flags_test.go`)**: matrix over `(packageDirSet, packageDir, packageBool, paths)` covering all valid, empty, and conflicting combinations.
- **End-to-end tests**: run built `ailang` binary against a minimal temp package with `ailang.toml` for:
  - `check --package-dir <dir>` and `check --package <dir>` (identical pass/exit)
  - `test --package-dir <dir>` and `test --package --format json <dir>` (identical pass/exit; replay target matches spelling)
  - `verify --package-dir <dir>` and `verify --package <dir>`
  - `check --package-dir <dir> <extra>` and `test --package-dir <dir> <extra>` (exit 2)
  - `check --package-dir <dir> --fix` and `check --package-dir <dir> --strict-bytecode` (exit 2 / refused)
  - `run --package-dir <dir> <file>` (unchanged)
- **Gates**: `make check-cli-docs`, `make check-stable-surface`, `go test ./cmd/ailang/...`.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| `check`/`test` callers passing `--package --format json .` broken by flag refactor | High | Option C keeps `--package` as `bool` completely unchanged; `pkg_quality.go:205` and `test_json_output_test.go:148` stay green |
| `--package-dir` combined with `--package` silently ignores one value | Low | `resolvePackageDirFlag` detects presence via `fs.Visit` and exits 2 on mismatch |
| `verify --package` + `--package-dir` with two different dirs resolves last-wins silently | Low | Either document last-wins (matching `aliasStringFlag`) or track both via separate `StringVar`s and refuse mismatched values with exit 2 |
| Future flag drift on Stable commands (`stability.md:177`: flags not yet gated in CI) | Low–Medium | Unit + e2e matrix tests pin both `--package-dir` and `--package` spellings |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Flag resolution is pure and order-independent (conflicts fail loudly) |
| A2: Replayability | +1 | `test` `ReplayTarget` records the exact package flag spelling used |
| A3: Effect Legibility | 0 | No effect or capability-grant semantics change |
| A4: Explicit Authority | 0 | `--policy` still refuses `--package-dir`; `[bin]` shims unchanged |
| A5: Bounded Verification | 0 | No verification changes |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | Eliminates the 3-way flag-shape trap that trips AI agents and scripts across `run`/`check`/`test`/`verify` |
| A8: Minimal Syntax | +1 | Converges 3 incompatible flag shapes onto 1 existing spelling (`--package-dir`) |
| A9: Cost Visibility | 0 | No resource changes |
| A10: Composability | 0 | No language composability changes |
| A11: Structured Failure | +1 | Explicit exit-2 diagnostics for empty or conflicting `--package-dir`/`--package`/positional combinations |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +4** ✅ Proceed to planning.

### Hard Violation Check

- [x] A1 (Determinism): no nondeterminism introduced
- [x] A3 (Effects): no effect changes
- [x] A4 (Authority): no widening of `--policy` or capability grants
- [x] A7 (Machines First): removes repeated flag-guessing errors for agents and CI pipelines

## Acceptance Criteria

- [ ] `ailang run --package-dir <dir> <file>`, `ailang check --package-dir <dir>`, `ailang test --package-dir <dir>`, and `ailang verify --package-dir <dir>` all work consistently.
- [ ] All legacy `--package` invocations remain green without deprecation stderr noise (`check --package`, `check --package <dir>`, `test --package`, `test --package --format json <dir>`, `verify --package <dir>`).
- [ ] Conflicting combinations (`--package-dir` + extra positional path, `--package-dir ""`, mismatched `--package-dir` + `--package <other>`) exit 2 with a clear error message.
- [ ] `--help` output for `check`, `test`, and `verify` lists `--package-dir <dir>` as canonical and `--package` as an accepted alias.
- [ ] `docs/docs/reference/cli.md` and `docs/docs/guides/packages.md` updated; `make check-cli-docs` and `make check-stable-surface` pass.
- [ ] `cmd/ailang/package_flags_test.go` added and `go test ./cmd/ailang/...` passes.

## References

- **Motivation**: GitHub issue `#2612` (`sunholo-data/ailang`)
- **Flag-aliasing precedent & helper**: `cmd/ailang/output_flags.go` (`aliasStringFlag`, lines 16-26 & 69-77)
- **CLI stability tiers**: [stability.md](../../../docs/docs/reference/stability.md) (lines 173-213)
- **CLI reference**: [cli.md](../../../docs/docs/reference/cli.md)
- **Axiom reference**: [Design Axioms](/docs/references/axioms)

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `ailang run` uses `--package-dir` (`string`), enforces `VER003`, refuses under `--policy`, and `[bin]` shims emit it | Read `cmd/ailang/main_run.go:97`, `cmd/ailang/main_run_exec.go:121,190-195`, `cmd/ailang/run_policy.go:86`, `internal/runner/run.go:57,244,300`, `internal/pkg/bin.go:262`, `internal/pkg/manifest.go:471` | **Confirmed** |
| V2 | `ailang check` and `ailang test` use `--package` (`bool`); `ailang verify` uses `--package` (`string`) | Read `cmd/ailang/commands_language.go:253,313-339,401,446-486`, `cmd/ailang/verify.go:28,51-61,75-77` | **Confirmed** |
| V3 | Live callers pass `ailang test --package --format json <dir>`, proving converting `--package` to `fs.String` would break them | Read `cmd/ailang/pkg_quality.go:205` and `cmd/ailang/test_json_output_test.go:148` | **Confirmed** |
| V4 | `aliasStringFlag` helper already exists in `cmd/ailang/output_flags.go` along with the no-stderr-spam policy for legacy spellings | Read `cmd/ailang/output_flags.go:16-26,69-77` | **Confirmed** |
| V5 | `--package-dir` is not currently registered on `check`, `test`, or `verify` | `grep -rn "package-dir" cmd/ailang/main_run.go cmd/ailang/commands_language.go cmd/ailang/verify.go` | **Confirmed** — only `cmd/ailang/main_run.go:97` registers it |
| V6 | All cited regression test files exist | `ls cmd/ailang/test_json_output_test.go test_multi_path_test.go check_package_strict_fallbacks_test.go pkg_relative_private_test.go verify_package_test.go run_policy_hardening_test.go internal/pkg/bin_test.go` | **Confirmed** — all seven exist |
| V7 | CLI flags are not yet machine-gated by `make check-stable-surface` | Read `docs/docs/reference/stability.md:177` | **Confirmed** — `"Flags are not gated yet"` |
| V8 | `run` (`stability.md:189`), `check` (`:183`), and `test` (`:190`) are Stable; `verify` (`:213`) is Experimental | Read `docs/docs/reference/stability.md:183,189,190,213` | **Confirmed** |

## Open Questions (for quorum / sprint planning)

1. Should `ailang run` also accept `--package <dir>` as a hidden alias for `--package-dir`, or keep `run` strictly on `--package-dir` (recommended: keep `run` on `--package-dir` only, avoiding adding a second spelling where only one exists today)?
2. On `ailang verify`, is `aliasStringFlag`'s last-wins behavior acceptable if someone passes both `--package a --package-dir b`, or should `verify` refuse mismatched values with exit 2 like `check` and `test`?
3. Should a follow-up PR migrate internal callers (`cmd/ailang/pkg_quality.go:205`, `cmd/ailang/pkg_checkpoint.go:164`, `cmd/ailang/coordinator_cloud_cascade.go:110,120`, `cmd/registry-validator/validate.go:82`) to `--package-dir` after v1.2.0 ships?

# M-BYTECODE-BRIDGE-RECORDS-AND-WARN: Bridge safety for nominal records and concise fallback note

- **Status**: Implemented (`v1.6.3`, commits `405cfb0044` & `617a86ed02` / PR `#2986`, 2026-12-24)
- **Date**: 2026-12-24
- **Origin**: [bytecode-bridge-record-result-fallback.md](../../planned/ailang-core-triage/bytecode-bridge-record-result-fallback.md) (ple-harness v1.6.0 report)

## Problem

1. **Over-broad nominal record rejection (`internal/bytecode/compiler/bridge_safety.go`)**:
   `vm.BytecodeToEval` and `vm.EvalToBytecode` already convert `TagRecord` ↔ `*eval.RecordValue` recursively, and `vm.EvalToBytecode` converts every `std/` ADT via declaration-order ordinals read from the embedded stdlib (`internal/vm/std_adt.go`, `stdADTOrdinals`).
   However, `unsafeType` in `bridge_safety.go` rejected every nominal record (`stmt.NamedType{Pointer: false}`) unconditionally with `"record <Name> (field types unknown)"` without consulting `declaredTypes`, and fell through to `default` for `stmt.StructType`. Any evaluator-only callee returning a record (e.g. `selfcheck/pkg.loadPackage() -> Package`, where `loadPackage` is evaluator-only because of a closure-arg builtin or `std/zip.scanFold`) poisoned its entire caller chain up to `main`.
2. **Erased type arguments in lowered record declarations (`internal/gen/lower/typeres.go`)**:
   `projectTypeApp` drops `t.Args` for non-`list`/non-`Option` generic type applications (e.g. `Result[Color, string]` or `FoldStep[Color]`), emitting `stmt.NamedType{Name: ..., Pointer: true, Args: nil}`. Allowing `bridge_safety.go` to walk `RecordDecl` fields without preserving those `Args` would let a record containing `Result[Color, string]` slip past the compile-time bridge check and crash at runtime in `EvalToBytecode`.
3. **Verbose nested default warning (`internal/runner/strict_report.go`)**:
   When a run falls back via the evaluator bridge, `WarnEvalOnly` printed a multi-line `⚠` banner with the full recursively-nested `EvalReason` chain (500+ chars for a 1-hop call). LLMs running `ailang run` misread it as an error in their script.

## Audit Findings

- **`stdADTTag` (`internal/vm/std_adt.go`)**: checks the hand-kept `bytecode.StdADTTag` table first, then falls back to `stdADTOrdinals()` parsed once from the embedded `std.FS` for any `std/` module. It covers every `std/` ADT, including `std/json.Json` (verified by `TestArgdecodeJsonBridgesToBytecodeVM`).
- **Direction asymmetry (`internal/vm/convert.go`)**:
  - `toVM` (`EvalToBytecode`): supports primitives, lists, tuples, arrays, records, maps, bytes, and `std/` ADTs. Rejects user ADTs and functions.
  - `toEvaluator` (`BytecodeToEval`): supports primitives, lists, tuples, arrays, records, maps, bytes. Rejects **all** `TagADT` values (including `std/` ADTs like `Option`, `Result`, `Json`) and closures.
- **Cross-module `TypeDecls` (`internal/runner/vm.go`)**: `CompileBytecodeFromResult` iterates every loaded module in `res.Modules` (including transitive imports like `std/json` and `selfcheck/pkg`) and lowers all `*ast.TypeDecl`s with `lowered.Module = modID`.
- **Consumers of `WarnEvalOnly` verbose output**: `tools/vm-parity` passes `--verbose` (`Quiet: false`) and parses the multi-line `⚠ bytecode:` format into `tests/vm_corpus/exceptions.json`; `internal/runner/engine_test.go` also passes `verbose: true`. Non-verbose runs (`Quiet: true`, the CLI default) do not need the full nested chain.

## Design

### 1. Preserve type arguments in `lower.projectTypeApp`
In `internal/gen/lower/typeres.go`, preserve `t.Args` on the `default:` branch of `projectTypeApp` so `Result[Color, string]` and `FoldStep[Color]` retain their element types in `RecordDecl` fields. (`Option` continues to project to `InterfaceType{}`, which `bridge_safety.go` conservatively rejects.)

### 2. Inspect `RecordDecl` fields with direction & cycle safety in `bridge_safety.go`
- Unify `unsafeType` and `unsafeField` around a single recursive helper taking `(t, dir, types, depth, visited, inField)`.
- For `stmt.NamedType` with `!t.Pointer` (nominal record):
  - If `len(types[t.Name]) == 0`, stay conservative: `"record " + t.Name + " (field types unknown)"`.
  - Otherwise, check **all** declarations in `types[t.Name]` (sound under bare-name collisions): every entry must be `stmt.RecordDecl`, and every field must be bridge-safe in direction `dir`.
- For `stmt.NamedType` inside a record field or `Option`/`Result` argument (`inField == true`):
  - If `dir == toEvaluator`: reject all ADTs (even `std/` ADTs), because `BytecodeToEval` rejects `TagADT`.
  - If `dir == toVM`: check `t.Args` recursively; allow `stmt.ADTDecl` only when `strings.HasPrefix(td.Module, "std/")`; recurse into `stmt.RecordDecl` fields; reject `TypeAliasDecl` and user ADTs.
- For `stmt.StructType`: walk `t.Fields` with `dir` and `visited`.
- For `stmt.TupleType`: recurse with `inField` preserved so `(int, Json)` works inside `toVM` records and `Option`/`Result`.
- Cycle safety: maintain a per-branch `visited` set for `RecordDecl` names (delete on return) plus the existing `depth > 20` cap, so recursive records like `type Tree = { val: int, children: [Tree] }` terminate cleanly without false positives.

### 3. Compact one-line `WarnEvalOnly` + keep `WarnEvalOnlyVerbose`
In `internal/runner/strict_report.go`:
- **`WarnEvalOnly`** (default / non-verbose): emits a single calm `note:` line (< ~140 chars for typical cases):
  - 1 entry: `note: 1 evaluator-only function(s) reachable from <entry>: <name>[ at <file>:<line>] (ran via evaluator; BC001)`
  - N > 1 entries: lists up to 3 names, then `+<rest> more`, on one line.
  - Uses `filepath.Base(filepath.ToSlash(e.File))` for short, Windows-safe locations.
- **`WarnEvalOnlyVerbose`** (`--verbose`): preserves the existing multi-line `⚠ bytecode:` format (up to 10 entries with full `e.Reason`) so `tools/vm-parity` and `tests/vm_corpus/exceptions.json` are unaffected.
- **`BC001Report` / `StrictEvalOnlyError`** (`--strict-bytecode`): unchanged — retains the full chain.

In `internal/runner/vm.go`, call `WarnEvalOnlyVerbose` when `!params.Quiet` and `WarnEvalOnly` when `params.Quiet`.

## Acceptance Criteria

1. A caller importing only an evaluator-only function that returns a nominal record (including cross-module records with `std/json.Json` fields, like `selfcheck/pkg.Package`) stays native on the VM (`main.EvalOnly == false`) and produces identical output on `--bytecode` and `--evaluator`.
2. Negative controls still reject before effects run:
   - Record containing a user ADT returned `toVM`.
   - Record containing `Result[Color, string]` (generic std ADT with user ADT arg) returned `toVM`.
   - Record containing `std/json.Json` or `Option[int]` passed `toEvaluator`.
   - Record with no `TypeDecl` in `prog.TypeDecls`.
   - Bare-name collision where one `TypeDecl` is an ADT or unsafe record.
3. Anonymous `stmt.StructType` is validated field-by-field in both directions.
4. `WarnEvalOnly` produces one short `note:` line (`< 140` chars on the `selfcheck/pkg.loadPackage` shape); `--verbose` and `--strict-bytecode` retain full diagnostics.
5. `gofmt`, `go test ./internal/bytecode/... ./internal/vm/... ./internal/runner/... ./internal/gen/lower/... ./cmd/ailang/...`, and `make test-core` pass.

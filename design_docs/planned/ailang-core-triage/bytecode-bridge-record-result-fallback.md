# Bytecode bridge: a record-typed result from an evaluator-only function pulls its whole caller chain off the VM, and the warning is hundreds of characters

- **Date**: 2026-12-24
- **Class**: bug (perf + DX, not correctness)
- **Recommend**: design-doc
- **Searched**: `bridge`, `evaluator-only`, `field types unknown`, `record` across `design_docs/`; read `m-vm-default.md`, `m-vm-coverage-letrec-prelude-bridge.md` (G4), `m-v1-nominal-type-identity.md`, and the `ifc-*`/`ailang-docs-package-module-signatures` triage rows; read `internal/bytecode/compiler/bridge_safety.go`, `internal/gen/lower/typeres.go`, `internal/runner/strict_report.go`
- **Verified**: reproduced first-party on the local v1.6.0 ops build (`8ae0ccf`) — a package-project module whose `loadPackage` is evaluator-only for its own root cause (closure-arg builtin `std/list.takeFlatMap`) and returns a record prints exactly the reported message, and `main` runs on the evaluator with correct output:

  ```
  ⚠ bytecode: 1 evaluator-only function(s) reachable from main run on the evaluator via the bridge (--strict-bytecode rejects them as BC001):
      run.main at run.ail:6: references evaluator-only demo/selfcheck/pkg.loadPackage, whose result (record Package (field types unknown)) cannot cross the VM/evaluator bridge; demo/selfcheck/pkg.loadPackage is evaluator-only because: references evaluator-only std/list.takeFlatMap, whose parameter 2 (a function value) cannot cross the VM/evaluator bridge; std/list.takeFlatMap is evaluator-only because: compiler: pure builtin "__list_takeFlatMap" has no VM implementation (closure-arg: function-typed parameter; needs a native HOF port)
  ```

  The reporter's own repro is external (ple-harness commit `bd1baaf`, `prompts/selfcheck/pkg.ail`) and not reachable from this repo; the mechanism above is the same shape.

## Why

The compile-time safety net (`markBridgeUnsafeCallers`, `internal/bytecode/compiler/bridge_safety.go`) marks a caller evaluator-only when it references an already-evaluator-only callee **and** the callee's signature has any unbridgeable part. The record arm of `unsafeType` (`bridge_safety.go:154`, "A nominal record: its field types are not projected") rejects **every** nominal record result unconditionally — `declaredTypes` is never consulted for a bare record, only for values inside `Option`/`Result` (`unsafeField`). So a callee that is evaluator-only for an unrelated root cause (an unported closure-arg builtin, in the repro) also poisons every caller that merely receives a record from it, up to `main`. Confirmed by contrast: when nothing is evaluator-only, the same cross-module record result compiles natively and passes `--strict-bytecode` — so the cost is entirely conditional on the callee's own fallback, and the reporter is right that the run stays correct.

Two separable defects, one report:

1. **Over-broad record rejection** — whether a record result can cross the bridge is decided without looking at the record's fields, even though the field types exist in the declaring module and `unsafeField` already walks them for `Option`/`Result` contents. The fix is the same trade M-VM-COVERAGE G4 already ruled on for ADTs ("carry type identity in VM values vs propagate evaluator-only status statically — both recommended, identity is the fix"): project record field types at lowering (`internal/gen/lower/typeres.go`, which today keeps fields only for anonymous records inside type arguments) or look up the declaring module's `RecordDecl` at bridge-check time, and correspondingly extend `EvalToBytecode` (`internal/vm/convert.go`) to actually carry the record. Relaxing a deliberately conservative check is a semantics decision — its own comment says a false negative costs a crash — so this is row 3/4, not a patch.
2. **The warning length** — `WarnEvalOnly` (`internal/runner/strict_report.go:125`) prints `e.Reason` verbatim, and `markBridgeUnsafeCallers` (`bridge_safety.go:69`) composes each caller's reason by *nesting* the callee's full reason, so the text grows with call-chain depth (the repro's one-callee line is already ~500 chars; a 3-deep chain would be far worse). Models read it as an error, which is the reported harm. On its own this is a ~10–15 line change (print only the first clause plus a pointer, full chain behind `--verbose` or `EvalOnlyEntry` decomposition) in 1–2 files — direct-fix scale — but it is the lesser half of this report and is listed here rather than dispatched separately.

**Not a duplicate.** `m-vm-coverage-letrec-prelude-bridge.md` (implemented) chose the static-propagation safety net and named value-level type identity as the real fix; this report is a residual of that net, not a re-litigation of G4. `m-v1-nominal-type-identity.md` (planned, P0, in progress) introduces qualified type identity and already touches `bridge_safety.go`'s bare-name tables (its §1 lists `bridge_safety.go:121`); it does not currently promise record-field projection across the bridge, so it is the natural home for fix 1 — a design doc should either fold this in as a milestone of that work or reference it for the declaration-lookup mechanism.

**Reporter's unmeasured claim**: the time cost of running `main` + loader on the evaluator is unmeasured; the design doc should measure it on the ple-harness shape before ranking the fix.

**Estimate if forced to direct-fix (obeyed: this fails it):** fix 1 spans `internal/gen/lower/typeres.go` or `internal/bytecode/compiler/bridge_safety.go` plus `internal/vm/convert.go` and the bridge tests; fix 2 spans `internal/runner/strict_report.go` plus the reason composition in `internal/bytecode/compiler/bridge_safety.go`. Both together: several files, well over 2 lines, and fix 1 changes what the gate accepts.

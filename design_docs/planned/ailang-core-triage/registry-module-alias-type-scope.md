# Module-registry type scope never binds `Alias.Type` — qualified types through `import X as Alias` fail in the WASM/browser build but pass on the CLI

- **Date**: 2026-07-18
- **Class**: bug (CLI/browser divergence; aliased-import types unreachable in the registry path)
- **Recommend**: design-doc
- **Searched**: `module alias`, `import alias`, `qualified type`, `QUALIFIED_TYPE`, `typeScope` across `design_docs/` (incl. `planned/`, `implemented/`, `rejected/`). Hits: `rejected/m-import-alias.md` — retracted doc, only rules that aliases *exist* and that `import M (f,g) as X` is the unsupported combined form, nothing on type-scope parity; `unknown-type-name-in-signature.md` — the elaborator-side "no authoritative in-scope type-name set" problem this report sits next to, but it rules on *unknown* names becoming opaque `TCon`s, not on the registry's scope construction; `test-harness-import-resolution-divergence.md` — same divergence family (harness/registry reconstructing import context instead of reusing the pipeline's) but for `ailang test` rows and loader bases, not the REPL/WASM type scope. No doc rules on this.
- **Estimate**: omitted (design-doc)

## Verified mechanism (all three citations check out at current dev)

- **CLI (working):** `internal/pipeline/pipeline_module_imports.go` (`imp.ModuleAlias` block, lines 199–230) binds every exported type of the aliased module as `Alias.<Name>` into `imports.ExplicitTypes`, plus the module-less builtin collections `M.Map` / `Array` special-cased for `std/map` / `std/array`, plus aliased re-exports and type aliases.
- **Registry (broken):** `internal/repl/registry_type_scope.go` (`ModuleRegistry.typeScope`) — the doc comment itself claims "the precedence is types.TypeScope's (the CLI pipeline's)" — binds local types, selective-import symbols (with per-symbol aliases), direct/closure module types and re-exports, but has **no `imp.ModuleAlias` branch at all**: no `Alias.<Name>` bindings, no Map/Array counterpart.
- **Failure point:** `internal/elaborate/type_scope.go:89` raises `TC_UNKNOWN_QUALIFIED_TYPE` when the qualified name misses. `ailangLoadModule` (`cmd/wasm/main.go:266`, wired to the `ModuleRegistry`) is the reported surface; the divergence also affects any registry consumer, not just WASM.

The report's controls confirm the split: selective `import std/map (Map, size, empty)` works (symbols path is implemented in the registry) and alias-qualified *values* work, only alias-qualified *types* miss. Same failure for `J.Json`, second-module `L.Box`, and `import lib (Box)` accepted — consistent with the mechanism.

## Why design-doc, not direct-fix

The concept is unambiguous — mirror the CLI's `Alias.<Name>` bindings in `typeScope`, using `s.BindExplicit(alias+"."+name, ref)` over `mr.modules[imp.Path].TypeNames` (the `TypeScope` API already accepts arbitrary binding names). But it is not a ≤2-line change and it is not mechanical:

1. **The Map/Array quirk must be decided, not copied.** The CLI block special-cases `std/map`/`std/array` because `Map`/`Array` are not declared via `export type` in any `.ail` file. The registry has no per-module "declares" set beyond `CachedModule.TypeNames`, so replicating the quirk means deciding whether the registry needs the same hardcoded switch or whether the underlying gap (builtin collection types invisible to export surfaces) should be fixed first — the latter touches the shared scope design.
2. **Precedence and collision semantics.** The pipeline wires qualified names through `imports.ExplicitTypes` with first-wins ordering (M-TYPE-NAME-SHADOW sorted-iteration rules live in the same file); the registry must decide how `Alias.X` interacts with its existing TC_AMBIGUOUS_TYPE_001 / MOD015 collision machinery and whether the binding is direct or closure-tier (the registry's "every loaded module is reachable" rule has no CLI analogue for qualified names).
3. **Same file, next function.** `constructorsInScope` in the same file has the identical omission for qualified constructor references — a doc should rule once on "the registry's type scope is the pipeline's" so both are fixed under one contract, exactly the shape `test-harness-import-resolution-divergence.md` argued for the test harness.
4. **Parity test surface.** The requested tests (repro loads via the registry and passes; `M.Nope` still rejected) belong next to the existing `internal/pipeline/qualified_type_test.go` expectations and `internal/repl/registry_parity*.go`, which should pin CLI↔registry equality going forward.

## Related prior art

- `unknown-type-name-in-signature.md` — elaborator type-name scope construction (the CLI-side counterpart surface).
- `test-harness-import-resolution-divergence.md` — the same contract drift in the `ailang test` harness; its thesis ("resolve like `ailang check`") extends naturally here.
- `rejected/m-import-alias.md` — aliases exist; only `import M (f,g) as X` is unsupported. Not a ruling on this defect.
- `m-type-name-shadow-and-cache.md` (implemented) — the sorted/first-wins precedence rules any new qualified binding must respect.

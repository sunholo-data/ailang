### Fixed — the REPL and the wasm playground resolve builtins as `ailang run` does (#2409)

At the prompt (native `ailang repl` and the playground's `ailangEval`), string interpolation failed
with `undefined global variable: show from $builtin`, `1 :: [2, 3]` with `undefined variable: ::`,
and `"a" < "b"` / `"x" == "y"` with `No instance for Ord[string]` / `Eq[string]`. The prompt had its
own copy of the pipeline phases: its elaborator never bound the builtin registry, its checker never
got the `$builtin` types, and its `std/prelude` import added Eq/Ord on int and float only. It now
uses the same sources of truth as the file pipeline: `AddBuiltinsToGlobalEnv` (every
`builtins.AllSpecs` name), the new shared `pipeline.RegisterBuiltinGlobalTypes` (also used by the
single-file pipeline and the wasm module registry, replacing two inline copies), and
`types.LoadBuiltinInstances`. A name the session binds (`let show = ...`, an imported export) still
shadows a builtin of the same name; interpolation's `show` stays the builtin. `:type` checks with
the same builtins. `internal/repl/builtin_parity_test.go` enumerates the builtin registry and fails if
any entry stops resolving at the native or wasm prompt; the one intentional exclusion (`::`, an
operator) is listed with its reason.

### Fixed — `deriving (Eq)` on a record alias: evaluator `==`, and aliases of it (#2318, #1954)

`type P = {x: int} deriving (Eq)` then `p == q` crashed the evaluator with `derived Eq for P:
expected TaggedValue, got *eval.RecordValue` (the VM was right), including inside an `ensures`
clause under `--verify-contracts` (#1954). The derived-Eq dictionary now compares two records
structurally, as it compares two constructors. `type Q = P` (or a longer chain, or a local alias of
an imported `P`) was rejected with `No instance for Eq[Q]`; a class constraint on an alias whose
chain ends at a record alias now resolves through that alias's own nominal type, so `Q` has `P`'s
`==`. The instance stays keyed by `P`'s defining module: an alias of a record that never derived Eq
still has no `==`, and a local `P` cannot borrow an imported `P`'s instance. Same results on the
evaluator, the VM and the wasm module registry.

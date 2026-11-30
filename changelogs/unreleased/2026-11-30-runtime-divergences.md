### Fixed — the REPL and the wasm playground resolve builtins as `ailang run` does (#2409)

At the prompt (native `ailang repl` and the playground's `ailangEval`), string interpolation failed
with `undefined global variable: show from $builtin`, `1 :: [2, 3]` with `undefined variable: ::`,
and `"a" < "b"` / `"x" == "y"` with `No instance for Ord[string]` / `Eq[string]`. The prompt had its
own copy of the pipeline phases: its elaborator never bound the builtin registry, its checker never
got the `$builtin` types, and its `std/prelude` import added Eq/Ord on int and float only. It now
uses the same sources of truth as the file pipeline: `AddBuiltinsToGlobalEnv` (every
`builtins.AllSpecs` name), the new shared `pipeline.RegisterBuiltinGlobalTypes` (also used by the
single-file pipeline and the wasm module registry, replacing two inline copies), and
`types.LoadBuiltinInstances`. A name the session binds (`let show = ...`, an export brought in with
`:import`) still shadows a builtin of the same name at the prompt, as a local `let` does. `:type`
checks with the same builtins. `internal/repl/builtin_parity_test.go` enumerates the builtin registry
and fails if any entry stops resolving, at the native or wasm prompt, to that registry entry; the
one intentional exclusion (`::`, an operator) is listed with its reason and checked not to resolve.

### Fixed — string interpolation can no longer be captured by a binding named `concat_String`

The interpolation desugar joins its parts with `concat_String`, and that reference resolved like a
name the program wrote: a local `let concat_String = ...` (or a REPL session binding) in scope took
over every `"...${x}..."` in it. The join is now hygienic, as the desugar's `show` wrapper already
was: it always reaches `$builtin.concat_String`. A `concat_String(a, b)` call the program writes
still resolves normally, and `ailang fmt` no longer rewrites such a hand-written call chain into
interpolation text. `ailang fmt` also prints a lone hole (`println("${n}")`) back as `"${n}"`; it
printed `show(n)`, which re-parsed differently, and refused the file as a formatter defect.

### Fixed — `deriving (Eq)` on a record alias: evaluator `==`, and aliases of it (#2318, #1954)

`type P = {x: int} deriving (Eq)` then `p == q` crashed the evaluator with `derived Eq for P:
expected TaggedValue, got *eval.RecordValue` (the VM was right), including inside an `ensures`
clause under `--verify-contracts` (#1954). The derived-Eq dictionary now compares two records
structurally, as it compares two constructors. `type Q = P` (or a longer chain, or a local alias of
an imported `P`) was rejected with `No instance for Eq[Q]`, both for `==` on a `Q` and for a `Q`
field (or a `[Q]` field) of another `deriving (Eq)` type (`cannot derive Eq for W: field 1 of
constructor V has type Q, which has no ==`). A plain alias of a named type is now checked as that
type on both paths, so `Q` has `P`'s `==`, and a field of an alias of a record that did not derive
Eq is checked by that record's fields, as the record itself already was. An alias of a record that
never derived Eq still has no `==` of its own, and a local `P` gets none from an imported `P`. Same
results on the evaluator, the VM and the wasm module registry.

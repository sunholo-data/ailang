### Fixed — contract clauses are effect-checked: `TC_CONTRACT_002` (#2297, 2026-11-30) (soundness)

A `requires`/`ensures` clause was type-checked (#2248) but never effect-checked. The effect
validator walked only the module's declarations, never the contracts in their metadata. So a
`pure func`'s `requires { noisy(x) > 0 }` could call an `! {IO}` helper, `ailang check` said
`✓ No errors found!`, and `ailang run --verify-contracts` printed from inside the precondition.

A clause is now checked exactly like the body of a `pure func`, whatever the function's own
effect row. A violation is reported as **`TC_CONTRACT_002`**, positioned at the effectful call's
callee; the text and `check --json` give the same position:

```text
TC_CONTRACT_002: requires clause of f requires effects ! {IO} at app.ail:6:29, but a contract is a predicate and must be pure (only the ghost effect Debug is allowed)
```

The rule, precisely:

- **Pure helpers are allowed.** A call of an effectful helper (`! {IO}`, `! {FS}`, …) is rejected,
  including inside a `forall`, a lambda or a match guard.
- **`Debug` is a ghost effect.** It is erased from a clause as from a body, so `std/debug`
  `log`/`check` are allowed, directly or through a helper.
- **An unannotated callback parameter (`g: (int) -> int`) may be called or handed on.** Its effects
  are charged to the caller at the hand-off, as in a body. A `! {}` callback is pure.
- **A callback parameter whose type writes an effect row is rejected.** This covers a concrete row
  (`g: (int) -> int ! {IO}`) and an effect variable (`g: (int) -> int ! {e}`). The clause may not
  call it or hand it on, in any form: directly, through a `let` or `letrec` alias (or a value built from one), a match binding, a record
  field, or a lambda that calls it. The message names the variable as written (`! {e}`).
- Both module pipelines check clauses:
  - the CLI's (`check`, `run`, `test`, `verify`);
  - the REPL/WASM `ModuleRegistry.LoadModule` (playground `ailangLoadModule`, REPL `:import`), the
    path #2410 found skipping checks.

  Both now infer a clause with the function's parameters as the clause's own binders, as a
  lambda's are its body's. Before, an `! {e}` row was closed to empty there, so `g(x)` in a clause
  required nothing.

**Known limit.** Under `run --verify-contracts`, an unannotated callback can still run its effects
inside a clause, exactly as it would inside a pure body: an effectful caller can pass an effectful
function to an unannotated callback parameter. Those effects are the caller's, declared and
granted at the call, but they run while the clause is evaluated. Annotate the parameter `! {}` to
require a pure callback.

**Match guards (same fix).** The effect collector skipped `match` arm guards, in bodies as well as
clauses. So `pure func f(x: int) -> int = match x { n if noisy(n) > 0 => 1, _ => 0 }` passed `check`
and printed at run time. A guard's effects are now its function's, and an inline lambda's `! {}`
annotation in a guard is checked. This is the existing "Effect checking failed for function"
error, not a new code.

**Soundness policy.** This change only rejects programs; an accepted program computes exactly what
it did before. It is an immediate error rather than a warning first, because the hole let a pure
function perform IO — behaviour its type forbids — and `--verify-contracts` performed it.

**Migration:**

- Call only pure helpers in `requires`/`ensures`. Move the effectful part into the function body,
  or into an exported entry run with `ailang run --caps …`.
- Annotate a callback the clause calls as unannotated or `! {}`, not `! {IO}` / `! {e}`.
- Declare a guard's effects on its function, or compute the value before the `match`.

**Measured blast radius: zero programs.**

- **In-repo:** `check` over every `.ail` in `examples/`, `std/`, `benchmarks/` and `tests/` (761
  files, 56 with contracts) gives the same outcome before and after.
- **Downstream:** the gate (`make downstream-check TIER=release FETCH_DEPS=1`, baseline = the parent
  commit's binary) is PASS with **0 newly failing** in every corpus: ailang-examples 0/581 files,
  docparse 0/47, ailang-parse 0/105, email-parse 0/57, daneel 0/95, motoko-fork 0/501,
  ailang-packages 0/624, world 0/46 (advisory).

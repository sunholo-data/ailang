### Fixed — contract clauses are effect-checked: `TC_CONTRACT_002` (#2297, 2026-11-30) (soundness)

A `requires`/`ensures` clause was type-checked (#2248) but never effect-checked: the effect
validator walked only the module's declarations, never the contracts in their metadata. So a
`pure func`'s `requires { noisy(x) > 0 }` could call an `! {IO}` helper, `ailang check` said
`✓ No errors found!`, and `ailang run --verify-contracts` printed from inside the precondition.

A clause is now effect-checked as the body of a `pure func` would be, whatever the function's own
effect row, with the effect checker's own collector, and a violation is **`TC_CONTRACT_002`** with
the clause's kind, function and source position (`check --json` carries the code and line):

```text
TC_CONTRACT_002: requires clause of f at app.ail:5:12 requires effects ! {IO}, but a contract is a predicate and must be pure (only the ghost effect Debug is allowed)
```

- The ghost effect `Debug` is erased from a clause as from a body, so a helper that only calls
  `std/debug` `log`/`check` is still allowed.
- A call of an unannotated callback parameter (`g: (int) -> int`) is charged to the caller at the
  hand-off, as in a body; a callback typed with a concrete effect (`! {IO}`) is not pure to call.
- Effects inside a `forall`, a lambda or a match guard in a clause are counted.
- Both module pipelines check it: the CLI's (`check`, `run`, `test`, `verify`) and the REPL/WASM
  `ModuleRegistry.LoadModule` (playground `ailangLoadModule`, REPL `:import`), the path #2410 found
  skipping checks.

**Match guards (same fix).** The effect collector skipped `match` arm guards, in bodies as well as
clauses, so `pure func f(x: int) -> int = match x { n if noisy(n) > 0 => 1, _ => 0 }` passed `check`
and printed at run time. A guard's effects are now its function's. This is the existing
"Effect checking failed for function" error, not a new code.

**Soundness policy.** This only rejects programs; an accepted program computes exactly what it did.
It is an immediate error, not a warning first, because the hole let a pure function perform IO —
behaviour its type forbids — and `--verify-contracts` performed it. **Migration:** call only pure
helpers in `requires`/`ensures` (move the effectful part into the function body, or an exported
entry run with `ailang run --caps …`); declare a guard's effects on its function or compute the
value before the `match`. **Measured blast radius: zero programs.** In-repo, `check` over every
`.ail` in `examples/`, `std/`, `benchmarks/` and `tests/` (761 files, 56 with contracts) gives the
same outcome before and after. The downstream gate (`make downstream-check TIER=release
FETCH_DEPS=1`, baseline = the parent commit's binary) is PASS with **0 newly failing** in every
corpus: ailang-examples 0/581 files, docparse 0/47, ailang-parse 0/103, email-parse 0/55,
daneel 0/95, motoko-fork 0/501, ailang-packages 0/624, world 0/46 (advisory).

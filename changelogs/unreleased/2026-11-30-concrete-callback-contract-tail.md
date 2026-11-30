### Fixed — a concrete callback contract's extra effects are charged where the function is used (#2525, #2295, #2325, #2546) (soundness)

A callback parameter with a concrete effect row, `g: int -> int ! {IO}`, accepts a function that
does more than `IO`. The rule for such a contract is now:

- **The labels belong to the function that declares the contract.** Inside that function, calling
  `g` costs `{IO}`, and so does handing `g` to another function, including an effect-polymorphic
  one (`poly(n: int, cb: int -> () ! {e}) -> int ! {e}`).
- **Anything beyond the labels is charged at every reference to the function whose parameter
  carries the contract.** That covers a direct call (`apply(leak, 1)`) and the function used as a
  value at a wider type. The value cases include:
  - passing it as an argument (`callWith(apply, 1)` where
    `f: (int -> int ! {IO, Env}, int) -> int ! {IO}`);
  - storing it (`{ run: apply }`);
  - binding it with a pattern (`match o { Some(ff) => ff(leak, 1) }`).

  In each case, the function that holds the reference is charged what the contract's parameter was
  instantiated with beyond `{IO}`.

The checker keeps each concrete contract's written labels on the type
(`TFunc2.ContractLabels`), so the extra labels are read from the solved type, whenever the tail was
bound.

- **#2525 (soundness).** A named function with a wider row (`leak ! {IO, Env}`, or a `let` alias
  of it) passed for `g` was charged to nobody. The same was true of a contract-taking function
  used as a value. `ailang check` accepted a `main ! {IO}` that read the environment, and only the
  runtime `--caps` gate stopped it. These are now rejected, naming the function that holds the
  reference:

  ```text
  Effect checking failed for function 'main'
    Missing effects: Env
  ```

  The callback can sit in a list, tuple, record, `Option` or record-alias parameter, and the result
  is the same. It can also be a value the caller's own callback RETURNS, which the callee then
  calls: `mk()(x)`, a record getter, or a list, tuple or `Option` result
  (`applyThunk(mk: () -> Option[int -> int ! {IO}], x)`). It can be built with a constructor, too
  (`Box(leak)` for `type Box = Box(int -> int ! {IO})`). Or it can sit two parameters down: in
  `runH(h: ((int -> int ! {IO}) -> int) -> int)`, `h`'s parameter is supplied by `runH`, and that
  parameter's own parameter is the caller's again. The rule is polarity: data positions and
  results keep it, parameters flip it. The checker erases exactly the contract tails at the
  caller-supplied positions inside the callee, and charges the same set at every reference. A
  position the callee supplies is never charged to the caller. It is also the same when the callee never calls it
  (`keep(g: int -> int ! {IO}) -> int`): referencing the function at that type is where the extra
  effects are charged. A contract clause that does this (`requires { keep(leak) > 0 }`) is
  `TC_CONTRACT_002` for the same reason.
- **#2295.** Handing a `! {IO}` callback parameter to an effect-polymorphic callee charged the
  function the contract's internal tail, so it was rejected with
  `Unresolved effect tail: ε_annotN`. It now checks and costs `{IO}`; the caller pays the rest.
- **#2546.** An imported function's concrete contract was a closed row. An importer passing a wider
  function got a unification error (`incompatible closed rows`), even when it declared the extra
  effect. The interface now keeps the contract's compatibility tail, so an importer is treated as
  the declaring module is: a declared extra effect is accepted, and an undeclared one is
  `Missing effects`. An imported constructor's field contract is still a closed row, so a
  wider argument there is a type error, as before.
- **#2325.** A function literal's own open annotation (`func(g: int -> () ! {e}) -> () ! {e} { … }`)
  did not bound the labels its body performs. A literal declaring `! {e}` that prints is now
  rejected, as the same top-level `func` is, and the error names the literal:
  `lambda at m.ail:4:11 uses effects not declared in its ! {e} annotation / Missing effects: IO`.
  Before, its `IO` was charged to the enclosing function, so nothing ran undeclared; the
  annotation just said less than the literal did.
  - The REPL/WASM module registry now passes the elaborator's effect annotations to the checker,
    as the CLI does. So it enforces a literal's annotation too, including `! {}`, which it used to
    ignore.

**Migration:**

- Declare the extra effects on the function the error names (`main() -> int ! {IO, Env}`). This now
  works for imported callees too.
- Alternatively, give the parameter the wider contract (`g: int -> int ! {IO, Env}`), or an effect
  variable (`g: int -> int ! {e}` with `! {IO, e}` on the function).
- Add the effects a function literal performs to its own annotation (`! {IO, e}`), or drop the
  annotation.

**Measured blast radius: zero programs.**

- **In-repo:** `check` over every `.ail` file in `examples/`, `std/`, `benchmarks/` and `tests/` (769
  files) gives the same outcome before and after.
- **Downstream:** the gate (`make downstream-check TIER=release FETCH_DEPS=1`, baseline = origin/dev's
  binary) is PASS with **0 newly failing** in every corpus:

  | corpus | newly failing / files |
  |---|---|
  | ailang-examples | 0/589 |
  | docparse | 0/47 |
  | ailang-parse | 0/105 |
  | email-parse | 0/62 |
  | daneel | 0/95 |
  | motoko-fork | 0/501 |
  | ailang-packages | 0/624 |
  | world (advisory) | 0/46 |

### Fixed — a concrete callback contract's extra effects are charged to the caller that supplies the callback (#2525, #2295, #2325) (soundness)

A callback parameter with a concrete effect row, `g: int -> int ! {IO}`, accepts a function that
does more than `IO`. One rule now covers every use of such a parameter:

- **The labels are the callee's.** Inside the function, calling `g` costs `{IO}`, and so does
  handing `g` to another function, including an effect-polymorphic one
  (`poly(n: int, cb: int -> () ! {e}) -> int ! {e}`).
- **Anything beyond the labels is the caller's.** Whatever the argument does beyond `{IO}` is
  charged to the function that passes it, at that call.

Before, this rule held only when the argument was a lambda.

- **#2525 (soundness).** A named function with a wider row (`leak ! {IO, Env}`, or a `let` alias
  of it) passed for `g` was charged to nobody. `ailang check` accepted a `main ! {IO}` that read
  the environment, and only the runtime `--caps` gate stopped it. It is now rejected on `main`:

  ```text
  Effect checking failed for function 'main'
    Missing effects: Env
  ```

  The same holds when the callback sits in a list or tuple parameter, is passed on through
  another `! {IO}` parameter, or is returned and called later. It also holds when the callee
  never calls it (`keep(g: int -> int ! {IO}) -> int`): handing a function over is where its
  extra effects are charged.
- **#2295.** Handing a `! {IO}` callback parameter to an effect-polymorphic callee was charged the
  contract's internal tail, so the function itself was rejected with
  `Unresolved effect tail: ε_annotN`. It now checks and costs `{IO}`; the caller pays the rest.
- **#2325.** A function literal's own open annotation (`func(g: int -> () ! {e}) -> () ! {e} { … }`)
  did not bound the labels its body performs. A literal declaring `! {e}` that prints is now rejected
  as the same top-level `func` is, naming the literal:
  `lambda at m.ail:4:11 uses effects not declared in its ! {e} annotation / Missing effects: IO`.
  Before, its `IO` was charged to the enclosing function, so nothing ran undeclared; the
  annotation just said less than the literal did. The REPL/WASM module registry now passes the
  elaborator's effect annotations to the checker, as the CLI does, so it enforces a literal's
  annotation too (`! {}` included, which it ignored before).

**Migration:**

- Declare the extra effects on the caller (`main() -> int ! {IO, Env}`). Alternatively, give the
  parameter the wider contract (`g: int -> int ! {IO, Env}`) or an effect variable
  (`g: int -> int ! {e}` with `! {IO, e}` on the function).
- Add the effects a function literal performs to its own annotation (`! {IO, e}`), or drop the
  annotation.

**Measured blast radius: zero programs.**

- **In-repo:** `check` over every `.ail` in `examples/`, `std/`, `benchmarks/` and `tests/` (769
  files) gives the same outcome before and after.
- **Downstream:** the gate (`make downstream-check TIER=release FETCH_DEPS=1`, baseline = origin/dev's
  binary) is PASS with **0 newly failing** in every corpus: ailang-examples 0/589 files,
  docparse 0/47, ailang-parse 0/105, email-parse 0/59, daneel 0/95, motoko-fork 0/501,
  ailang-packages 0/624, world 0/46 (advisory). A first version broke 51 motoko-fork files
  (a literal forwarding its own `! {IO}` callback to a record field's `! {IO}` parameter); that
  was a bug in the fix, corrected before merge, and the shape is now a regression test.

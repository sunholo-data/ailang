---
reviewed: 2026-11-27
reviewBy: 2027-05-26
---

# AILANG Known Limitations

> **Canonical page:** [docs/docs/reference/limitations.md](docs/docs/reference/limitations.md) ([ailang.sunholo.com/docs/reference/limitations](https://ailang.sunholo.com/docs/reference/limitations)) carries full workaround snippets and diagnostic codes.

**Every row is measured, not remembered:** each one is backed by a probe in [`docs/limitation_probes/`](limitation_probes/) that CI re-runs (`make check-limitation-probes`), or by a reasoned line in its `UNPROBED.txt`. A fix that lifts a limitation turns the gate red until this page and the site page say so. Last full re-measure: `v1.0.0-rc.1`, `2026-11-30`.

## Capability & Cliff Matrix

| Area | Constraint / Cliff (`v1.0`) | Workaround |
|---|---|---|
| **Int64 wrap vs Z3** | Runtime `int` wraps at 64 bits; `verify` defaults to unbounded `Int` (with `int_overflow` caveat note). | Run `ailang verify --int-model=int64` or bound inputs in `requires`. |
| **Non-tail recursion** | Default `10,000` level/frame cap (`RT_REC_003` / `stack overflow`); non-tail frames use ~5 KB. | Use tail recursion, `map`/`foldl`, or `--max-recursion-depth N`. |
| **List prepend & strict `take`** | `::` and `++` copy `O(n)` per step; `take(n, flatMap(f, xs))` materialises `flatMap` first. | Use `map`, `takeMap`, `takeFlatMap`, or scalar `foldl`. |
| **Bounded Z3 verification** | Recursion unrolls to depth `2` (`--verify-recursive-depth`), HOF lambdas to depth `3`. Induction proves direct self-recursion on a list tail (`x :: rest`) or on `n - k` when `requires` implies `n >= 0`; mutual recursion, recursion in a helper or inside `map`/`foldl` stays bounded. Scalar bitwise goals use 64-bit bitvectors; bitwise goals using integer fields or elements in records, ADTs, or lists are skipped, as are fn args. Floats model as non-NaN `Real`; `--bytecode --verify-contracts` refused (`CTR004`). | Bound depth/lists in `requires`, check NaN with `std/math.isNaN`, run `--verify-contracts` on evaluator. |
| **Explicit-flow IFC** | Taint labels (`T<label>`) track explicit data flow, not implicit branch channels; single `not` refinement per param. | Use `Declassify` at trust boundaries and shared parent labels for multi-exclusion. |
| **`--bytecode` VM coverage** | `186 / 205` runnable examples run natively; remaining fallbacks warn on stderr (`BC001` under `--strict-bytecode`). `@limit`/`@min`/`Rand[mode]`/`Net[scope]` functions run natively, but a *nested lambda* declaring one sends its enclosing function to the evaluator. `Map.insert`/`Set.insert`/`Array.set` copy `O(n)`. | Gate with `ailang check --strict-bytecode`; bulk-build via `fromList`/`updateMany`/`accumulate`. |
| **Constructors through a module alias** | `import M as C` binds `C.f` and `C.T`, but `C.Red` is `IMP010` for every module. | Import constructors by name: `import M (Color, Red)`. |
| **No ad-hoc user typeclasses** | Built-in `Num`/`Eq`/`Ord`/`Show`/`Fractional` + `deriving (Eq, Json)` only; no user `class`/`instance` or higher-kinded types. | Pass explicit record dictionaries or use ADTs. |
| **Syntax & WASM budgets** | Multi-statement `else` requires `{ ... }`; `expr?` is `let`-spine only (`PAR_TRY_LET_ONLY`); RE2 regex has no backreferences; WASM has a `2 s` type-check wall-clock budget. | Wrap multi-statement branches in `{ ... }`; flatten nested matches; raise `ailangSetTypeCheckBudget` in WASM hosts. |
| **Z3 `requires` at callers with no `ensures`** | `verify` checks a callee's `requires` at every call, helpers included (`requires_violation`). In a caller with no `ensures` (uncontracted export, or `requires`-only) a break is an advisory note on its row and the exit status is unchanged; `--strict` makes it a violation. Effectful or otherwise unencodable callers (including a record mixed with bitwise operators) stay unchecked, but are named: `CALLS NOT CHECKED` with the reason (`requires_unchecked`). | Add a `requires` that implies the callee's, or run `--strict` / `--verify-contracts`. |
| **Undeterminable callback effects (`TC_CALLBACK_ROW_001`)** | A function literal written with an effect variable (`func(x: int) -> int ! {e} {…}`) handed to a function that calls it, or a record/list of closures whose arrow types carry no written row handed to a function, is rejected with `TC_CALLBACK_ROW_001` even when it is effect-correct: the checker cannot yet tell such a row is unconstrained (#2324, #2314; #2542 carried contract tails in the latent row, parameter tails are still to do). | Give the literal a closed row (`! {}`, `! {IO}`) or none; write the row on stored arrow types (`[float -> float ! {}]`). |
| **Static effect checking of forwarded callbacks** | `check` can accept a function whose callback performs effects it does not declare when the callback is forwarded rather than called: a function literal passing its own `! {e}` callback on inside a list or record (#2551), or an unannotated callback parameter that returns a function (#2557). The runtime capability gate still refuses the undeclared effect. | Write a concrete row on the callback type (`g: int -> int ! {IO}`, `mk: () -> (int -> int ! {IO})`), and run with the narrowest `--caps`. |
| **Nominal record `Eq` (`rc.1`)** | `==` on a record needs its own `deriving (Eq)`; imported same-named types no longer lend one. | Add `deriving (Eq)` when all fields support it. |
| **Pipe `_` placeholder (`rc.1`)** | `xs \|> filter(p, _)` takes one `_` per stage (`TC_PIPE_001` for more); `5 \|> makeAdder(1)` still works. | Use a lambda for multi-use. |

```ailang
module docs/root_limitations_check

import std/list (takeMap)

export pure func incBounded(x: int) -> int
  requires { x >= 0 && x < 9223372036854775807 }
  ensures { result > x }
{
  x + 1
}

export pure func topDoubled(xs: [int], k: int) -> [int] =
  takeMap(k, \x. x * 2, xs)
```

## Policy Confinement Residuals (`--policy`)

Restricted mode mediates `IO`, `FS`, `Net`, `Clock`, `Rand`, and `Stream`. Everything below sits outside that boundary:

| Residual | Impact | Mitigation |
|---|---|---|
| **CPU & memory** | No portable effect-level CPU/RAM bound. | Run inside a container/cgroup (`AILANG_EVAL_MAX_RSS`). |
| **HTTP proxies & loopback** | Restricted mode refuses proxies (`E_NET_PROXY_REFUSED`) and loopback/metadata. | Use `trusted_host` for local model servers or unset proxies. |
| **`std/ai` HTTP client** | Uses Go `http.DefaultClient` rather than pinned `Net` dialer; capped by `[budgets] AI`. | Pin `ai_provider` and set `[budgets] AI`. |
| **Hard links / `/proc` / artifacts** | Root-relative `os.Root` APIs cannot sever pre-seeded links or post-run artifact commits. | Provision clean task roots; enforce `fs_deny_write` and PR review. |
| **Descendants that leave the process group** | A `std/process` timeout, `cancelProcess` or owner exit kills the child's whole process group. A descendant that calls `setsid` or daemonizes has left that group and keeps running (#2037). Stronger containment (cgroups, a subreaper, `Pdeathsig`) is out of scope: these are Linux-only and AILANG makes the same promise on macOS. | Run untrusted process workloads inside a container or cgroup; restrict `--process-allowlist` to binaries that do not daemonize. |
| **Windows / WASM** | No restricted process-group teardown; restricted mode refuses at startup. | Run confined policy workloads on Linux/macOS. |

## Reporting New Limitations

File an issue at [github.com/sunholo-data/ailang/issues](https://github.com/sunholo-data/ailang/issues) with `ailang --version`, a minimal repro, and expected vs actual behavior.

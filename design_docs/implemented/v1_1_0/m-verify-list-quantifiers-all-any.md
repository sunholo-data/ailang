# M-VERIFY-LIST-QUANTIFIERS-ALL-ANY: Encode `all` and `any` over Lists with First-Order Lambdas in Contracts

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — removes the most common contract-writing workaround for list invariants)
**Estimated**: ~10 hours (2 milestones)
**Source**: `inbox_1797286408870_e8f26068` (2026-12-14, cli)
**Dependencies**:
- `internal/smt/hof_inline.go` (implemented — `HOFAny`, `HOFMap`, `HOFFilter`, `HOFFoldl`, `HOFFlatMap`, `HOFFindIndex`)
- `internal/smt/codegen_quantifier.go` (implemented — bounded `forall i: lo..hi => body`)
- `internal/smt/codegen.go:769` (`inlineContractHOFs` — already specializes HOFs inside `requires`/`ensures`)

## Problem

On v1.0.0, a function whose contract quantifies over a list parameter:

```ailang
ensures { result == (selfInForce && basis != [] && all(\g. g, basis)) }
```

is skipped by `ailang verify` with:
`uses higher-order functions; uses an unencodable builtin: std/list.all`.

The only workaround is to hoist counting out of the proved function into unproved callers (`nBasis: int, nGone: int`, `result == (selfInForce && nBasis > 0 && nGone == nBasis)`), which weakens the proof boundary. Predicates over every element of an input list ("every cited act is repealed", "every line is a placeholder") are the most common shape of a data-checking contract.

## Current Code & Gaps

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`):

- **`std/list.ail:172,176-177`**:
  - `any[a](p: a -> bool, xs: [a]) -> bool = _list_any(p, xs)`
  - `all[a](p: a -> bool, xs: [a]) -> bool = !_list_any(\x. !p(x), xs)` (no `_list_all` builtin; defined in stdlib via `_list_any`).
- **`internal/smt/types.go:388,459`**:
  - `std/list.length` is **already** mapped to `_list_length` → `(seq.len xs)` (`ListBuiltinSpecial`).
- **`internal/smt/hof_inline.go:14-75`**:
  - `HOFAny` is already in `HOFKind`, `knownHOFBuiltins` (`"_list_any"`), and `knownHOFStdlib` (`"any"`).
  - **`HOFAll` is missing** from `HOFKind` and `knownHOFStdlib` (`"all"`).
- **`internal/smt/encodable.go:81,538,633`**:
  - `hasHigherOrder` + `AllHigherOrderIsInlinable` and `firstUnencodableBuiltin` / `hasUnencodableTypes` accept calls matched by `matchHOFCall` in `body`, which currently rejects `std/list.all` with both `HIGHER_ORDER` and `UNENCODABLE_TYPE` (`std/list.all`).
  - Furthermore, `encodable.go` gates the function body, while `inlineContractHOFs` (`internal/smt/codegen.go:769-796`) specializes HOF calls inside `requires` and `ensures`. Any `std/list.all` in a contract or body hits the missing `HOFAll` case.
- **Unbounded vs. bounded limitation**:
  - `hof_inline.go` unrolls `HOFAny` to a bounded depth `HOFBoundedDepth`, which means:
    1. A property over an unbounded list parameter `xs` cannot be proved for lists longer than `depth` unless the function body mirrors the same unrolling;
    2. Any `sat` model under `HOFBoundedDepth > 0` is downgraded to `inconclusive` (`verify.go:400-402`) and must rely on witness replay.

## Design

Support `std/list.all(p, xs)` and `std/list.any(p, xs)` (plus `$builtin._list_any`) for first-order literal lambdas `p` via a **two-tier encoding** (exact unbounded sequence quantifier first, bounded HOF specialization fallback):

### 1. Direct Unbounded Sequence Quantifier Encoding (Preferred for First-Order `p`)

When `all(\x. P(x), xs)` or `any(\x. P(x), xs)` appears in a contract (`requires`/`ensures`) or pure body AND `P` is a first-order, non-recursive lambda whose body contains no bounded/unrolled callees and whose element sort is SMT-encodable:

- **`all(\x. P(x), xs)`**:
  ```smt2
  (forall (($i Int))
    (=> (and (<= 0 $i) (< $i (seq.len xs)))
        <Encode(P[(seq.nth xs $i) / x])>))
  ```
- **`any(\x. P(x), xs)`**:
  ```smt2
  (exists (($i Int))
    (and (<= 0 $i) (< $i (seq.len xs))
         <Encode(P[(seq.nth xs $i) / x])>))
  ```

**Soundness properties:**
- **Empty list**: `seq.len xs = 0` makes `0 <= $i < 0` false, so `all(p, [])` evaluates to `true` and `any(p, [])` evaluates to `false`, matching `std/list.ail` exactly.
- **Fresh index binder**: `$i` is generated fresh (mirroring `codegen_quantifier.go:33-50`) so nested `all`/`any` calls never capture outer binders.
- **Call facts**: Inside `P`, `captureCallFacts` (as in `codegen_quantifier.go:56-68`) lifts any call facts guarded by `(and (<= 0 $i) (< $i (seq.len xs)))` so uninterpreted/contracted callees inside `P` remain sound.
- **BV64 mode (`--int-model int64`)**: `seq.len` and `seq.nth` take SMT `Int` indices, so `$i` is always SMT `Int`; if the element type is `int`, `(seq.nth xs $i)` has sort `(_ BitVec 64)` under BV64 and `Int` under unbounded mode.
- **No `HOFBoundedDepth` penalty**: Because the quantifier is exact (no unrolling frontier), `result.HOFBoundedDepth` is not raised; true counterexamples are direct `counterexample` results without needing witness replay.

### 2. Bounded Specialization Fallback (`HOFAll` in `hof_inline.go`)

Add `HOFAll` to `HOFKind` and `"all": HOFAll` to `knownHOFStdlib` in `internal/smt/hof_inline.go`, with `SpecializeAll` in `internal/smt/hof_specialize.go`:

```ailang
_all_spec(xs) =
  if seq.len(xs) == 0 then true
  else let h = seq.nth(xs, 0) in
       let t = seq.extract(xs, 1, seq.len(xs) - 1) in
       if p(h) then _all_spec(t) else false
```

Used when:
- `all` appears in a function body alongside `map`/`filter`/`foldl` where Z3's sequence-quantifier instantiation returns `unknown` (matching `unrolledUndecided` fallback), or
- `P` calls a bounded-unrolled helper.

### 3. Encodability Gate Updates (`internal/smt/encodable.go`)

- Adding `"all": HOFAll` to `knownHOFStdlib` automatically makes `matchHOFCall` recognize `std/list.all(\x. ..., xs)` in `AllHigherOrderIsInlinable`, `hasUnencodableTypes`, and `firstUnencodableBuiltin`.
- Verify that `length(xs)` (`std/list.length` → `seq.len`) continues to compose freely with `all`/`any` inside the same contract expression (e.g., `basis != [] && all(\g. g, basis)` and `length(basis) > 0 && all(\g. g, basis)`).

## Implementation Plan

### Milestone 1: `HOFAll` Specialization + Encodability Gate
- `internal/smt/hof_inline.go`: add `HOFAll` to `HOFKind`, `"all": HOFAll` to `knownHOFStdlib`, wire into `matchHOFCall`, `InlineHOFCalls`, and result-sort inference (`Bool`).
- `internal/smt/hof_specialize.go`: implement `SpecializeAll` (mirroring `SpecializeAny`, base case `true`, recursive case `and(p(h), rec(t))`).
- `internal/smt/hof_inline_test.go`: unit tests for `std/list.all` in body and contracts.

### Milestone 2: Direct Unbounded Quantifier Encoding for First-Order `all` / `any`
- `internal/smt/codegen_quantifier.go` (or `internal/smt/codegen_list_quantifier.go`): implement `encodeListQuantifier(kind HOFKind, lam *core.Lambda, listExpr core.CoreExpr)` emitting `(forall ...)` / `(exists ...)` with fresh `$i` and `captureCallFacts`.
- `internal/smt/codegen_apps.go`: intercept first-order `std/list.all` / `std/list.any` / `$builtin._list_any` when quantifier-eligible before falling back to bounded specialization.
- `cmd/ailang/verify_list_quantifier_e2e_test.go`: end-to-end Z3 tests covering:
  - `ensures { result == (selfInForce && basis != [] && all(\g. g, basis)) }` → `verified`
  - Buggy implementation (`!all(...)` or missing `basis != []`) → `counterexample` (not `inconclusive`!)
  - `all(\x. x > 0, xs)` and `any(\x. x == 0, xs)` over `[int]` and `[Record]`
  - Empty list edge cases (`all(p, []) == true`, `any(p, []) == false`)
  - Nested `all` / `any` with same-named lambda variable `\x` (no binder capture)

## Acceptance Criteria

- The reported contract `ensures { result == (selfInForce && basis != [] && all(\g. g, basis)) }` verifies with status `verified` (no skip).
- A mutated body violating `all(\g. g, basis)` or `any(\x. x > 0, xs)` produces `counterexample` directly from Z3.
- `all(p, [])` proves `true`; `any(p, [])` proves `false`.
- Non-literal function variable `all(pred, xs)` still skips cleanly with `HIGHER_ORDER` (no silent unsoundness).
- `go test ./internal/smt/... ./cmd/ailang -run TestVerify` passes.

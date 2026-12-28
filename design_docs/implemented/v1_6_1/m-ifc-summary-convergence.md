# M-IFC-SUMMARY-CONVERGENCE: finite, sound IFC summaries for recursive HOFs, shapes, and state callbacks

**Status:** Implemented (`v1.6.1`, commit `df8c1b8983` / PR `#2988`, 2026-12-24)
**Priority:** P0 — blocked `ple-harness` (3 times on 2026-12-24, `bench/ailang_gaps/ifc_summary_size.ail`) and `ohmyailang` (`ui.ail` with `Launch.fresh`, 2026-12-23) with `information-flow analysis limit exceeded (summary size)`.
**Follows:** [M-IFC-RECURSIVE-LAMBDA-FOLD](../../planned/v0_57_1/m-ifc-recursive-lambda-fold.md), [M-IFC-DATA-CALLABLE-PRUNE](../../planned/v0_57_2/m-ifc-data-callable-prune.md), and triage reports [ifc-summary-size-mutual-recursion.md](../../planned/ailang-core-triage/ifc-summary-size-mutual-recursion.md) and [ifc-summary-size-function-value-in-record-state.md](../../planned/ailang-core-triage/ifc-summary-size-function-value-in-record-state.md).
**Scope:** `internal/types` IFC summary pass only (`ifc_param_bound_struct.go`, `ifc_callable.go`, `ifc_callable_fold.go`, `ifc_summary_local.go`, `ifc_analysis_limits.go`, `ifc_check.go`, `ifc_summary.go`). No syntax, HM type, CoreTI, iface, or codegen changes.

## Root Cause Analysis (Measured)

Per-round fingerprint dumps of `summariseModule` on both real-world reproductions revealed **five distinct non-converging or super-linear growth mechanisms** in the IFC abstract domain:

1. **Unbounded `ifcShape` nesting in `substShape`** (`ifc_summary_size.ail` and recursive `++` record rebuilds):
   - In `ifc_param_bound_struct.go`, `substShape` substituted a bare `ρowner#idx` child with `args[idx].shape` without depth bounds.
   - Recursive calls passing a list literal (`callFn("SUMIFS", [target, area, cond], m, q)`) or a rebuilt record (`{ a: acc.a ++ item.a, ... }`) wrapped `ρ` one level deeper every fixed-point round: `#[ρ]`, `#[ρ#[ρ]]`, `#[ρ#[ρ#[ρ]]]`, ... (`O(k²)` for lists, `O(F^k)` for `F`-field records).
   - Additionally, `ifcShape` children carried `.fn` callables even though `walkStructDemand` only ever reads `.label` (duplicating callable keys `F` times per record in `shapeKey`).

2. **Unbounded `fnProbe.res` application counter** (`ohmyailang` `ui.ail` with `Launch.fresh`):
   - `Launch` held `fresh: () -> Result[string, string] ! {FS, Clock}`, making `Ui` non-`dataOnly`.
   - `submit` called `let start = u.launch.fresh; match start() ...`, producing `P:f:submit#0^1` in the updated `Ui`.
   - Threading `Ui` around the recursive UI loop (`sessions → loop → next → press → keys → enter → submit → sessions`) incremented `fnProbe.res` every round (`P^0, P^1, P^2, ..., P^17, ...` — exceeding 64 KiB at round 7: 111,464 bytes in `sessions`).

3. **Duplicate `deferred` entries in `fnLambda`** (`ohmyailang` `ui.ail` even without `fresh`):
   - `substCallable` appended substituted deferred calls without deduplicating by `deferredKey`, and `foldSelf` did not deduplicate `n.deferred` after `cutDeferred` collapsed distinct lambda instances onto `fnSelf`. Each round appended another copy of `[O|S:λ11](⊥&_)` (growing quadratically, never converging).

4. **Multiple `fnLambda` instances of the same `owner` in `ifcCallable.alts`**:
   - `joinCallable` deduplicated by full `fnKey`, keeping multiple versions of the same syntactic lambda literal (e.g. round `k-1`'s `λ2` beside round `k`'s `λ2`), causing exponential multiplication across mutually recursive callees.

5. **Mutual lambda cycles in `foldSelf` (`cutSelf` escape + `N!` clique nesting)**:
   - When `foldSelf(λ2)` hoisted an inner `λ2` out from inside an enclosing `λ1`, any `fnSelf(λ1)` inside the hoisted `λ2` escaped outside `λ1` (risking an unresolved-self panic).
   - Larger cliques of `N` mutually recursive lambdas (`λ1..λN` each returning peers via branches) expanded factorially (`N!`) because `foldSelf` only cut self-nesting.

## Design & Soundness Argument

Every change strictly preserves (or over-approximates) the IFC lattice: **no label, sink refinement (`{not ℓ}` / Check A), or positive parameter cover (`<ℓ>` / Check C) can be dropped.**

### 1. Bounded, label-only, normalized `ifcShape` (`ifc_param_bound_struct.go`)
- **Label-only children:** `ifcShape` children store `{label, shape}` with `fn: nil`. The enclosing `ifcVal.fn` already carries the join of all child callables, and `walkStructDemand` → `checkLeafDemand` reads only `.label`.
- **Uniform non-ADT collapse (exact):** A record, tuple, or list shape (`ctor == ""`) whose children all have `shape == nil` and `LabelEqual(child.label, parentLabel)` is normalized to `nil`. Checking label `L` against every child bound `B_i` is identical to checking `L` against `⊓_i B_i = paramBoundIn(t)`. ADT constructor shapes (`ctor != ""`) are preserved even when uniform because `paramBoundIn` meets across sibling constructors.
- **Finite depth/node cap (sound):** `normalizeShape` caps nesting at `ifcMaxShapeDepth = 4` and `ifcMaxShapeNodes = 32`, and `substShape` bounds grafted shapes to `ifcMaxShapeDepth - depth`. Dropping `.shape = nil` beyond the cap keeps `.label` (the join of the subtree), causing `walkStructDemand` to fall back to `walkLeafType` (`paramBoundIn`), which is strictly at least as conservative.

### 2. Sound probe-depth widening (`ifc_callable.go`, `ifc_summary_local.go`)
- Probes track exact currying depth for `res ∈ [0, ifcMaxProbeRes)` (`ifcMaxProbeRes = 4`).
- Deeper applications widen to `probeAnyRes` (`-1`, rendered `P:owner#idx^*`), which is a fixed point of `nextProbeRes`.
- Substituting `probeAnyRes` with actual callable `fn` invokes `resultStar(fn, ifcMaxProbeRes)`: the worklist transitive closure of `resultStep` starting at `resultN(fn, ifcMaxProbeRes)` (bounded by `visited` and `analysisStep`).
- **Soundness:** `resultStar` joins every callable reachable at application depth `k ≥ ifcMaxProbeRes`. Applying the join checks every alternative's demands, so curried sinks at arbitrary depth (including depth 40 in `TestIFCFunctionValueReturnedProbeDepth`) remain enforced.

### 3. Canonical `fnLambda` deduplication, merging, and cycle folding (`ifc_callable.go`, `ifc_callable_fold.go`)
- **`dedupDeferred`:** Canonical deduplication by `deferredKey` runs in `foldSelf`, `rebuildLambda`, and `substCallable`.
- **Same-owner merge in `joinCallable`:** Two `fnLambda` alternatives with the same `owner` merge into one canonical instance (`mergeLambda`) with unioned `params`, deduplicated union of `deferred`, and joined `result`. Applying the merged instance checks the union of all demands of both inputs.
- **Capture-safe `cutSelf`:** When `cutSelf` hoists an instance of `owner` from inside an enclosing lambda `a`, it resolves `fnSelf(a.owner)` against the rebuilt `a` (`resolveSelfInFn`) before hoisting, and `resolveSelf` is capture-avoiding (`a.owner != inst.owner`).
- **Clique nesting bound (`boundLambdaNest`):** At nesting depth `≥ 1`, a child lambda that is cyclic (`depth+1 ≥ 2` and contains a `fnSelf`) or exceeds `ifcMaxLambdaDepth = 4` is soundly absorbed into its enclosing lambda (unioned `params`, `deferred`, `result`, with `ρ`/`fnProbe`/`fnSelf` renamed to the parent's owner via `renameLambdaOwner` and replaced by `fnSelf(parent.owner)`). Non-cyclic curried lambdas up to depth 3 and 2-lambda mutual cycles remain untouched with zero precision loss.

### 4. Actionable `ifcAnalysisLimit` diagnostic (`ifc_analysis_limits.go`)
- `ifcAnalysisLimit` now carries `observed`, `limit`, `unit`, and `component`.
- On `ifcSummaryBytes` breach, `summarizeLargestContributor` (called only on the error path) identifies the largest summary contributor — parameter probe deferred calls (and composite-shape share), callee deferred calls, or result callable (and largest lambda).
- Rendered message example:
  `information-flow analysis limit exceeded (summary size: 72410 bytes > 65536 limit) while analysing function callFn; largest contributor: deferred calls on parameter "m" (48200 bytes across 42 entries; 41000 bytes in composite shapes); callable requirements could not be verified`
- Suggestion updated to mention recursive higher-order calls, function-valued record fields, nested closures, and data-only annotations.

## Verification Results

| Target | Before | After |
|---|---|---|
| `ifc_summary_size.ail` (41 decls, `ailang check`) | Fails in `callFn` (>65 KiB) | Converges in 6 rounds, max summary 2,034 B (`✓ No errors found!`) |
| `ohmyailang` `ui.ail` (orig, 273 lines) | Diverges (>17 KiB at round 15) | Converges in 4 rounds, max summary 805 B |
| `ohmyailang` `ui.ail` + `Launch.fresh` | Fails in `sessions` at round 7 (111,464 B) | Converges in 7 rounds, max summary 3,959 B |
| Recursive `++` record rebuild (`collect`) | Fails at 71,902 B (69,123 B shapes) | Converges cleanly |
| Full 6-lambda mutual clique | Factorial expansion / hang | Converges in 4 rounds, max summary 934 B |

All existing IFC tests (`internal/types/ifc_*_test.go`) and new convergence + soundness negative-control tests (`internal/types/ifc_summary_convergence_test.go`, covering Checks A & C through mutually recursive HOFs, record rebuilds, state-record callbacks, cross-lambda cycles, and widened probes) pass.

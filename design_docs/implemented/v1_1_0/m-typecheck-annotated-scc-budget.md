# M-TYPECHECK-ANNOTATED-SCC-BUDGET: Annotated Recursive SCC Splitting, Incremental Constraint Solving & String Interpolation Step Cost

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — cuts browser WASM type-check steps by 45–65% on real `ailang-parse` modules and removes the penalty on idiomatic string interpolation)
**Estimated**: ~2–3 days (3 incremental milestones, each independently testable and measurable via `typeCheckSteps`)
**Source**: `inbox_1796925740322_7097b2b7` (2026-12-10, `ailang-parse` — "Type-check cost: annotated recursive cycles are checked as a group (~40k steps), and string interpolation is expensive per use")
**Related**: `#662` (WASM type-check budget), `#2361` (per-`let` quadratic cost in large functions), `internal/types/typecheck_budget.go`

## Problem & Measured Evidence

In `ailang-parse` (browser WASM engine, gating every module at 100k `typeCheckSteps` because WASM enforces a wall-clock budget per `#662`), two distinct patterns dominate type-check step cost:

1. **Fully-annotated mutually-recursive cycles cost ~40k steps as a group**:
   - `docparse/services/eml_parser.ail` (89,374 steps) contains a 6-function cycle (`parseEml -> emlParseBody -> emlParseMimePart -> emlParsedAttachmentBlocks -> emlParseAttachmentContent -> parseEml`) where **every** function carries a full explicit type + effect signature.
   - Stubbing **any single function** in the cycle saves 39,690–45,220 steps (~45% of the entire module), while the next-largest function outside the cycle costs only 4,591 steps.
2. **String interpolation is ~2.6× more expensive than `join("", [...])`**:
   - `fmtNum` in `step_ifc_parser.ail` (11 lines, 4 interpolations of shape `"${sign}${show(whole)}.${show(frac)}"`) costs **4,918 steps**; rewriting with `join("", [sign, w, ".", show(frac)])` drops it to **~1,900 steps**.
   - `texExpandOneMacro` in `tex_parser.ail` (9-entry list of `"\\${name}{}"`-style pairs) costs **7,949 steps**.
   - Because `++` is restricted to lists, `"${...}"` is the documented string idiom — making idiomatic AILANG the expensive path.
3. **Context (`#2361` family)**: Single functions with ~40 `let`s or 30-branch `if/else` chains cost 73k–117k steps; splitting into typed helpers cut `step_ifc_parser.ail` from 241k → 91k steps.

## Code-Verified Root-Cause Analysis

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`).

Every call to `inferCore` and `Unify` increments `wasmBudget.steps` (`internal/types/typecheck_budget.go:105-117`). Three compounding mechanisms in `internal/types/` and `internal/parser/` explain all three measurements:

### Cause A: `InferenceContext.SolveConstraints()` re-solves the entire constraint slice from scratch on every `let`

- `internal/types/inference_helpers.go:243-272`:
  ```go
  func (ctx *InferenceContext) SolveConstraints() (Substitution, []ClassConstraint, error) {
      sub := make(Substitution)
      sub, pending, err := ctx.solveEqualitiesPending(sub, ctx.constraints)
      ...
  ```
  `SolveConstraints()` starts from an **empty `Substitution`** and replays **every constraint in `ctx.constraints` from index 0**.
- `internal/types/typechecker_functions.go:188`: **Every `core.Let`** (including compiler-generated ANF temporaries `$tmp1`, `$tmp2`, ... that are expansive and never generalized!) calls `ctx.solveConstraintsAt(let)` → `ctx.SolveConstraints()`.
- Therefore, a single declaration with $L$ `core.Let` bindings (user `let`s + ANF temporaries) and $M$ total constraints executes $O(L \cdot M)$ `Unify` steps!

### Cause B: Mutually-recursive SCCs share one `InferenceContext` and ignore full explicit signatures

- `internal/elaborate/file.go:320-405`: `BuildCallGraph` + `graph.SCCs()` emits every mutual-recursion cycle as a single `*core.LetRec` containing all $N$ bindings.
- `internal/types/typechecker_core.go:572-598`: `CheckCoreProgram` creates one fresh `InferenceContext` per top-level declaration (`checkCoreExpr`). Non-recursive functions each get their own small `ctx.constraints`; a 6-function `LetRec` puts **all 6 bodies into ONE `InferenceContext`**.
- `internal/types/typechecker_functions.go:273-418` (`inferLetRec`):
  1. `initialLetRecBindingType` (`internal/types/typechecker_effect_union.go:277-308`) only seeds the declared closed effect row (`declaredRow`) — it allocates fresh `TVar`s for every parameter and return type even when every member has a complete explicit signature.
  2. As bindings $1 \dots N$ are inferred (lines 304–323), every inner `let` and ANF temporary in binding $k$ calls `ctx.SolveConstraints()`, re-unifying all constraints from bindings $1 \dots k$!
  3. Then in the generalization loop (lines 368–378), `ctx.SolveConstraints()` is called **again once per binding** ($N$ more full solves of the entire SCC's constraints), even when `len(defaulting[i]) == 0`.
- Stubbing **any** function in a 6-function cycle breaks the SCC into 5 separate top-level `core.Let` declarations, each with its own `InferenceContext` — eliminating the cross-binding $O(N^2)$ multiplication and explaining the exact ~40k step drop regardless of which member is stubbed.

### Cause C: String interpolation multiplies ANF `core.Let` bindings and `show` instantiations

- `internal/parser/parser_literals.go:161-261` (`parseInterpolatedString`):
  - Wraps **every** interpolated hole in a polymorphic `$builtin.show(expr)` call (`∀α. α -> string`, `internal/builtins/show.go:57-60`), even when `expr` is already a `show(...)` call (`${show(whole)}` → `show(show(whole))`) or a string literal.
  - Folds $k$ segments into a left-associative chain of $k-1$ binary `concat_String(a, b)` calls (lines 249–260).
- During ANF elaboration, each `show(...)` and each `concat_String(a, b)` introduces a fresh `core.Let` (`$tmp*`). A 4-part interpolation like `"${sign}${show(whole)}.${show(frac)}"` emits **6+ nested `core.Let` bindings**, each triggering a full `SolveConstraints()` pass over the enclosing function's accumulated constraints (Cause A)!

## Proposed Design (3 Incremental Milestones)

### Milestone 1: Split Fully-Annotated `LetRec` SCCs in `inferLetRec` (Targets Cause B)

When a `*core.LetRec` has `len(letrec.Bindings) > 1` and **every** binding is a `*core.Lambda` with a complete explicit signature (all parameter types, return type, and closed/explicit effect annotation present in `tc.paramAnnots` / `tc.returnAnnots` / `tc.effectAnnotsFull`, with no wildcard/omitted annotations):

1. **Pre-seed declared schemes**: Build each member's declared `Scheme` from its explicit AST/elaborated annotations (respecting rigid type params `#2273` and declared effect rows `#1091`) and bind all $N$ members in `newEnv` up front.
2. **Isolate per-member checking**: Check each member body in its **own child `InferenceContext`** (fresh `constraints` slice, sharing `tc.inferFreshCounter`, `debugSink`, `baseEnv`, `baseEnvFreeVars`) against its declared signature.
   - Because each member's constraints live in its own `InferenceContext`, inner `let`s in member $k$ never re-solve constraints from members $1 \dots k-1$.
   - The emitted `TypedLetRec` and runtime `core.LetRec` are **unchanged** — mutual recursion, effect-row closure, rigid-var checking, and cycle semantics remain 100% identical.
3. **General fallback cleanup (unannotated / partially-annotated SCCs)**: In `inferLetRec` lines 368–385, skip the per-binding `ctx.SolveConstraints()` call when `len(defaulting[i]) == 0` and reuse the substitution already computed at line 331 (only re-solve if defaulting actually introduced new bindings).

**Expected impact**: Reduces a fully-annotated $N$-member SCC from $O(N^2)$ to $O(N)$ — recovering the full ~40k step overhead on `eml_parser.ail`.

### Milestone 2: Skip Full Re-Solve on Expansive ANF Temporaries & Add Incremental `SolveConstraints` (Targets Cause A + `#2361`)

1. **Incremental equality-constraint cursor in `InferenceContext`**:
   - Maintain a cached `solvedSub Substitution` and `solvedIdx int` (index into `ctx.constraints` up to which equalities have already been unified into `solvedSub`), plus the list of still-pending deferred constraints (`#2239`).
   - On `SolveConstraints()`, unify only `ctx.constraints[solvedIdx:]` into a copy/extension of `solvedSub`, then resolve pending deferred constraints.
   - Invalidate (`solvedIdx = 0`, `solvedSub = nil`) whenever `ctx.constraints` is mutated in-place (e.g., after defaulting replaces constraints) or truncated.
2. **Fast path for non-generalized ANF temporaries in `inferLet`**:
   - Compiler-generated ANF temporaries (`!isCoreValue(let.Value)` and no user let annotation) are never generalized (`typechecker_functions.go:232`). With incremental `SolveConstraints`, each ANF `let` only processes the 1–3 constraints added by its own RHS rather than replaying the entire function's history.

**Expected impact**: Turns $O(L \cdot M)$ into $O(L + M)$ across **every** function, directly addressing `#2361` (large `let` chains and `if/else` ladders) and collapsing the per-`let` amplification of string interpolation.

### Milestone 3: Compact Multi-Part String Interpolation Desugaring (Targets Cause C)

1. **N-ary string join for multi-segment interpolations (`len(parts) >= 3`)**:
   - In `internal/parser/parser_literals.go:249-260`, when `len(parts) >= 3`, desugar `"a${x}b${y}"` into a single call to a hygienic builtin `concat_StringList([a, show(x), b, show(y)])` (backed by existing `strings.Builder` concat, matching `std/string.concat` / `join("", ...)`), instead of `len(parts)-1` nested `concat_String(a, b)` calls.
   - Keep `len(parts) == 1` (`show(x)`) and `len(parts) == 2` (`concat_String(a, b)`) unchanged to preserve existing SMT string-concat encoding (`internal/smt/`). Update `internal/pipeline/show_normalize.go` and `internal/smt/` so `concat_StringList` also participates in `show(string)` elision and Z3 `str.++` encoding!
2. **Hygienic redundant `show` elision**:
   - In `parseInterpolatedString` (or elaboration after name resolution), avoid double-wrapping `show(expr)` when `expr` is a `StringLit` or already a call to `$builtin.show`.

**Expected impact**: Brings `"${sign}${show(whole)}.${show(frac)}"` down to parity with (or cheaper than) `join("", [...])` (~2.5× fewer steps per interpolation) while keeping idiomatic AILANG the fastest path.

## Invariants & Guardrails

- **Soundness**: Milestone 1 must ONLY trigger when every member in the SCC has a complete explicit signature (no missing param/return types or open implicit effect rows); any partially-annotated SCC falls back to the existing joint inference path.
- **No silent semantic drift**: Rigid type variable checks (`#2273`), effect-row closure (`#1091`), deferred field-access resolution (`#2239`), and numeric defaulting (`#2378`) must produce identical inferred schemes and identical error messages on all existing `internal/types` tests.
- **SMT parity**: Milestone 3 must keep `M-SMT-INTERP-SHOW` (`internal/pipeline/show_normalize.go`) working so interpolated string functions stay inside the Z3-decidable fragment.
- **Deterministic step-budget regression tests**: Every milestone adds a native Go test using `BeginWasmTypeCheck` / `LastWasmTypeCheckSteps` (`internal/types/typecheck_budget.go`) asserting concrete step-count bounds — no wall-clock sleeps.

## Acceptance Criteria & Verification

1. **Milestone 1 (`internal/types/typecheck_budget_test.go`)**:
   - A synthetic 6-function mutually-recursive fully-annotated cycle type-checks in $O(N)$ steps: step count is within 1.25× of the same 6 functions checked non-recursively (vs ~3–5× today).
   - Partially-annotated and unannotated mutual cycles still infer and report identical errors (`go test ./internal/types/...`).
2. **Milestone 2 (`internal/types/typecheck_budget_test.go`)**:
   - A 40-`let` function's step count grows linearly with `let` count (ratio of 40-`let` to 10-`let` steps is `< 5.5×`, vs quadratic today).
   - Full `make test-core` passes with zero scheme or diagnostic regressions.
3. **Milestone 3 (`internal/parser/interpolation_test.go`, `internal/types/typecheck_budget_test.go`, `internal/smt/`)**:
   - A 4-interpolation function matching `fmtNum`'s shape uses $\le 1.1\times$ the `typeCheckSteps` of the equivalent `join("", [...])` form.
   - `show_normalize` and Z3 string-concat verification tests pass on multi-part interpolations.
   - Evaluator and `--bytecode --strict-bytecode` produce identical output on interpolated strings.

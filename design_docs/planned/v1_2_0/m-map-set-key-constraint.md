# M-MAP-SET-KEY-CONSTRAINT: Compile-Time Key Validity for `std/map`, `std/set`, and `std/list.groupBy`

**Status**: Planned
**Target**: v1.2.0 (Phase 1 warning / static check); v1.3.0 or approved soundness override (Phase 2 `MapKey` typeclass constraint)
**Priority**: P2 (Medium — issue-sweep triage marks #2376 `KEEP-ORPHAN (P2)`)
**Estimated**: 2 days (Phase 1 static check + tests + downstream scan); 4–5 days (Phase 2 `MapKey` constraint class, synthesis, interface serialization, overrides)
**Dependencies**: None hard. Builds on the `BuiltinSpec.EqVars` pattern (`#2291`) and `internal/pcoll/key.go` (`MapKey` canonical key grammar).
**Change class**: **Type-system / pipeline change — security- and semantics-sensitive** (Phase 1 touches `internal/pipeline/`; Phase 2 touches `internal/types/`, `internal/builtins/`, `internal/link/`, and `.stdlib-golden/` — quorum review recommended before Phase 2 sprint planning per `AGENTS.md`).

**Source**: GitHub issue #2376 (sunholo-data/ailang), triaged in `design_docs/planned/issue-sweep/2026-12-15.md` line 246 (`std/set, std/map accept function keys at check, fail at run`).

## Problem Statement

`std/map` and `std/set` — and `std/list.groupBy`, which delegates to `_map_from_list` / `_map_lookup` / `_map_keys` — currently expose **unconstrained polymorphic key types** (`insert[k, v]`, `Set[a]`, `groupBy[a, k]`). Passing a value whose runtime representation cannot be encoded by `internal/pcoll/key.go` (such as a function `int -> int` or a list `[int]`) passes `ailang check` with zero errors and crashes at runtime:

- `Map[int -> int, string]` + `M.insert(m, \x. x + 1, "inc")`:
  - `ailang check` → `✓ No errors found!` (exit 0, Verification Log V1)
  - `ailang run --caps IO --entry main` → `Error: execution failed: map_insert: unsupported map key type: function (supported: int, string, bool, float, unit, and tuples, records and constructors of those)` (V1)
- `Map[[int], string]` + `M.insert(m, [1, 2], "pair")`:
  - `ailang check` → `✓ No errors found!` (exit 0, V2)
  - `ailang run --caps IO --entry main` → `Error: execution failed: map_insert: unsupported map key type: list (supported: int, string, bool, float, unit, and tuples, records and constructors of those)` (V2)

`std/map.ail` lines 4–6 and `std/set.ail` lines 4–6 and 13–14 document this honestly as a runtime error on every operation (including `lookup` and `member`), because `internal/pcoll/key.go` fails loudly instead of returning a silent `false`. That honors CLAUDE.md §2 at runtime, but leaves a hole in static checking: AI-generated code and human callers receive no feedback from `ailang check` when they construct a `Map` or `Set` keyed by a function, list, array, map, or byte slice.

### Critical Constraint 1: `std/map`, `std/set`, and `std/list` are `tier: stable`

In `v1.1.0` (`std/VERSION`), all three affected modules are **Stable** in `std/STABILITY.toml`:

- `std/map` — `"stable"` (`std/STABILITY.toml:26`)
- `std/set` — `"stable"` (`std/STABILITY.toml:31`)
- `std/list` — `"stable"` (`std/STABILITY.toml:16`, exports `groupBy` at `std/list.ail:241`)

The CI gate `make check-stable-surface` runs `tools/stable_surface/rules.ail`. Its `funcSig` function (`tools/stable_surface/rules.ail:89-92`) includes **`"constraints"`** in the compared signature string (`compareFunc` lines 125–138). Adding any class constraint (e.g. `Eq[k]` or `MapKey[k]`) to an existing Stable export is therefore flagged as a **`retyped` breaking change** against the release-tag baseline in `.stdlib-golden/map.json`, `.stdlib-golden/set.json`, and `.stdlib-golden/list.json` (V4).

`docs/docs/reference/stability.md:31-38` defines the **Soundness fixes** carve-out:

- A soundness fix may ship in a `1.x` minor (requiring an explicit entry in `stability/overrides.yaml`, which currently has `overrides: []` at line 17).
- It must be run against `make downstream-check` first, with the count of affected programs published.
- Where feasible, it should **ship as a warning for at least one minor before becoming an error** — while immediately erroring when the hole lets a program reach behavior its types forbid.

### Critical Constraint 2: `MapKey` and `Eq` Have Different Type Domains

The obvious instinct — reuse `BuiltinSpec.EqVars` (`internal/builtins/spec.go:30-34`, `#2291`) just as `std/list.contains`, `dedup`, `union`, `intersect`, and `difference` do — **does not match** `internal/pcoll/key.go`!

| Type shape | `pcoll.MapKey` (`eval/value_mapkey.go` + `bytecode/value_map.go`) | `Eq` (`internal/types/instances*.go`) | Match? |
|---|---|---|---|
| `int`, `string`, `bool` | Supported (`i:`, `s:`, `b:`) | Supported (builtin instances in `instances.go:416-453`) | Yes |
| `float` | Supported (`f:`), `-0.0` folded to `+0.0`; **`NaN` rejected at runtime** (`key.go:157-161`) | Supported (`instances.go:426-433`, IEEE `NaN != NaN`) | Type: Yes; value `NaN`: Runtime error |
| `unit` (`()`) | **Supported** (`u:`, `key.go:152`; V3) | **Rejected** (`instances_eq_hint.go:49-51`: no `Eq` on `()`) | **Mismatch** |
| Anonymous record `{ name: string, id: int }` | **Supported** (`r:`, `key.go:188-213`; V3; `examples/runnable/map_tuple_record_keys.ail:15`) | **Rejected** (`instances.go:267`: anonymous records have no `Eq`) | **Mismatch** |
| Nominal record without `deriving (Eq)` | **Supported** (same `RecordValue`/`TagRecord` walker) | **Rejected** (`instances_eq_synth.go:94-99`) | **Mismatch** |
| ADT without `deriving (Eq)` | **Supported** (`c:`, ctor name + fields, `key.go:216-222`; V3; `examples/runnable/map_tuple_record_keys.ail:8,17`) | **Rejected** (`instances_eq_hint.go:47-68`) | **Mismatch** |
| `list` (`[a]`) | **Rejected** (`unsupported map key type: list`; V2) | **Supported** whenever `Eq[a]` holds (`instances_eq_synth.go:48-50`) | **Mismatch** |
| `tuple` (`(a, b, ...)`) | Supported recursively (`t:`) | Supported recursively (`instances_eq_synth.go:52-53`) | Yes (on valid leaves) |
| `Option[a]`, `Result[a, b]` | Supported recursively (encoded as ADTs by ctor name + fields) | Supported recursively (`instances_eq_synth.go:61-65`) | Yes (on valid leaves) |
| `function` (`a -> b`) | **Rejected** (`unsupported map key type: function`; V1) | **Rejected** (`instances.go:261-262`) | Yes (both reject) |
| `Array[a]`, `Map[k, v]`, `bytes` | **Rejected** (`eval/value_mapkey.go:15-16,71`; `bytecode/value_map.go:75`) | Not defined as builtin `Eq` instances in `builtinInstances()` | Yes (both reject) |

Notice the double failure of `Eq`:

1. **False rejections (breaks existing valid code)**: `unit`, anonymous records, nominal records without `deriving (Eq)`, and ADTs without `deriving (Eq)` all work today and are explicitly demonstrated in `examples/runnable/map_tuple_record_keys.ail` (lines 8, 15, 17).
2. **False acceptance (fails to fix the bug class)**: `[int]` (and `[(int, string)]`, etc.) satisfies `Eq[[int]]` via `synthesizeEq`, yet still crashes at runtime with `unsupported map key type: list` (V2).

## Goals

**Primary Goal:** Reject invalid `Map` and `Set` key types (functions, lists, arrays, maps, byte slices — directly or nested inside tuples, records, or ADTs) at compile time without breaking valid `unit`, anonymous-record, or non-`deriving (Eq)` ADT key callers, and in full compliance with the AILANG 1.x stability promise.

**Success Metrics:**
- `Map[int -> int, string]`, `Set[int -> int]`, `Map[[int], string]`, `Map[(string, int -> int), int]`, and `groupBy(\x. \y. x, xs)` are all caught by `ailang check` (warning in Phase 1, error in Phase 2).
- Zero regressions on existing valid key callers: `examples/runnable/map_tuple_record_keys.ail`, `examples/runnable/map_basic.ail`, `examples/runnable/map_strict_parity.ail`, `examples/runnable/visited_set_bfs.ail`, and `examples/runnable/cycle_detection_visited_set.ail` all continue to pass `ailang check` and run identically on evaluator and strict bytecode VM.
- Zero breaking drift against `make check-stable-surface` in Phase 1; Phase 2 carries an explicit, approved `stability/overrides.yaml` soundness entry and published `make downstream-check` count.
- Exact alignment between the compile-time key predicate and `internal/pcoll/key.go` (+ `eval/value_mapkey.go` / `bytecode/value_map.go`).

## Non-Goals

- Changing `internal/pcoll/key.go` to support `list`, `Array`, `Map`, or `bytes` keys (that is a separate collection/key-grammar design decision — see Open Questions).
- Statically rejecting `float` `NaN` keys (`NaN` is a runtime value, not a type; `pcoll.KeyWriter.Float` at `internal/pcoll/key.go:157-161` remains the authoritative runtime guard).
- Implementing general user-declared typeclasses or instances (`parseClassDeclaration` and `parseInstanceDeclaration` in `internal/parser/parser_func.go:629-637` remain stubs).
- Changing `std/map` / `std/set` runtime performance characteristics or `pcoll` key encoding byte grammar.
- Fixing the unrelated `canonicalKey` helper in `internal/builtins/canonical_key.go` (used by `std/list` set ops, not `std/map`/`std/set`).

## Design Options

### Option A — Dedicated `MapKey` (or `Hashable`) builtin typeclass with structural synthesis

Add a compiler-internal builtin class `MapKey` (analogous to `Eq`, `Ord`, `Num`, `Show`, `Fractional` in `internal/types/instances.go:389-542`) whose domain **exactly mirrors `internal/pcoll/key.go`**:

- **Base instances**: `int`, `string`, `bool`, `float`, `unit` (`()`).
- **Structural synthesis** (`synthesizeMapKey`, mirroring `synthesizeEq` in `internal/types/instances_eq_synth.go:90-114`, depth-capped):
  - `*TTuple`: iff every element is `MapKey`.
  - `*TRecord` (both anonymous **and** nominal, with or without `deriving (Eq)`): iff every field type is `MapKey`.
  - ADTs (`*TCon` / `*TApp` whose constructors are known): iff every constructor field type is `MapKey` (cycle-safe with an expanding-type set, mirroring `checkDerivedEqField` in `internal/types/instances_eq_synth.go:172-227`).
  - Explicitly rejected: `*TFunc2`, `*TList`, `*TArray`, `*TMap`, `bytes`, `*TRecordOpen` when bound to a non-`MapKey` field.
- **Builtin wiring**: Add `MapKeyVars []string` to `BuiltinSpec` (`internal/builtins/spec.go:30-35`) mirroring `EqVars` (`#2291`), and generalize `builtinEqConstraints` (`internal/link/builtin_module.go:75-87`) into `builtinClassConstraints` emitting `MapKey` constraints for the key-taking builtins in `internal/builtins/map.go`:
  - Key-taking ops: `_map_insert` (`["k"]`), `_map_lookup` (`["k"]`), `_map_member` (`["k"]`), `_map_remove` (`["k"]`), `_map_from_list` (`["k"]`).
  - Decision point on `_map_empty`, `_map_size`, `_map_keys`, `_map_values`, `_map_to_list`: attaching `MapKeyVars: ["k"]` to `_map_empty` as well rejects `let m: Map[int -> int, string] = M.empty()` even with no subsequent `insert`, whereas omitting it keeps `empty` unconstrained and catches invalid keys at the first operation or `Map[K, V]` use.
- **Non-ground reduction**: Extend `InstanceEnv.reduceConstraint` (`internal/types/instances_reduce.go:64-76`) to call `reduceMapKey`, mirroring `reduceEq` (`internal/types/instances_eq_synth.go:268-299`). Bare type variables stay polymorphic and propagate across module boundaries as `TC_CONSTRAINT_001` (`internal/types/imported_constraints.go:17`).
- **Pros**: Sound across module boundaries, through higher-order wrappers, and inside polymorphic functions (`func put[k, v](m: Map[k, v], k: k, v: v) = M.insert(m, k, v)` propagates `MapKey[k]`). Exact domain match with `pcoll/key.go` — zero breakage for `unit`, anonymous records, or non-`deriving (Eq)` ADTs. Directly reuses the `#2291` `BuiltinSpec` + `link` + `TC_CONSTRAINT_001` machinery.
- **Cons**: Changes exported `constraints` in `.stdlib-golden/map.json`, `.stdlib-golden/set.json`, and `.stdlib-golden/list.json` (`groupBy`), which `tools/stable_surface/rules.ail:90,127-133` flags as `retyped` — requires a `stability/overrides.yaml` soundness entry. Touches `internal/types/`, `internal/builtins/`, and `internal/link/`.

### Option B — Constrain `std/map`, `std/set`, and `std/list.groupBy` with `Eq`

Reuse `BuiltinSpec.EqVars` (`internal/builtins/spec.go:34`) directly with no new class.

- **Pros**: Smallest compiler diff (~10 lines in `internal/builtins/map.go`).
- **Cons (fatal)**:
  1. Breaks valid, documented programs using `()` keys, anonymous record keys, or ADTs without `deriving (Eq)` — including `examples/runnable/map_tuple_record_keys.ail` (lines 8, 15, 17).
  2. Still accepts `Map[[int], string]` and `Set[[int]]` at `ailang check` time, because `Eq` synthesizes over lists (`instances_eq_synth.go:48-50`), while `pcoll/key.go` rejects lists at runtime (V2).
  3. Requires the same `stability/overrides.yaml` break as Option A, while delivering a strictly wrong domain.
- **Verdict**: **Rejected.**

### Option C — Static pipeline check / warning pass without changing exported signatures

Add a post-typecheck diagnostic pass in `internal/pipeline/` (following the existing `internal/pipeline/warn_*.go` convention — `warn_json_jint.go`, `warn_take_after_flatmap.go`, `warn_split_args.go`, `warn_type_names.go`) that walks Core / resolved types for:

- Applications of `std/map` (`empty`, `insert`, `lookup`, `getOrElse`, `member`, `remove`, `fromList`, `update`, `filter`, `keys`, `toList`), `std/set` (`empty`, `fromList`, `insert`, `remove`, `member`, `toList`, `union`, `intersect`, `difference`), and `std/list.groupBy`; and
- Any concrete type instantiating `Map[K, V]` or `Set[K]` where `K` is statically known to contain a non-`MapKey` type (`TFunc2`, `TList`, `TArray`, `TMap`, `bytes`) directly or nested inside a tuple, record, or ADT.

Emit a new diagnostic code `TC_MAP_KEY_001` (verified unallocated, V6) naming the offending key type, the call site, and the supported domain from `pcoll.SupportedKeyKinds`.

- **Pros**: **Zero signature change** to `tier: stable` exports. `.stdlib-golden/map.json`, `.stdlib-golden/set.json`, and `.stdlib-golden/list.json` are completely untouched. Zero `stability/overrides.yaml` entry required. Follows the exact `docs/docs/reference/stability.md:38` "warning for at least one minor before it becomes an error" discipline.
- **Cons**: Not a full type-system constraint: a generic wrapper `func wrap[k, v](m: Map[k, v], k: k, v: v) = M.insert(m, k, v)` in module A called with a function key in module B is not caught across the module boundary (unless the pass also inspects instantiated `Map[K, V]` types at the call site in module B — which catches most wrappers, but not unannotated opaque helpers). Also cannot be reflected in `ailang iface` output.

### Comparison Matrix

| Criterion | Option A (`MapKey` class) | Option B (reuse `Eq`) | Option C (static check, no sig change) |
|---|---|---|---|
| Rejects `Map[int -> int, _]` / `Set[int -> int]` | ✓ (error) | ✓ (error) | ✓ (warning, or error on ground sites) |
| Rejects `Map[[int], _]` / `Set[[int]]` | ✓ (error) | ✗ (false accept!) | ✓ |
| Preserves `unit`, anonymous record, non-`Eq` ADT keys | ✓ | ✗ (breaks `examples/runnable/map_tuple_record_keys.ail`) | ✓ |
| Sound across module boundaries / polymorphic wrappers | ✓ (`TC_CONSTRAINT_001`) | Partial | Partial (instantiated `Map`/`Set` only) |
| Touches `tier: stable` golden signatures | Yes (needs `overrides.yaml`) | Yes (needs `overrides.yaml`) | **No** |
| Matches `stability.md:38` warning-first guidance | Only if staged | No | **Yes** |
| Touches `internal/types/` | Yes | Minimal | **No** (read-only type inspection) |

## Recommended Approach: Staged Option C → Option A

The safest 1.x-compatible path combines **Option C as Phase 1 (`v1.2.0`)** and **Option A as Phase 2 (`v1.3.0`, or earlier with explicit soundness-override approval)**:

1. **Phase 1 — `v1.2.0` (Zero breaking change, immediate visibility)**:
   - Implement the `TC_MAP_KEY_001` static diagnostic pass in `internal/pipeline/` using a shared pure predicate `IsSupportedMapKeyType(t, adtDefs)` matching `internal/pcoll/key.go` exactly.
   - Start as a **warning** (or opt-in error under strict mode) on `ailang check` so no existing 1.x program suddenly stops compiling.
   - Run `make downstream-check` across all known repos and publish the count of flagged sites (per `docs/docs/reference/stability.md:36-37`).
   - Do **not** modify `.stdlib-golden/map.json`, `.stdlib-golden/set.json`, `.stdlib-golden/list.json`, or `stability/overrides.yaml`.

2. **Phase 2 — `v1.3.0` (Full soundness via `MapKey` builtin typeclass)**:
   - Add `MapKey` builtin class + structural synthesis (`synthesizeMapKey`, `reduceMapKey`) to `internal/types/`, reusing the same domain table as Phase 1 (so Phase 1 and Phase 2 cannot drift).
   - Add `MapKeyVars []string` to `BuiltinSpec` (`internal/builtins/spec.go`) and attach it to the key-taking builtins in `internal/builtins/map.go` (exact list finalized per Open Question 1).
   - Generalize `builtinEqConstraints` (`internal/link/builtin_module.go:75`) to emit both `Eq` and `MapKey` constraints; export `MapKey[k]` in module schemes and report violations with `TC_CONSTRAINT_001`.
   - Record the soundness-fix override in `stability/overrides.yaml` for `std/map`, `std/set`, and `std/list.groupBy` against the active release-tag baseline, citing `#2376` and `make downstream-check` output.
   - Retire (or downgrade to unreachable guard) the Phase 1 duplicate check in `internal/pipeline/`.

### Note on Runtime `NaN`

`pcoll.KeyWriter.Float` (`internal/pcoll/key.go:157-161`) continues to reject `NaN` at runtime with `unsupported map key: NaN`. Both Phase 1 and Phase 2 explicitly note in their diagnostic text that `float` is a valid key *type*, while `NaN` values remain rejected at runtime.

### Note on ADT Constructor Names in `pcoll/key.go`

`internal/pcoll/key.go:33-35` encodes an ADT constructor by its constructor name alone (without module or type name), relying on well-typed maps holding constructors of a single type. Neither Phase 1 nor Phase 2 changes this invariant.

## Implementation Plan

### Phase 1 (v1.2.0 — ~2 days)

1. **New file**: `internal/pipeline/warn_map_key.go` — `CodeMapKey = "TC_MAP_KEY_001"`, `MapKeyWarning` implementing `elaborate.Warning` (following `internal/pipeline/warn_json_jint.go`), and Core/type walker detecting invalid `Map[K, V]`/`Set[K]` key types at `std/map`, `std/set`, and `std/list.groupBy` sites.
2. **Wire** the pass into the module pipeline next to existing `DetectJSONIntArm` / `DetectTakeAfterFlatMap` passes.
3. **New tests**: `internal/pipeline/warn_map_key_test.go` covering:
   - Function key (`int -> int`), list key (`[int]`), array key (`Array[int]`), map key (`Map[string, int]`), `bytes` key.
   - Nested invalid keys: `(int, int -> int)`, `{ f: int -> int }`, `Option[int -> int]`, `Result[[int], string]`, recursive ADTs containing a function field.
   - Valid keys (MUST produce zero warnings): `int`, `string`, `bool`, `float`, `unit`, `(int, string)`, anonymous record `{ name: string, team: int }`, ADT without `deriving (Eq)`, `examples/runnable/map_tuple_record_keys.ail`.
4. **Telemetry check**: Run `make downstream-check` and record results before deciding whether to keep warning-only for v1.2.0 or seek early override approval for Phase 2.

### Phase 2 (v1.3.0 — ~4–5 days, separate sprint after Phase 1 + approval)

1. `internal/types/`: add `MapKey` builtin instances (`int`, `string`, `bool`, `float`, `unit`), `synthesizeMapKey`, `reduceMapKey`, and `mapKeyInstanceHint` reusing `pcoll.SupportedKeyKinds` wording.
2. `internal/builtins/spec.go` + `internal/builtins/map.go`: add `MapKeyVars []string` and annotate key-taking `_map_*` builtins.
3. `internal/link/builtin_module.go`: generalize `builtinEqConstraints` to `builtinClassConstraints`.
4. `stability/overrides.yaml` + `make freeze-stdlib`: add approved soundness override entries against the active baseline tag and regenerate `.stdlib-golden/map.json`, `.stdlib-golden/set.json`, `.stdlib-golden/list.json`.
5. `internal/pipeline/exported_constraints_test.go` (or sibling test): mirror `TestListEqConstraint_2291` for `std/map`, `std/set`, and `std/list.groupBy`.
6. Remove or narrow Phase 1 `warn_map_key.go` so there is a single source of truth.

## Conflict Surface

*Phase 1* reads elaborated Core/types only (no grammar or unification change). *Phase 2* modifies `internal/types/`, `internal/builtins/`, and `internal/link/` (security- and semantics-sensitive).

1. **Positions extended**: Typeclass constraint resolution and `BuiltinSpec` registration for `std/map`, `std/set`, and `std/list.groupBy`. No parser, lexer, or surface-syntax positions change (no new keyword, no syntax for writing `MapKey[k]` in user code).
2. **Existing constructs in those positions**: `Eq`, `Ord`, `Num`, `Fractional`, `Show` builtin constraints (`internal/types/instances.go:389-542`); `BuiltinSpec.EqVars` (`internal/builtins/spec.go:34`); `ReduceConstraints` (`internal/types/instances_reduce.go:40-76`); `TC_CONSTRAINT_001` cross-module constraint errors (`internal/types/imported_constraints.go:17`).
3. **Disambiguation**: `MapKey` is a distinct class name from `Eq`; `reduceConstraint` dispatches `case "Eq":` to `reduceEq` and `case "MapKey":` to `reduceMapKey`. It never synthesizes or alters `Eq` instances, and `Eq` never implies `MapKey` (nor vice versa, because of `list` vs `unit`/records/non-`Eq` ADTs).
4. **Fixtures that MUST still work** (all verified to exist, V7):
   - `examples/runnable/map_tuple_record_keys.ail` (tuple, anonymous record, and ADT without `deriving (Eq)` keys)
   - `examples/runnable/map_basic.ail`
   - `examples/runnable/map_strict_parity.ail`
   - `examples/runnable/visited_set_bfs.ail`
   - `examples/runnable/cycle_detection_visited_set.ail`
5. **Intentional incompatibilities**:
   - Phase 1: previously-silent programs constructing `Map`/`Set` with function, list, array, map, or `bytes` keys emit `TC_MAP_KEY_001` warning (still exit 0).
   - Phase 2: those same programs fail `ailang check` with `TC_CONSTRAINT_001` (exit ≠ 0), because they already unconditionally fail at runtime on every operation (`pcoll/key.go`). Also, polymorphic helper functions that wrap `std/map`/`std/set`/`std/list.groupBy` without concrete key types gain an inferred `MapKey[k]` constraint in their module interface.

## Testing Strategy & Acceptance Criteria

- [ ] Phase 1: `ailang check` emits `TC_MAP_KEY_001` on function keys (`Map[int -> int, string]`, `Set[int -> int]`), list keys (`Map[[int], string]`, `Set[[int]]`), `Array`, `Map`, and `bytes` keys, including nested positions (`(int, int -> int)`, `{ f: int -> int }`, `Option[int -> int]`).
- [ ] Phase 1: zero warnings on `examples/runnable/map_tuple_record_keys.ail`, `map_basic.ail`, `map_strict_parity.ail`, `visited_set_bfs.ail`, `cycle_detection_visited_set.ail`, and a unit-key fixture.
- [ ] Phase 1: `make check-stable-surface` passes with **zero** entries added to `stability/overrides.yaml`.
- [ ] Phase 1: `make downstream-check` executed and count of flagged downstream call sites recorded in CHANGELOG/PR.
- [ ] Phase 2: `MapKey` synthesis handles recursive ADTs without infinite loops (depth-capped / expanding-set cycle guard).
- [ ] Phase 2: Cross-module `TC_CONSTRAINT_001` rejects calling an imported `std/map`/`std/set`/`std/list.groupBy` wrapper with a function or list key, mirroring `TestListEqConstraint_2291` (`internal/pipeline/exported_constraints_test.go:257`).
- [ ] Phase 2: Evaluator and strict bytecode VM parity unchanged (`internal/vm/mapkey_cross_engine_test.go` and `internal/vm/map_structured_keys_test.go` pass).
- [ ] Phase 2: Interface cache (gob + JSON) round-trips `MapKey` constraints cleanly without `CACHE_WRITE_FAILED`.
- [ ] Phase 2: `stability/overrides.yaml` records the approved soundness override against the active release-tag baseline.

## Migration & Stability Notes

- **Phase 1 (`v1.2.0`)**: Completely non-breaking under the 1.x stability promise. No stdlib interface changes, no `.stdlib-golden/` updates, no `overrides.yaml` entries.
- **Phase 2 (`v1.3.0`)**: Listed in CHANGELOG under `Fixed — ... (soundness)` per `docs/docs/reference/stability.md:36`. Existing callers using `int`, `string`, `bool`, `float`, `unit`, tuples, anonymous records, nominal records, or ADTs of those require **zero changes**. Only programs that previously crashed at runtime with `unsupported map key type: ...` (or polymorphic wrappers whose callers pass such types) are rejected.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Phase 1 and Phase 2 key-validity predicates drift out of sync | Medium | Define one shared `internal/types` helper table mirroring `internal/pcoll/key.go`; unit-test against the same key-kind table as `internal/vm/mapkey_cross_engine_test.go`. |
| Recursive ADT check loops during `synthesizeMapKey` | High | Maintain an `expanding` visited map (same pattern as `checkDerivedEqField` at `internal/types/instances_eq_synth.go:172-227`) plus a depth cap (`eqSynthDepthCap = 8` precedent). |
| Open-record or polymorphic key variables over-flagged in Phase 1 | Medium | Phase 1 warns **only** when a known-invalid type constructor (`TFunc2`, `TList`, `TArray`, `TMap`, `bytes`) is reached; unconstrained type variables stay silent. |
| `MapKey` constraint leaks into `make check-stable-surface` unexpectedly in Phase 2 | Medium | Staged warning-first rollout; explicit `stability/overrides.yaml` entry scoped to `std/map`, `std/set`, and `std/list.groupBy` with `make downstream-check` evidence. |
| Polymorphic user libraries re-exporting `Map[k, v]` helpers get an inferred `MapKey[k]` constraint | Low | Document in CHANGELOG; note that Phase 2 has zero effect on callers instantiating `k` with supported key types. |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Moves a deterministic runtime failure earlier to compile time; canonical key ordering unchanged |
| A2: Replayability | 0 | No runtime trace format change |
| A3: Effect Legibility | 0 | Pure compile-time check; no effects added or removed |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | +1 | Locally checkable, cycle-safe, depth-capped structural check |
| A6: Safe Concurrency | 0 | No concurrency impact |
| A7: Machines First | +1 | AI agents catch invalid map/set keys during `ailang check` instead of after running |
| A8: Minimal Syntax | +1 | Zero new surface syntax; reuses existing `TC_CONSTRAINT_001` / `warn_*.go` conventions |
| A9: Cost Visibility | 0 | No runtime cost changes |
| A10: Composability | +1 | Preserves `unit`, tuple, anonymous-record, and ADT keys without forcing `deriving (Eq)` |
| A11: Structured Failure | +1 | Actionable diagnostic naming the invalid type, site, and supported key domain |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +6** ✅ Proceed to planning (Phase 1); quorum recommended before Phase 2.

### Hard Violation Check

- [x] A1 (Determinism): compile-time check is deterministic and preserves `pcoll` canonical order
- [x] A3 (Effects): no effects changed
- [x] A4 (Authority): no authority changes
- [x] A7 (Machines First): structured diagnostic with exact offending key type and supported domain

## References

- **Source issue**: #2376 (sunholo-data/ailang); `design_docs/planned/issue-sweep/2026-12-15.md` line 246
- **Canonical key grammar**: `internal/pcoll/key.go`, `internal/eval/value_mapkey.go`, `internal/bytecode/value_map.go`
- **Stdlib modules**: `std/map.ail`, `std/set.ail`, `std/list.ail` (`groupBy` at line 241), `internal/builtins/map.go`
- **Stability promise & CI gate**: `std/STABILITY.toml`, `docs/docs/reference/stability.md`, `tools/stable_surface/rules.ail`, `stability/overrides.yaml`, `.stdlib-golden/map.json`, `.stdlib-golden/set.json`, `.stdlib-golden/list.json`
- **Typeclass & `EqVars` precedent**: `internal/builtins/spec.go` (`EqVars`), `internal/link/builtin_module.go` (`builtinEqConstraints`), `internal/types/instances.go`, `internal/types/instances_eq_synth.go`, `internal/types/instances_eq_hint.go`, `internal/types/instances_reduce.go`, `internal/types/imported_constraints.go`, `internal/pipeline/exported_constraints_test.go` (`TestListEqConstraint_2291`)
- **Pipeline warning precedent**: `internal/pipeline/warn_json_jint.go`, `internal/pipeline/warn_take_after_flatmap.go`
- **Implemented container-Eq doc**: `design_docs/implemented/v0_42_0/m-eq-derive-containers.md`
- **Planned persistent-collections doc**: `design_docs/planned/v0_55_0/m-persistent-collections.md`

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `Map[int -> int, string]` with `M.insert` passes `ailang check` and fails at runtime with `unsupported map key type: function` | `ailang check` + `ailang run --caps IO --entry main` on temp file (installed `v1.1.0` binary, commit `154bc3a`; note stdlib version warning `expected v1.1.0, found v1.0.2 at /Users/voightkampff/dev/sunholo-data/ailang/std`) | **Confirmed** — `check`: `✓ No errors found!` (`CHECK_EXIT=0`); `run`: `Error: execution failed: map_insert: unsupported map key type: function (supported: int, string, bool, float, unit, and tuples, records and constructors of those)` |
| V2 | `Map[[int], string]` with `M.insert` passes `ailang check` and fails at runtime with `unsupported map key type: list` | `ailang check` + `ailang run --caps IO --entry main` on temp file | **Confirmed** — `check`: `✓ No errors found!` (`CHECK_EXIT=0`); `run`: `Error: execution failed: map_insert: unsupported map key type: list (...)` |
| V3 | `unit`, anonymous record `{ name: "a", id: 1 }`, and ADT `type Tag = A \| B` (no `deriving (Eq)`) all succeed in both `std/map` and `std/set` | `ailang check` + `ailang run --caps IO --entry main` on temp file | **Confirmed** — printed `1,1,1,1,1,1` |
| V4 | `std/map`, `std/set`, `std/list` are all `tier: stable`; adding a class constraint fails `make check-stable-surface` as `retyped` | Read `std/STABILITY.toml` lines 16, 26, 31; read `tools/stable_surface/rules.ail` lines 89–92, 125–138; read `stability/overrides.yaml` (`overrides: []`) | **Confirmed** |
| V5 | `BuiltinSpec.EqVars` already exists for `std/list` set/contains builtins (`#2291`) and exports `"constraints": ["Eq[a]"]` in `.stdlib-golden/list.json` | Read `internal/builtins/spec.go:30-34`, `internal/builtins/list.go:323`, `internal/builtins/list_set.go:27`, `internal/link/builtin_module.go:75-87`, `.stdlib-golden/list.json:225-269` | **Confirmed** |
| V6 | Diagnostic codes `TC_MAP_KEY` / `TC_MAP_KEY_001` and `E_MAP_KEY` are unallocated | `grep -rn "TC_MAP_KEY\|E_MAP_KEY" internal/ cmd/` | **Confirmed** — empty output (unallocated) |
| V7 | All five regression fixtures exist | `ls examples/runnable/map_tuple_record_keys.ail map_basic.ail map_strict_parity.ail visited_set_bfs.ail cycle_detection_visited_set.ail` | **Confirmed** — all five exist; `map_tuple_record_keys.ail` lines 8, 15, 17 use anonymous record and non-`Eq` ADT keys |
| V8 | `parseClassDeclaration` and `parseInstanceDeclaration` are stubs (no user-defined typeclass syntax exists) | Read `internal/parser/parser_func.go:629-637` | **Confirmed** — both contain `// TODO` and `return nil` |
| V9 | `internal/pcoll/key.go` accepts `int`, `string`, `bool`, `float` (rejecting `NaN`), `unit`, tuples, records, ADTs; `eval/value_mapkey.go` and `bytecode/value_map.go` reject functions and default to `w.Unsupported(...)` for lists/arrays/maps/bytes | Read all three files in full | **Confirmed** |

## Open Questions (for quorum / sprint planning)

1. In Phase 2, should `MapKeyVars: ["k"]` be placed on **`_map_empty`** (catching `let m: Map[int -> int, string] = M.empty()` immediately, even with no `insert`), or **only on key-taking operations** (`_map_insert`, `_map_lookup`, `_map_member`, `_map_remove`, `_map_from_list`)? Note: placing it on `empty` causes `let m = M.empty()` without a type annotation to carry a deferred `MapKey[k]` constraint until `k` is resolved.
2. Should Phase 1 ship `TC_MAP_KEY_001` as a **non-blocking warning** for all of `v1.2.0` (matching `docs/docs/reference/stability.md:38`), or as a **hard error** on concrete `Map[int -> int, _]` / `Set[int -> int]` immediately (if `make downstream-check` finds 0 affected programs)?
3. Is there any demand to extend `internal/pcoll/key.go` to support `list` or `bytes` keys separately, or should the `pcoll` key domain stay frozen at its current set?
4. Should `std/map.keys` / `std/map.toList` / `std/set.toList` carry `MapKey` in Phase 2, or rely on the invariant that no invalid key can enter a `Map`/`Set` once constructors (`empty`/`insert`/`fromList`) are constrained?

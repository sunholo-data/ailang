# std/map.insert folds are O(n²) — MapValue copies its whole Go map per call

- **Date**: 2026-11-11
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: design_docs/ for `persistent`, `treap|avl|red-black|HAMT`, `quadratic|linear`, `std/map|_map_insert|MapValue|copy-on-write`, `updateMany|accumulate`; backlog `ailang-core-backlog.md` and the `ailang-core-triage/` folder have no prior row on `std/map` performance. Closest neighbours are the list-side docs (`m-list-cons-quadratic.md`, `m-list-cons-cells-decomposition.md`) — related copy-on-write family, but a different structure and a different ledger.
- **Estimate**: (design-doc — omitted)

The mechanism is real and first-party confirmed: `MapValue.Insert` (`internal/eval/value.go`, symbol `Insert`) builds a fresh `map[string]*MapEntry` and copies every entry on each call, so `insert` is O(n) and a `foldl` over `insert` is O(n²) — reproduced at HEAD (v1.0.1, d12bfa3): n=5000/10000/20000 insert-fold measured 1208/5180/16200 ms against `fromList` at 6/15/21 ms. But this is **documented intended behaviour, not a latent bug**: `std/map.ail` leads with the cost model ("insert O(n) copy-on-write", "Avoid repeated insert() in loops — use fromList") and repeats it as a TIP at `:41`; the builtin's `LongDesc` says "O(n) copy-on-write"; `docs/LIMITATIONS.md` row "`--bytecode` VM coverage" states "Map.insert/Set.insert/Array.set copy O(n)". What the report actually surfaces is that the documented workaround is insufficient for the incremental-index-building use case: `fromList` requires the full pair list in memory (the same streaming-accumulation tension `m-take-flatmap-peak-memory.md` ruled on for lists), and the LIMITATIONS row's other remedies — `updateMany`/`accumulate` — are `std/array` builtins only; `std/map` and `std/set` (which is `Map[a, ()]` under the hood, same O(n) cost model at `std/set.ail:27-30`) have no incremental bulk path. This is also **not the same root cause** as the cons-in-fold report sent alongside: `ListValue` is a flat element array (`::` is O(n) per the D-19 ruling) and swaps are owned by `m-list-cons-cells-decomposition.md`; `MapValue` is a separate Go-map copy and none of the list lanes touch it.

## Why design-doc, not direct-fix

- **Row 3**: at least three defensible designs — a HAMT/persistent hash trie (O(log n) insert, structural sharing), a transient/mutable builder builtin (`_map_builder`-style, insert then `done`, mirroring the "built mutably internally" trick `fromList` already uses), or extending the bulk API family (`updateMany`/`accumulate` for maps). A reviewer could disagree with the direction.
- **Row 4**: the cost model is public surface — `std/map.ail`'s header, builtin `LongDesc`s, and `docs/LIMITATIONS.md` all pin "insert O(n)"; changing asymptotics means rewriting those contracts plus the determinism story (`sortedCanonicalKeys` A1 ordering must survive any new structure).
- **Row 5**: the change spans `internal/eval/value.go` (or a new persistent-structure package), `internal/builtins/map.go`, `std/map.ail`, `std/set.ail`, and the docs — far beyond `DIRECT_FIX_MAX_LINES`=2 / `DIRECT_FIX_MAX_FILES`=1.

## Suggested framing for the eventual doc

Scope it as "incremental map building for streaming/index workloads", not "fix insert": decide between persistent-structure (structural sharing, also fixes `std/set`) and a transient builder (smaller surface, keeps `MapValue` frozen); carry the A1 deterministic-iteration invariant and the `MapKey` canonical-key encoding (`internal/pcoll/key.go`) as fixed constraints; cite LIMITATIONS row to be updated whichever way it lands.

### Changed — Int arrays and ranges use less memory on the bytecode VM

- `Array[int]` stores 8 bytes per element instead of 40, as `Array[float]` already did. `Array.set`
  on an int array copies a fifth as much.
- `map`, `filter` and folds over `std/list.range` count through the range without building it. A map
  and fold over 200,000 numbers allocates half as much; a 2048 x 2048 Game of Life step peaks 18%
  lower.
- `make perf-sweep` banks `vm_lifesparse` (maps) and `rss_life_1024_mb` (a million-cell board).
- Design doc: `design_docs/implemented/v1_4_1/m-vm-packed-int-arrays.md`.

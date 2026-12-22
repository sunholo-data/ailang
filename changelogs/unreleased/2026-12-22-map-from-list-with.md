### Added — `std/map.fromListWith` counts and groups in one pass

- `fromListWith(combine, pairs)` builds a map and combines the values of repeated keys with
  `combine(old, new)`, in list order. It replaces a fold of `lookup` and `insert`, which copies part
  of the tree for every item.
- Example: `examples/runnable/map_from_list_with.ail`.

### Fixed — `std/map` documented the wrong costs

- `lookup`, `member`, `insert`, `remove` and `update` are O(log n). The docs still described the old
  hash map, where `insert` copied everything.

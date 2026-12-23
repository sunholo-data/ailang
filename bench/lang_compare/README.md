# AILANG on the VM against Python

Nine small programs, each written the same way in AILANG and Python. `compare.py` checks that the
answers match and prints CPU time and peak memory for both.

```bash
bench/lang_compare/compare.py bin/ailang 3
```

Best of three on an M4 Max, start-up included, 2026-12-23 (`dd782ebbd`, Python 3.14.5). "Trial" has
all four changes planned in `design_docs/planned/v1_6_0/`: `m-vm-float-fast-path`,
`m-vm-list-patterns`, `m-vm-compact-values` and `m-vm-map-cost`.

| Program | What it stresses | AILANG | Trial | Python |
|---|---|---|---|---|
| `fib` | Calls | 0.16 s | 0.15 s | 0.16 s |
| `loop` | Integer tail recursion | 0.16 s | 0.13 s | 0.15 s |
| `lists` | `map`, `filter`, `foldl` over 1M items | 0.13 s | 0.09 s | 0.08 s |
| `mandel` | Floats | 1.70 s | 0.82 s | 0.83 s |
| `queens` | `h :: t` recursion | 5.60 s | 2.96 s | 1.58 s |
| `map_insert` | 600,000 inserts | 0.87 s | 0.50 s | 0.13 s |
| `map_bulk` | `M.fromList` of 600,000 pairs | 0.41 s | 0.19 s | 0.11 s |
| `map_count` | Counting into 5,000 keys | 0.32 s | 0.23 s | 0.05 s |
| `map_lookup` | 1M lookups | 0.88 s | 0.73 s | 0.44 s |

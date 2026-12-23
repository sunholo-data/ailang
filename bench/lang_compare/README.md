# AILANG on the VM against Python

Nine small programs, each written the same way in AILANG and Python. `compare.py` checks that the
answers match and prints CPU time and peak memory for both.

```bash
bench/lang_compare/compare.py bin/ailang 3
```

Best of six on an M4 Max, start-up included, 2026-12-23, Python 3.14.5. "Before" is `3fa6f8d23`.
"AILANG" has the four changes in `design_docs/implemented/v1_6_0/`: `m-vm-float-fast-path`,
`m-vm-list-patterns`, `m-vm-compact-values` and `m-vm-map-cost`.

| Program | What it stresses | Before | AILANG | Python |
|---|---|---|---|---|
| `fib` | Calls | 0.16 s | 0.15 s | 0.16 s |
| `loop` | Integer tail recursion | 0.16 s | 0.13 s | 0.15 s |
| `lists` | `map`, `filter`, `foldl` over 1M items | 0.10 s | 0.07 s | 0.08 s |
| `mandel` | Floats | 1.72 s | 0.81 s | 0.85 s |
| `queens` | `h :: t` recursion | 5.64 s | 2.76 s | 1.62 s |
| `map_insert` | 600,000 inserts | 0.82 s | 0.53 s | 0.17 s |
| `map_bulk` | `M.fromList` of 600,000 pairs | 0.46 s | 0.18 s | 0.13 s |
| `map_count` | Counting into 5,000 keys | 0.36 s | 0.24 s | 0.05 s |
| `map_lookup` | 1M lookups | 1.15 s | 0.88 s | 0.68 s |

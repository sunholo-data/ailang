# AILANG on the VM against Python

Seventeen small programs, each written the same way in AILANG and Python. `compare.py` checks that the
answers match and prints CPU time and peak memory for both.

```bash
bench/lang_compare/compare.py bin/ailang 3
```

Best of nine on an M4 Max, start-up included, 2026-12-25, Python 3.14.5, arms alternating, load 7 to 12.
"AILANG" is v1.6.2 with [M-VM-FAST-MAPS](../../design_docs/planned/v1_7_0/m-vm-fast-maps.md).

| Program | What it stresses | v1.6.2 | AILANG | Python |
|---|---|---|---|---|
| `fib` | Calls | 0.14 s, 38 MB | 0.14 s, 38 MB | 0.16 s, 15 MB |
| `loop` | Integer tail recursion | 0.13 s, 37 MB | 0.13 s, 37 MB | 0.15 s, 15 MB |
| `lists` | `map`, `filter`, `foldl` over 1M items | 0.07 s, 85 MB | 0.07 s, 86 MB | 0.08 s, 100 MB |
| `mandel` | Floats | 0.77 s, 39 MB | 0.80 s, 39 MB | 0.83 s, 15 MB |
| `queens` | `h :: t` recursion | 2.73 s, 54 MB | 2.71 s, 55 MB | 1.59 s, 15 MB |
| `map_insert` | 600,000 inserts | 0.54 s, 352 MB | 0.18 s, 240 MB | 0.14 s, 94 MB |
| `map_bulk` | `M.fromList` of 600,000 pairs | 0.17 s, 227 MB | 0.15 s, 176 MB | 0.12 s, 137 MB |
| `map_count` | Counting into 5,000 int keys | 0.23 s, 61 MB | 0.09 s, 57 MB | 0.05 s, 15 MB |
| `map_strcount` | The same with string keys | 0.26 s, 62 MB | 0.12 s, 59 MB | 0.07 s, 16 MB |
| `map_lookup` | 1M lookups | 0.84 s, 219 MB | 0.52 s, 173 MB | 0.47 s, 46 MB |
| `map_tuple` | A `Set[(int, int)]` as a visited set | 0.29 s, 141 MB | 0.09 s, 84 MB | 0.07 s, 29 MB |
| `map_small` | 100,000 maps of 3 to 6 entries | 0.21 s, 56 MB | 0.16 s, 56 MB | 0.05 s, 15 MB |
| `map_iter` | A walk over 5,000 entries after each insert | 0.07 s, 70 MB | 0.07 s, 73 MB | 0.09 s, 16 MB |
| `map_branch` | Search that uses each set twice | 0.11 s, 60 MB | 0.12 s, 61 MB | 0.07 s, 15 MB |
| `map_derived` | Two maps counted up from one base | 0.25 s, 69 MB | 0.18 s, 67 MB | 0.04 s, 15 MB |
| `map_hist` | Keeps 20,000 versions and changes each | 0.05 s, 71 MB | 0.05 s, 82 MB | 1.49 s, 3015 MB |
| `map_hold` | Large strings replaced while the first version is held | 0.15 s, 109 MB | 0.12 s, 164 MB | 0.03 s, 16 MB |

The last four use old versions of a map, which a Python `dict` does not have: the Python programs copy it.
`map_bulk` varies most from run to run: 0.12 to 0.15 s for AILANG here, 0.09 to 0.12 s for Python.
`mandel` uses no map. Its difference comes from where the linker puts the code: over four builds of each
version, with unused code added, the best times were 0.78 to 0.79 s before and 0.79 to 0.80 s after.

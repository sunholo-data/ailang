# M-CORE2-ARRAY-OPS-BLAS: `std/array` Bulk Ops, Int Encoders, BLAS-2/3 & WASM Float Kernels

**Status**: Implementing
**Parent**: [M-ECOSYSTEM-NUMERIC-PACKAGES](m-ecosystem-numeric-packages.md) (Track B, Core-2)
**Target**: v1.7.x (`@experimental` exports in `std/array`)

## Goal

Add the missing pure bulk operations, binary integer encoders, and flat row-major BLAS-2/3 primitives to `std/array`, and compile `std/array` float kernels (including the backlogged `_array_f_sum`) directly in `internal/kernel` so Wave 2 packages (`table_core`, `ndarray`, `linalg`, `stats_desc`, `ml_*`) run without `toList`/`fromList` churn or VM fallback.

## Public API (`std/array`, all `@experimental`, pure)

### 1. Polymorphic Bulk Ops (`Array[a]`)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `slice` | `slice[a](arr: Array[a], start: int, end: int) -> Array[a]` | `_array_slice` | Clamped safe bounds: `s = clamp(start, 0, n)`, `e = clamp(end, 0, n)`. Returns empty array if `e <= s`, otherwise copies `[s:e]`, preserving packed float/int storage. |
| `map` | `map[a, b](f: a -> b, arr: Array[a]) -> Array[b]` | `_array_map` | Iterative left-to-right map. Preserves packed storage for all-float (evaluator + VM) and all-int (VM) results. Callback errors include index. |
| `foldl` | `foldl[a, b](f: (b, a) -> b, acc: b, arr: Array[a]) -> b` | `_array_foldl` | Iterative left fold matching `std/list.foldl` parameter order `(f, acc, arr)`. |
| `filter` | `filter[a](p: a -> bool, arr: Array[a]) -> Array[a]` | `_array_filter` | Iterative left-to-right filter preserving order and packed storage when non-empty. Predicate must return `bool`. |
| `sortBy` | `sortBy[a](cmp: (a, a) -> int, arr: Array[a]) -> Array[a]` | `_array_sortBy` | Deterministic stable sort (`sort.SliceStable`) matching `std/list.sortBy` (`cmp(a, b) < 0` means `a` precedes `b`). Records first comparator error and short-circuits. |

All 4 higher-order builtins have native HOF VM implementations (`OpBuiltinCallHOF`) and effect-polymorphic builtin types matching `std/list` so `--strict-bytecode` executes them directly without evaluator fallback.

### 2. Binary Integer Encoders (`Array[int]`)

Matching the existing `decodeI64LE` / `decodeU32LE` decoders and `encodeF64LE`:

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `encodeI64LE` | `encodeI64LE(arr: Array[int]) -> bytes` | `_array_encode_i64le` | Packs each element as signed two's-complement 8-byte little-endian integer. Exact inverse of `decodeI64LE`. |
| `encodeU32LE` | `encodeU32LE(arr: Array[int]) -> bytes` | `_array_encode_u32le` | Packs each element as unsigned 4-byte little-endian integer. Fails loudly with index and value if outside `[0, 4294967295]`. Exact inverse of `decodeU32LE`. |

### 3. Flat Row-Major BLAS-2/3 (`Array[float]`)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `matvec` | `matvec(a: Array[float], rows: int, cols: int, x: Array[float]) -> Array[float]` | `_array_f_matvec` | Computes `y[i] = sum_{j=0..cols-1} float64(a[i*cols+j] * x[j])` in strict ascending `j` order. Errors on negative dims, overflow, `len(a) != rows*cols`, or `len(x) != cols`. |
| `matmul` | `matmul(a: Array[float], m: int, k: int, b: Array[float], n: int) -> Array[float]` | `_array_f_matmul` | Computes `c[i*n+j] = sum_{p=0..k-1} float64(a[i*k+p] * b[p*n+j])` in strict ascending `p` order. Errors on negative dims, overflow, `len(a) != m*k`, or `len(b) != k*n`. `k == 0` yields `m*n` zeros; `m == 0` or `n == 0` yields empty array. |

## Determinism & Anti-FMA

- All new float products use explicit `float64(x * y)` barriers before addition so arm64 and amd64/v3 produce zero FMA instructions (`scripts/check_no_fma.sh`) and agree bit-for-bit (#1465).
- Accumulation runs strictly in ascending index order (`j = 0..cols-1`, `p = 0..k-1`).
- WebAssembly 1.0 `f64.mul` / `f64.add` are separately rounded, matching anti-FMA Go bit-for-bit.

## WASM Numeric Kernel Wiring (`internal/kernel`)

All 10 `std/array` float kernels are implemented directly as inline WASM loops in `internal/kernel/array_float.go` (zero new host imports — `TestImports` stays minimal and closed):

- Reductions: `std/array.sum` (`__array_f_sum`), `std/array.dot` (`__array_f_dot`), `std/array.argmax` (`__array_f_argmax`)
- Elementwise / BLAS-1: `std/array.scale` (`__array_f_scale`), `std/array.add` (`__array_f_add`), `std/array.sub` (`__array_f_sub`), `std/array.mul` (`__array_f_mul`), `std/array.axpy` (`__array_f_axpy`)
- BLAS-2/3: `std/array.matvec` (`__array_f_matvec`), `std/array.matmul` (`__array_f_matmul`)

Dimension/length mismatches and empty `argmax` trap with `trapFault` so the VM reports the canonical error message. All loops emit `c.poll()` so cancellation and GC remain responsive. `sum` and `scale` are added to `totalFunc`.

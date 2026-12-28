# M-ECOSYSTEM-NUMERIC-PACKAGES: Modular Top-100 Python/R Package Ecosystem & Core Enablers

**Status**: Planned
**Target**: v1.7.0 (umbrella roadmap + Core-1 / Wave 0–1) through v1.8.x (Core-2..6 / Wave 2–3)
**Priority**: P1 (High)
**Estimated**: Umbrella program — Core-1 (`std/math` deterministic specials) ~2 agent-days; Wave 0 (5 existing package upgrades) ~2–3 agent-days; Wave 1 (20 pure leaf packages, parallelized via swarm) ~4–6 agent-days; Wave 2–3 phased behind Core-2..6
**Dependencies**: [M-VM-FULL-COVERAGE](../../implemented/v1_6_2/m-vm-full-coverage.md) (landed on `dev`), [M-VM-FAST-MAPS](m-vm-fast-maps.md) (built on `dev`), [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md) (Phases 0–2 on `dev`), [M-KERNEL-LIST-MEMORY](m-kernel-list-memory.md) (Phases 0–3 merged `1aed40be16`)
**Planner-Lane**: opus-required for core enablers; parallel swarm for modular `sunholo-data/ailang-packages` waves

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | New `std/math` transcendentals go through `internal/mathx` (anti-FMA pure-Go FDLIBM, pinned bit-exact in `golden_test.go`); new `sunholo/prng` passes explicit PRNG state with zero ambient RNG |
| A2: Replayability | +1 | Pure cores accept explicit seeds and timestamps; Python/R reference fixtures are frozen offline JSON oracles |
| A3: Effect Legibility | +1 | Every ported library is split into a pure `! {}` core package and a minimal-ceiling effectful adapter (`FS`, `Net`, `Clock`, `Process`) |
| A4: Explicit Authority | 0 | No ambient capabilities; external tool adapters stay behind `std/process` allowlists and `Net` domain policies |
| A5: Bounded Verification | +1 | Pure domain invariants (shapes, probability bounds, tolerances, conservation) carry non-vacuous Z3 `requires`/`ensures` contracts checked by `ailang pkg quality --strict` |
| A6: Safe Concurrency | 0 | Immutable values only; packages run safely on the single-engine VM and parallel package swarms |
| A7: Machines First | +1 | Small 150–600 LOC single-responsibility packages with `AGENT.md` guides and `--signatures` fit inside bounded worker context (`3k–8k` tokens) and avoid monolithic API sprawl |
| A8: Minimal Syntax | 0 | Zero new syntax required; existing `{ defaultOpts() \| field: val }` record update already covers kwargs-heavy Python/R options records |
| A9: Cost Visibility | +1 | Pure numeric packages benchmark VM vs `AILANG_COMPILE=on` vs Python/R and expose `ailang disasm` kernel eligibility directly |
| A10: Composability | +1 | Strict 4-layer acyclic DAG (`std/` → Leaf Pure → Domain Pure → Effect Adapter) with root `[overrides]` preventing diamond republish churn |
| A11: Structured Failure | +1 | All parsers, decoders, and numerical solvers return typed `Option`/`Result` ADTs rather than panicking or returning sentinel NaNs silently |
| A12: System Boundary | 0 | Host boundaries remain explicit (`std/fs`, `std/net`, `std/process`, `std/stream`) |

**Net Score: +8** → **Decision: Proceed (subject to Design Freeze human approvals)**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced (`internal/mathx` bit-exact rule enforced; pure PRNG explicit-state)
- [x] A3 (Effects): No hidden side effects (strict pure-core / effect-adapter split; `Debug` ghost logging only for optional diagnostics)
- [x] A4 (Authority): No ambient access granted
- [x] A7 (Machines First): Optimized for small composable modules, machine-checkable contracts, and parallel agent swarms

---

## Problem Statement

AILANG v1.6.4–v1.7.0 closes the historical performance objection to writing numeric, statistical, and data-processing libraries in AILANG:
- **Bytecode VM completeness:** `M-VM-FULL-COVERAGE` emptied `vm_gaps.txt` (0 missing built-ins).
- **Fast persistent maps/sets:** `M-VM-FAST-MAPS` brought `std/map` and `std/set` from `3.5×–4.7×` slower than Python down to `1.10×–1.82×` of Python `dict`.
- **WASM numeric kernels:** `M-WASM-NUMERIC-KERNELS` + `M-KERNEL-LIST-MEMORY` compile pure numeric functions over numbers, records, arrays, and nested lists to native code via wazero — running `4.1×–15.1×` faster than the VM and `3.6×–9.1×` faster than plain Python (`nbody` 6.1×, `blur` 9.1×, `align` 3.6×; `linsolve` 11.1× vs VM, `tone_finder` FFT 6.3× vs VM, `customer_segments` k-means 6.8× vs VM, `option_price` 13.8× vs VM).

Yet the package ecosystem (`72` published packages in the registry) is heavily weighted toward cloud/GCP connectors, billing, agent harnesses, and specialized physics/domain apps (`relativity`, `celestial`, `observe`, `worlds`, `audio`). Everyday foundations that Python and R developers reach for immediately are missing or fragmented:
- **Zero general packages** for CSV, TOML, `.env`, SemVer, POSIX paths, priority queues, deques, diffs, fuzzy text matching, retry/backoff, SQL query building, descriptive/inferential statistics, probability distributions, linear algebra on `Array[float]`, optimization, ODEs, FFT, columnar tables, or declarative SVG/Vega-Lite plotting.
- **Several foundational `sunholo/*` packages are thin or stale** (`testing_utils@0.1.2` broke on strict `++` list-only semantics per `maintenance-bench/DATA_SCIENCE_GAPS.md`; `config@0.1.2` only loads strings; `http_helpers@0.1.5` covers only minimal Bearer GET/POST).
- **Reusable numerical primitives are trapped inside domain packages** (Bessel $J_0/J_1$ and `gaussTail` inside `observe`; RK4 and Carlson $R_F$ inside `relativity`; inverse-CDF and Poisson samplers inside `celestial`; biquad/SVF filters inside `audio`).
- **Missing real-world numeric workloads for `M-WASM-NUMERIC-KERNELS` Phase 4:** As [M-NUMERIC-WORKLOADS](m-numeric-workloads.md) noted, *"nobody writes a simulation in a language that is too slow for one, so our own corpus holds few of them."* Without real numeric/data packages exercising the VM and kernel compiler, core roadmap prioritization relies on synthetic benchmarks instead of real package friction.

**Impact:** Users and AI agents adopting AILANG v1 for data science, engineering, web tooling, or scientific work must reinvent basic primitives from scratch — wasting tokens, repeating bugs, and leaving the new VM/kernel speedups underutilized.

---

## Goals

**Primary Goal:** Establish a reuse-first, modular porting system (and the minimal AILANG core enablers it needs) to cover the core capabilities of the top ~100 Python and R libraries through small, composable `sunholo/*` packages that exercise and validate AILANG's v1.7+ numeric VM/kernel stack.

**Success Metrics:**
1. **Reuse-first upgrades (Wave 0):** 5 existing foundational `sunholo/*` packages (`testing_utils`, `config`, `http_helpers`, `duckdb`, `terminal_ui`) upgraded and passing `ailang pkg quality --strict .` + `ailang check --strict-bytecode` before new dependents are built.
2. **Modular leaf foundation (Wave 1):** 20 pure, zero-dependency leaf packages (`150–600 LOC` each) published in `sunholo-data/ailang-packages`, each with `AGENT.md`, meaningful Z3 contracts where applicable, native tests, and frozen Python/R reference oracle tests for numerical/parser modules.
3. **Deterministic math enabler (Core-1):** `std/math` gains bit-exact `isInf`, `isFinite`, `copysign`, `lgamma`, `erf`, `erfc`, `log2`, `cbrt`, `hypot` (via `internal/mathx` where transcendental) with `golden_test.go` cross-arch pins and kernel-compiler eligibility, unblocking Wave 2 statistical distributions and hypothesis tests.
4. **Numeric kernel feedback loop:** Every Wave 1–2 numeric package records a `VM` vs `AILANG_COMPILE=on` vs Python/R timing row and `ailang disasm` eligibility audit, feeding real-world evidence into `M-WASM-NUMERIC-KERNELS` Phase 4 and `design_docs/planned/ailang-core-backlog.md`.

---

## High-Impact Decisions

| # | Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|----------|-----------------|-----------|----------|-------------|
| D1 | **Decompose monolithic Python/R libraries into small single-responsibility packages (1–4 modules, 150–600 LOC) in a strict 4-layer DAG** | Shapes naming, import paths, and dependency topology of 40–60 published packages in `sunholo-data/ailang-packages` | human (approved 2026-12-28) | design | high |
| D2 | **Pure core (`! {}`) / thin effect adapter split + explicit PRNG/timestamp state** | Prevents `FS`/`Net`/`Clock`/`Rand` effect cascades and guarantees Z3 verifiability + deterministic replay across the entire ecosystem | human (approved 2026-12-28) | design | high |
| D3 | **Prioritize Core-1 (`std/math` special functions via `internal/mathx`) and Core-2 (`std/array` bulk ops + BLAS-2/3) ahead of Core-3..6** | Determines whether Wave 2 statistics/linalg packages can use native deterministic builtins vs hand-rolled approximations | human (approved 2026-12-28) | design | med |
| D4 | **Keep existing scientific domain packages (`relativity`, `celestial`, `observe`, `audio`) untouched initially while building clean standalone leaf packages (`special_math`, `prng`, `ode`, `dsp`)** | Avoids destabilizing already-verified scientific packages while establishing clean downward dependencies for new work | human (approved 2026-12-28) | design | low |
| D5 | **Database strategy (`G-DB`): pure-AILANG persistent worker protocol over `std/stream` + `std/process` first; revisit native SQL only if proven needed** | Decides whether SQLite/Postgres/DuckDB sessions stay zero-core-effect packages or become a new runtime capability | human (approved 2026-12-28) | design (before Wave 3) | high |
| D6 | **Standardize options-record idiom on existing `{ defaultOpts() \| field: val }` update syntax + explicit dictionary records for generic algorithms (no wait on typeclasses)** | Unblocks Wave 0–2 APIs immediately with zero language changes; remains forward-compatible with `m-record-defaultable-fields.md` | agent (verified live) | design | low |
| D7 | **Every numerical/statistical/parser package ships frozen offline Python/R oracle fixtures** | Prevents silent numerical/edge-case drift and provides deterministic CI verification without requiring Python/R at test time | agent | compile | low |

### Design Freeze

All design-freeze items resolved (Mark, 2026-12-28):

- [x] **D1**: 4-layer small-package DAG (`150–600 LOC` leaves); start with Wave 0 upgrades + all 20 Wave 1 pure leaves in 3 parallel batches
- [x] **D2**: Strict pure-core (`! {}`) / thin effect-adapter packages with explicit PRNG state and timestamps
- [x] **D3**: **Core-1** (`std/math` deterministic specials via `internal/mathx`) first, then **Core-2** (`std/array` bulk ops + BLAS-2/3) for Wave 2
- [x] **D4**: Leave `relativity`, `celestial`, `observe`, and `audio` untouched for now; build clean standalone leaf packages and refactor opportunistically later
- [x] **D5**: Pure-AILANG persistent worker protocol over `std/stream` + `std/process` first (zero new core effects); revisit native SQL only if proven needed

---

## Verification Log (Live-Checked on `v1.6.4-58-ge7eea2f122`)

Every positive and negative-existence claim below was verified against the current repository and binary on `2026-12-28`:

| # | Claim | Check | Measured Result |
|---|-------|-------|-----------------|
| V1 | Record update syntax `{ defaults() \| a: 2, c: true }` is supported on strict VM | `ailang check --strict-bytecode` + `ailang run --strict-bytecode` on temp `.ail` | **PASS** — prints `{a: 2, b: "hello", c: true}`. (Stale V2 claim in `v1_1_0/m-record-defaultable-fields.md` updated on 2026-12-28) |
| V2 | Omitting fields in a bare closed record literal (`{ a: 1 }` for `{ a: int, b: string }`) is rejected | `ailang check` on `rec_omit.ail` | **CONFIRMED** — `record field mismatch: expected 1 fields, got 2` |
| V3 | Root `[overrides]` is ALREADY implemented in `internal/pkg` | `grep -rn "overrides" internal/pkg/` | **CONFIRMED** — `internal/pkg/overrides.go` (`OVR001`), `internal/pkg/resolver.go:36` suggests `[overrides]` (moved to `implemented/v1_3_0/m-pkg-semver-overrides.md`) |
| V4 | `std/net` ALREADY supports `GET, POST, PUT, PATCH, DELETE, HEAD` | `grep -rn "PUT\|PATCH\|DELETE" internal/effects/net.go` | **CONFIRMED** — `internal/effects/net.go:532` allowlists all 6 methods (stale comment in `std/net.ail` fixed on 2026-12-28) |
| V5 | `std/math` does NOT export `lgamma`, `erf`, `erfc`, `isInf`, `isFinite`, `log2`, `cbrt`, `hypot`, `copysign` | `ailang check` importing `lgamma, erf, isInf, log2` + `grep '^export' std/math.ail` | **CONFIRMED** — `IMP010: symbol 'lgamma' not exported by 'std/math'` |
| V6 | `internal/mathx/` enforces bit-exact cross-arch determinism for transcendentals via explicit `float64(...)` anti-FMA casts | Read `internal/mathx/doc.go` + `internal/builtins/math_determinism_test.go` | **CONFIRMED** — transcendentals live in `internal/mathx` with pinned `golden_test.go` digests; exact IEEE-754 ops (`Sqrt`, `Floor`, classification) stay on host `math` |
| V7 | `std/array` has unboxed `Array[float]` BLAS-1 (`dot`, `axpy`, `scale`, `add`, `sub`, `mul`, `sum`, `argmax`) and `decodeI64LE`/`decodeU32LE`/strided decoders, but NO `slice`, `map`, `foldl`, `sort`, `matmul`, or int encoders | `ailang check` importing `slice, map, foldl, sort` + read `std/array.ail` (206 lines) | **CONFIRMED** — `IMP010: symbol 'slice' not exported by 'std/array'` |
| V8 | `std/bytes` has NO `fromHex`, endian int/float readers, or binary encoders | `ailang check` importing `fromHex, readI64LE, writeI64LE` + read `std/bytes.ail` exports | **CONFIRMED** — `IMP010: symbol 'fromHex' not exported by 'std/bytes'` |
| V9 | `std/gzip` and `std/deflate` cross the boundary as base64 `string`, not `bytes` | Read `std/gzip.ail` (32 lines) + `std/deflate.ail` exports | **CONFIRMED** — `decompress(input: string) -> Result[string, string]` |
| V10 | `std/fs` has NO `stat`, `tempDir`, `glob`, or streaming chunk/line fold | `ailang check` importing `stat, tempDir, glob` + `grep '^export' std/fs.ail` | **CONFIRMED** — `IMP010: symbol 'stat' not exported by 'std/fs'` |
| V11 | `std/datetime` is UTC-ms only with NO `parseFormat`/`formatWith`/`inTimezone` | `ailang check` importing `parseFormat, formatWith, inTimezone` + `grep '^export' std/datetime.ail` | **CONFIRMED** — `IMP010: symbol 'parseFormat' not exported by 'std/datetime'` |
| V12 | `std/crypto` has only SHA-256, HMAC-SHA256, constant-time eq, RSA PKCS1v15 verify (no SHA-512, AES-GCM, Ed25519, KDF, RSA sign) | `ailang check` importing `sha512Hex, aesGcmEncrypt, ed25519Sign` + `grep '^export' std/crypto.ail` | **CONFIRMED** — `IMP010: symbol 'sha512Hex' not exported by 'std/crypto'` |
| V13 | User `class`/`instance` typeclasses are unsupported | `ailang check` on `class MyShow a { ... }` + `docs/LIMITATIONS.md` | **CONFIRMED** — `PAR_UNEXPECTED_TOKEN` |
| V14 | Current registry has 72 published packages; `sunholo-data/ailang-packages` has 65 package dirs; `std/` has 54 modules (17 stable, 34 experimental, 3 internal) | `ailang search`, `ls ../ailang-packages/packages`, read `std/STABILITY.toml` | **CONFIRMED** |
| V15 | `M-VM-FULL-COVERAGE` emptied `vm_gaps.txt`; `M-KERNEL-LIST-MEMORY` merged (`1aed40be16`); `M-VM-FAST-MAPS` built | Read `implemented/v1_6_2/m-vm-full-coverage.md`, `m-vm-fast-maps.md`, `m-kernel-list-memory.md`, `git log -n 12` | **CONFIRMED** |

---

## Solution Design

### Overview

The program operates as **two coupled tracks** linked by a data-driven feedback loop:

1. **Track A — Modular Package Ecosystem (`sunholo-data/ailang-packages`)**: Apply a 4-stage reuse-first funnel to the top ~100 Python and R libraries, upgrading 5 existing packages (Wave 0) and building small, single-responsibility packages across a strict 4-layer DAG (Waves 1–3) via parallel package swarms.
2. **Track B — Core Language & Stdlib Enablers (`sunholo-data/ailang`)**: Ship targeted, low-surface stdlib and kernel enablers (starting with Core-1 `std/math` deterministic specials and Core-2 `std/array` bulk ops + BLAS-2/3) only where pure AILANG cannot achieve bit-exactness, safety, or competitive performance.

```
   ┌────────────────────────────────────────────────────────────────────┐
   │  Top ~100 Python/R Library Audit (4-Stage Reuse-First Funnel)      │
   │  1. Covered by std/?  →  2. Upgrade sunholo/*?                     │
   │  3. Blocked by core gap?  →  4. Decompose into Pure + Adapter pkgs │
   └──────────────┬────────────────────────────────────┬────────────────┘
                  │                                    │
                  ▼                                    ▼
   ┌─────────────────────────────┐      ┌──────────────────────────────┐
   │ Track A: ailang-packages    │      │ Track B: ailang core roadmap │
   │ Wave 0: Upgrade 5 existing  │─────▶│ Core-1: std/math (mathx)     │
   │ Wave 1: 20 pure leaves      │friction│ Core-2: std/array ops+BLAS  │
   │ Wave 2: Numeric/Data/Viz    │& perf│ Core-3: std/bytes + raw zip  │
   │ Wave 3: Crypto/TZ/DB/Stream │data  │ Core-4..6: fs, tz, crypto,db │
   └──────────────┬──────────────┘      └──────────────┬───────────────┘
                  │                                    │
                  └──────► Independent real-world ◄────┘
                           workloads for M-WASM-NUMERIC-KERNELS Ph 4
```

### Architecture

#### 1. Four-Layer Acyclic Package DAG (`sunholo-data/ailang-packages`)

| Layer | Allowed Dependencies | Effect Ceiling | Sizing Rule | Examples |
|---|---|---|---|---|
| **Layer 0: `std/`** | None (built into `ailang`) | Built-in | Native Go / VM / `mathx` | `std/array`, `std/math`, `std/numeric`, `std/map`, `std/json`, `std/xml`, `std/stream` |
| **Layer 1: Pure Leaves** | Layer 0 only (**0 package deps**) | `Pure` (`! {}`) | 1–3 modules, 150–500 LOC | `prng`, `csv`, `toml`, `dotenv`, `path`, `semver`, `uri`, `retry`, `pqueue`, `deque`, `iter_ext`, `text_metrics`, `diff`, `format_num`, `color`, `scales`, `decode`, `stats_desc`, `graph_core`, `sql_builder` |
| **Layer 2: Pure Domain Cores** | Layer 0–1 (or lower Layer 2) | `Pure` (`! {}`) | 2–5 modules, 300–900 LOC | `special_math`, `distributions`, `hypothesis`, `ndarray`, `linalg`, `optimize`, `ode`, `fft`, `dsp`, `glm`, `survival`, `timeseries`, `ml_metrics`, `ml_split`, `ml_preprocess`, `ml_cluster`, `table_core`, `table_verbs`, `table_reshape`, `table_clean`, `table_fmt`, `plot_spec`, `svg_plot`, `graph_algo`, `css_select`, `markdown`, `template`, `cron`, `duration` |
| **Layer 3: Thin Effect Adapters** | Layer 0–2 | Minimal (`FS`, `Net`, `Clock`, `Env`, `IO`) | 1–3 modules, 100–400 LOC | `http_helpers` (v0.2), `config` (v0.2), `testing_utils` (v0.2), `csv_io`, `cli_kit`, `bench` |
| **Layer 4: Service & External Backends** | Layer 0–3 | `Net`, `Process`, `FS`, `Stream` | Thin bridge | `duckdb` (v0.3), `bigquery`, `s3_sigv4`, `sqlite_worker`, `ailang_parse` |

#### 2. Reuse-First Upgrade Targets (Wave 0)

| Existing Package | Current Version | Upgrade Scope (Before New Dependents) | Replaces (Python / R) |
|---|---|---|---|
| `sunholo/testing_utils` | `0.1.2` | Fix v1.6 string syntax (replace legacy `++`), add `assertApprox(exp, act, relTol, absTol)`, `assertListEq`, `assertDiff`, golden fixture compare | `pytest` assertions, `testthat` |
| `sunholo/config` | `0.1.2` | Add typed parsers (`requireInt`, `requireFloat`, `requireBool`, `requireEnum`, `requireCsvList`), multi-error collection, optional `.env` ingestion | `pydantic-settings`, `python-dotenv`, R `config` |
| `sunholo/http_helpers` | `0.1.5` | Fluent request options record (`{ defaultRequest() \| ... }`), query params, `PUT`/`PATCH`/`DELETE`/`HEAD`, `httpRequestWith` timeouts, typed `HttpError`, pagination helper | `requests`, `httpx`, `httr2` |
| `sunholo/duckdb` | `0.2.1` | Safe SQL literal/identifier escaping (via `sql_builder` or local leaf), CSV/Parquet export/import helpers, typed row decoding | `duckdb` (Py/R), partial `DBI` |
| `sunholo/terminal_ui` | `0.4.1` | Expose reusable pure table/box/progress formatters cleanly for CLI packages | `rich`, R `cli`, `progress` |

#### 3. Top-100 Python & R Decomposition Summary

Big libraries are explicitly split rather than ported monolithically:
- **`pandas` / `polars` / `dplyr` / `tidyr` / `janitor`** → `table_core` (columnar `Column` ADT over `Array[int]`/`Array[float]`/`Array[string]`/`Array[bool]`) + `table_verbs` (`select`, `filter`, `mutate`, `arrange`, `groupBy`, `summarize`, `join`) + `table_reshape` (`pivotLonger`/`pivotWider`) + `table_clean` (`cleanNames`/`dedupRows`) + `sunholo/duckdb` for >100k-row Parquet analytics.
- **`scipy` / `numpy` / R `stats` / `Matrix`** → `ndarray` + `linalg` + `special_math` + `prng` + `stats_desc` + `distributions` + `hypothesis` + `optimize` + `integrate` + `ode` + `interpolate` + `fft` + `dsp` + `spatial`.
- **`scikit-learn` / `tidymodels` (`yardstick`, `rsample`, `recipes`) / `statsmodels` / `broom` / `survival`** → `ml_metrics` + `ml_split` + `ml_preprocess` + `ml_cluster` + `ml_trees` + `glm` + `survival` + `timeseries` + `forecast`.
- **`ggplot2` / `altair` / `matplotlib` / `scales` / `viridis`** → `color` + `scales` + `plot_spec` (typed Grammar-of-Graphics / Vega-Lite JSON) + `svg_plot` (pure standalone deterministic SVG renderer with zero C/GUI deps!).
- **`networkx` / `igraph` / `graphviz`** → `graph_core` (with DOT/Mermaid export) + `graph_algo` (BFS/DFS, Dijkstra/A*, TopoSort, Tarjan SCC, MST, PageRank — powered by `pqueue` + v1.7 fast `Map`).
- **`requests` / `httpx` / `tenacity` / `httr2`** → `retry` (pure backoff + jitter + circuit breaker) + `uri` (URL/query builder) + upgraded `http_helpers`.
- **`pydantic` / `checkmate` / `csv` / `tomllib` / `bs4` / `rvest` / `markdown` / `jinja2`** → `decode` + `csv` + `toml` + `dotenv` + `css_select` (over `std/xml`/`std/html`) + `markdown` + `template`.

#### 4. Core Enabler Roadmap (`sunholo-data/ailang`)

Each core enabler will be executed via its own focused child design doc (or direct sprint where trivial and zero-syntax):

| Track | Scope | Target | Est. | Why Core (Not Userland Package) |
|---|---|---|---|---|
| **Core-1: `std/math` deterministic specials** | Add `isInf`, `isFinite`, `copysign` (host IEEE-754) + `lgamma`, `erf`, `erfc`, `log2`, `cbrt`, `hypot` (deterministic FDLIBM in `internal/mathx`, pinned in `golden_test.go`) + register in `internal/kernel` host math table | `v1.7.0` | 2d | Bit-exact cross-arch determinism (Axiom A1, `#1465`) + kernel-compiler callability; unlocks `distributions`, `hypothesis`, `glm`, `survival` |
| **Core-2: `std/array` bulk ops & BLAS-2/3** | Add `slice`, `map`, `foldl`, `filter`, `sortBy` on `Array[a]`, `encodeI64LE`/`encodeU32LE`, and flat row-major `Array[float]` `matvec`/`matmul` kernels | `v1.7.x` | 3–4d | Eliminates `toList`/`fromList` allocation overhead in `table_core`, `ndarray`, `linalg` |
| **Core-3: `std/bytes` writers & `bytes`-native compression** | Finish remaining 20 readers from `m-binary-integer-readers.md` (`std/bytes` scalar readers, BE variants, and `i32`/`u16` decoders — LE `i64`/`u32` packed & strided already shipped in `v1.2.0`), add `fromHex` + endian writers, and add `bytes`-returning/accepting variants in `std/gzip`, `std/deflate`, `std/zip` | `v1.8.0` | 3d | Avoids 33% base64 bloat for `msgpack`, `raster` (PNG), Arrow IPC |
| **Core-4: `std/fs` metadata & streaming folds** | Add `stat`, `tempDir`/`createTemp`, `copyFile`, `glob`, and bounded `foldLinesStep`/`foldChunksStep` (matching `std/xml.parseFoldStep`) | `v1.8.0` | 3d | Required for `pathlib`/R `fs` parity and >100 MB CSV/NDJSON streaming |
| **Core-5: `std/datetime` IANA tz/formats + `std/json` strict ints** | Add `strftime`/`strptime` + IANA tzdb in `std/datetime`; add strict integer / duplicate-key rejection mode in `std/json` (measured in `DATA_SCIENCE_GAPS.md`) | `v1.8.0` | 4–5d | Unblocks `lubridate`/`dateutil` and lossless strict schema decoding |
| **Core-6: `std/crypto` AEAD/sign/KDF/CSPRNG + DB story (`D5`)** | Add AES-GCM, ChaCha20-Poly1305, Ed25519, SHA-512, HKDF/Argon2, CSPRNG `randomBytes`; separately decide persistent worker vs native SQL effect | `v1.8.x` | 5–6d | Constant-time crypto must never be hand-rolled in userland AILANG |

**Already-planned core work leveraged (not duplicated here):**
- [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md) Phase 4 (turn compiled numeric kernels on by default) + [M-KERNEL-LIST-MEMORY](m-kernel-list-memory.md) Phase 4 (independent real-world packages from Waves 1–2 serve as Phase 4 validation!).
- [m-record-defaultable-fields.md](../v1_1_0/m-record-defaultable-fields.md) (additive ABI convenience on top of working `{ defaultOpts() | ... }` update syntax).
- Path-dep compile cache invalidation in [ailang-core-backlog.md](../ailang-core-backlog.md) (speeds up monorepo multi-package iteration in `ailang-packages`).

### Implementation Plan

**Phase 0 — Catalog & Wave 0 Upgrades (~2–3 agent-days, `ailang-packages`)**
- [ ] Add `ECOSYSTEM_CATALOG.toml` in `sunholo-data/ailang-packages` tracking layer, status, replaced Python/R libs, deps, oracle lang, and gap blockers.
- [ ] Upgrade `sunholo/testing_utils` → `0.2.0` (`assertApprox`, `assertListEq`, `assertDiff`, v1.6 string fix).
- [ ] Upgrade `sunholo/config` → `0.2.0`, `sunholo/http_helpers` → `0.2.0`, `sunholo/duckdb` → `0.3.0`, `sunholo/terminal_ui` → `0.5.0`.
- [ ] Verify all 5 with `ailang check --strict-bytecode` and `ailang pkg quality --strict .`.

**Phase 1 — Core-1 Deterministic Math Enabler (~2 agent-days, `ailang`)**
- [ ] Add `isInf`, `isFinite`, `copysign` (host IEEE-754) and `lgamma`, `erf`, `erfc`, `log2`, `cbrt`, `hypot` (anti-FMA FDLIBM in `internal/mathx`) + pinned `golden_test.go` digests.
- [ ] Register builtins + `std/math.ail` exports + `internal/kernel` math import table entries.
- [ ] Verify `make test-core`, `make vm-parity`, `make vm-parity-compiled`, and `TestStabilityDocMatchesManifest`.

**Phase 2 — Wave 1 Pure Leaf Swarm (~4–6 agent-days wall-clock in parallel, `ailang-packages`)**
- [ ] Fan out 20 zero-dependency Layer 1 pure leaf packages in parallel batches (4–6 packages per batch):
  - Batch 1A (Numeric/Data leaves): `prng`, `csv`, `stats_desc`, `color`, `scales`, `format_num`
  - Batch 1B (Data structures & Text leaves): `pqueue`, `deque`, `iter_ext`, `graph_core`, `text_metrics`, `diff`
  - Batch 1C (Config/Web/SQL leaves): `toml`, `dotenv`, `path`, `semver`, `uri`, `retry`, `decode`, `sql_builder`
- [ ] Each package passes: `ailang check --strict-bytecode`, `ailang test --package .`, inline tests, frozen Python/R oracle parity (where applicable), `ailang pkg quality --strict .`, and `ailang disasm` kernel benchmark note (for numeric leaves).

**Phase 3 — Core-2 (`std/array` bulk ops + BLAS-2/3) & Wave 2 Domain Cores (~2–3 weeks, phased)**
- [ ] Ship Core-2 child design doc + implementation in `ailang`.
- [ ] Swarm Wave 2 Layer 2 packages in topological batches:
  - Stats/Math: `special_math`, `distributions`, `hypothesis`, `ndarray`, `linalg`, `optimize`, `ode`, `fft`, `dsp`, `glm`, `survival`, `timeseries`
  - Tabular & Viz: `table_core`, `table_verbs`, `table_reshape`, `table_clean`, `table_fmt`, `plot_spec`, `svg_plot`
  - ML & Graph/Parse: `ml_metrics`, `ml_split`, `ml_preprocess`, `ml_cluster`, `graph_algo`, `css_select`, `markdown`, `template`, `cron`, `duration`
- [ ] Feed measured `VM` vs `AILANG_COMPILE=on` vs Python/R numbers and any kernel refusals back into `M-WASM-NUMERIC-KERNELS` Phase 4 and `ailang-core-backlog.md`.

**Phase 4 — Core-3..6 & Wave 3 (v1.8.x)**
- [ ] Schedule Core-3..6 child docs based on measured Wave 1–2 demand; build Wave 3 packages (`msgpack`, `raster`, `csv_stream`, `timezone`, DB workers/drivers, `s3_sigv4`, `bigquery`).

### Files to Modify/Create

**In `sunholo-data/ailang` (Core-1 only; Core-2..6 get their own child design docs):**
- `internal/mathx/special.go` (~250 LOC) — anti-FMA pure-Go FDLIBM `Lgamma`, `Erf`, `Erfc`, `Log2`, `Cbrt`, `Hypot`
- `internal/mathx/golden_test.go` (+60 LOC) — bit-exact cross-arch sweep digests
- `internal/builtins/math_trig.go` or `math_special.go` (~160 LOC) — builtin registrations
- `internal/kernel/host.go` / `library.go` (~40 LOC) — wire new pure math functions into WASM kernel host imports
- `std/math.ail` (+50 LOC) — `@experimental` pure exports with inline tests
- `.stdlib-golden/math.json` + `docs/docs/reference/stability.md` — regenerated golden interface & stability manifest

**In `sunholo-data/ailang-packages` (Wave 0–1):**
- `ECOSYSTEM_CATALOG.toml` (~200 LOC) — machine-readable registry of target packages, layers, oracle parity, and gap links
- `packages/{testing-utils,config,http-helpers,duckdb,terminal-ui}/` — Wave 0 upgrades
- `packages/{prng,csv,toml,dotenv,path,semver,uri,retry,pqueue,deque,iter-ext,text-metrics,diff,format-num,color,scales,decode,stats-desc,graph-core,sql-builder}/` — Wave 1 pure leaf packages (each with `ailang.toml`, `AGENT.md`, `CHANGELOG.md`, `*.ail`, `*_test.ail`, `_smoke.ail`, and frozen oracle fixtures where applicable)

---

## Conflict Surface

- **Umbrella doc (Track A):** touches zero compiler, parser, typechecker, or VM files; packages live in `sunholo-data/ailang-packages`.
- **Core-1 (`std/math`):** additive-only pure builtins (`@experimental` in `std/math.ail`, new symbols in `internal/mathx` and `internal/kernel` host math table). Zero grammar, type-system, or effect-row changes.
  - **Must still work:** `internal/mathx/golden_test.go`, `internal/builtins/math_determinism_test.go`, `internal/iface` `TestStabilityDocMatchesManifest`, `make vm-parity`, `make vm-parity-compiled`, `benchmarks/numeric/*`.
- **Core-2..6:** each will carry its own child design doc and full Conflict Surface before sprint planning.

---

## Examples

### Example 1: Kwargs-Heavy Python/R API Without New Syntax (`sunholo/csv`)

```ailang
module example/load_sales

import pkg/sunholo/csv/parser (CsvOptions, defaultOptions, parseWith)

-- Uses existing record-update syntax (verified V1 on v1.6.4 --strict-bytecode)
export pure func parseEuropeanCsv(text: string) -> Result[[[string]], string] {
  let opts = { defaultOptions() | delimiter: ";", trimFields: true };
  parseWith(opts, text)
}
```

### Example 2: Pure Deterministic Statistical Pipeline (`sunholo/prng` + `sunholo/stats_desc` + `sunholo/distributions`)

```ailang
module example/ab_check

import pkg/sunholo/stats_desc/summary (mean, sampleStdDev)
import pkg/sunholo/hypothesis/ttest (welchTTest, TTestResult)
import pkg/sunholo/plot_spec/spec (histogram, toVegaLiteJson)
import pkg/sunholo/svg_plot/render (renderSvg)

-- 100% pure (! {}), deterministic, strict-bytecode & WASM-kernel eligible
export pure func analyze(control: Array[float], treatment: Array[float]) -> Option[(TTestResult, string)] =
  match welchTTest(control, treatment) {
    None => None,
    Some(res) => Some((res, renderSvg(histogram("Treatment", treatment, 20))))
  }
```

---

## Success Criteria

- [ ] **TST-ECO-01 (Core-1 determinism):** `go test ./internal/mathx ./internal/builtins ./internal/kernel` passes with bit-exact `golden_test.go` digests on all new `std/math` functions, and `make vm-parity` + `make vm-parity-compiled` pass with zero regressions.
- [ ] **TST-ECO-02 (Wave 0 upgrades):** All 5 upgraded existing packages pass `ailang check --strict-bytecode`, `ailang test --package .`, and `ailang pkg quality --strict .` with exit 0.
- [ ] **TST-ECO-03 (Wave 1 leaf quality):** All 20 Wave 1 leaf packages have 0 external package deps, pass `ailang check --strict-bytecode`, `ailang test --package .`, inline module tests, and `ailang pkg quality --strict .`.
- [ ] **TST-ECO-04 (Cross-language oracles):** Every numerical, statistical, and RFC-format package in Waves 1–2 includes frozen Python/R reference oracle tests verifying agreement within declared IEEE-754 tolerances.
- [ ] **TST-ECO-05 (Kernel feedback):** Every numeric package records `VM` vs `AILANG_COMPILE=on` vs Python/R timings and `ailang disasm` refusal reasons in `ECOSYSTEM_CATALOG.toml` (and files recurring core gaps in `design_docs/planned/ailang-core-backlog.md`).
- [ ] **TST-ECO-06 (DAG hygiene):** `ailang pkg tree` across `sunholo-data/ailang-packages` confirms zero cycles and downward-only layer dependencies.

---

## Testing Strategy

| Level | Coverage |
|---|---|
| **Core unit & determinism** | `internal/mathx/golden_test.go` (cross-arch anti-FMA bit digests), `internal/builtins/math_determinism_test.go`, `internal/kernel` parity tests comparing VM vs WASM-compiled calls |
| **Package native tests & properties** | `ailang test --package .` (`*_test.ail` + `property` algebraic invariants: round-trip parse/format, symmetry, monotonicity, conservation) plus inline tests on source modules |
| **Static contracts** | `ailang verify` / `ailang pkg quality --strict .` verifying non-vacuous `requires`/`ensures` (reporting proved/unknown/skipped honestly, zero vacuous contracts) |
| **Cross-language reference oracles** | Offline frozen golden JSON fixtures generated once from Python (`numpy`/`scipy`/`csv`/`tomllib`) or R (`stats`/`scales`), replayed deterministically in AILANG tests |
| **Performance & kernel audit** | `ailang disasm` eligibility report + `VM` vs `AILANG_COMPILE=on` vs Python/R timing script for numeric packages |

---

## Deferred Decisions

The following are intentionally left open for the implementer / sprint planner:

- Exact module filenames and internal helper structure inside each Wave 1–2 package — **worker/agent may choose** (subject to `ailang-packages` underscore conventions).
- Exact golden oracle sample inputs and tolerance thresholds (e.g. `1e-12` vs `1e-9` for iterative solvers) — **worker/agent may choose**, documented in each package's `AGENT.md`.
- Ordering of batches within Wave 1 (Data/Stats leaves vs Web/DevEx leaves) — **human or coordinator at sprint kickoff**.
- Choice of specific PRNG algorithm (`Xoshiro256**` vs `PCG64` vs `SplitMix64`) in `sunholo/prng` — **agent may choose** (must pass standard statistical test vectors and stay 64-bit signed-int safe).
- Whether `sunholo/table_core` uses bitmask arrays or `Option` arrays for missing values (`NA`) — **agent may choose based on benchmarked memory/speed in Wave 2**.

---

## Non-Goals

- **No 1-to-1 monolithic clones** of `pandas`, `scipy`, `scikit-learn`, or `ggplot2` in single mega-packages.
- **No user typeclasses (`class`/`instance`) or higher-kinded types** in v1.x — packages use explicit dictionary records and closed ADTs.
- **No GPU / CUDA / C-FFI bindings** (PyTorch, TensorFlow, cuDF, BLAS via cgo) — out of scope for portable single-binary AILANG; external compute uses `Process` or `Net` adapters.
- **No hand-rolled cryptography in userland AILANG** — symmetric/asymmetric crypto and KDFs wait for Go-backed `std/crypto` (Core-6).
- **No automatic publishing without explicit human approval** — swarm workers build, verify, and checkpoint locally; `ailang publish` runs only on explicit user sign-off.

---

## Timeline

- **Week 1:** Design Freeze approvals + Core-1 (`std/math` specials, ~2d) + Phase 0 (`ECOSYSTEM_CATALOG.toml` + Wave 0 upgrades to 5 existing packages, ~2–3d).
- **Week 2:** Wave 1 parallel swarm (20 pure leaf packages across 3 batches, ~4–6d wall-clock) + oracle verification + first publish wave.
- **Week 3–4:** Core-2 (`std/array` bulk ops + BLAS-2/3, ~3–4d) + Wave 2 domain cores (`distributions`, `hypothesis`, `linalg`, `optimize`, `table_core`/`table_verbs`, `plot_spec`/`svg_plot`, `graph_algo`) + `M-WASM-NUMERIC-KERNELS` Phase 4 real-workload benchmark report.
- **v1.8.x:** Core-3..6 child docs & Wave 3 packages driven by measured friction from Waves 1–2.

---

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| **Package sprawl / inconsistent APIs across parallel swarm workers** | High | Lead authors `ECOSYSTEM_CATALOG.toml`, shared conventions (`{ defaultOpts() \| ... }`, typed error ADTs, `AGENT.md` template), and reviews Layer 1 interfaces before Layer 2 starts |
| **Floating-point bit drift across macOS arm64 / Linux x86_64 / WASM** | High | All new `std/math` transcendentals use `internal/mathx` anti-FMA barriers + `golden_test.go` digests; package oracles specify explicit tolerances |
| **Numerical packages accidentally falling off WASM numeric kernels** | Medium | Require `ailang disasm` audit on every numeric package in Waves 1–2; keep hot loops free of strings/maps/uncompiled calls, and log genuine compiler gaps to `ailang-core-backlog.md` |
| **Diamond version conflicts as package DAG deepens** | Medium | Enforce strict 4-layer DAG (Layer 1 has 0 package deps), publish leaves first, and leverage shipped root `[overrides]` (`internal/pkg/overrides.go`) |
| **Stale compile cache on local path deps during monorepo swarm work** | Medium | Use `ailang pkg checkpoint` isolation (`ailang-pkg-swarm` protocol) and prioritize path-dep cache invalidation from `ailang-core-backlog.md` |

---

## Related Documents

- [M-NUMERIC-WORKLOADS](m-numeric-workloads.md) — Demand test and Pass/Fail evidence for numeric compilation
- [M-WASM-NUMERIC-KERNELS](../v1_6_0/m-wasm-numeric-kernels.md) — WASM numeric compiler (Phases 0–2 done; Phase 4 validated by this program's real packages)
- [M-KERNEL-LIST-MEMORY](m-kernel-list-memory.md) — Nested lists, `[]`, and `::` in compiled code (Phases 0–3 merged `1aed40be16`)
- [M-VM-FAST-MAPS](m-vm-fast-maps.md) — Fast persistent maps/sets near Python `dict` speed
- [M-VM-FULL-COVERAGE](../../implemented/v1_6_2/m-vm-full-coverage.md) — Complete VM built-in coverage (`vm_gaps.txt` empty)
- [M-VM-SINGLE-ENGINE](m-vm-single-engine.md) — Moving test/REPL/embed/serve-api onto the single VM engine
- [m-record-defaultable-fields.md](../v1_1_0/m-record-defaultable-fields.md) — Additive defaultable record fields (complements working `{ defaultOpts() \| ... }`)
- [m-binary-integer-readers.md](../v1_2_0/m-binary-integer-readers.md) — Packed/strided binary integer decoders (4/24 LE `i64`/`u32` decoders shipped in `v1.2.0`; remaining 20 scalar/BE/`i32`/`u16` readers feed Core-3)
- [m-pkg-semver-overrides.md](../../implemented/v1_3_0/m-pkg-semver-overrides.md) — Root `[overrides]` design (shipped in `v1.3.0`, `internal/pkg/overrides.go`)
- [ailang-core-backlog.md](../ailang-core-backlog.md) — Triaged core defects (incl. path-dep compile cache invalidation and `#1328`)
- `sunholo-data/ailang-packages/packages/maintenance-bench/DATA_SCIENCE_GAPS.md` — Empirical data-science gap ledger from real AILANG package authoring

---

## References

- [Design Axioms](/docs/references/axioms)
- [Known Limitations](/docs/reference/limitations)
- [Stability Promise](/docs/reference/stability)
- [Parallel Swarms Architecture](/docs/finetuning/parallel-swarms)

---

## Swarm Execution Contract

> Executed in parallel across independent package directories in `sunholo-data/ailang-packages` (and cleanly separated core slices in `sunholo-data/ailang`). Model tier assignments (e.g., Helium workers + Frontier coordinator/verifier) belong in the sprint plan, not here.

### File Ownership Matrix

| Worker | Workspace | Owns (Write) | Do Not Touch |
|---|---|---|---|
| `core-math` *(Track B)* | `share` (`ailang`) | `internal/mathx/special.go`, `internal/mathx/golden_test.go`, `internal/builtins/math_special.go`, `std/math.ail`, `internal/kernel/*` math table | `.stdlib-golden/**`, `prompts/**`, `docs/docs/reference/stability.md`, `changelogs/**` |
| `pkg-<name>` *(Track A, 1 worker per package)* | `share` or leased package dir (`ailang-packages`) | `packages/<name>/**` only (leased via `ailang pkg claim`) | `ECOSYSTEM_CATALOG.toml`, `README.md`, any sibling `packages/<other>/**` |
| `verifier` | `inherit` | *(none — read-only)* | Everything (runs `ailang check --strict-bytecode`, `ailang test --package`, `ailang pkg quality --strict`, `ailang disasm`, and reports) |
| **Coordinator** | main | `ECOSYSTEM_CATALOG.toml`, `README.md`, `.stdlib-golden/**`, `docs/docs/reference/stability.md`, `changelogs/unreleased/`; merges slices in topological order | Never runs `ailang publish` or `git push` without explicit human approval |

### Hard Stop-Gates

- Workers edit **only** their owned package/slice paths; if a shared interface or core gap is discovered, post on the board and wait.
- Every package worker runs `ailang check --strict-bytecode`, `ailang test --package .`, inline source tests, and `ailang pkg quality --strict .`, posts a concise receipt (`files`, `tests`, `z3_contracts`, `disasm_eligible`, `open_gaps`), and goes idle (`waiting`).
- No package is published until its Layer-lower dependencies are green and verified, and the user approves publication.

---

## Future Work

- **Wave 2b/3 specialized domains:** symbolic differentiation (`expr_diff`), Bayesian MCMC (`bayes`), BPE tokenizer (`bpe`), BM25/TF-IDF (`text_nlp`), geospatial (`geo`), pure PNG/PPM raster (`raster`).
- **Automated cross-package benchmark dashboard:** track `VM` vs `AILANG_COMPILE=on` vs Python/R across releases in `ailang-packages` to catch numeric regressions automatically.
- **Opportunistic refactoring of existing scientific packages:** migrate `relativity`, `celestial`, `observe`, and `audio` onto the new pure leaf math packages once those reach `stable` tier.

---

**Document created**: 2026-12-28
**Last updated**: 2026-12-28

---
title: Stdlib Index
description: Every AILANG stdlib module at a glance — purpose, capability required, import path
sidebar_label: Stdlib Index
reviewed: 2026-11-26
reviewBy: 2027-05-26
---

# Stdlib Index

Every module that ships with AILANG, grouped by what it's for. **Pure** modules can be imported anywhere; **capability** modules need their capability passed via `--caps` at run time.

```bash
ailang run --caps IO,Net,Clock examples/runnable/myprogram.ail
```

See [Effects](/docs/reference/effects) for how the capability system works, [Modules](/docs/reference/modules) for import syntax, and [Browse Packages](/docs/packages) for third-party modules published to the registry.

**Tiers.** Which modules — and which functions inside them — the 1.x promise covers is on the [Stability Promise](/docs/reference/stability#stdlib-surface) page; `ailang docs std/<module>` and `ailang iface std/<module>` show each function's tier. In `std/array`, the numeric kernels (`dot`, `axpy`, `scale`, `add`, `sub`, `mul`, `sum`, `argmax`, `scatterAdd`, `accumulate` and the `F64LE`/`F32LE` codecs) are Experimental inside a Stable module. Sixteen legacy names were deprecated in the 0.6x line (`head_or` → `headOr`, `rand_int` → `randInt`, `readFileBytes` → `readFileBase64`, …) and **were removed in `v0.64.0` before `1.0.0`**; importing a removed name produces `IMP010` naming its replacement — see [Deprecated stdlib names](/docs/reference/stability#deprecated-stdlib-names).

## Data & Collections

| Module | Purpose | Capability |
|---|---|---|
| `std/list` | Functional list operations: `map`, `filter`, `filterMap`, `partition`, `foldl`, `find`, `findIndex`, `any`, `all`, `enumerate`, `take`, `drop`, `takeWhile`, `dropWhile`, `span`, `chunk`, `groupBy`, `sortBy`, `flatMap`, `zipWith`, plus effectful `*E` combinators ([list_combinators.ail](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/list_combinators.ail)) | — |
| `std/array` | O(1) indexed arrays; `set`/`append` copy the array (O(n)), so build with `fromList`/`updateMany` ([bulk_build_cost_model.ail](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/bulk_build_cost_model.ail)). `Array[float]` is stored unboxed (8 B/element) with native kernels `dot`, `axpy`, `scale`, `add`, `sub`, `mul`, `sum`, `argmax` (equal lengths required); `updateMany`/`scatterAdd`/`accumulate(arr, writes, combine)` batch many writes into one copy ([difference_array_accumulate.ail](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/difference_array_accumulate.ail)); `encodeF64LE`/`decodeF64LE` (exact) and `encodeF32LE`/`decodeF32LE` (lossy) binary codecs. `get`/`set` out of bounds are errors | — |
| `std/map` | Immutable maps (`M.Map[k, v]`): `empty`, `insert`, `lookup`, `getOrElse`, `member`, `remove`, `update`, `mapValues`, `filter`, `keys`, `values`, `fromList`, `fromListWith` (count or group repeated keys), `toList`. Keys: int, string, bool, float, unit, and tuples/records/ADT constructors of those; `lookup`/`insert`/`remove`/`update` on the newest version of a map are O(1) on average. Going back to an old version of a large map costs a short pause and makes later changes O(log n); `M.fromList(M.toList(m))` ends that. Example: [map_tuple_record_keys.ail](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/map_tuple_record_keys.ail) | — |
| `std/set` | Immutable sets (`Set[a]` or qualified `S.Set[a]`): `member` O(1), `insert`/`remove` O(n) copy today, `union`/`intersect`/`difference` in one bulk build. Elements take every Map key kind, e.g. a visited `S.Set[(int, int, Dir)]`. Examples: [visited_set_bfs.ail](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/visited_set_bfs.ail), [cycle_detection_visited_set.ail](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/cycle_detection_visited_set.ail) | — |
| `std/string` | Length, substring, trim, split, replace, case; `indexOf`, `stripPrefix`, `stripSuffix`, `padLeft`, `padRight`, `lines`, `unlines`; `formatFixed(x, decimals)` for bounded fixed-decimal reports | — |
| `std/regex` | Linear-time (RE2) regex: match, find, replace, split ([example](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/regex_basics.ail)) | — |
| `std/bytes` | UTF-8 encoding, base64, byte-level operations | — |
| `std/iter` | `FoldStep` and bounded folds for early exit | — |

### Fixed-decimal reports

`std/string.formatFixed(x, decimals)` returns a string with exactly the requested
decimal places for finite values. Precision must be 0..1000; values outside that
range fail at run time, without requiring contract
flags. It follows Go strconv float64 formatting, including nearest-even ties,
signed zero and visible `NaN`/`+Inf`/`-Inf`. More digits can expose binary-float
representation: `formatFixed(0.1, 20)` is `"0.10000000000000000555"`. This is
formatting, not decimal arithmetic; existing `floatToStr` output is unchanged.

See [the runnable formatter example](https://github.com/sunholo-data/ailang/blob/dev/examples/runnable/string_format_fixed.ail).

## Algebraic Data Types

See [Option vs Result](./option-vs-result) for choosing between `Option` and `Result` and using `let x = expr?` spine propagation.

| Module | Purpose | Capability |
|---|---|---|
| `std/option` | `Some(x)` / `None` for values that may not exist (`map`, `flatMap`, `getOrElse`, `isSome`, `isNone`) | — |
| `std/result` | `Ok(x)` / `Err(e)` for operations that can fail: `map`, `mapErr`, `flatMap`, `getOrElse`, `toOption`, `fromOption`, `isOk`, `isErr` | — |

## Numerics & Randomness

| Module | Purpose | Capability |
|---|---|---|
| `std/math` | Trigonometric, exponential, logarithmic, rounding | — |
| `std/numeric` | Interpolation, small linear systems, cash flows, summary statistics, numerical integration; invalid input gives `None` | — |
| `std/rand` | Random integers, floats, booleans (seeded) | `Rand` |

## Time

| Module | Purpose | Capability |
|---|---|---|
| `std/datetime` | Pure date/time math (parsing, formatting, arithmetic) | — |
| `std/clock` | Wall-clock time and sleep; deterministic mode supported | `Clock` |
| `std/game` | Frame timing for game loops: delta time, FPS | `Clock` |

## Encoding & Serialization

| Module | Purpose | Capability |
|---|---|---|
| `std/json` | JSON encode/decode. Integer literals that fit int64 decode as exact `JInt(int)`, other numbers as `JNumber(float)`; `decode` rejects trailing data. Through text the numeric value round-trips, the constructor does not: a whole-number `JNumber` encodes as `3`, so `decode(encode(jnum(3.0)))` is `Ok(JInt(3))`; `decodeFloatArray` parses a flat number array straight into an `Array[float]` with no `Json` tree | — |
| `std/jsonschema` | Validate `std/json` values against JSON Schema Draft 2020-12 (local `$ref` only; unknown keywords are refused) | — |
| `std/yaml` | [Decode YAML into the same `Json` ADT as `std/json`](./std-yaml) via a pure, WASM-portable YAML→JSON bridge (`yamlToJson`, `decode`) and encode ordered, quoted block YAML (`encode`) | — |
| `std/xml` | Parse XML strings into `XmlNode` trees, query elements, and walk large trees with [performance builtins](./std-xml) (`foldChildren`, `getAttrMap`, `nodeKind`). Limits: 50 MB input, depth 256 | — |
| `std/html` | Lenient HTML5 parse (WHATWG-spec) into the same `XmlNode` ADT and limits as `std/xml`, so its query functions work on HTML too | — |
| `std/gzip` | Gzip compress/decompress (base64-encoded I/O) | — (`FS` for `decompressFile`) |
| `std/deflate` | Raw deflate (RFC 1951) and zlib-wrapped (RFC 1950) primitives — PDF FlateDecode, HTTP `Content-Encoding: deflate`, PNG IDAT | — |
| `std/audio` | [PCM to WAV (pure AILANG) and PCM to Ogg Opus](./std-audio) (`wavFromPcm`, `durationMs`, deterministic `encode`) | — |
| `std/zip` | Read, write and stream ZIP archives (including `.docx`, `.xlsx`, `.epub`), by path or in memory. Limits: 10,000 entries, 100 MB decompressed | `FS` (none in memory) |
| `std/tar` | List, read and extract tar archives; read single entries from `.tar.gz` | `FS` |
| `std/jwt` | Parse and verify JSON Web Tokens | — |
| `std/crypto` | Hash, HMAC, symmetric/asymmetric primitives | — |

## I/O

| Module | Purpose | Capability |
|---|---|---|
| `std/io` | Print to stdout, string or Option line input, exit codes, raw bytes | `IO` |
| `std/terminal` | Configured TTY facts and scoped key/resize events (macOS/Linux) | `IO` |
| `std/fs` | Read/write files (`readFile`, `writeFile`, `readLines`, `writeLines`, `readLinesResult`, `writeLinesResult`, `walk`, `walkWithSuffix`); sandboxed via `AILANG_FS_SANDBOX` | `FS` |
| `std/env` | Environment variable access (snapshot, allowlist, redaction) | `Env` |
| `std/args` | Parse command-line arguments, for example from `std/env.getArgs()`, without effects | — |
| `std/process` | Execute external commands; allowlist + timeout + size limits | `Process` |
| `std/secret` | Gated secret resolution (`op://…`); resolved value is tainted `<secret>` until an explicit `Declassify` step | `Secret` |

## Network

| Module | Purpose | Capability |
|---|---|---|
| `std/net` | HTTP GET/POST; HTTPS by default, DNS rebinding prevention | `Net` |
| `std/web` | Web search and page fetch through the fixed Ollama backend | `Net` |
| `std/stream` | WebSocket (bidirectional), SSE (server-sent events), subprocess output | `Stream`, plus `Process` for subprocess sources |

## AI & Semantic

| Module | Purpose | Capability |
|---|---|---|
| `std/ai` | General-purpose AI oracle: `string -> string`, JSON variants | `AI`, plus `FS` for image files |
| `std/embedding` | Pure `[float]` vector math, native loops: `dot`, `cosine`, `magnitude`, `normalize`, `scale`, `add_vectors`, `axpy`, `euclidean_distance`, `cosine_encoded`, and the `[float]` binary codecs `encodeF64LE`/`decodeF64LE` (exact), `encodeF32LE`/`decodeF32LE` (lossy) | — (`IO` for the `ollamaEmbed*Result` calls) |
| `std/sem` | Semantic frame caching primitives | `Clock`, `SharedMem`, `SharedIndex` |
| `std/sharedmem` | Key-value shared memory (effect wrappers for caching) | `SharedMem` |
| `std/sharedindex` | Namespace-partitioned similarity search index | `SharedIndex` |
| `std/simhash` | SimHash fingerprints for near-duplicate detection | — |

## Package & Extension Authoring

| Module | Purpose | Capability |
|---|---|---|
| `std/package` | [Resolve paths to assets shipped inside a package](./std-package) (helper scripts, schemas, templates) | `FS` |
| `std/extension` | [Conventions and helpers for packages that plug into a host runtime](./std-extension) (workdir requirements, etc.) | `FS` |
| `std/smoke` | Pre-publish smoke-gate helpers: `dispatchAllTools`, `dispatchTool`, `okSuite` for canonical smoke suites | `IO` |

## Cognitive OS (Browser substrate)

| Module | Purpose | Capability |
|---|---|---|
| `std/dom` | Canonical DOM patches for replayable UI mutations (`AddPanel`, `ApplyPatch`, etc.) | `DOM`, plus `Cog` for `subscribe` |
| `std/cognition` | Lamport-clocked Msg fabric (`sendMsgResult`, `recvMsg`) + event-log sinks | `Msg`, `Cog` |

## Tracing & Debug

| Module | Purpose | Capability |
|---|---|---|
| `std/debug` | Structured tracing and assertions; **erased in `--release` mode** | `Debug` (ghost) |
| `std/trace` | Emit custom spans and events into the trace pipeline | `Trace` |
| `std/trace_test` | Test helpers for trace-based assertions | `Trace` |

---

## Importing modules

```ailang
module myapp

import std/io (println)
import std/list (map, filter)
import std/result (Result, Ok, Err)

export func main() -> unit ! {IO} {
  let xs = [1, 2, 3, 4, 5]
  let evens = filter(\x. x % 2 == 0, xs)
  println("evens: ${evens}")
}
```

Run with: `ailang run --caps IO myapp.ail`

## Where the standard library comes from

Every command that reads the stdlib — `run`, `check`, `iface`, `test`, the REPL, `docs`, and the
"add the matching import" hint on an undefined name — uses one resolver
(`internal/stdlibroot`). It picks **one root per process**; the first candidate that contains
`io.ail` wins:

1. `--stdlib-path <dir>` (on `ailang run`)
2. `AILANG_STDLIB_PATH` (a path-list, OS separator)
3. `./std` in the working directory (development and `go run`)
4. `<binary>/../std` (tarball layout)
5. the user data directory (`~/Library/Application Support/ailang/std`, `$XDG_DATA_HOME/ailang/std`, `%APPDATA%\ailang\std`)
6. `/usr/local/share/ailang/std`, `/usr/share/ailang/std` (not on Windows)
7. the stdlib built into the binary, which always exists and matches the binary's version

So `ailang docs std/stream` works from any directory, including a scratch directory outside
any project. Three rules follow from "one root":

- An explicit override (1 or 2) beats `./std`. If it names no directory holding `io.ail`, the
  command fails and lists what it tried; it never falls back to a different stdlib.
- A module missing from the chosen root is an error naming that root. A partial `./std` is not
  topped up from another stdlib.
- `ailang docs prelude` reads no stdlib file, so it never depends on any of this.

`ailang run --trace-loader` prints the chosen root, every candidate tried, and where each std
module was read from. `ailang run --strict` turns a stdlib `VERSION` mismatch into an error.

## See also

- **[Option vs Result](./option-vs-result)** — choosing between `Option`/`Result` and `let x = expr?` propagation
- **[Deep-dive stdlib guides](./std-audio)**: [`std/audio`](./std-audio) · [`std/xml` (perf)](./std-xml) · [`std/yaml`](./std-yaml) · [`std/package`](./std-package) · [`std/extension`](./std-extension)
- **[Effects](/docs/reference/effects)** — how the capability system works
- **[Modules](/docs/reference/modules)** — import syntax, `module`, `export func`
- **[Browse Packages](/docs/packages)** — third-party modules published to the registry
- **[Language Syntax](/docs/reference/language-syntax)** — full reference

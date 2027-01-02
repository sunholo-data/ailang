# M-BINARY-INTEGER-READERS: packed and strided fixed-width integer binary readers in std/bytes and std/array

**Status**: Implemented (all 24 binary integer readers shipped: 4 `std/array` LE decoders + 2 strided float decoders in `v1.2.0` commit `b32c99c469` / PR `#2856`; 8 `std/bytes` scalar readers in `v1.7.0`; remaining 12 `std/array` BE/`i32`/`u16` packed and strided decoders + runnable example + docs completed on `dev` 2027-01-02)
**Target**: v1.2.0 (initial 4); v1.7.0 (`std/bytes` scalar); v1.11.0 (remaining 12 `std/array` decoders)
**Priority**: P3 (the issue-sweep triage of #2592 says KEEP-ORPHAN (P3); a measured stdlib gap, nothing is broken without it)
**Estimated**: 2–3 days (5 h Go implementation + unit tests, 4 h std wrappers + parity tests + runnable example, 4 h gates and docs; doubled from the first guess, per house convention)
**Dependencies**: None hard. Follows the D4 conventions of [M-NUMERICS-VEC-ARRAY-INGEST](../implemented/v0_47_0/m-numerics-vec-array-ingest.md) (implemented): width-in-the-name, `Result` for bulk decode, Err naming byte counts.
**Source**: issue [#2592](https://github.com/sunholo-data/ailang/issues/2592) (stapledons_godot; tracker: [ai-language-landscape.md](../ai-language-landscape.md), entry "Packed and strided integer binary readers", 2026-12-20). Triage: `design_docs/planned/issue-sweep/2026-12-15.md` row 2592 — "No planned doc for int/strided decode" (verified, V2).
**Quorum**: trigger 1 does not fire — all Design Freeze items below are resolved in this doc. `ailang design-quorum` is optional per the design-doc-creator skill; the sprint-planner may run it cheaply before planning.

## Implementation Status (Completed 2027-01-02)

- **Shipped in `v1.2.0` (`std/array`, `internal/builtins/array_codec.go`)**:
  - [x] Packed LE: `decodeI64LE`, `decodeU32LE` (`_array_decode_i64le`, `_array_decode_u32le`)
  - [x] Strided LE: `decodeI64LEStrided`, `decodeU32LEStrided` (`_array_decode_i64le_strided`, `_array_decode_u32le_strided`)
  - [x] Bonus strided float decoders: `decodeF64LEStrided`, `decodeF32LEStrided`
  - [x] Unit & VM parity tests: `internal/builtins/array_codec_test.go`, `internal/vm/builtins_array_codec_test.go`
- **Shipped in `v1.7.0` (`std/bytes`, `internal/builtins/bytes_binary.go`)**:
  - [x] `std/bytes` scalar readers (8/8): `readI64LE`, `readI64BE`, `readI32LE`, `readI32BE`, `readU32LE`, `readU32BE`, `readU16LE`, `readU16BE`
- **Completed 2027-01-02 (`std/array`, `internal/builtins/array_codec_int.go`)**:
  - [x] `std/array` packed decoders (6/6 remaining): `decodeI64BE`, `decodeI32LE`, `decodeI32BE`, `decodeU32BE`, `decodeU16LE`, `decodeU16BE`
  - [x] `std/array` strided decoders (6/6 remaining): `decodeI64BEStrided`, `decodeI32LEStrided`, `decodeI32BEStrided`, `decodeU32BEStrided`, `decodeU16LEStrided`, `decodeU16BEStrided`
  - [x] Unit tests (`internal/builtins/array_codec_int_test.go`), both-engine source parity test (`internal/vm/int_codec_parity_test.go`), runnable example (`examples/runnable/stdlib/array_int_binary_readers.ail`), and reference docs (`stdlib.md`, `arrays.md`, `stability.md`)

## Problem Statement

AILANG can decode a whole byte buffer as little-endian **floats** (`std/array.decodeF64LE` / `decodeF32LE`, and `std/embedding`'s `[float]` versions), but it has **no primitive that decodes a signed or unsigned fixed-width integer** from bytes, at any granularity:

- `std/bytes` stops at one byte: `byteAt(b, i) -> Option[int]` (0–255), `toInts(b) -> [int]`, `fromInts(xs) -> bytes`. There is no multi-byte read, no signedness, no endianness (V1, V6).
- `std/array` has only the two float codecs. No int codecs, no offset, no stride (V1, V24).

The impact is measured in #2592 on a real workload (a 14.5 MB file of 302,239 rows × 48 bytes, one int64 id column plus two float columns per row):

| Approach (today) | CPU | RSS |
|---|---:|---:|
| One `decodeF64LE` of the whole file | ~0.02 s | +45 MB |
| Row-by-row: 3 × `std/bytes.sliceLen`, 2 × `decodeF64LE`, the 8 id bytes via `toInts` + `foldl` | **0.92 s** | **+210 MB** |

There is no third option: an int64 id cannot be decoded at all except by splitting it into two floats or re-deriving it byte by byte.

**The workaround exists and is the problem.** A user-level `readU16LE` composes `byteAt` with shifts (verified to compile and run on both engines, V4); an `readI32LE` additionally needs a hand-rolled two's-complement correction — 26 lines, four nested `match`es, and the `2147483648`/`4294967296` constants spelled out — to turn `#[255,255,255,255]` into `-1` (V5). Sign extension, endianness order, and the `offset + width <= length` bounds check are exactly the details AI-generated code gets silently wrong (a wrong sign flag or a reversed byte order still "works" on test data), and each row-by-row read pays list/allocation costs — the 46× CPU and 4.7× RSS in the table above.

**Impact:**
- Any AILANG program that ingests a binary format — WAV/OGG containers, PNG chunk headers, network-order protocols, model files with int64 id columns — i.e. the stapledons_godot asset pipeline that filed #2592.
- The language runtime itself already does these reads in private Go: `internal/builtins/audio_wav.go` and `audio_pcm.go` read u16/u32/i16 little-endian fields, and `audio_ogg.go` writes them (V22). Users get none of that; each user re-implements it, wrongly, per program.

## Goals

**Primary Goal:** a program can decode any column of i64/i32/u32/u16 values — signed or unsigned, little- or big-endian, packed or strided — from a `bytes` buffer it already holds, in one native, bounds-checked, deterministic call that runs identically on the evaluator and the strict bytecode VM.

**Success Metrics:**
- The #2592 workload shape (302,239 × 48-byte rows, extract the int64 id column) decodes in **≤ 0.1 s CPU** and bounded RSS via `decodeI64LEStrided(b, 0, 48, 302239)`, against 0.92 s / +210 MB for the row-by-row workaround (measured in the sprint, same host, same file shape).
- Zero new syntax, zero new effects, zero new error codes: 24 pure registry builtins, all reaching the VM through the existing adapted-builtin path (V11–V13).
- Engine parity: the same program using all 24 primitives produces byte-identical output on the evaluator and `ailang run --strict-bytecode` (existing `runParityProgram` harness, V23).
- Every out-of-range access is a typed `None`/`Err` naming the numbers involved — never a panic, never a partial read.

## High-Impact Decisions

| # | Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|----------|-----------------|-----------|----------|-------------|
| D1 | **Module split**: scalar per-offset readers in `std/bytes` (`readI64LE`…), bulk packed/strided decoders in `std/array` (`decodeI64LE`, `decodeI64LEStrided`…) | Public API placement; moving functions later breaks importers. Matches where the neighbours live: `byteAt` is in std/bytes, the float codecs are in std/array (V1, V6, V7) | agent | design | med |
| D2 | **Width/signedness set = i64, i32, u32, u16** × LE/BE — exactly the set #2592 asks for. `u64` is excluded because AILANG `int` is 64-bit signed and values ≥ 2^63 are unrepresentable (V8); `i16` is deferred (see Deferred Decisions); `u8` already exists as `toInts`/`byteAt` | The set is a public contract; a wrong width list means a second naming sweep later | human (task directive / issue) | design | med |
| D3 | **Error surface**: scalar readers return `Option[int]` (the `byteAt` precedent: `None` on any out-of-bounds), bulk decoders return `Result[Array[int], string]` with `Err` naming byte counts (the float-codec precedent, V6, V7; rationale per [option-vs-result](/docs/reference/option-vs-result)) | Two conventions already coexist in std/bytes; each new function must land on the right one or the API becomes self-inconsistent | agent | design | low |
| D4 | **Strided decode is 4-arg and strict**: `decodeWStrided(b, offset, stride, count)` — `Err` on `offset < 0`, `stride < width`, `count < 0`, or when `offset + (count-1)*stride + width > length(b)`; `count` is exact, not "as many as fit" | This is the semantics contract every caller programs against; loosening it later silently changes error behaviour. Strictness follows the std/array doctrine that a silently wrong-shaped read is a bug (float kernels error on length mismatch, V7) | agent | design | med |
| D5 | **Decoders only, no encoders** in this doc | Encoding is composable today (`fromInts` + shifts) and was not the measured gap; decoders were (V3, V4, V5) | human (task directive scope) | design | low |
| D6 | **Output container is the boxed `Array[int]`** (no packed int store) | A packed `[]int64` store like `Array[float]`'s would touch `eval.ArrayValue`, both VM bridges, show/equality — an M-NUMERICS-scale change. Boxed is O(n) with a small constant and already crosses the VM bridge (V12) | agent | design | med |
| D7 | **Register as pure adapted registry builtins**, no native VM ports | The generic adapter already gives strict-VM parity for these exact signature shapes (V11, V12); native ports are a measured-perf follow-up, per the [M-FIRST-CLASS-BITWISE-OPS](../implemented/v1_1_0/m-first-class-bitwise-ops.md) precedent | agent | compile | low |

### Design Freeze

All resolved in this doc (nothing blocks sprint-executor):

- [x] D1 module split (`std/bytes` scalar / `std/array` bulk)
- [x] D2 the four widths × two endiannesses; `u64` excluded on representability grounds
- [x] D3 `Option` for scalar reads, `Result` for bulk decodes
- [x] D4 strided semantics: 4-arg, strict validation, exact `count`
- [x] D6 boxed `Array[int]` output (packed store is Future Work)

## Solution Design

### Overview

Add 24 pure builtins, generated from two generic Go helpers parameterised by (width, signedness, byte order), wrapped by thin `std/bytes` and `std/array` exports. Scalar readers answer "what is the u32 BE length field at offset 4 of this header"; packed decoders answer "decode this whole buffer as i64 LE values"; strided decoders answer "give me column k of this fixed-width-row table" — the #2592 case, without per-row slicing.

Nothing else changes: no grammar, no type-system, no new effect, no new opcode. The VM runs the new builtins through the existing adapted-builtin dispatch (`internal/vm/builtins_adapted.go`), which calls the same registered Go `Impl` the evaluator calls, so engine parity is by construction and enforced by existing coverage tests (V11, V15).

### API Surface

**`std/bytes` — scalar fixed-width readers** (8 functions; all `@experimental`, all pure):

| Export | Signature | Value range |
|---|---|---|
| `readI64LE(b, i)` / `readI64BE(b, i)` | `bytes -> int -> Option[int]` | −2^63 .. 2^63−1 (every 8-byte pattern is representable) |
| `readI32LE(b, i)` / `readI32BE(b, i)` | `bytes -> int -> Option[int]` | −2^31 .. 2^31−1 (sign-extended) |
| `readU32LE(b, i)` / `readU32BE(b, i)` | `bytes -> int -> Option[int]` | 0 .. 4294967295 (zero-extended) |
| `readU16LE(b, i)` / `readU16BE(b, i)` | `bytes -> int -> Option[int]` | 0 .. 65535 (zero-extended) |

Semantics: `Some(v)` iff `i >= 0` and `i + width <= length(b)`; otherwise `None` — the exact bounds convention of `byteAt` (`i < 0 || i >= len` → `None`, V6), extended from one byte to `width` bytes. `i` is a byte offset, 0-based; the width is in the name (D4 convention of M-NUMERICS: the caller can see the size class without consulting docs). The width-in-name also carries the signedness and the byte order, so no argument can be mistyped into the wrong interpretation.

**`std/array` — packed decoders** (8 functions; all `@experimental`, all pure):

| Export | Signature |
|---|---|
| `decodeI64LE(b)` / `decodeI64BE(b)` | `bytes -> Result[Array[int], string]` |
| `decodeI32LE(b)` / `decodeI32BE(b)` | `bytes -> Result[Array[int], string]` |
| `decodeU32LE(b)` / `decodeU32BE(b)` | `bytes -> Result[Array[int], string]` |
| `decodeU16LE(b)` / `decodeU16BE(b)` | `bytes -> Result[Array[int], string]` |

Semantics: `Ok(arr)` with `length(arr) = length(b) / width` iff `length(b)` is a multiple of `width`; otherwise `Err` naming the count, mirroring the float codecs verbatim (V7):

```
decodeI32LE: 5 bytes is not a whole number of 4-byte i32s
```

Empty buffer → `Ok(#[])` (0 is a multiple of every width).

**`std/array` — strided decoders** (8 functions; all `@experimental`, all pure):

| Export | Signature |
|---|---|
| `decodeI64LEStrided(b, offset, stride, count)` / `decodeI64BEStrided(…)` | `bytes -> int -> int -> int -> Result[Array[int], string]` |
| `decodeI32LEStrided(…)` / `decodeI32BEStrided(…)` | " |
| `decodeU32LEStrided(…)` / `decodeU32BEStrided(…)` | " |
| `decodeU16LEStrided(…)` / `decodeU16BEStrided(…)` | " |

Element `k` (0-based, `k < count`) is read at byte offset `offset + k * stride`. Validation, in order, each producing an `Err` that names the numbers:

1. `offset < 0` → `decodeI64LEStrided: offset -3 is negative`
2. `stride < width` → `decodeI64LEStrided: stride 4 is smaller than the 8-byte element width` (overlapping reads are a miscomputed layout, not a feature — D4)
3. `count < 0` → `decodeI64LEStrided: count -1 is negative`
4. `count == 0` → `Ok(#[])` (no reads; the buffer may even be empty)
5. else `offset + (count-1)*stride + width > length(b)` → `decodeI64LEStrided: 302239 elements of 8 bytes at stride 48 from offset 0 need 14507432 bytes, but the buffer has 100`

**Laws** (each becomes a unit test):

- `decodeI64LE(b) ≡ decodeI64LEStrided(b, 0, 8, length(b) / 8)` whenever `length(b) % 8 == 0` — packed is the strided special case.
- `readU16LE(b, i) ≡` element 0 of `decodeU16LEStrided(b, i, 2, 1)` when in bounds.
- `toInts(b)` remains the u8 packed decode (0..255), `byteAt` its scalar form — the new functions add widths ≥ 2 only, so nothing overlaps or duplicates (V1, V10).
- Endianness is a fixed property of the name; no function reads host byte order (A1: byte order cannot silently vary by platform).

**Cost model** (documented in the std/ comments, per the std/array house style):

- Scalar read: O(width).
- Packed decode: one pass, O(n) elements; output is a boxed `Array[int]` — ~24 B/element RSS (slice slot + `IntValue`), stated honestly because there is no packed int store (D6).
- Strided decode: one pass, O(count); reads exactly the bytes in `[offset, offset + (count-1)*stride + width)`; `count` is the caller's cost dial (A9).
- On the strict VM, each call crosses the generic adapter (VM→evaluator arg conversion, registry call, result back), as every adapted builtin does today — a per-call constant, not per-element (V12).

### Architecture

**Components:**

1. **`internal/builtins/int_codec.go`** (new, ~220 LOC): two generic helpers —
   - `readInt(b []byte, off, width int, signed bool, le bool) int` — sign- or zero-extends via `int(int64(...))`/`int(uint32(...))`-shaped conversions so every width is exact;
   - `decodeInts(b []byte, off, stride, count, width int, signed bool, le bool) ([]int, error)` — the ordered validation from above, then one allocation and one pass.
   Three registration loops (scalar `std/bytes`, packed `std/array`, strided `std/array`) driven by one width table `{i64: 8 signed, i32: 4 signed, u32: 4 unsigned, u16: 2 unsigned}` × `{LE, BE}`, reusing `resultOk`/`resultErr` from `float_codec.go` and building boxed arrays with `eval.NewArray` + `&eval.IntValue`. `bytes`/`int` parameters are scalars and `Option[int]`/`Result[Array[int], string]` are result positions, so all 24 signatures pass `bytecode.AdaptReason` and land in `AdaptedBuiltinNames` automatically — no VM file changes (V11).
2. **`std/bytes.ail` + `std/array.ail`**: one-line exported wrappers per function with the cost model and bounds contract in the doc comments (the std/array house style, ~130 LOC total). The strided section header states the #2592 shape: "48-byte rows, int64 id at offset 0 → `decodeI64LEStrided(b, 0, 48, n)`".
3. **Gates and generated surfaces** (no hand-editing): `.stdlib-golden/` re-freeze, `builtin_types.golden`, stdlib-history ledger, examples manifest — see Implementation Plan.

### Implementation Plan

**Phase 1: builtins + unit tests** (~5 h)
- [ ] `internal/builtins/int_codec.go`: helpers + 24 registrations (`Module: "std/bytes"` / `"std/array"`, `IsPure: true`, `Since: v1.2.0`, `Stability: StabilityExperimental`, full `BuiltinMetadata` with `SeeAlso` cross-links)
- [ ] `internal/builtins/int_codec_test.go`: golden byte patterns (`0x12345678` in both orders), sign extension (−1, INT_MIN = `#[0,0,0,128]` as i32BE → −2147483648, `#[255,255,255,255]` → −1, `#[0,0,0,128]` as u32BE → 2147483648), zero extension, every `Err` message above, `Ok(#[])` cases, all five strided validation branches, the three laws
- [ ] `make test-core` green; `TestAdaptedBuiltinsNeverPanic` and `TestPureBuiltinCoverage` pick the new builtins up automatically and must stay green (they call every adapted builtin with sample args — `bytes` of length 1, `int` 1 — so every new builtin must answer `None`/`Err`, never panic; V15, V16)
- [ ] Confirm the OpBuiltinCall index space still fits: `len(BuiltinNames) + len(AdaptedBuiltinNames) <= 512` (measured headroom in V13; the compiler panics loudly at startup if exceeded, so a miss cannot ship silently)

**Phase 2: std wrappers + parity + example** (~4 h)
- [ ] `std/bytes.ail`: 8 scalar readers; `std/array.ail`: 16 decoders, with the cost-model comments
- [ ] `internal/vm/int_codec_parity_test.go` using the existing `runParityProgram` harness (V23): one program exercising all 24 (a small synthetic 48-byte-row table), asserted byte-identical on evaluator and strict VM
- [ ] `examples/runnable/stdlib/array_int_binary_readers.ail` (modelled on `array_float_bytes_encoding.ail`): build a two-row table with `fromInts`, read the header fields with `readU32BE`/`readU16LE`, decode the id column with `decodeI64LEStrided`, show a truncated-buffer `Err`; regenerate `examples/manifest.json` (auto-generated, V26); `make verify-examples`
- [ ] Re-run the #2592 shape benchmark (302,239 rows × 48 bytes; a Go-side `go test -bench` or a runnable example timed with the existing bench tooling — agent's choice): record CPU/RSS for `decodeI64LEStrided` vs the row-by-row workaround; the success metric is ≤ 0.1 s CPU

**Phase 3: gates, docs, changelog** (~4 h)
- [ ] `UPDATE_GOLDEN=1 go test ./internal/pipeline -run TestBuiltinTypes_GoldenSnapshot` (V18); `go run ./tools/stdlib-history` to refresh the embedded ledger (the drift test fails otherwise, V19)
- [ ] `make freeze-stdlib` — **intentional** re-freeze of `std/bytes` and `std/array` goldens; the commit message must say the interface growth is deliberate (the tool's own warning: a silent re-freeze is a rubber stamp, V17)
- [ ] Docs: `docs/docs/reference/stdlib.md` (std/bytes and std/array rows), `docs/docs/reference/arrays.md` (binary codecs section), `ailang docs std/bytes`/`std/array` metadata comes from the registry
- [ ] Changelog fragment `changelogs/unreleased/<date>-binary-integer-readers.md` (one file per change, per `changelogs/unreleased/README.md`)
- [ ] Teaching-prompt note: `prompts/v0.16.21.md` mentions the float codecs by name (V20), so the decoders deserve one line in the same section — follow the existing prompt-change discipline (mutable prompt + embedded/website copies; coordinate with prompt-manager, do not hand-edit frozen prompt versions)

### Files to Modify/Create

**New files:**
- `internal/builtins/int_codec.go` (~220 LOC) — helpers + 24 registrations
- `internal/builtins/int_codec_test.go` (~200 LOC) — golden patterns, sign/zero extension, all error branches, laws
- `internal/vm/int_codec_parity_test.go` (~80 LOC) — both-engine parity via `runParityProgram`
- `examples/runnable/stdlib/array_int_binary_readers.ail` (~60 LOC) — runnable example

**Modified files:**
- `std/bytes.ail` (+~45 LOC) — 8 scalar readers + cost model
- `std/array.ail` (+~90 LOC) — 16 decoders + cost model + section header
- `internal/pipeline/testdata/builtin_types.golden` (generated) — 24 new signatures
- `internal/stdlibhistory/data/stdlib-history.json` (generated) — 24 new exports
- `.stdlib-golden/bytes.json`, `.stdlib-golden/bytes.sha256`, `.stdlib-golden/array.json`, `.stdlib-golden/array.sha256` (generated) — interface re-freeze
- `examples/manifest.json` (generated) — new example entry
- `docs/docs/reference/stdlib.md`, `docs/docs/reference/arrays.md` (+~30 LOC) — reference rows
- `changelogs/unreleased/` (+1 fragment)

## Examples

### Example 1: the #2592 id column

**Before** (0.92 s CPU, +210 MB RSS for 302,239 rows — every row allocates slices and lists):

```ailang
-- per row: 3 slices, 2 float decodes, and the 8 id bytes re-assembled by hand
let idBytes = toInts(idSlice)
let id = foldl(\acc by. acc * 256 + by, 0, idBytes)   -- WRONG for negative ids:
                                                          -- no sign extension
```

**After** (one call, one pass, bounds checked; verified syntax shapes on both engines — V25, V27):

```ailang
import std/array (decodeI64LEStrided, length)
import std/result (Result, Ok, Err)

-- 48-byte rows, int64 id at offset 0 of each row
export pure func countIds(buf: bytes) -> int = match decodeI64LEStrided(buf, 0, 48, 302239) {
  Ok(ids) => length(ids),                        -- Array[int], length 302239
  Err(e)  => 0 - 1                               -- e names the byte counts
}
```

### Example 2: a PNG-style header, without manual two's complement

**Before** — 26 lines, four nested matches, hand-rolled sign extension (V5):

```ailang
export pure func readI32LE(b: bytes, i: int) -> Option[int] {
  match byteAt(b, i) {
    None => None,
    Some(b0) => match byteAt(b, i + 1) {
      None => None,
      Some(b1) => match byteAt(b, i + 2) {
        None => None,
        Some(b2) => match byteAt(b, i + 3) {
          None => None,
          Some(b3) => {
            let u = b0 + b1 * 256 + b2 * 65536 + b3 * 16777216
            Some(if u >= 2147483648 then u - 4294967296 else u)
          }
        }
      }
    }
  }
}
```

**After** — one line each, sign-correct by construction:

```ailang
import std/bytes (readI32LE, readU32BE)
import std/option (Some, None)

-- big-endian u32 chunk length (PNG), little-endian i32 sample value (WAV)
match readU32BE(header, 0) { Some(len) => useLen(len), None => shortHeader() }
match readI32LE(block, 4)  { Some(v) => useSample(v),  None => shortBlock() }
```

(both arms are ordinary expressions — the caller decides whether a short header is a default, an `Err`, or a `None`-propagating path; there is no `panic` builtin in AILANG, V25)

## Success Criteria

- [ ] All 24 functions exported from `std/bytes` and `std/array`, each `@experimental`, each with cost-model doc comments
- [ ] Unit tests: golden byte patterns in both byte orders, sign/zero extension boundaries (−1, INT_MIN, 2^31 as u32), every documented `Err`/`None` branch, and the three laws
- [ ] Engine parity: strict-VM and evaluator outputs byte-identical on a program using all 24 (`runParityProgram`); `ailang run --strict-bytecode` on the runnable example succeeds
- [ ] `TestPureBuiltinCoverage`, `TestAdaptedBuiltinsNeverPanic`, `make test-core`, `make verify-stdlib` (after the intentional re-freeze), `make verify-examples` all green
- [ ] The #2592 benchmark shape measured: id-column decode ≤ 0.1 s CPU (vs 0.92 s workaround), recorded in the changelog fragment
- [ ] Generated surfaces regenerated: `builtin_types.golden`, stdlib-history ledger, `.stdlib-golden/{bytes,array}.*`, `examples/manifest.json`
- [ ] Docs updated (stdlib.md, arrays.md) and a changelog fragment written; prompt note added per prompt discipline
- [ ] No new error codes, opcodes, effects, or syntax (verified by the goldens: only additive rows)

## Conflict Surface

This adds registry builtins and std-module exports; it touches no parser, lexer, type-system, lowering, or opcode file. The surfaces that could collide:

**Positions extended:**
- Top-level `export pure func` declarations in `std/bytes.ail` and `std/array.ail` — the same position every existing export of those modules occupies; no grammar production changes.
- The builtin name namespace (`_bytes_readI64LE`, `_array_decode_i64le`, `_array_decode_i64le_strided`, …) — verified unallocated (V10); the registry key is `Module + Name`, and `internal/builtins` has no `_bytes_read*`/`_array_decode_[iu]*` today.
- The adapted-builtin index space: new names are inserted into the **sorted** `AdaptedBuiltinNames`, shifting the OpBuiltinCall indices of existing adapted builtins. This is safe because the tables are rebuilt and cross-validated at package init (`validateBuiltinTables`) and bytecode images are never persisted across binary versions — no encoder/decoder or disk format for images exists (V14). Strictly in-memory, per-process.
- The stdlib interface goldens for two modules — the change is the point; the freeze tooling makes the diff explicit and requires an intentional re-freeze (V17).

**What else lives there:** the other ~50 exports of `std/array` (float kernels with `@experimental`, bulk updates, float codecs) and ~15 of `std/bytes` — new functions must not shadow or alias any of them (checked: the name sets are disjoint, V1, V10). `Option`/`Result`/`Array` type positions are used exactly as the float codecs and `byteAt` already use them.

**Disambiguation:** none needed — no syntax changes; the only "disambiguation" is naming discipline: `read*` (std/bytes, scalar, `Option`) vs `decode*` (std/array, bulk, `Result`), with `Strided` marking the 4-arg form.

**Programs that MUST still work (regression fixtures for the sprint):**
- `examples/runnable/stdlib/array_float_bytes_encoding.ail` — the float codecs' import sites and `Result` match arms
- `examples/runnable/array_float_kernels.ail` — std/array float kernels
- `examples/runnable/stdlib/embedding_packed_f32.ail` — std/embedding codecs
- `tests/stdlib/audio_wav_test.ail` — std/audio over the same bytes builtins
- `std/array.ail` and `std/bytes.ail` themselves (all existing exports unchanged; `ailang check` on every std module is part of the freeze gate)

**What deliberately changes:** only additions. The exported interfaces of `std/bytes` and `std/array` grow (goldens re-frozen, intentionally); `builtin_types.golden` grows 24 rows; adapted indices shift internally (unobservable). No existing function's name, signature, error text, or result value changes.

## Testing Strategy

**Unit tests** (`internal/builtins/int_codec_test.go`): byte-order goldens both ways; sign/zero extension at every boundary; every `Err`/`None` branch of the five strided validations and the packed multiple-of-width rule; `count = 0`, empty buffer, `offset` at the last legal byte; the three laws as executable assertions.

**Engine parity** (`internal/vm/int_codec_parity_test.go`): `runParityProgram` runs one source under both engines and asserts identical output — covers argument conversion (`bytes`, `int`) and result conversion (`Option[int]`, boxed `Array[int]` through `EvalToBytecode`/`NewArray`) in both directions.

**Regression-surface tests**: the five fixtures above run under `make verify-examples` / the stdlib freeze gate; the coverage and never-panic tests sweep every new builtin with type-directed sample arguments (V15, V16).

**Performance**: the #2592 shape (302,239 × 48 B) as a benchmark, comparing `decodeI64LEStrided` against the row-by-row workaround on one host; the number lands in the changelog fragment.

**Manual**: `ailang doctor builtins` (registry validation), `ailang docs std/bytes` / `std/array` (metadata rendering), `ailang run --strict-bytecode` on the new example.

## Deferred Decisions

The following are intentionally left open for the implementer:

- Whether `i16` ships in the same sweep — the mechanism makes it one extra table row, but it is not in the requested set (D2). **Agent may add it** if the registration loop stays table-driven; otherwise it is Future Work. (`u8` is not deferred: `toInts`/`byteAt` already are the u8 primitives.)
- Exact `Err` message wording beyond the required content (the numbers involved) — agent may choose, keeping the float-codec phrasing as the model.
- Benchmark harness choice (`go test -bench` vs timed runnable example) — agent may choose.
- Whether the scalar readers also get a `readI32LEStrided`-style bulk-scalar form — not requested; agent should NOT add it without a measured need.

## Non-Goals

**Not attempted in this feature:**
- **Encoders** (`encodeI64LE(v: Array[int]) -> bytes`, …) — composable today via `fromInts` + shifts; decode was the measured gap (D5). Future Work.
- **`u64`** — impossible without widening `int`: values ≥ 2^63 are unrepresentable (V8). Not a matter of effort; a `decodeU64` that silently wrapped or errored on half its input space would be worse than none.
- **A packed (unboxed) `Array[int]` store** — M-NUMERICS-scale change to `eval.ArrayValue`, both VM bridges, show/equality. The boxed array is honest and sufficient for the measured workload (D6). Future Work if a workload shows the ~24 B/element matters.
- **`[int]` list decoders in `std/embedding`** — `Array[int]` + `toList` composes; adding parallel list codecs doubles the surface for no measured need.
- **Rebuilding `std/audio` on these primitives** — audio decodes s16le to *normalised floats*, a different product with its own clipping/quantisation policy (V22); possible later dedup.
- **Native VM opcodes/ports for these builtins** — only if the adapted path shows up in a profile (the [M-FIRST-CLASS-BITWISE-OPS](../implemented/v1_1_0/m-first-class-bitwise-ops.md) precedent: measure first, then port).
- **Z3/contract encoding of the new builtins** — they stay opaque calls, like the float codecs; no verifier work.

## Timeline

**Day 1** (5 h): Phase 1 — helpers, 24 registrations, unit tests, coverage/never-panic green.
**Day 2** (4 h): Phase 2 — std wrappers, parity test, runnable example, benchmark measurement.
**Day 3** (4 h): Phase 3 — goldens, ledger, re-freeze, docs, changelog fragment, prompt note; full `make test`.

**Total: ~13 h across 3 days** (first guess ~6 h, doubled).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Sign-extension or byte-order bug (the classic this feature exists to remove) | High — silently wrong values, the exact failure mode of the user-level workaround | Golden unit tests on −1, INT_MIN, 2^31-as-u32 in both byte orders, before any std wrapper is written |
| 24 new adapted builtins exceed the 512-entry OpBuiltinCall index space | Medium — startup panic (loud, but blocking) | Impossible by measurement: even all 268 pure registry builtins as native+adapted is 392 < 512 (V13), and the compiler panics at init on overflow, so it cannot ship silently |
| Interface re-freeze done as a rubber stamp | Medium — the freeze gate exists to force exactly this review | The freeze commit must name the two modules and cite this doc; `make verify-stdlib` diff reviewed in the PR |
| Namespace/semantic overlap with `byteAt`/`toInts` confuses users ("which do I use?") | Low | The std doc comments and `SeeAlso` metadata state the split: u8/`byteAt`/`toInts` for single bytes and whole-buffer bytes, `read*`/`decode*` for widths ≥ 2 with signedness |
| Teaching prompt still teaches the manual workaround after this ships | Low — eval models keep generating the 26-line sign-extension code | Prompt note is a Phase 3 task with an owner (prompt discipline), not an afterthought |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Byte order and signedness are fixed properties of the function *name*, not of the host; decode is a pure one-pass function of the buffer with a defined element order. Replaces user-level byte-shuffling whose sign/endian handling varied per program |
| A2: Replayability | 0 | Pure builtins; no trace or timing changes |
| A3: Effect Legibility | 0 | All 24 are pure; no effect rows touched |
| A4: Explicit Authority | 0 | Decodes a buffer the caller already holds; no capability or IO boundary crossed |
| A5: Bounded Verification | 0 | The builtins are opaque to Z3, like the float codecs; no verifier change |
| A6: Safe Concurrency | 0 | No concurrency surface |
| A7: Machines First | +1 | AI-generated parsers stop hand-rolling two's complement (26 measured lines, 4 magic constants, per program) and get a name that encodes width/signedness/order — the wrong-sign and wrong-endian classes of silent bug become unrepresentable |
| A8: Minimal Syntax | 0 | No syntax; library functions only |
| A9: Cost Visibility | +1 | Cost model documented per function; `count` makes the strided output size an explicit argument; the boxed-array memory cost is stated rather than hidden |
| A10: Composability | +1 | `Option`/`Result` results compose with the existing combinators; `Array[int]` feeds `toList`, the float-kernel-style batch ops, and `updateMany` unchanged |
| A11: Structured Failure | +1 | Every out-of-range access is a typed `None`/`Err` naming the byte counts involved — never a panic, never a silently truncated or partial read |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +5** → **Decision: Move forward.** No −1 on A1/A3/A4/A7.

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism — fixed byte order per name, sequential one-pass decode
- [x] A3 (Effects): no hidden side effects — all pure
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): not human sugar; removes a measured class of silent AI-code bugs

## Verification Log

Every "AILANG does/doesn't support X" claim above was checked against the live system (`ailang` v1.0.1 binary, repo at 9d216e8b) or the code, per the design-doc-creator hard gate.

| # | Claim | How verified |
|---|---|---|
| V1 | `std/array` binary codecs are float-only (`encodeF64LE`/`decodeF64LE`/`encodeF32LE`/`decodeF32LE`); `std/bytes` has no multi-byte reader | Read `std/array.ail` (codec section, `@experimental`, lines to EOF) and `std/bytes.ail` in full |
| V2 | No planned doc covers int/strided binary decode | `grep -rln "decodeI64\|strided"` over `design_docs/planned/` → only the issue-sweep triage row (2026-12-15.md:365), which says "No planned doc for int/strided decode" |
| V3 | #2592's measurements (0.92 s / +210 MB row-by-row vs 0.02 s / +45 MB whole-file; asks `decodeI64LE(bytes) -> Result[Array[int], string]` and a strided (offset, stride, count) decode) | Fetched the issue body via the GitHub API (`api.github.com/repos/sunholo-data/ailang/issues/2592`) |
| V4 | A user-level `readU16LE` composes today, but only by hand | Wrote `claimcheck/workaround.ail`: `byteAt` + `* 256` composition; `ailang check` clean; `ailang run --caps IO` → `4660` (0x1234 from `#[0x34, 0x12]`); `ailang run --strict-bytecode --caps IO` → same |
| V5 | An i32 read needs 26 lines / 4 nested matches / hand-rolled two's complement | Wrote `claimcheck/i32workaround.ail` with the `2147483648`/`4294967296` correction; `ailang check` clean; both engines print `-1` for `#[255,255,255,255]` |
| V6 | `byteAt` returns `None` iff `i < 0 \|\| i >= length` | Read `_bytes_byte_at` impl, `internal/builtins/bytes_ints.go:99-101` |
| V7 | Float codec error convention: `Err` naming the byte count ("N bytes is not a whole number of W-byte floats") | Read `decodeFloatsLE`, `internal/builtins/float_codec.go:50-66` |
| V8 | AILANG `int` is Go `int` (64-bit on every shipped GOOS/GOARCH: linux/amd64 `GOAMD64=v1`, arm64, js/wasm) | Read `internal/eval/value.go:19-21` (`IntValue{Value int}`); release targets grep over `make/build.mk` shows no 32-bit GOARCH |
| V9 | `u64` excluded on representability (values ≥ 2^63 don't fit a signed 64-bit int) | Follows from V8; not an existence claim |
| V10 | Builtin names `_bytes_read*`, `_array_decode_i*`, `_array_decode_u*` are unallocated | `grep -rn "_bytes_read\|_array_decode_i\|_array_decode_u" internal/ --include=*.go` → empty |
| V11 | New pure builtins with scalar params and `Option`/`Result`-of-`Array[scalar]` results are auto-adapted to the VM (no VM file changes needed) | Read `bytecode.AdaptReason`/`convertReason`, `internal/bytecode/builtin_adapt.go:45-125`: `bytes`/`int` params are scalars; `Option`/`Result` are rejected only as *parameters* (`ReasonADTParam`); `Array[scalar]` results pass |
| V12 | `Option[int]` and boxed `Array[scalar]` results already cross the VM bridge today | `_bytes_byte_at` is not native (`grep builtin_names.go` empty for it), not in `unportedPure`, hence adapted; the V4/V5 strict-bytecode runs used it end-to-end, and `EvalToBytecode` has the boxed-array path (`internal/vm/convert.go:156-169`) |
| V13 | Index-space headroom for 24 new adapted builtins | `ailang doctor builtins` (v1.0.1): 410 builtins, 268 pure; counted from source: `BuiltinNames` = 124, `HOFBuiltinNames` = 14; the cap is 512 with a startup panic (`internal/bytecode/compiler/builtins.go:26-30`). Even if every pure registry builtin were native-or-adapted, 124 + 268 = 392 < 512, so 24 more cannot overflow |
| V14 | Bytecode images are never persisted across versions, so adapted-index shifts are unobservable | `grep -rn "SaveImage\|LoadImage\|WriteImage\|ReadImage"` and a `BytecodeImage` × marshal/gob/WriteFile grep over `internal/ cmd/` → empty; images are built per process (`NewImage`, `internal/bytecode/image.go:136`) |
| V15 | Every pure builtin must land in a VM bucket (native / adapted / listed-unported) or the coverage test fails | Read `internal/vm/builtin_coverage_test.go:18-95` (`unportedPure` ratchet: "The list may only shrink") |
| V16 | `TestAdaptedBuiltinsNeverPanic` calls every adapted builtin with sample args (1-byte `bytes`, `int` 1), so the new builtins must answer `None`/`Err` without panicking | Read the test, `internal/vm/builtin_coverage_test.go:113-135` and `sampleValue` |
| V17 | Adding std exports trips the interface-freeze gate; re-freezing is a deliberate act | Read `tools/freeze-stdlib.sh` ("RE-FREEZING ACCEPTS WHATEVER THE INTERFACES CURRENTLY ARE") and `tools/verify-stdlib.sh` (fails on any diff, and on unfrozen modules) |
| V18 | Builtin type-signature golden must be regenerated | Read `internal/pipeline/builtin_golden_types_test.go:1-60` (`UPDATE_GOLDEN=1` procedure) |
| V19 | New std exports require the stdlib-history ledger regeneration | Read `internal/stdlibhistory/drift_test.go:20-96` ("live std/ exports missing from embedded ledger (run `go run ./tools/stdlib-history`)") |
| V20 | The teaching prompt names the float codecs, so it is the natural place for a one-line note | `prompts/v0.16.21.md:783` (import list incl. `encodeF64LE, decodeF64LE`), `:1267` (codec paragraph) |
| V21 | Next version is v1.2.0 (hence the `v1_2_0` folder for this doc) | `changelogs/unreleased/` holds six `*-v1-2-0-wave*` fragments dated 2026-12-19/20; the create script's `v1_1_1` suggestion is parsed from the released CHANGELOG and is stale |
| V22 | The runtime already reads/writes u16/u32/i16 LE fields in private Go (audio) | `grep -n "LittleEndian" internal/builtins/audio_*.go` → `audio_wav.go:126-136`, `audio_pcm.go:54,111`, `audio_ogg.go:71-133` |
| V23 | A both-engine parity harness already exists | Read `runParityProgram`, `internal/vm/std_args_fromcharcode_parity_test.go:12-36` |
| V24 | No "stride" concept exists anywhere in std or the builtins | `grep -rn -i "stride" std/ internal/builtins/ internal/eval/ internal/vm/` (non-test) → empty |
| V25 | `Result`/`Option` match syntax used in the examples is correct | The V4/V5 programs use exactly these match forms and compile clean under `ailang check` |
| V26 | `examples/manifest.json` is generated, and a runnable stdlib example is the house pattern | `examples/manifest.json` header (`"generator": "auto-metadata-v0.6.2"`); `examples/runnable/stdlib/array_float_bytes_encoding.ail` + its manifest entry |
| V27 | The doc's example syntax shapes compile and run on both engines: `export pure func f(x: bytes) -> int = match r { Ok(..) => .., Err(e) => .. }`, `foldl(\acc by. acc * 256 + by, 0, bs)`, `"${e}"` interpolation | Wrote `claimcheck/docshapes.ail`, `docshapes2.ail`, `foldlshape.ail` mirroring the doc examples (with `decodeF64LE` standing in for the not-yet-existing `decodeI64LEStrided`); `ailang check` clean on all three; evaluator and `--strict-bytecode` outputs identical (`docshapes2`: `1`; `foldlshape`: `4660`) |

## Related Documents

The auto-search (SimHash + neural) returned no genuinely related doc — its top hits (`m-csp-session-types.md`, `m-coord-cli-shared-store.md`, "1.00") are keyword artifacts with no binary-decode content; the duplicate/coverage gate does not fire. The docs that actually shaped this design:

- [M-NUMERICS-VEC-ARRAY-INGEST](../implemented/v0_47_0/m-numerics-vec-array-ingest.md) (implemented v0.47.0) — the float codecs this doc extends; D4 "width in the name" and the `Result`-with-count error convention
- [M-BYTES-TOINTS-BYTEAT](../implemented/v0_21_0/m-bytes-toints-byteAt.md) (implemented v0.21.x) — `byteAt`'s `Option[int]` bounds convention, which the scalar readers inherit
- [M-FIRST-CLASS-BITWISE-OPS](../implemented/v1_1_0/m-first-class-bitwise-ops.md) (implemented v1.1.0) — the adapted-builtin cost analysis and the measure-then-port-native precedent; also the doc that mentions the same consumer (stapledons_godot)
- [ai-language-landscape.md](../ai-language-landscape.md) — the tracker entry (2026-12-20) that routed this doc from the open-issue gap audit
- [issue-sweep 2026-12-15](issue-sweep/2026-12-15.md) row 2592 — the triage that held #2592 as KEEP-ORPHAN pending exactly this doc

## References

- **Issue**: [#2592](https://github.com/sunholo-data/ailang/issues/2592) — "[stapledons_godot] std/array: no int64/u32 or strided binary decode (only decodeF64LE/decodeF32LE)"
- **Prior art**: Go `encoding/binary` (the implementation substrate); Python `struct.unpack`; Rust `byteorder` — all follow width-and-endianness-in-the-name, which is the D4 doctrine here
- **Axioms reference**: [Design Axioms](/docs/references/axioms)
- **Error-surface rationale**: [Option vs Result](/docs/reference/option-vs-result)
- **Verification**: the Verification Log above; claim-check programs from `/tmp/claimcheck/` (workaround.ail, i32workaround.ail, docshapes.ail, docshapes2.ail, foldlshape.ail)

## Future Work

- **Encoders** (`encodeI64LE(v: Array[int]) -> bytes`, strided variants) — the natural mirror, one `PutInt` helper away, if a writer workload appears.
- **A packed (unboxed) `Array[int]` store** — same shape as the float store; M-NUMERICS-scale, gated on a measured memory need.
- **`i16`** (and only then a `decodeI16LEStrided`) — one table row each, if PCM-into-ints becomes a real ask.
- **Rebuilding `std/audio`'s field reads on these primitives** — dedup, not behaviour change.
- **Native VM ports** if profiles show the adapted path in hot loops (M-FIRST-CLASS-BITWISE-OPS precedent).

---

**Document created**: 2026-12-20
**Last updated**: 2026-12-28 (status audited against `v1.2.0` commit `b32c99c469` and `std/array.ail` / `std/bytes.ail`)

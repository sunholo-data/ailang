# M-CORE3-BYTES-COMPRESSION: `std/bytes` Binary Readers/Writers & `bytes`-Native Compression

**Status**: Implementing
**Parent**: [M-ECOSYSTEM-NUMERIC-PACKAGES](../v1_7_0/m-ecosystem-numeric-packages.md) (Track B, Core-3)
**Related**: [M-BINARY-INTEGER-READERS](../v1_2_0/m-binary-integer-readers.md)
**Target**: v1.8.0 (`@experimental` pure exports in `std/bytes`, `std/gzip`, `std/deflate`, `std/zip`)

## Goal

Eliminate base64 round-trip overhead and hand-rolled bit-twiddling for binary format codecs (PNG, WAV, PDF, ZIP, wire protocols) by adding:

1. `std/bytes.fromHex` and scalar little/big-endian readers & writers for `u16`, `i32`, `u32`, `i64`, `f32`, and `f64`.
2. Pure `bytes`-native compression/decompression in `std/gzip`, `std/deflate` (raw RFC 1951 + zlib RFC 1950), and `std/zip` (in-memory reader/writer helpers).

All 34 functions are pure, deterministic (fixed endianness in the name; MS-DOS epoch for ZIP entries), `@experimental`, `Since: "v1.8.0"`, and have matching native VM handlers in `internal/vm/builtins_bytes_binary.go`.

## Public API

### 1. `std/bytes` (25 exports, all `@experimental`, pure)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `fromHex` | `(s: string) -> Result[bytes, string]` | `_bytes_from_hex` | Decodes hex string (upper or lower); `Err` on odd length or invalid hex char. Exact inverse of `toHex` on lowercase input. |
| `readU16LE` / `readU16BE` | `(b: bytes, offset: int) -> Option[int]` | `_bytes_read_u16{le,be}` | Zero-extended 0..65535. `None` if `offset < 0` or `len(b) - offset < 2`. |
| `readI32LE` / `readI32BE` | `(b: bytes, offset: int) -> Option[int]` | `_bytes_read_i32{le,be}` | Sign-extended −2³¹..2³¹−1. `None` if out of bounds. |
| `readU32LE` / `readU32BE` | `(b: bytes, offset: int) -> Option[int]` | `_bytes_read_u32{le,be}` | Zero-extended 0..4294967295. `None` if out of bounds. |
| `readI64LE` / `readI64BE` | `(b: bytes, offset: int) -> Option[int]` | `_bytes_read_i64{le,be}` | Signed 64-bit two's-complement int. `None` if out of bounds. |
| `readF32LE` / `readF32BE` | `(b: bytes, offset: int) -> Option[float]` | `_bytes_read_f32{le,be}` | IEEE-754 binary32 widened to `float64`. `None` if out of bounds. |
| `readF64LE` / `readF64BE` | `(b: bytes, offset: int) -> Option[float]` | `_bytes_read_f64{le,be}` | IEEE-754 binary64. `None` if out of bounds. |
| `writeU16LE` / `writeU16BE` | `(v: int) -> bytes` | `_bytes_write_u16{le,be}` | 2-byte low-16-bit truncating encoding (`uint16(v)`). |
| `writeI32LE` / `writeI32BE` | `(v: int) -> bytes` | `_bytes_write_i32{le,be}` | 4-byte two's-complement low-32-bit encoding (`uint32(int32(v))`). |
| `writeU32LE` / `writeU32BE` | `(v: int) -> bytes` | `_bytes_write_u32{le,be}` | 4-byte low-32-bit truncating encoding (`uint32(v)`). |
| `writeI64LE` / `writeI64BE` | `(v: int) -> bytes` | `_bytes_write_i64{le,be}` | 8-byte two's-complement encoding (`uint64(int64(v))`). |
| `writeF32LE` / `writeF32BE` | `(v: float) -> bytes` | `_bytes_write_f32{le,be}` | 4-byte IEEE-754 binary32 (rounded from `float64`). |
| `writeF64LE` / `writeF64BE` | `(v: float) -> bytes` | `_bytes_write_f64{le,be}` | 8-byte IEEE-754 binary64 (exact bit pattern). |

Bounds checks use `offset < 0 || offset > len(b) || len(b)-offset < width` to remain overflow-safe even when `offset == math.MaxInt`. Writers are total and never panic; integer writers truncate to the target width (low bits, two's complement).

### 2. `std/gzip` (2 new exports, `@experimental`, pure)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `compressBytes` | `(data: bytes, level: int) -> Result[bytes, string]` | `_gzip_compress_bytes` | RFC 1952 gzip compress; `level` in `[-1..9]`. |
| `decompressBytes` | `(data: bytes) -> Result[bytes, string]` | `_gzip_decompress_bytes` | RFC 1952 gzip decompress with existing 100 MB safety cap (`gunzipBounded`). |

### 3. `std/deflate` (4 new exports, `@experimental`, pure)

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `compressBytes` | `(data: bytes, level: int) -> Result[bytes, string]` | `_deflate_compress_bytes` | Raw RFC 1951 deflate compress; `level` in `[-1..9]`. |
| `decompressBytes` | `(data: bytes) -> Result[bytes, string]` | `_deflate_decompress_bytes` | Raw RFC 1951 inflate with 100 MB cap (`readBounded`). |
| `zlibCompressBytes` | `(data: bytes, level: int) -> Result[bytes, string]` | `_deflate_zlib_compress_bytes` | RFC 1950 zlib compress (header + deflate + Adler-32; PNG/PDF/HTTP); `level` in `[-1..9]`. |
| `zlibDecompressBytes` | `(data: bytes) -> Result[bytes, string]` | `_deflate_zlib_decompress_bytes` | RFC 1950 zlib inflate with 100 MB cap (`readBounded`). |

### 4. `std/zip` (3 new exports, `@experimental`, pure)

Existing `std/zip` functions (`readEntryBytes`, `readEntryBytesFrom`, `buildArchiveWithBytes`, `listEntriesBytes`) operate over FS paths or base64 strings. Three pure raw-`bytes` counterparts are added without modifying existing APIs:

| Export | Signature | Builtin | Semantics |
|--------|-----------|---------|-----------|
| `listEntriesFromBytes` | `(data: bytes) -> Result[[string], string]` | `_zip_list_entries_from_bytes` | Lists entry names from in-memory ZIP `bytes`. Enforces `zipMaxArchiveContentSize` (100 MB) and `zipMaxEntries` (10,000). |
| `readEntryFromBytes` | `(data: bytes, entry: string) -> Result[bytes, string]` | `_zip_read_entry_from_bytes` | Reads entry as raw `bytes`. Rejects `..` path traversal; enforces 100 MB archive and decompressed entry caps. |
| `createArchiveBytes` | `(entries: [{ name: string, data: bytes }]) -> Result[bytes, string]` | `_zip_create_archive_bytes` | Builds deterministic in-memory ZIP `bytes` (MS-DOS epoch). Rejects `..` path traversal; enforces 10,000 entry limit, 100 MB per-entry cap, and 100 MB total content cap. |

## Architecture & Parity

- `internal/builtins/bytes_binary.go`: pure table-driven helpers and registrations for all 25 `std/bytes` builtins.
- `internal/builtins/compression_bytes.go`: exported pure Go helpers (`GzipCompressBytes`, `GzipDecompressBytes`, `DeflateCompressBytes`, `DeflateDecompressBytes`, `ZlibCompressBytes`, `ZlibDecompressBytes`, `ZipListEntriesBytes`, `ZipReadEntryBytes`, `ZipCreateArchiveBytes`) reusing `gunzipBounded`, `readBounded`, `validateDeflateLevel`, `findZipEntry`, `readZipEntry`, and zip safety limits.
- `internal/vm/builtins_bytes_binary.go`: matching native VM handlers (`builtinBytes*`, `builtinGzip*`, `builtinDeflate*`, `builtinZip*`) calling the same shared Go helpers for guaranteed evaluator/VM parity.
- Shared registration tables (`internal/bytecode/builtin_names.go`, `internal/vm/builtins.go`, goldens) are wired by `@core-integrator`.

## Safety & Determinism

- Fixed endianness in every function name; never depends on host byte order.
- Overflow-safe bounds checks on all scalar readers.
- Existing 100 MB decompression caps, 10,000 entry caps, and `..` path traversal rejections preserved verbatim for all `bytes`-native compression and ZIP helpers.
- Deterministic ZIP archives (zero `time.Time` / MS-DOS epoch).

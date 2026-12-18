# M-CLI-ARGS-JSON-AND-CRYPTO-HMAC-BYTES: `Json` Entry Decoding for `--args-json` and Byte-Oriented HMAC-SHA256 in `std/crypto`

**Status**: Planned
**Target**: v1.1.0
**Priority**: P2 (Medium — ergonomic CLI gap + unblocks AWS SigV4 / Azure SAS signing without sidecar proxies)
**Estimated**: ~6 hours (2 independent milestones)
**Sources**:
- `inbox_1797286418526_c0a5eda7` (2026-12-14, CLI `--args-json` with `Json` param)
- `inbox_1796117290282_989732c6` (2026-12-01, `docparse` AWS SigV4 & Azure SAS signing)

## Problem

Two compact, self-contained stdlib/CLI gaps:

1. **`ailang run --args-json` rejects entry parameters of type `Json`.** Running:
   ```ailang
   export func main(cfg: Json) -> () ! {IO} = ...
   ```
   with `ailang run --caps IO --entry main --args-json '{"x":"y"}' js.ail` fails with:
   `failed to decode arguments: unsupported type constructor: Json (only scalars, list[T], records and record type aliases decode from JSON)`.
   Decoding JSON into `std/json.Json` is the identity operation and is the natural signature for tools that forward, validate, or dynamically inspect arbitrary JSON payloads.
2. **`std/crypto` only exposes string/hex HMAC-SHA256.** `hmacSha256(message: string, key: string) -> string` returns lowercase hex and takes UTF-8 strings. Binary-keyed signing protocols cannot be expressed:
   - **AWS SigV4** chains 4 raw 32-byte HMACs (`kDate = HMAC("AWS4"+secret, date)`, `kRegion = HMAC(kDate, region)`, `kService = HMAC(kRegion, service)`, `kSigning = HMAC(kService, "aws4_request")`). Passing a hex string as the next key produces the wrong MAC.
   - **Azure Storage SAS / Shared Key** signs using a base64-decoded raw byte account key (`std/bytes.fromBase64` already exists).

## Current Code & Gaps

Verified against `origin/dev` (`32b8bce71`):

- **`internal/runtime/argdecode/argdecode.go`**:
  - `DecodeJSONWithAliases` (line 46) unmarshals via `unmarshalWithNumbers` (using `dec.UseNumber()`) and dispatches in `decoder.value` (lines 93–178).
  - Under `case *types.TCon:` (lines 95–119), only `Unit`/`unit`/`()`, `Int`/`int`, `Float`/`float`, `String`/`string`, `Bool`/`bool` are handled; any other `TCon` (including `std/json.Json`) hits the `default:` error.
  - `internal/eval/json_decode_core.go` already provides the canonical single-pass `eval.DecodeJSON[V](input, sink)` and `eval.JSONNumber(json.Number)` (B1 trailing data, B2 empty-string keys & key order, B3 `JInt` vs `JNumber` rules), shared by both the evaluator and VM.
- **`std/json.ail`** (`stable` in `std/STABILITY.toml`):
  - `export type Json = JNull | JBool(bool) | JNumber(float) | JString(string) | JArray([Json]) | JObject([{ key: string, value: Json }]) | JInt(int) deriving (Eq)` (line 14).
- **`std/crypto.ail`** (`experimental` in `std/STABILITY.toml`) & **`internal/builtins/crypto.go`**:
  - Exports `sha256Hex(string) -> string`, `sha256Bytes(bytes) -> string`, `hmacSha256(message: string, key: string) -> string`, `constantTimeEqual(string, string) -> bool`, `rsaVerifyPKCS1v15(bytes, bytes, string) -> Result[bool, string]`.
  - No raw-bytes HMAC or raw-bytes SHA-256 exists.
- **`std/bytes.ail`** (`stable` in `std/STABILITY.toml`): already exports `toBase64`, `fromBase64`, `toBase64URL`, `fromBase64URL`, `fromString`, `toString`, `concat`, `length`, `slice`, but has no `toHex` helper (relevant for AWS SigV4's final lowercase hex signature; see Open Questions).

## Exact API & CLI Design

### Part A: `argdecode` Support for `std/json.Json`

No AILANG syntax or `std/json` API changes (preserving `std/json`'s `stable` tier).

1. **Nominal identity check in `internal/runtime/argdecode/argdecode.go`**:
   - Helper `isStdJsonCon(con *types.TCon) bool`: returns `con.Name == "Json" && (con.Module == "" || con.Module == "std/json")`. This accepts `std/json.Json` (and unit tests using bare `T.Con("Json")`) while rejecting a user-defined `type Json = ...` in another module (`con.Module != "" && con.Module != "std/json"`).
2. **Top-level fast path (exact `std/json.decode` parity)**:
   - In `DecodeJSONWithAliases(jsonStr, expectedType, aliases)`: after expanding aliases via `d.expand(expectedType)`, if the target is `isStdJsonCon`, decode `jsonStr` directly using `eval.DecodeJSON(jsonStr, evalJSONSink{})` (the same `JSONSink[eval.Value]` used by `internal/builtins/json_decode.go`).
   - Preserves **100% parity** with `std/json.decode`: object key order, empty-string keys, duplicate keys, `JInt` vs `JNumber` (B3), and trailing-data rejection (B1).
3. **Nested `Json` support (`{ cfg: Json }`, `[Json]`, `type Alias = Json`)**:
   - In `decoder.value`, under `case *types.TCon:` when `isStdJsonCon(typ)`: convert `raw` recursively via `decodeRawToJsonADT(raw)`:
     - `nil` → `JNull`
     - `bool` → `JBool(b)`
     - `json.Number` → `eval.JSONNumber(n)` → `JInt(i)` or `JNumber(f)` (errors on out-of-range float64 like `1e400`)
     - `string` → `JString(s)`
     - `[]any` → `JArray([decodeRawToJsonADT(e)...])`
     - `map[string]any` → `JObject([{key, value}...])` with keys sorted lexicographically for deterministic evaluation.
   - All `TaggedValue` nodes set `ModulePath: "std/json"`, `TypeName: "Json"` so `internal/vm/convert.go` (`EvalToBytecode` → `stdADTTag`) maps constructor ordinals identically on the VM.
4. **Improved error message for other unsupported `TCon`s**:
   - Keep rejecting arbitrary ADTs, with a clearer hint:
     `unsupported type constructor: %s (supported: scalars, Json, list[T], records and record type aliases — consider declaring a record type alias)`

### Part B: `std/crypto` Byte-Oriented HMAC-SHA256 & Raw SHA-256

`std/crypto` is `experimental` in `std/STABILITY.toml`; adding pure functions is purely additive.

```ailang
-- std/crypto.ail

-- Raw 32-byte SHA-256 digest of bytes (for binary protocols, key derivation).
export pure func sha256Raw(input: bytes) -> bytes = _crypto_sha256raw(input)

-- Byte-oriented HMAC-SHA256 returning the raw 32-byte MAC.
-- Parameter order matches hmacSha256(message, key) for consistency.
export pure func hmacSha256Bytes(message: bytes, key: bytes) -> bytes =
  _crypto_hmacsha256bytes(message, key)
```

> **Design Decision (for user review):**
> 1. **Parameter order of `hmacSha256Bytes`**: Existing `std/crypto.hmacSha256(message: string, key: string)` puts `message` first and `key` second, whereas `inbox_1796117290282_989732c6` sketched `hmacSha256Bytes(key: bytes, msg: bytes)`. This doc recommends `(message: bytes, key: bytes)` to match `hmacSha256` and prevent silent arg-swap bugs within `std/crypto`.
> 2. **Hex encoding for AWS SigV4 final step**: AWS SigV4 chains 4 raw `hmacSha256Bytes` calls and hex-encodes the 5th (while Azure SAS base64-encodes via existing `std/bytes.toBase64`). Should we also add `std/crypto.hmacSha256BytesHex(message: bytes, key: bytes) -> string` (or `std/bytes.toHex(b: bytes) -> string`) in this same milestone so SigV4 needs zero manual hex loops?

### Evaluator + Bytecode VM Parity

- **Part A (`argdecode`)**: `argdecode` runs in `internal/runner/entrypoint.go` before execution; for `--bytecode`, `EvalToBytecode` converts `std/json.Json` `TaggedValue` via `stdADTTag` (`internal/vm/std_adt.go`), which already supports `JNull`..`JInt` in declaration order.
- **Part B (`std/crypto`)**: Both `_crypto_sha256raw` (`bytes -> bytes`) and `_crypto_hmacsha256bytes` (`(bytes, bytes) -> bytes`) are pure registry builtins whose types convert cleanly both ways; `internal/bytecode/builtin_adapt.go` (`AdaptedBuiltinNames`) automatically adapts them for the bytecode VM with zero hand-written VM glue.

## Implementation Plan

### Milestone 1: `argdecode` `Json` Support
- `internal/eval/json_decode_core.go` (or exported helper): reuse `eval.JSONSink[eval.Value]` / `eval.DecodeJSON` cleanly from `argdecode` without duplicating B1/B2/B3 logic.
- `internal/runtime/argdecode/argdecode.go`: add `isStdJsonCon`, top-level `eval.DecodeJSON` fast path, nested `decodeRawToJsonADT`, and updated error hint.
- `internal/runtime/argdecode/argdecode_test.go` + `cmd/ailang/`: add unit tests and evaluator/VM parity tests (`--bytecode --strict-bytecode`).

### Milestone 2: `std/crypto` `hmacSha256Bytes` & `sha256Raw`
- `internal/builtins/crypto.go`: register `_crypto_sha256raw` and `_crypto_hmacsha256bytes` (`IsPure: true`, `Module: "std/crypto"`).
- `std/crypto.ail`: export `sha256Raw` and `hmacSha256Bytes`.
- `internal/builtins/crypto_test.go` + `internal/vm/builtin_coverage_test.go`: unit tests (RFC 4231 HMAC-SHA256 test vectors, AWS SigV4 key-derivation chain test vector, SHA-256 raw digest vector) and VM parity verification.

## Acceptance Criteria & Tests

- **`argdecode` tests**:
  - Top-level `main(cfg: Json)` decodes objects, arrays, strings, `null`, `bool`, `JInt(42)` vs `JNumber(42.0)`, empty-string keys `{"": 1}`, and preserves key order.
  - Nested `{ cfg: Json }`, `[Json]`, and `type MyCfg = Json` decode identically.
  - User-defined `TCon{Name: "Json", Module: "my/pkg"}` is still rejected (no nominal hijacking).
  - `ailang run --entry main --args-json '{"x":1}'` and `ailang run --bytecode --strict-bytecode --entry main --args-json '{"x":1}'` produce identical output.
- **`std/crypto` tests**:
  - `sha256Raw(fromString("hello"))` returns exact 32-byte digest matching `sha256Hex("hello")`.
  - `hmacSha256Bytes` matches RFC 4231 Test Cases 1–4 and the official AWS SigV4 `kDate -> kRegion -> kService -> kSigning` derivation vector (with raw binary keys containing non-UTF-8 bytes `>= 0x80` and `\x00`).
  - Evaluator and `--bytecode --strict-bytecode` return byte-identical results for both functions; `internal/vm/builtin_coverage_test.go` passes.

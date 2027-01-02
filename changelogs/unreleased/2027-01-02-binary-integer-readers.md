### Added — Complete `std/array` binary integer decoders (`M-BINARY-INTEGER-READERS`) (2027-01-02)

Completed the remaining 12 `@experimental` packed and strided fixed-width integer binary decoders in `std/array` (`decodeI64BE`, `decodeI32LE`, `decodeI32BE`, `decodeU32BE`, `decodeU16LE`, `decodeU16BE`, and their `*Strided(b, offset, stride, count)` counterparts), finishing all 24 primitives specified in `design_docs/planned/v1_2_0/m-binary-integer-readers.md` (#2592):

- Added table-driven pure builtins `_array_decode_{i64be,i32le,i32be,u32be,u16le,u16be}` and `*_strided` in `internal/builtins/array_codec_int.go`, sharing overflow-safe strided bounds validation and auto-adapting cleanly to the strict bytecode VM (`unported=0`).
- Added unit tests for LE/BE golden byte patterns, sign/zero-extension boundaries, bounds/overflow errors, and packed/strided/scalar equivalence laws (`internal/builtins/array_codec_int_test.go`), plus full 24-primitive evaluator vs strict-bytecode VM parity tests (`internal/vm/int_codec_parity_test.go`, `internal/vm/builtins_array_codec_test.go`).
- Measured the #2592 workload shape (`BenchmarkDecodeI64LEStrided_2592`, 302,239 × 48-byte rows): `10.69 ms/op`, `9.24 MiB/op` (vs `0.92 s` / `+210 MB` row-by-row workaround; target ≤ `0.1 s`).
- Added runnable example `examples/runnable/stdlib/array_int_binary_readers.ail` and updated `std/array.ail`, `.stdlib-golden/array.*`, `builtin_types.golden`, `stdlib-history.json`, `docs/docs/reference/{arrays,stdlib,stability}.md`, and the design doc status.

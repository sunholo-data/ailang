# M-STDLIB-ZIP-MEMORY-READ: Pure In-Memory ZIP Reading and Streaming XML Fold

**Status:** Implemented (`v1.6.3`, commit `69f06466ec` / PR `#2985`, 2026-12-24)
**Target:** v1.6.0 (shipped in v1.6.3)
**Triage Source:** [`design_docs/planned/ailang-core-triage/std-zip-in-memory-read.md`](../../planned/ailang-core-triage/std-zip-in-memory-read.md)
**Related:** `ailang#644` (PR #784, `buildArchive` / `buildArchiveWithBytes`), `M-STREAMING-ZIP-XML` (`scanFold` / `scanFoldStep`), `M-VM-PURE-BUILTIN-COVERAGE` (`#1447`)

## Problem

`std/zip` is asymmetric: the write side already has pure in-memory constructors (`buildArchive`, `buildArchiveWithBytes`), while the entire read side (`listEntries`, `readEntry`, `readEntryBytes`, `scanFold`, `scanFoldStep`) accepts only filesystem paths and carries `! {FS}`.

Real-world callers (such as `ple-harness` inspecting `.xlsx`/`.docx` files embedded inside a submission `.zip` via `selfcheck/pkg.ail`) must extract the inner archive with `readEntryBytes`, write it to a scratch file via `std/fs`, open it by path, read or `scanFold` its XML entries, and delete the scratch file. That:

1. Adds `! {FS}` effects and capability budget consumption to logically pure reads.
2. Creates race/collision hazards when parallel executions share a scratch directory.
3. Cannot run in WASM/browser hosts where no filesystem exists — the same host gap `ailang#644` fixed for archive generation.

## Design Decisions

Settling the open questions raised in the triage report:

1. **Representation:** Base64 `string` in and out, matching `readEntryBytes`, `buildArchive`, and `buildArchiveWithBytes`. This composes directly with `readEntryBytes` and `buildArchive*` without forcing callers to convert through `std/bytes` on every call.
2. **Naming:** Exact names requested by `ple-harness` where specified, plus consistent `*From` suffixes for the remaining read/fold counterparts:
   - `listEntriesBytes(data: string) -> Result[[string], string]` (requested name)
   - `readEntryFrom(data: string, entry: string) -> Result[string, string]` (UTF-8 counterpart of `readEntry`)
   - `readEntryBytesFrom(data: string, entry: string) -> Result[string, string]` (requested name; base64 counterpart of `readEntryBytes`)
   - `scanFoldFrom[a](data: string, entry: string, tag: string, init: a, f: (a, XmlNode) -> a) -> Result[a, string]`
   - `scanFoldStepFrom[a](data: string, entry: string, tag: string, init: a, f: (a, XmlNode) -> FoldStep[a]) -> Result[a, string]`
3. **Scope:** Include `scanFoldFrom` and `scanFoldStepFrom`. The primary consumer (`selfcheck/pkg.ail` `loadWorkbook`) needs streaming XML folds over `xl/sharedStrings.xml` and sheet rows inside an in-memory `.xlsx`; shipping read-without-fold would leave the scratch-file workaround in place.
4. **Limits & Security:**
   - All five functions are `export pure func` (`IsPure: true`, `Effect: ""`) — no FS capability needed.
   - `openZipBytesReader` enforces `zipMaxArchiveContentSize` (100 MB, existing `var` in `zip_memory.go`) on decoded archive bytes, with a pre-decode fast-fail (`len(dataB64) > zipMaxArchiveContentSize*2`) to reject absurdly large inputs before allocating while still allowing line-wrapped base64.
   - `listEntriesBytes` shares `listZipEntries` with `listEntries`, enforcing `zipMaxEntries` (10,000 entries).
   - `readEntryFrom`, `readEntryBytesFrom`, `scanFoldFrom`, and `scanFoldStepFrom` reject `entry` containing `".."` before opening the archive, matching their FS siblings.
   - `readEntryFrom` and `readEntryBytesFrom` share `findAndReadZipEntry` / `readZipEntry`, enforcing `zipMaxDecompressedSize` (100 MB per entry).
   - Invalid base64, corrupt ZIP bytes, missing entries, and oversized archives always return `Err(message)` — never panic.
5. **Bytecode VM & Strict-Bytecode Parity:**
   - **Do NOT touch `internal/bytecode/effect_names.go` indices `0..63`.** These are pure builtins, not effect builtins.
   - `_zip_listEntriesBytes`, `_zip_readEntryFrom`, and `_zip_readEntryBytesFrom` have monomorphic scalar/list/Result signatures, so `bytecode.AdaptedBuiltinNames` (`#1447`) automatically adapts them to `OpBuiltinCall` with zero `BC001` evaluator-only entries under `--bytecode --strict-bytecode`.
   - `_zip_xml_scanFoldFrom` and `_zip_xml_scanFoldStepFrom` are polymorphic HOFs accepting `init: a` and closure arguments (`FnCallerN`), so `bytecode.AdaptReason` classifies them as `ReasonPolymorphic` (returning on the first unadaptable parameter, matching `_xml_parseFoldStep`). They are added to `unportedPure` in `internal/vm/builtin_coverage_test.go`, matching `_zip_xml_scanFold` / `_zip_xml_scanFoldStep` (which are also excluded from native VM dispatch because they require `FnCallerN`).

## Files Changed

- `internal/builtins/zip.go` — extract shared `listZipEntries`, `findZipEntry`, and `readZipEntryByName` helpers.
- `internal/builtins/zip_xml.go` — extract shared `scanZipEntryFold` and `scanZipEntryFoldStep` helpers.
- `internal/builtins/zip_read_memory.go` — new file implementing `openZipBytesReader` and the 5 pure in-memory builtins.
- `internal/builtins/zip_read_memory_test.go` — unit, error-branch, limit, and determinism tests.
- `std/zip.ail` — export `listEntriesBytes`, `readEntryFrom`, `readEntryBytesFrom`, `scanFoldFrom`, `scanFoldStepFrom`.
- `internal/vm/builtin_coverage_test.go` — record `__zip_xml_scanFoldFrom` and `__zip_xml_scanFoldStepFrom` under `unportedPure` with `bytecode.ReasonClosure`.
- `internal/pipeline/testdata/builtin_types.golden` — regenerate snapshot for the 5 new builtin signatures.
- `internal/runner/zip_strict_bytecode_test.go` — add `TestStdZipMemoryRead_StrictBytecodeParity` and `TestStdZipMemoryScanFold_PureEndToEnd`.

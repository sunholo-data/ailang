### Fixed — `std/string.substring` quadratic scan on ASCII and UTF-8 strings

- Replaced the per-call full-string `isASCII` scan and `[]rune(str)` allocation in both `internal/builtins/string.go` (`strSliceImpl`) and `internal/vm/builtins_string.go` (`builtinStrSlice`) with a shared, race-free, bounded 8-entry rune-offset checkpoint cache (`internal/strutil.SliceRunes`).
- Repeated `substring(s, i, i+1)` scans over the same string (`>64` bytes, `<=16 MiB`) now run in `O(n)` instead of `O(n^2)` for both ASCII and multi-byte UTF-8 while keeping exact `[]rune` clamping (`#2745`) and invalid-UTF-8 `U+FFFD` replacement semantics.
- One-off slices avoid building an index and run in a single zero-allocation pass for valid UTF-8.

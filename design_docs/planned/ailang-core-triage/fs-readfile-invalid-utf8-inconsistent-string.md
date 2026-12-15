# fs.readFile silently passes invalid UTF-8 through; rune ops and byte ops disagree on it

- **Date**: 2026-12-15
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `readBytes|read_bytes`, `utf` in design_docs/, `dxf|windows-1252`, `readFile` in std/ and internal/, `m-dx-utf8-string-ops`, ailang-core-backlog.md for utf/FFFD
- **Estimate**: omitted (design-doc recommendation)

## Why

Verified repro at HEAD `5e6ece482` is sound; I confirmed the mechanism in the code:

- `internal/effects/fs.go` (`fsReadFile`) returns `&eval.StringValue{Value: string(content)}` — a raw Go conversion that keeps the invalid byte (0xB0) in the string. No UTF-8 validation or decode step.
- `internal/builtins/string.go` (`_str_find`) uses `strings.Index`, so `contains` is a **byte** search — it cannot see a byte-level 0xB0 as U+FFFD.
- `internal/builtins/string.go` (`_str_upper`, `strings.ToUpper`) and `internal/builtins/string_char.go` (`_str_charCode`, `runeAt`) are **rune-decoding** ops: Go's decoder yields `utf8.RuneError` (U+FFFD) for the invalid byte, and `toUpper` re-encodes that into a real 3-byte U+FFFD.

So the language's implicit model is "AILANG strings are Go strings that may contain invalid UTF-8; rune ops substitute U+FFFD, byte ops don't." The rune-substitution half is clearly intentional — `string_char.go` even has a comment that `runeAt` must reproduce `utf8.RuneError` byte-for-byte as a semantics guarantee. The gap is that **readFile never validates**, so a program holding a file's text cannot ask "was this valid UTF-8?" without the `toUpper` round-trip hack. Any fix lands on a stable public surface (`std/fs.readFile` is `StabilityStable` since v0.2.0) and interacts with every rune/byte op, so it is not a two-line change.

Existing coverage: `design_docs/implemented/v0_10_0/m-dx-utf8-string-ops.md` fixed byte/rune **index** mismatches (`_str_find` byte offsets) — related, not overlapping. It does not rule on readFile's encoding behavior. `design_docs/planned/ailang-core-backlog.md`: no matching entry. Terms searched: `readBytes|read_bytes`, `utf`, `dxf|windows-1252`, `readFile` — nothing else rules on this.

## Rubric

Row 3 fires: the report itself names multiple acceptable models — (a) readFile decodes invalid bytes to U+FFFD, (b) readFile returns an error/Result for invalid UTF-8, (c) a `readBytes` + explicit decode path. Row 4 also fires: `readFile` semantics are a public, stable std surface; choosing a model is a semantics decision someone could disagree with. Either row alone → design-doc.

Note: the "AILANG Parse" DXF parser (pre-R2007 Windows-1252 files) referenced in the report is external to this repo; the workaround `contains(toUpper(s), "\u{fffd}")` is its user-side symptom, not code to change here.

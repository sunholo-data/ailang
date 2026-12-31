### Changed — IMP010 typed, abbreviation-first import suggestions (#2922)

`IMP010` ("symbol not exported by") now ranks strict-prefix abbreviations (2+ chars) ahead of Levenshtein ties and renders up to 4 candidate suggestions with their type signatures from the producer's export table (loader, linker, and REPL).

- `import std/json (ji)` now suggests `jint` (`int -> Json`) first instead of `ja`, alongside typed close siblings (`also close: ...`).
- Non-stdlib user modules now receive ranked, typed suggestions instead of a bare `IMP010` error.
- `errors.Report.Data["suggestions"]` carries the sorted candidate list for machine consumers while preserving the `did you mean 'X'?` prefix contract used by `quickfix` / `ailang check --fix`.

# Parse errors need a source excerpt and a targeted hint for `,`/`=>` after an early `}`

- **Date**: 2026-12-09
- **Class**: feature (diagnostic quality; the parser's errors are correct but unactionable for this failure shape)
- **Recommend**: design-doc
- **Searched**: `PAR_NO_PREFIX_PARSE`, `noPrefixParseFnError`, `source excerpt`, `caret`, `excerpt|caret|error-quality` across `design_docs/`; prior triage rows under `ailang-core-triage/`
- **Estimate**: part 2 alone ~10–15 lines in `internal/parser/parser_error.go`; part 1 spans the parser, loader rendering, and every `parser.New` construction site — well over `DIRECT_FIX_MAX_LINES`=2 / `DIRECT_FIX_MAX_FILES`=1

## Why

Repro verified first-party on this checkout: a nested `match` with one extra `}` closing the outer match one line early produces exactly the reported output — `PAR_NO_PREFIX_PARSE ... unexpected token in expression: ,` then `=>`, both with only the generic "This token cannot start an expression" suggestion, and no source context showing the stray `}` on the preceding line. The cost claim is credible: this is the same blind-rewrite failure shape that motivated M-AILANG-ERROR-QUALITY (the in-code precedent for targeted hints, e.g. `PAR016` for `|`, added after gemma thrashed 17+ turns on `dense_operator_program`).

The report's hook site holds: `noPrefixParseFnError` (`internal/parser/parser_error.go:188`; the report's `:262` lands inside its delimiter-hint block, which already special-cases `RBRACE`/`RPAREN`/`RBRACKET`). One correction: the token is `lexer.FARROW`, not `FATARROW` (`internal/lexer/token.go:85`). The hint half alone would be a mechanical extension of that block — but it exceeds the 2-line direct-fix budget, and the excerpt half is a real design decision, not a patch:

1. **The parser never sees the source text.** `parser.New(l *lexer.Lexer)` (`internal/parser/parser.go:83`) holds only tokens; `ParserError` carries `Pos`/`NearToken` but no lines. Rendering an excerpt requires either threading source into the parser (touching every `parser.New` call site: `internal/pipeline/pipeline_single.go:89`, `internal/loader`, `internal/repl` ×2, `internal/vm/std_adt.go:30`) or rendering at the loader's `ParseErrors.Error()` (`internal/loader/loader.go:789`), which does have the file. Multiple acceptable mechanisms (row 3), more than one file (row 5).
2. **It interacts with an already-planned policy.** `design_docs/planned/m-parser-error-cascade-suppression.md` (§Prominence, "Context surviving around the primary") already reserves "the source line" as primary-error context that suppression must not edit. The excerpt should be designed against that ruling — presumably primary-only, coded as part of (or a rider to) that doc's implementation — not bolted on per-error, or it re-creates the cascade noise the suppression policy exists to kill.

No existing doc rules on the excerpt or the `,`/`=>` hint specifically (searched; none found — the closest prior triage rows, `ai-deadline-and-named-test-roundtrip.md` and `mcp-files-0.1.0-friction-batch.md`, cover different `PAR_NO_PREFIX_PARSE` root causes: source-strip brace leaks and printer bugs, not diagnostic rendering). Genuine gap, design-doc warranted; the eval evidence (12 wasted turns on `config_file_parser`) is exactly the demand signal the designer should start from.

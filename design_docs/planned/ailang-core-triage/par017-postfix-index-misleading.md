# Misleading PAR017 cascade on postfix subscript `r[0]` inside `{ }` block: add PAR_POSTFIX_INDEX hint

- **Date**: 2026-12-09
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `PAR017`, `postfix`, `x[i]`/`PAR_POSTFIX_INDEX`, `charAt|substring|indexing` across `design_docs/` and `docs/` — none found. PAR017 appears in `design_docs/v1-mission.md` (line 1990, historical acceptance fixtures) and `design_docs/implemented/v0_61_0/m-agent-diagnostics-ergonomics.md`, but neither covers postfix-index detection; the `v0_61_0` ergonomics doc's diagnostic pattern is the closest precedent for how a new PAR code should be specced.
- **Estimate**: ~40–80 lines across `internal/parser/parser_expr.go` (or `parser_literals.go`), `internal/parser/parser_error.go` / diag registry, and `internal/diag/footgun_fixtures_test.go` + parser tests

**Repro verified on this checkout** (AILANG v1.0.0, commit 32083c8): a `let first = r[0];` inside an `else { ... }` block yields `expected ; or }, got [`, a false PAR017 blaming `;` "not in expression-body functions" (the body IS a block), and a trailing `PAR_NO_PREFIX_PARSE` on the closing `}`. Mechanism confirmed: `LBRACKET` is registered prefix-only (`internal/parser/parser.go:101`, list literal) with no infix slot, so `parseExpression` stops at `r`, and the block-statement loop at `internal/parser/parser_literals.go:684` (`expected ; or }, got %s`) aborts the block with `return nil`, so the line-5 `;` is re-examined out of block context and misreported by the PAR017 handler in `internal/parser/parser_error.go:208-232`. The reporter's analysis is accurate.

**Why design-doc, not direct-fix.** The report proposes a genuinely good fix (dedicated `PAR_POSTFIX_INDEX` diagnostic naming `charAt`/`substring`/`nth`/`nthOr`/`get`, consuming through the matching `]` so the enclosing block survives), but it is not a ≤2-line change and it embeds several decisions a reviewer could reasonably make differently:

1. **Where to hook**: an infix-check at primary-expression level (`parseExpression` peek after primary), inside the block-statement loop alongside the `expected ; or }` branch, or as a new arm in the `noPrefixParseError` handler — each has different cascade behavior and different coverage of non-block contexts (e.g. `= r[0]` in an expression-body function).
2. **Error vs recover**: consuming through the matching `]` is error-recovery behavior that must respect the repo's no-silent-fallbacks posture — the diagnostic must still be a hard parse error, and the consume-to-`]` logic needs to handle nesting (`xs[ys[0]]`) and unterminated `[` (EOF) without eating the enclosing block.
3. **Scope of the surface**: a new PAR code becomes part of the diagnosed public error surface (`internal/diag/footgun_fixtures_test.go` pins codes; goldens/tests may shift), and the hint text hard-codes the recommended stdlib helpers — which should be cross-checked against the actual `std/string`, `std/list`, `std/array` exports so the hint doesn't itself name a non-existent helper (report hasn't verified `charAt` exists under that name).
4. **Alternative remedy**: the root friction (small models writing Python/JS-style `s[0]`) could also be addressed by teaching the prompt (`ailang prompt` teaching text) rather than only the parser, or both — that split is a deliberate choice worth a doc.

This is a high-value DX fix (verified from held-out Round 7.2 traces on a core benchmark task) and the report already did the locating work; the remaining content is diagnostics design, which is what the design-doc lane is for.

- **Suggested doc seed**: `m-par-postfix-index-diagnostic.md` — spec the hook site, the PAR_POSTFIX_INDEX code + hint text (with verified stdlib helper names), the consume-through-`]` recovery rules (nesting, EOF, non-block contexts), and fixture tests asserting no cascading PAR017/PAR_NO_PREFIX_PARSE (mirror of the `internal/diag/footgun_fixtures_test.go` import-placement pattern at line 434).

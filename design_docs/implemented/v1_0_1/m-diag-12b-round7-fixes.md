# M-DIAG-12B-ROUND7: Six Diagnostic Fixes from Gemma 4 12B Round 7.2 Evals

**Status**: Implemented
**Target**: v1.0.1 (landed in 2be61ef62, after the v1.0.0 tag)
**Priority**: P1 (High — directly eliminates multi-turn agent failure loops measured in Round 7.2 held-out core evals)
**Estimated**: 0.5 day
**Dependencies**: None (all 6 are diagnostic/error-recovery improvements; no language semantics changes)
**Source**: 6 reports from `finetune-round7` (Gemma 4 12B g2c) in `ailang-core` inbox (`inbox_1796819217968_d0b19e0c`, `inbox_1796819184572_d0380e46`, `inbox_1796819177669_004d94aa`, `inbox_1796808768137_e8d21d02`, `inbox_1796808760572_789a353f`, `inbox_1796808754152_900b91c0`)

---

## Problem Statement

Round 7.2 held-out core evaluation traces (Gemma 4 12B g2c under 2k compact prompts) identified 6 recurring diagnostic blind spots where AILANG's error messages either mislead the agent or omit the one-step fix, burning 10–57 turns per task:

1. **Matching `Ok`/`Some` on a plain non-ADT scrutinee** (`pipeline` t2, 57 turns): `M-MATCH-ADT-XCHECK` (`internal/types/typechecker_patterns.go:196`) only fires when the scrutinee is *another* ADT. When matching `Ok(line)` on `readLine() -> string`, it falls back to bare `cannot unify Result[a4, a5] with string`, causing the model to toggle between `Ok` and `Some` instead of using the unwrapped value directly.
2. **`PAR_NO_PREFIX_PARSE` on stray `,` / `=>` + missing source excerpt** (`config_file_parser`, 12 turns): An extra `}` closing a `match` one line early causes `PAR_NO_PREFIX_PARSE` on `,` and `=>` with generic `"This token cannot start an expression"` and no source snippet, leaving the agent blind to the extra `}` on the previous line.
3. **Misleading `PAR017` on postfix subscript `r[0]` inside `{ ... }` block** (`contract_roman_numeral`): `parser_literals.go:684` aborts block parsing (`return nil`) when `peekToken == LBRACKET`, causing the trailing `;` to be parsed outside block context and emit a false `PAR017` claiming `;` is invalid in expression-body functions, with no hint naming AILANG's indexing helpers.
4. **`IMP010` `closestByWordOverlap` false suggestions** (`contract_roman_numeral` + eval logs): `import std/string (stringLength)` suggests `stringToFloat` instead of `length` (module-name echo `"string"` ties `"length"` and wins the length-diff tie-breaker), and `import std/string (stripPrefix)` suggests `floatToStr` (asymmetric `len(ww) >= 4` check matches 5-char `"strip"` against 3-char `"str"`).
5. **Undefined variable `fst`/`snd` has no tuple destructuring hint** (`merge_sort` t2): Since there is no `std/tuple`, `importHint` returns `""` and the model gets a bare `undefined variable: fst` without being told to use `let (a, b) = pair in ...` or `match pair { (a, b) => ... }`.
6. **List pattern (`c :: rest`) on `string` has no `chars` hint** (#1 recurring type error across 57-benchmark harvest: `balanced_parens`, `contract_rle_roundtrip`): Fails with bare `type unification failed at [list pattern]: cannot unify string with [a2]` instead of pointing to `std/string (chars)`.

---

## Goals

- **Primary Goal**: Convert all 6 dead-end or misleading diagnostics into one-step actionable hints with zero language semantics changes and zero regressions on valid AILANG programs.
- **Success Metrics**:
  - All 6 exact reproducers from `finetune-round7` produce the targeted actionable diagnostic.
  - No false positives on valid AILANG programs (`make test-core` passes 100%).
  - `make check-boundaries` and `make lint` remain green.

---

## Verification Log

| # | Claim | Verification Method | Result |
|---|---|---|---|
| V1 | `PAR_POSTFIX_INDEX` is unallocated | `grep -rn "PAR_POSTFIX_INDEX" internal/ cmd/` | Confirmed — 0 hits |
| V2 | `lexer.Lexer` retains normalized source `input string` | Read `internal/lexer/lexer.go:11-24` | Confirmed — `l.input` is stored on `Lexer`, so `Parser` (`p.l`) already has source text without changing `parser.New` call sites |
| V3 | `[` is never a valid same-line infix expression operator | `grep -n "LBRACKET" internal/parser/*.go` + read `internal/parser/parser_func.go:451-456` | Confirmed — `LBRACKET` is registered only as prefix (`parseListLiteral`); `#[...]` is handled by `HASH` prefix; `tests [...]` / `requires [...]` are keyword-led in `parseFuncDecl`; types are in `parseType` |
| V4 | Suggested stdlib helpers in #3 and #6 exist | `grep -nE "export (pure )?func (charAt\|substring\|nth\|nthOr\|get\|chars)\b" std/string.ail std/list.ail std/array.ail` | Confirmed — `std/string.ail`: `substring:16`, `chars:82`, `charAt:174`; `std/list.ail`: `nth:130`, `nthOr:145`; `std/array.ail`: `get:60` |
| V5 | `NewMatchForeignConstructorError` only fires when `scrutineeADTName(scrutType) != ""` | Read `internal/types/typechecker_patterns.go:196-210` | Confirmed |
| V6 | `closestByWordOverlap` has module-echo tie and asymmetric `len(ww) >= 4` check | Read `internal/importhint/importhint.go:187-217` | Confirmed — line 206 checks `len(ww) >= 4` without `len(ew) >= 4`, and `modID` is not passed into `closestExport` |
| V7 | `importHint` has `preludeImports` map and returns `""` for `fst`/`snd` | Read `internal/types/import_hint.go:16-47` | Confirmed |
| V8 | List pattern adds `Path: []string{"list pattern"}` constraint formatted in `unifyFailure` | Read `internal/types/typechecker_patterns.go:369-373` and `internal/types/ambiguous_ctor_cause.go:75-81` | Confirmed |

---

## Solution Design

### Fix 1: Plain Non-ADT Scrutinee Hint for `Option`/`Result` Constructors (`internal/types/`)
- **Files**: `internal/types/typechecker_patterns.go`, `internal/types/errors.go`
- **Mechanism**: In `checkPattern`'s `*core.ConstructorPattern` branch (right after the existing `if scrutADT := tc.scrutineeADTName(scrutType)` check at line 196), when `adtTypeName == "Option" || adtTypeName == "Result"` and `scrutType` is a concrete non-ADT type (e.g., `TCon` like `string`/`int`/`float`/`bool`/`bytes`/`()`, `*TList`, `*TRecord`, `*TTuple`, or `*TApp` whose head is not an ADT and not a type var — never firing on `*TVar`/`*TVar2` polymorphic scrutinees):
  - Return a `*TypeCheckError` (or `NewMatchPlainScrutineeError`) naming the constructor, expected ADT, and concrete scrutinee type, plus:
    `"the matched expression already has plain type <T> (not Option or Result); bind or use the value directly without Ok(...)/Some(...) wrapping"`
- **Why pre-empt at `checkPattern` rather than string-appending in `unifyFailure`**: Mirrors `M-MATCH-ADT-XCHECK` directly, avoids polymorphic false positives (fresh `TVar2` falls through to constraint solving as before), and fails fast with a structured `TypeCheckError`.

### Fix 2: `PAR_NO_PREFIX_PARSE` `,`/`=>` Hint + 3-Line Primary Source Excerpt (`internal/lexer/`, `internal/parser/`)
- **Files**: `internal/lexer/lexer.go`, `internal/parser/parser_error.go`
- **Mechanism**:
  1. Add `(l *Lexer) FormatSourceWindow(line, col int) string` in `internal/lexer/lexer.go` that renders a compact 3-line window (`line-1`, `line`, caret `^` at `col`, `line+1`) with line numbers. Returns `""` if `line <= 0` or `l == nil` or `l.input == ""`.
  2. Add `SourceExcerpt string` to `ParserError` in `internal/parser/parser_error.go` and render it in `ParserError.Error()` right after the header line when non-empty.
  3. In `(p *Parser) Errors() []error`, lazily populate `SourceExcerpt` on the **first** `*ParserError` only (if `p.l != nil` and `pe.SourceExcerpt == ""`), preserving compactness on secondary/cascade errors per `design_docs/planned/m-parser-error-cascade-suppression.md`.
  4. In `noPrefixParseFnError` (`internal/parser/parser_error.go:262`), add a case for `lexer.COMMA` and `lexer.FARROW`:
     `"Unexpected \",\" or \"=>\" outside a match/call/list — check whether an extra \"}\" on the preceding line closed an outer match or block early."`

### Fix 3: `PAR_POSTFIX_INDEX` Diagnostic + Recovery on Same-Line `expr[...]` (`internal/parser/`)
- **Files**: `internal/parser/parser.go`, `internal/parser/parser_expr.go`, `internal/parser/parser_error.go`
- **Mechanism**:
  1. Register `lexer.LBRACKET` as an infix parse function `p.parsePostfixIndexError` at `CALL` precedence (or check same-line `LBRACKET` inside `parseInfixTail` so newline-separated `[1, 2]` block statements are NEVER treated as postfix indexing).
  2. **Crucial disambiguation**: In `parseInfixTail` (just like `LPAREN` / `UNIT` already breaks on newline at `parser_expr.go`), only trigger `parsePostfixIndexError` when `p.peekToken.Line == p.curToken.Line` (same-line `[`). A `[` on a new line breaks out of `parseInfixTail` so newline-separated block statements starting with `[1, 2]` continue to work identically.
  3. `parsePostfixIndexError(left ast.Expr) ast.Expr` emits `NewSuggestionError("PAR_POSTFIX_INDEX", ...)` with message `"postfix indexing/slicing with '[...]' is not supported in AILANG"` and suggestion:
     `"AILANG has no postfix x[i] indexing or x[a..b] slicing — use charAt(s, i) or substring(s, start, end) from std/string, nth(xs, i) / nthOr(xs, i, default) from std/list, or get(arr, i) from std/array"`
  4. Recovery: consume tokens from `[` through the matching `]` (tracking nested `[` depth, stopping safely at `EOF` or `RBRACE`/`SEMICOLON` if unclosed), leaving `p.curToken` at `]` (or the delimiter before `}` / `;`) and returning `left` so the enclosing `{ ... }` block continues parsing cleanly without cascading false `PAR017` / `PAR_NO_PREFIX_PARSE`.

### Fix 4: `IMP010` `closestByWordOverlap` Module-Echo & Asymmetric Prefix Fixes (`internal/importhint/`)
- **Files**: `internal/importhint/importhint.go`, `internal/importhint/importhint_test.go`
- **Mechanism**:
  1. Pass `modID` into `closestExportWithMod(want, modID string, exports []string)` (keeping `Closest(want, candidates)` passing `""` for callers like `TC_MATCH_001`).
  2. Extract `modBare := strings.ToLower(strings.TrimPrefix(modID, "std/"))`. In `closestByWordOverlap(want, modBare string, exports []string)`:
     - Require `len(ww) >= 4 && len(ew) >= 4` on the prefix-match branch (line 206), preventing `"strip"` (5) from matching `"str"` (3) in `floatToStr`.
     - Down-weight exact/prefix matches where `ww == modBare` (e.g., `"string"` in `std/string`, `"list"` in `std/list`, `"json"` in `std/json`) to a minimal tie-breaking weight (e.g. `1`) instead of `len(ww)*2`, so substantive words like `"length"` (12) decisively beat module-echo `"string"` (1), and an export that matches *only* the module name (`stringToFloat` for `stringLength` when `"length"` is present) loses to `length`.

### Fix 5: Foreign-Idiom Hint for `fst`/`snd` (`internal/types/`)
- **Files**: `internal/types/import_hint.go`, `internal/types/import_hint_test.go`
- **Mechanism**: Add a small `foreignIdiomHints` map in `internal/types/import_hint.go` checked inside `importHint(name)` right after `preludeImports` (and before `ImportSuggester == nil` early return, so it works even in unit tests without `ImportSuggester` wired):
  - `"fst"`, `"snd"` → `" — AILANG has no fst/snd; unpack tuples with `let (a, b) = pair in ...` or `match pair { (a, b) => ... }`"`

### Fix 6: List Pattern on `string` -> `std/string (chars)` Hint (`internal/types/`)
- **Files**: `internal/types/ambiguous_ctor_cause.go`, `internal/types/typechecker_patterns_test.go` (or new test file)
- **Mechanism**: In `unifyFailure(eq TypeEq, sub Substitution, err error)` (`internal/types/ambiguous_ctor_cause.go:75`), after building `failure` and checking `explainCtorFailure`:
  - Check if `eq.Path` contains `"list pattern"` and the substituted `eq.Left` / `eq.Right` pair is `string` (`TCon{Name: "string"}`) vs list (`*TList` or `TApp` with `"list"`).
  - If so, wrap with:
    `"%w — strings are not lists; convert with `import std/string (chars)` and match `chars(s) { ... }` (or use `charAt` / `substring`)"`
  - Using `unifyFailure` (after substitution is applied) ensures this fires even when the scrutinee's `string` type is inferred via constraints rather than annotated on the parameter.

---

## Conflict Surface Analysis

| Position Extended | Other Valid Constructs in Same Position | Disambiguation | Must-Keep Working Fixtures |
|---|---|---|---|
| `parseInfixTail` on `lexer.LBRACKET` (Fix 3) | Newline-separated list literal statement inside `{ ... }` block (e.g., `let x = 1\n[x, 2]`); array literal `#[1, 2]`; `tests [...]` / `properties [...]` / `requires [...]` / `ensures [...]` after func header; list patterns `[a, b]` | Only fires in expression `parseInfixTail` when `p.peekToken.Line == p.curToken.Line`; `#[` is prefix `HASH`; contract/test blocks are parsed in `parseFuncDecl`; patterns are in `parsePattern` | `examples/runnable/lists.ail`, `internal/parser/par020_block_semicolon_test.go`, `internal/parser/parser_literals_test.go` |
| `Parser.Errors()` attaching `SourceExcerpt` (Fix 2) | Existing parser error tests asserting exact or substring error strings | Appended as a separate indented source block on the first `*ParserError` only; preserves `CODE at file:line:col: msg` prefix and `Suggestion:` / `Did you mean` lines | All existing `internal/parser/*_test.go` and `internal/loader/parse_errors_test.go` |
| `checkPattern` `*core.ConstructorPattern` (Fix 1) | Polymorphic scrutinee (`TVar`/`TVar2`), ADT-vs-ADT mismatch (`M-MATCH-ADT-XCHECK`), type aliases (`type MyOpt = Option[int]`) | Runs only when `scrutineeADTName(scrutType) == ""` AND `scrutType` is a concrete non-ADT type (never `*TVar`/`*TVar2`, and after alias expansion via `expandAlias`) | `internal/types/match_adt_xcheck_test.go`, `examples/runnable/adt_option.ail` |
| `unifyFailure` on `"list pattern"` (Fix 6) | Any other list-pattern unification failure (e.g., `int` vs `[a]`) | Only appends hint when one side is `string` and the other is a list type | Existing `internal/types/*_test.go` |
| `importHint` on `fst`/`snd` (Fix 5) | Local variable or imported function named `fst`/`snd` | `importHint` is ONLY called when variable lookup has already failed (`undefined variable`) | Existing `internal/types/*_test.go` |

---

## Axiom Compliance

- **A1 (Determinism)**: +1 — All 6 diagnostics are pure, deterministic functions of AST/tokens/types/exports.
- **A3 (Effect Transparency)**: 0 — No effect changes.
- **A4 (Explicit Capabilities)**: 0 — No capability changes.
- **A7 (Machines First)**: +2 — Directly reduces 12B agent failure loops from 12–57 turns to 1-step self-corrections.
- **Net Score**: **+3** (no violations).

---

## Success Criteria

- [x] Fix 1: `match readLine() { Ok(line) => line, Err(_) => "" }` reports plain type `string` unwrap hint without breaking polymorphic or ADT-vs-ADT matches.
- [x] Fix 2: Stray `,` / `=>` after extra `}` prints a 3-line source excerpt with caret on the primary error and the early-close `}` hint.
- [x] Fix 3: `let first = r[0];` inside `{ ... }` emits `PAR_POSTFIX_INDEX` naming `charAt`/`substring`/`nth`/`nthOr`/`get` and does NOT emit false `PAR017` or `PAR_NO_PREFIX_PARSE`.
- [x] Fix 4: `import std/string (stringLength)` suggests `length` (not `stringToFloat`); `import std/string (stripPrefix)` gives no misleading `floatToStr` suggestion.
- [x] Fix 5: `fst(p)` / `snd(p)` suggests `let (a, b) = pair in ...` / `match pair { (a, b) => ... }`.
- [x] Fix 6: `match s { "" => 0, c :: rest => 1 }` suggests `import std/string (chars)` and `chars(s)`.
- [x] `go test` on all modified packages, `make build`, `go vet`, and `make check-boundaries` pass.

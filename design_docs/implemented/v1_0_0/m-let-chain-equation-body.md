# M-LET-CHAIN-EQUATION-BODY: Newline-Separated `let` Chains in `=` Bodies

**Status**: Implemented on dev for rc.5 (option A). Mark asked 2026-12-03 for the fixes Luna tripped on to go into rc.5, which settles D1 = A; the round-2 answers were not re-reviewed by the quorum. Evidence: V17.
**Target**: v1.0.0 (a parser change on the error path today; small, so it can land before the final tag)
**Priority**: P1
**Estimated**: 1 day, plus a `make downstream-check` run
**Dependencies**: none. Completes [M-SYNTAX-AI-FORGIVING](../../implemented/v0_30_0/m-syntax-ai-forgiving.md) R1/R2 for the one form they left out.
**Created**: 2026-12-03, from the v1.0.0 benchmark anchor ([m-v1-benchmark-baseline-curation.md](../../planned/v1_0_0/m-v1-benchmark-baseline-curation.md) V18, V19)
**Routing lane**: AILANG fix (parser)

## Problem Statement

Models write an equation-form function body as a newline-separated `let` chain without `in`:

```ailang-invalid
pure func intersection(old: Line, fresh: Line) -> float =
  let numerator = …
  let denominator = logDiffExp(old.logM, fresh.logM)
  numerator - denominator
```

This is the newline version of a form AILANG already accepts twice over:

| Form | Today (rc.4) |
|---|---|
| `{ let x = … ⏎ let y = … ⏎ x - y }` (block body, newline separators) | ✓ R2 (V3, case F) |
| `= let x = …; let y = …; x - y` (`=` body, `;` separators) | ✓ R1 (V3, case L) |
| `= let x = … in let y = … in x - y` (expression style) | ✓ (V3, case G) |
| `= let x = … ⏎ let y = … ⏎ x - y` (`=` body, newline separators) | ✗ **this doc** |

What happens today (V1, V2): `parseLetExpression` finds no `in` and returns a `Let` whose `Body` is nil. That
ends the function, because `parseEquationBody` only continues past a `;`. Every following line is then parsed
at module level: the `let`s become module bindings and the final expression fires `MOD017` ("top-level
expression"). Its advice, "move it into a func", is wrong; the line already is in one.

**Measured cost** (rc.4, standard mode, V4): 3 of the 16 AILANG compile errors in the v1.0.0 anchor runs,
across 2 models (GPT-6 Luna `cp_60166`, `parse_prec_climb`; GLM 5.3 Flash `intent_annotated_solver`, stage 1).
Both of Luna's were cells Python passed, and they are most of why Luna scores 23/28 on stretch in AILANG
against 28/28 in Python. The teaching prompt states the rule ("With `=` bodies, use `in`", §Let Bindings)
and documents the reverse `= {` trap, so this is not a teaching gap: models know the rule and write the
newline form anyway.

## Goals

**Primary goal:** the newline-separated `let` chain in an `=` body means what the model meant, the same as its
`;` and `{ }` spellings.

**Success metrics:**
- The 3 measured failures no longer stop at the `let` chain: each reaches its next diagnostic, and `parse_prec_climb` passes once its one missing import is added (TST-LETCHAIN-05). The let-chain fix alone does **not** turn them into passes: all three also omit a stdlib import (`length`, `nth`, `chars`; V14). Recovery needs this fix **and** the repair turn on unrecognised compiler errors (`TOOLCHAIN_ERROR`, landed with this doc's evidence run), which quotes the import diagnostic back to the model.
- Every currently valid program keeps its meaning: corpus AST diff unchanged, `make downstream-check` reports no difference (TST-LETCHAIN-06, -07).
- Where the form still cannot be accepted, the error names the `let` and gives the right fix (TST-LETCHAIN-04).

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Parse-time only |
| A2: Replayability | 0 | No runtime change |
| A3: Effect Legibility | 0 | Effects unchanged; the body is the same AST as the `;` form |
| A4: Explicit Authority | 0 | No capability change |
| A5: Bounded Verification | 0 | Type checking unchanged |
| A6: Safe Concurrency | 0 | n/a |
| A7: Machines First | +1 | Removes a measured model failure; `fmt` still emits one canonical form (block body, V6) |
| A8: Minimal Syntax | +1 | Removes an asymmetry: "statements separate by `;` or newline" now holds in both body forms, as R1/R2 intended |
| A9: Cost Visibility | 0 | n/a |
| A10: Composability | 0 | n/a |
| A11: Structured Failure | +1 | The residual case gets a precise, located diagnostic instead of a misleading `MOD017` |
| A12: System Boundary | 0 | n/a |

**Net score: +3.** No −1 on A1/A3/A4/A7.

## High-Impact Decisions

| Decision | Why it matters | Owner | Kind | Impact |
|---|---|---|---|---|
| D1: **Accept** the newline chain (option A) or only **diagnose** it (option B) | A changes the parse of one form that has no valid meaning today except in one corner case (Conflict Surface row 4); B keeps the parse and fixes only the message | human | design | med |

### Design Freeze
- [ ] D1: option A (recommended) or option B

## Solution Design

### Option A (recommended): continue the `=` body after a dangling `let`

In `parseEquationBody` (`internal/parser/parser_func.go`), the statement loop today continues only on `;`.
Add one condition: after a **root** statement of the body that is itself a `Let` / `LetRec` / `LetPattern`
with a nil `Body` (a **dangling let**; try-lets are `ast.Let` with `IsTry`, V10), continue when
`p.peekStartsNewlineBlockStatement() && !p.peekIsDeclBoundary()`. The predicate does **not** walk through
`Body`: a mixed chain `let x = … in let y = …` is out of scope, because its `in`-scoped `x` is invisible to
the next statement in every body form today (V15), so continuing would only trade `MOD017` for
"undefined variable".

The rule, exactly:

1. **Continue** while the last root statement ends in a dangling let and the next token is a statement
   starter on a later line that is not a declaration boundary.
2. **No continuation consumed** (the next token is a boundary or EOF): unchanged. A lone dangling let
   still types as `()` (V3 case I).
3. **Continuation consumed and the body ends in a dangling let** (e.g. `-> () = let x = 1 ⏎ let k = 5`,
   V3 case M): accepted, returning `()`, exactly as the `;` form (V11 case N) and a `{ }` block (V16 case S)
   already do. This is the one meaning change (Conflict Surface row 4): `k` becomes local to `f`. It is
   observable only if something outside `f` names `k`, which then fails loudly as an undefined variable;
   an `export` on the next line is a declaration boundary and stops the continuation.
4. **Dangling let followed by a later-line token that is neither a starter nor a boundary** (e.g. an
   anonymous `func (`, V12 case Q): `PAR_LET_NEEDS_IN`, replacing today's `PAR_UNEXPECTED_TOKEN`.

Only root statements are inspected. A dangling let inside an `if`/`else` branch is already handled by the
branch parser today and runs correctly (V13 case O), so the trigger never fires for it.

- `peekStartsNewlineBlockStatement` is R2's existing test: the next token is on a later line **and** is an
  unambiguous statement starter (`let`, `letrec`, `if`, `match`, identifier, literal, `(`/`{`/`[`). It is
  line-based, not column-based, so this adds no indentation sensitivity.
- `peekIsDeclBoundary` is R1's existing test (`export`, `type`, `import`, `extern`, `@`, `pure`, `func IDENT`, EOF).
- The resulting AST is the same `ast.Block` R1 produces for the `;` form, so elaboration, typing and both
  engines see nothing new (V3 case L runs to the right answer today).

The trigger is deliberately narrow: **only after a dangling let.** A normal `= expr` body followed by a
newline and a module-level `let` is unchanged, so `func f() = e ⏎ let k = 5` still binds `k` at module level.

### Option B: diagnose only

Keep the parse. In the same place, when the body ends in a dangling let and the next token is a non-boundary
statement starter on a later line, record `PAR_LET_NEEDS_IN` (unallocated, V5) at the `let`:

> `let numerator` in the `=` body of `func intersection` (54:3) has no `in`, so the lines after it are not part
> of the function. Fix: drop the `=` and wrap the body in `{ … }` (one `let` per line), or end each `let` with `in`.

and add a `check --fix` rewrite (drop `=`, wrap in braces) alongside the existing `= {` rewrite in
`internal/quickfix/quickfix.go`.

### Common to both
- Option A still needs the diagnostic for what it cannot accept: a dangling let followed by something that is
  neither a statement starter nor a boundary. That is a parse error today; it becomes `PAR_LET_NEEDS_IN`.
- One row in the teaching prompt's trap list only under option B (under A the form is valid, and `fmt`
  rewrites it to a block, V6).

### Conflict Surface

1. **Position extended:** the token after a dangling-let statement in an `=` body, on a later line.
2. **Constructs that live there today:**

   | # | Construct after the function | Today | Option A | Option B |
   |---|---|---|---|---|
   | 1 | Next declaration (`func`, `pure func`, `export`, `type`, `import`, `@`, EOF) | ends the body | unchanged (boundary) | unchanged |
   | 2 | Indented `let` / expression continuing the body (the trap) | `MOD017` or silent module lets | **accepted as body** | `PAR_LET_NEEDS_IN` |
   | 3 | Module-level `let` after a **non-dangling** body (`= e ⏎ let k = 5`) | module binding | unchanged (trigger needs a dangling let) | unchanged |
   | 4 | Module-level `let` after a **dangling** body (`-> () = ⏎ let x = … ⏎ let k = 5`, V3 case M) | compiles: `f` returns `()`, `k` is a module binding | `k` joins `f`'s body (rule 3, same as `;`/`{ }`); a later reference to `k` fails as undefined | `PAR_LET_NEEDS_IN` |
   | 5 | Anonymous `func (` on the line after a dangling let (V12 case Q) | `PAR_UNEXPECTED_TOKEN` at module level (`func` then `(`) | `PAR_LET_NEEDS_IN` (rule 4; error to better error) | `PAR_LET_NEEDS_IN` |
   | 6 | Multi-line expression (`= 1 ⏎ + 2`) | one expression | unchanged (an operator is not a statement starter) | unchanged |
   | 7 | Dangling let inside an `if`/`else` branch (V13 case O) | accepted by the branch parser; runs correctly | unchanged (root statement is the `if`) | unchanged |

3. **Disambiguation:** R2's line test plus R1's boundary set, gated on the dangling-let predicate. No new lookahead.
4. **Programs that must still work:** `examples/` and `std/` through `TestCorpusASTDiff` (`internal/parser/corpus_astdiff_test.go`);
   the existing R1/R2 tests in `internal/parser/syntax_ai_forgiving_test.go`; V3 cases F, G, K and L.
5. **Intentional changes:** row 4 (`k` re-scoped into `f`, matching the `;` and `{ }` forms) and row 5 (one
   error becomes a clearer one). A function whose `=` body is a bare `let` without `in` has no use except returning `()`. The
   repo has **zero** such functions in 1,162 `.ail` files (V7, scanner proven on positives), so none followed by
   a module-level `let`. Downstream corpora are checked by `make downstream-check` (TST-LETCHAIN-07).

### Files to Modify/Create

- `internal/parser/parser_func.go` — `parseEquationBody` continuation + `endsInDanglingLet` helper (~30 LOC; file is 579 lines)
- `internal/parser/syntax_ai_forgiving_test.go` — TST-LETCHAIN-01..04 (~90 LOC)
- `internal/errors/codes.go` — `PAR_LET_NEEDS_IN` registry row (~3 LOC)
- `internal/quickfix/quickfix.go` — option B only: the wrap-in-braces rewrite (~40 LOC)
- `examples/let_chain_equation_body.ail` — the accepted form, with an inline test
- `changelogs/unreleased/<date>-let-chain-equation-body.md`

## Examples

Accepted under option A, equal in meaning and in `fmt` output to the `{ }` form:

```ailang-invalid
pure func f(a: int, b: int) -> int =
  let x = a + 1
  let y = b * 2
  x - y
-- fmt writes: pure func f(a: int, b: int) -> int { let x = a + 1 ⏎ let y = b * 2 ⏎ x - y }
```

Unchanged (row 3): `func g() -> int = 1` followed by `let k = 5` at module level still binds `k`.

## Success Criteria

- [ ] The V3 cases A–E parse to the same AST as their `;` spelling (option A) or report `PAR_LET_NEEDS_IN` at the `let` (option B) (TST-LETCHAIN-01, -02, -04)
- [ ] Rows 1, 3, 6 and 7 of the Conflict Surface are unchanged (TST-LETCHAIN-03); rows 4 and 5 change exactly as stated (TST-LETCHAIN-04)
- [ ] The three banked failures run to their expected output on the new binary (TST-LETCHAIN-05)
- [ ] Corpus AST diff and downstream check unchanged (TST-LETCHAIN-06, -07)
- [ ] Evaluator and strict VM agree on the example (TST-LETCHAIN-08)

## Testing Strategy

| ID | Level | Given | When | Then |
|---|---|---|---|---|
| TST-LETCHAIN-01 | unit | `= let x = … ⏎ let y = … ⏎ x - y` | parse | AST equals the `;` form (A) |
| TST-LETCHAIN-02 | unit | V3 cases A, C, D, E and P (single let, `in` then dangling, call last, tuple let, `letrec`) and a try-let `let x = e?` | parse | as 01 (A) / `PAR_LET_NEEDS_IN` (B) |
| TST-LETCHAIN-03 | unit | rows 1, 3, 6 and 7 of the Conflict Surface, and a lone dangling let before a boundary (case I) | parse/run | AST identical to rc.4; case O still prints 5 for `f(-3, 4)` |
| TST-LETCHAIN-04 | unit | rule 3 (case M) and rule 4 (case Q) | parse | case M: same AST as its `;` spelling, and a sibling function that names `k` fails as undefined; case Q: `PAR_LET_NEEDS_IN` at the `let`, naming the function |
| TST-LETCHAIN-05 | integration | banked code of `cp_60166`, `parse_prec_climb` (Luna) and `intent_annotated_solver` (GLM Flash, stage 1) | `ailang check` | no `MOD017`; the first error is the missing-import diagnostic (V14). With `import std/string (chars)` added, `parse_prec_climb` prints the expected stdout |
| TST-LETCHAIN-06 | regression | `examples/`, `std/` | `TestCorpusASTDiff` | no diff |
| TST-LETCHAIN-07 | regression | downstream corpora | `make downstream-check` | no difference vs rc.4 |
| TST-LETCHAIN-08 | parity | `examples/let_chain_equation_body.ail` | evaluator and strict VM | same output; `make verify-examples` green |

## Non-Goals

- Changing R1's `;` form or block bodies. Rule 3 matches them rather than diverging (V11, V16).
- Mixed chains (`let x = … in let y = …` then a newline); broken in every form today (V15).

- Newline separators in `=` bodies in general (`= e1 ⏎ e2`). Only the dangling-let case is unambiguous; the
  general case collides with Conflict Surface row 3.
- Changing `MOD017` itself. Its message is right for real top-level expressions.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| A downstream program relies on row 4 | Low | Zero in-repo instances (V7); `make downstream-check` gate (TST-LETCHAIN-07) |
| The predicate misses a let form (e.g. a try-let `let x = e?`) | Med | `endsInDanglingLet` walks `Let`, `LetRec`, `LetPattern`; TST-LETCHAIN-02 covers the tuple form; add a try-let case |
| Module-level try-let rewrite (`isModuleTopLevelLet`) interacts | Low | That path needs `curDecl == ""`, which is false inside a function body (V2) |
| The fix is credited with passes it does not produce | Med | TST-LETCHAIN-05 asserts the *next* error, not a pass; the measured recovery path is this fix plus the `TOOLCHAIN_ERROR` repair turn (V14) |

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | A `let` without `in` yields a `Let` with nil `Body` | read `parseLetExpression`, `internal/parser/parser_expr.go:125-201` | Confirmed: `Body` is set only on the `IN` branch |
| V2 | `=` bodies continue only past `;`; module-level try-let rewrite is gated on `curDecl == ""` | read `parseEquationBody` and `peekIsDeclBoundary` (`parser_func.go:502-560`); `isModuleTopLevelLet` (`parser_try_let.go:31`) | Confirmed |
| V3 | Behaviour on rc.4 (`ailang check`/`run`, scratch binary first on PATH) | cases A–M in a scratch module | A–E: `MOD017` on the last line. F (block), G (`in`), K (module let), L (`;` body, runs → `-4`) compile. H (lone let, `-> int`): `() vs int`. I (lone let, `-> ()`) compiles. M (dangling unit body then module `let k`) compiles and runs |
| V4 | 3 of 16 rc.4 AILANG compile errors are this pattern | re-checked every banked rc.4 compile error with the rc.4 binary | `MOD017` ×3: Luna `cp_60166`, `parse_prec_climb`; GLM Flash `intent_annotated_solver` (stage 1) |
| V5 | `PAR_LET_NEEDS_IN` is unallocated | `grep -rn "LET_NEEDS_IN" internal cmd docs/docs` | No hits (`PAR_LET_PATTERN`, `PAR_LET_TUPLE` exist and are different) |
| V6 | `fmt` canonicalizes a `;`-sequence `=` body to a block body | `ailang fmt` on case L | Confirmed: emits `{ let x = … ⏎ let y = … ⏎ x - y }` |
| V7 | No repo `.ail` file has an `=` body that is a dangling let | scanner over `git ls-files '*.ail'` (1,162 files), proven on a positive set (detects the Luna code and a lone-let body) | 0 dangling-let bodies |
| V8 | R2's newline test exists and is line-based | read `peekStartsNewlineBlockStatement`, `parser_func.go:424-443` | Confirmed: `peekToken.Line > curToken.Line` plus statement-starter set |
| V10 | `letrec`, pattern-let and try-let leave `Body` nil without `in` | read `parseLetRecExpression` (`parser_expr.go:240-252`), `parseLetPatternWithTry` (`parser_try_let.go:118-130`); try-let is `ast.Let` with `IsTry` set by `parseLetRHS`, rewritten only on the module-top-level path | Confirmed: `Body` is set only on the `IN` branch in all three; V3 case P (`letrec` without `in`) gives the same `MOD017` |
| V11 | R1's `;` form accepts a body ending in a dangling let | case N: `-> () = let x = 1; let k = 5` on rc.4 | Compiles and runs, prints `()`: `k` is function-local there. Hence rule 3 refuses the newline version instead of re-scoping silently |
| V12 | An anonymous `func (` after a dangling let is a module-level parse error today | case Q on rc.4 | `PAR_UNEXPECTED_TOKEN … expected next token to be IDENT, got (`. The earlier draft's "inside the body" was wrong (quorum round 1, `oc-glm-5-3`) |
| V13 | A dangling-let chain inside an `else` branch already works | case O: `if a > 0 then a else let y = b ⏎ y + 1` on rc.4 | Runs: `f(3, 4)` → 3, `f(-3, 4)` → 5. The branch parser consumes it; root-only inspection leaves it alone |
| V14 | What the 3 measured programs hit once the let chain is fixed | rewrote each dangling-let `=` body to a block body (scratch `to_block.py`), ran on rc.4, then added the named import | All three next fail on a missing stdlib import: `cp_60166` → `nth`, then `length`; `parse_prec_climb` → `chars`, then **passes**; GLM `intent_annotated_solver` → `length`. Across all 16 rc.4 AILANG compile errors, an undefined stdlib name appears in 7 |
| V15 | A mixed chain (`in` then a dangling let) cannot see its `in`-scoped name from the next statement, in any form | cases R (`;` form) and T (block form) on rc.4 | Both: `undefined variable: x`. Out of scope; the predicate is root-only |
| V16 | A block body ending in a dangling let is accepted | case S: `-> () { let x = 1 ⏎ let k = 5 }` on rc.4 | Compiles, runs, prints `()`. So `;` and `{ }` agree; rule 3 follows them |
| V17 | Option A implemented and measured | `internal/parser/parser_func.go` (`isDanglingLet`, `peekIsTopLevelDeclStart`, continuation in `parseEquationBody`); `let_chain_equation_body_test.go`; `examples/let_chain_equation_body.ail` | TST-LETCHAIN-01..04 pass and fail when the continuation is disabled (mutation, scratch copy); unchanged-position tests still pass under the mutation, as they should. `make test-core` and the full parser package (incl. `TestCorpusASTDiff`) pass. TST-08: evaluator, `--bytecode` and `--strict-bytecode` print the same output. V3 cases A, B, D, E, F, G, K, P and row 3 give their expected values; Q reports `PAR_LET_NEEDS_IN` first. Luna rerun on its 5 failed AILANG benchmarks × 3 trials, dev build with this fix + `TOOLCHAIN_ERROR` repair + fixed task prompts ($0.09): 10/15 (rc.4: 0/5); `parse_prec_climb` 3/3, `cp_60166` 1/3 (no `MOD017` in any of the 15 runs; its failures are an `IMP010` import of `show` and a wrong answer). TST-05/-07 (banked programs end-to-end, `downstream-check`) not run |
| V9 | The teaching prompt already states the rule | `ailang prompt` (rc.4) | §Let Bindings: "Inside `{ }` blocks, one `let` per line (no `in`). With `=` bodies, use `in`." |

## Quorum

Trigger 1 fires (D1 is a design-freeze item).

**Round 1 (2026-12-03, $0.22): BLOCKED**, 3 of 3 seated reviewers. All objections accepted:
- `gemini-4-carbon`: TST-LETCHAIN-05 assumed the let chain was the only error, and nested/try-let forms were
  unverified. True: each program has a second error (V14); the goal and test now say so. Nested forms are
  already handled (V13); `letrec`/pattern/try-let verified (V10).
- `oc-glm-5-3`: Conflict Surface row 5 was wrong (an anonymous `func (` is a parse error today, not part of the
  body). Corrected from a measurement (V12) and given its own rule (rule 4).
- `oc-kimi-k3`: the rule did not say what happens when the continuation itself ends in a dangling let; the
  `;` form silently re-scopes (V11). Rule 3 now refuses it loudly.

**Round 2 (2026-12-03, $0.22): BLOCKED** again, 3 of 3. The re-quorum-once guardrail is spent, so the doc goes
to the human; every round-2 objection was then answered by a measurement, **not re-reviewed**:
- `gemini-4-carbon`: case C (`in`, then a dangling let) would put `x` out of scope. True in every form (V15);
  the predicate is now root-only and case C is a Non-Goal.
- `oc-glm-5-3`: Success Criteria listed row 5 as unchanged while rule 4 changes it. Fixed (rows 1, 3, 6, 7
  unchanged; rows 4, 5 change as stated).
- `oc-kimi-k3`: rule 3's error made a third behaviour where `;` and `{ }` both accept (V16). Rule 3 now matches
  them; the re-scoping is observable only as a loud undefined-variable error.

## Related Documents

- [M-SYNTAX-AI-FORGIVING](../../implemented/v0_30_0/m-syntax-ai-forgiving.md) — R1 (`;` in `=` bodies) and R2 (newline in blocks); this doc closes the combination they left
- [M-PARSER-BLOCK-LET-SEPARATOR](../../planned/v0_30_0/m-parser-block-let-separator.md) — parked, different trap (separator after a block-RHS `let` inside `{ }`)
- [M-V1-BENCHMARK-BASELINE](../../planned/v1_0_0/m-v1-benchmark-baseline-curation.md) — the evidence (V18, V19)

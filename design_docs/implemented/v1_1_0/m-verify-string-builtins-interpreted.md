# M-VERIFY-STRING-BUILTINS-INTERPRETED: Sound Axioms & Bounded Encodings for String Builtins and Per-Character Invariants

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — enables Z3 to refute buggy case-folding and string-scanning contracts instead of returning `inconclusive`)
**Estimated**: ~14 hours (2 milestones)
**Source**: `inbox_1797286404026_a0a19e47` (2026-12-14, cli)
**Dependencies**:
- `internal/smt/codegen_string_extra.go` (implemented — `stringUF`, `stringFacts`)
- `internal/smt/codegen_quantifier.go` (implemented — `forall i: lo..hi => body`)
- `internal/smt/verify.go:435-454` (`uninterpretedInconclusive` + `replayInconclusive`)

## Problem

`internal/smt/codegen_string_extra.go` encodes `toLower`, `toUpper`, `trim`, `split`, `chars`, `join`, `repeat`, and `replace` as uninterpreted functions (`useUninterpreted`). While a correct contract can still verify when its proof only needs length preservation, any **wrong** implementation (or contract mutant) causes Z3 to return a spurious model (e.g. `$str_lower("a") = "Z"`). Because `len(encResult.Uninterpreted) > 0`, `verify.go:435-437` downgrades the `sat` result to `inconclusive`, and witness replay (`replayInconclusive`) fails to confirm the spurious model on the real Go runtime.

Measured on v1.0.0 with a repeated-word scanner (`isLetter(c) = toLower(c) != toUpper(c)`, words compared with `toLower`): **every mutant** of the scanner's pair test came back `inconclusive` rather than `counterexample`, so mutants could only be killed by unit tests.

A second limit compounds it: self-recursion over string indices is unrolled to a bounded depth (`@verify(depth: N)`, max 10), so a property of every character of a word ("all characters in `[a, b)` are letters") cannot be proved for arbitrary-length words via recursion.

## Current Code & Gaps

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`):

- **`internal/builtins/string.go:457,501`**:
  - `_str_upper` calls Go's `strings.ToUpper(str)` and `_str_lower` calls `strings.ToLower(str)`.
  - Both perform **1:1 rune-by-rune mapping** (`unicode.ToUpper(r)` / `unicode.ToLower(r)`), so for every valid UTF-8 string `s`:
    - `length(toLower(s)) == length(s)` and `length(toUpper(s)) == length(s)`
    - `toLower(toLower(s)) == toLower(s)` and `toUpper(toUpper(s)) == toUpper(s)`
    - `substring(toLower(s), i, j) == toLower(substring(s, i, j))` and `charAt(toLower(s), i) == toLower(charAt(s, i))` (and same for `toUpper`)
    - `toLower("") == ""` and `toUpper("") == ""`
    - On ASCII codepoints (`0 <= c <= 127`), `toLower` maps `65..90` (`'A'..'Z'`) to `c + 32` and fixes all other ASCII runes; `toUpper` maps `97..122` (`'a'..'z'`) to `c - 32` and fixes all other ASCII runes.
- **`internal/smt/codegen_string_extra.go:130-177`**:
  - `stringFacts` currently emits **only** `(= (str.len ($str_lower s)) (str.len s))` for `strLower`/`strUpper`.
  - No idempotence, no empty-string identity, no `charAt`/`substring` commutation, and no ASCII character mapping.
  - `strTrim` has `(str.contains s r)` and `(<= (str.len r) (str.len s))`, but lacks idempotence (`trim(trim(s)) == trim(s)`) and `trim("") == ""`.
  - `strChars` has only `(= (seq.len r) (str.len s))`, lacking the element-wise relation `(= (seq.nth r i) (str.at s i))`.
- **`internal/smt/codegen_quantifier.go`**:
  - `forall i: a..b => P(charAt(s, i))` already encodes to `(forall ((i Int)) (=> (and (>= i a) (< i b)) P[(str.at s i)]))`.
  - However, `forall` inside `ensures` lacks documented patterns and end-to-end tests combining `charAt(s, i)` with `toLower`/`toUpper` (and relates to #1955).

## Design

### Milestone 1: Sound Algebraic & ASCII Pointwise Axioms (`internal/smt/codegen_string_extra.go`)

Strengthen `stringFacts` (and emit once-per-declaration quantified axioms when `$str_lower` / `$str_upper` / `$str_trim` / `$str_chars` are declared) while keeping every axiom **100% sound** with respect to Go's runtime semantics:

1. **Case-folding algebraic facts (`$str_lower`, `$str_upper`)**:
   - Length preservation (existing): `(= (str.len ($str_lower s)) (str.len s))`
   - Empty string: `(= ($str_lower "") "")`, `(= ($str_upper "") "")`
   - Idempotence: `(= ($str_lower ($str_lower s)) ($str_lower s))`, `(= ($str_upper ($str_upper s)) ($str_upper s))`
   - Cross-idempotence: `(= ($str_lower ($str_upper s)) ($str_lower s))` — wait: **verify Unicode soundness first!** (Some Unicode titlecase/ligature or Kelvin/long-s runes like `\u212A` `'K'` or `\u017F` `'ſ'` satisfy `ToLower(ToUpper(r)) == ToLower(r)`? Actually `unicode.ToUpper('\u017F') == 'S'`, `unicode.ToLower('S') == 's'`, whereas `unicode.ToLower('\u017F') == '\u017F'`! So **do NOT emit** cross-idempotence unconditionally — only same-function idempotence `ToLower(ToLower(r)) == ToLower(r)`, which holds for all Go `unicode.ToLower` / `unicode.ToUpper` runes; verify with an exhaustive Go unit test over `[0..0x10FFFF]`!).
   - Substring / `charAt` commutation (sound because Go's `strings.ToLower`/`ToUpper` is strictly 1:1 rune-by-rune):
     - For any call `($str_lower (str.substr s i n))` or `(str.at ($str_lower s) i)`, emit pointwise commutation:
       ```smt2
       (forall ((s String) (i Int))
         (=> (and (<= 0 i) (< i (str.len s)))
             (= (str.at ($str_lower s) i) ($str_lower (str.at s i)))))
       ```
     - Triggered via SMT pattern `:pattern ((str.at ($str_lower s) i))` to prevent quantifier-instantiation blowup.
2. **Exact ASCII single-character axiom (`$str_lower`, `$str_upper`)**:
   - Note that Z3's `str.to_code` is exact on `[0, 0x2FFFF]` (which strictly contains ASCII `[0, 127]`). Emit a triggered single-char axiom for ASCII runes:
     ```smt2
     (forall ((c String))
       (! (=> (and (= (str.len c) 1) (<= 0 (str.to_code c)) (<= (str.to_code c) 127))
              (= ($str_lower c)
                 (ite (and (<= 65 (str.to_code c)) (<= (str.to_code c) 90))
                      (str.from_code (+ (str.to_code c) 32))
                      c)))
          :pattern (($str_lower c))))
     ```
     and symmetrically for `$str_upper` (`97..122` → `-32`).
   - **Why this fixes mutant refutation**: When a contract like `isLetter(c) = toLower(c) != toUpper(c)` is mutated, Z3 can no longer invent `$str_lower("a") = "Z"`; it picks a genuine ASCII witness (e.g. `"a"`, `"0"`, `"A"`) that **replays cleanly** in `replayInconclusive` and is promoted from `inconclusive` to `counterexample`!
3. **`trim`, `chars`, and `replace` facts**:
   - `trim`: add `(= ($str_trim "") "")` and idempotence `(= ($str_trim ($str_trim s)) ($str_trim s))`.
   - `chars`: add element relation `(forall ((i Int)) (=> (and (<= 0 i) (< i (str.len s))) (= (seq.nth r i) (str.at s i))))`.
   - `replace`: keep existing safe facts (Z3's `str.replace_all` caused `unknown`, so stay uninterpreted + add `(=> (= s "") (=> (not (= old "")) (= r "")))`).
4. **Timeout / `unknown` guard**:
   - Quantified axioms on strings can occasionally push Z3 to `unknown` on complex formulas. Keep `:pattern` triggers tight, and verify with the full `internal/smt` + `cmd/ailang` test suite that no existing verified contract regresses to `unknown` or slows down beyond the 5s per-function timeout.

### Milestone 2: Unbounded Per-Character Properties via `forall` over Positions

Document and verify the unbounded per-character quantifier pattern:

```ailang
ensures {
  forall i: a..b => isLetter(charAt(s, i))
}
```

- Verify `forall i: a..b => P(charAt(s, i))` works in both `requires` and `ensures` (closing the gap noted alongside #1955) when `P` is a first-order helper (such as `isLetter(c) = toLower(c) != toUpper(c)` or `charCode(c) >= 65 && charCode(c) <= 90`).
- Ensure `encodable.go` and `callee_resolver.go` resolve user helpers called inside `forall` bodies in `ensures`.
- Add runnable contract examples and E2E tests proving both valid invariants (`verified`) and mutated invariants (`counterexample` via ASCII witness replay).

## Implementation Plan

### Milestone 1: String Builtin Axioms & Soundness Proof Test
- `internal/smt/codegen_string_extra.go`: add algebraic axioms (empty, idempotence) and triggered ASCII single-char axioms for `$str_lower`/`$str_upper`, plus `trim`/`chars`/`replace` facts.
- `internal/smt/codegen_string_extra_test.go`:
  - Exhaustive Go soundness test over all valid Unicode runes `0..0x10FFFF` confirming every emitted axiom holds for Go's `strings.ToLower` / `strings.ToUpper` / `strings.TrimSpace`.
  - Z3 refutation tests showing buggy `isLetter` / case-folding contracts produce `counterexample` (via witness replay) instead of `inconclusive`.

### Milestone 2: Per-Character `forall` in `requires`/`ensures`
- `internal/smt/codegen_quantifier.go` & `internal/smt/verify_encode.go`: verify helper resolution inside `forall` contract bodies.
- `cmd/ailang/verify_string_builtins_e2e_test.go`: E2E tests for `toLower`/`toUpper` mutant refutation and `forall i: a..b => isLetter(charAt(s, i))`.
- Update `docs/docs/guides/contracts.md` (or verification guide) with the unbounded per-character `forall` pattern.

## Acceptance Criteria

- Exhaustive rune test (`0..0x10FFFF`) passes for every emitted `toLower`/`toUpper` axiom (zero unsoundness).
- A buggy `isLetter(c)` or case-insensitive word-comparison mutant returns `counterexample` (not `inconclusive`).
- `forall i: a..b => isLetter(charAt(s, i))` verifies without hitting `@verify(depth:)` recursion limits.
- Zero regressions in existing `internal/smt` and `cmd/ailang` verify tests (no new `unknown` or timeouts).

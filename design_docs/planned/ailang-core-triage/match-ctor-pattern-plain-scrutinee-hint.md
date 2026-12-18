# Constructor patterns for Option/Result against a plain scrutinee type give a bare "cannot unify" instead of the M-MATCH-ADT-XCHECK-style hint

- **Date**: 2026-12-27 (shift fact sf-1, from Round 7.2 held-out core eval trace g2c, pipeline Trial 2, 57 turns)
- **Class**: bug (diagnostic-quality defect; no wrong semantics — the error is correct but useless)
- **Recommend**: design-doc
- **Searched**: `match-adt-xcheck`, `foreign constructor`, `scrutinee`, `cannot unify`, `constructor pattern`, `error hint`/`diagnostic` over `design_docs/` (planned + implemented), plus `design_docs/planned/ailang-core-triage/` and `ailang-core-backlog.md`. Existing coverage found: `design_docs/implemented/v0_18_10/m-match-adt-xcheck.md` — but it rules only on the ADT-vs-ADT case (Result ctor on an Option scrutinee). No doc covers the ADT-ctor-vs-plain-type fallback; none found.
- **Estimate**: ~30–50 lines across `internal/types/errors.go`, `internal/types/typechecker_patterns.go` (+ `typechecker_ctor_scope.go`), and new/updated tests — exceeds DIRECT_FIX_MAX_LINES (2) and DIRECT_FIX_MAX_FILES (1), so design-doc by rows 5/6 of the rubric. Row 3 also applies: the report scopes the hint to Option/Result constructors only, and there is a second acceptable shape (new structured error kind vs appended suggestion on the unification error) — a choice a reviewer could disagree with.

**Repro (verified on this workspace's binary, v1.0.0 / commit 32083c8, `ailang check` rc=1):**

```ailang
module test/m
import std/io (readLine)
export func f() -> string ! {IO} =
  match readLine() {
    Ok(line) => line,
    Err(_) => ""
  }
```
→ `Error: type error in test/m (decl 0): type unification failed at [constructor pattern Ok (ADT type Result)]: cannot unify Result[α3, α4] with string`

## Reason

M-MATCH-ADT-XCHECK (v0.18.10) added a fast-fail that names both ADTs and their constructor lists — `NewMatchForeignConstructorError` (`internal/types/errors.go`, constructor at the site the report cites; the message-builder now lives at `errors.go:135`, hook at `internal/types/typechecker_patterns.go:196` and `internal/types/typechecker_ctor_scope.go:42`). Both hooks gate on `tc.scrutineeADTName(scrutType) != ""` (`internal/types/nominal_head.go`, `scrutineeADTName`), which returns `""` when the scrutinee is a plain non-ADT type (`string`, `int`, `float`, `bool`, list, record — confirmed by `nominal_head_test.go:73` asserting `""` for a non-ADT). So for `match readLine() { Ok(line) => ... }` the fast-fail never fires; the code falls through to the `TypeEq` constraint path (`typechecker_patterns.go`, "M-TAPP-FIX" block), and unification emits the bare `cannot unify Result[a, b] with string`.

Impact measured in evals: on pipeline Trial 2, g2c spun for 57 turns toggling between `Ok(line)` and `Some(line)` without learning that `std/io.readLine()` returns an unwrapped `string`. `std/string.find() -> int` hits the same wall. This is exactly the consumer the language is built for (A7/A11) — the fix is cheap relative to the 57-turn burn.

**Proposed fix (from the report, verbatim intent):** alongside `NewMatchForeignConstructorError`, when a constructor pattern of `Option[T]` or `Result[T, E]` is matched against a *concrete non-ADT* scrutinee type, append: `" — the matched expression already has plain type <T> (not Option or Result); bind or use the value directly without Ok(...)/Some(...) wrapping."`

## Why design-doc, not direct-fix

1. **Size**: detecting "concrete non-ADT" (TCon primitives vs unresolved TVars vs TApp/TList/TRecord) without regressing the documented conservative behaviour (polymorphic scrutinees must keep falling through), adding the message, and covering both hook sites is ~30–50 lines plus tests — over the direct-fix threshold.
2. **A real design choice**: scope to `Option`/`Result` only (report's proposal) vs any registered ADT constructor whose scrutinee is concretely non-ADT; and structured `TypeCheckError` kind (machine-readable, matches the M-MATCH-ADT-XCHECK precedent and A11) vs a plain string append. Either is defensible.
3. **Existing doc is adjacent but does not rule on this**: `m-match-adt-xcheck.md` explicitly designed for ADT-vs-ADT; extending its contract belongs in a doc that references it.

## Suggested doc inputs for the designer

- Precedent: `design_docs/implemented/v0_18_10/m-match-adt-xcheck.md` (error shape, suggestion field, LSP wiring) — extend, don't fork.
- Hook sites: `typechecker_patterns.go:196` block and `typechecker_ctor_scope.go:42`; both key off `scrutineeADTName` returning `""`.
- Trap to design around: unresolved TVars must still fall through (the existing comment says the check is deliberately conservative); `string.find() -> int` and record scrutinees should be in the test matrix.
- Error-text changes may touch goldens; check `goldens/` when scoping.

**TRIAGE_FILE:** `design_docs/planned/ailang-core-triage/match-ctor-pattern-plain-scrutinee-hint.md`
**RECOMMEND:** `design_docs/planned/ailang-core-triage/match-ctor-pattern-plain-scrutinee-hint.md`

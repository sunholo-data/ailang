# substring(s, a, b) with negative end panics the interpreter while verify proves `result == ""`

- **Date**: 2026-12-14
- **Class**: bug
- **Recommend**: direct-fix
- **Searched**: `substring`, `_str_slice`, `slice bounds`, `negative end`, `str.substr` across `design_docs/` (implemented + planned + archive) and all existing `ailang-core-triage/` rows — none found that rules on negative-end slicing. The four triage rows mentioning `substring` (`list-pattern-on-string-hint`, `par017-postfix-index-misleading`, `ai-transport-error-cause-masked`, `rt-rec-003-infinite-recursion-hint`) do so only incidentally. Nearest neighbour: `design_docs/planned/v1_0_0/m-v1-verification-honesty-and-semantic-decisions.md` rules on verify-proves-what-runtime-crashes for *shift* semantics (`1 << 64`, negative shift) but not for substring.
- **Estimate**: 2 lines in `internal/builtins/string.go` (plus regression tests in `internal/builtins/string_test.go`)
- **Issue**: https://github.com/sunholo-data/ailang/issues/2745

## Why

Mechanism confirmed in code (`strSliceImpl`, `internal/builtins/string.go`): both the ASCII fast path and the Unicode slow path clamp `start < 0`, `end > length`, and `start > end` — but never `end < 0`. When `end < 0`, the `start > end` clamp fires and sets `start` to the *negative* end, so the Go slice `str[-1:-1]` (or `runes[-5:-5]`) panics with slice-bounds-out-of-range. Reproduced on v1.0.0-134, rc.5, and origin/dev `248e9e11` per the report.

This is direct-fix, not design-doc, because the semantics decision row 3 would normally require is **already made in-repo, twice**:

1. The SMT verifier encodes `_str_slice(s, start, end)` as `(str.substr s start (- end start))` (`internal/smt/types.go:355`, `internal/smt/codegen_apps.go:255`), and SMT-LIB `str.substr` returns `""` for a non-positive length — so the verifier's model *is* the reporter's proposed fix. Clamping `end < 0 → 0` makes the runtime agree with the verifier instead of inventing new semantics; any alternative (error, panic) would diverge verify from runtime and reopen this exact class of finding.
2. The builtin's own metadata contract says "Indices are clamped to valid ranges" (`registerStringSlice`, same file).

The downstream blast radius (verify proves `requires b<0 ensures result == ""` for a function that then crashes at runtime; `ailang verify` exits 2 with no JSON when replaying the witness; `ailang test` aborts the run) is all downstream of the same root cause — once the clamp lands, witness replay evaluates `substring(s, 0, -1)` → `""` and passes. The S3 item (forall-in-ensures unevaluable by replay) is known issue #1955 and the reporter already commented there; not part of this fix.

Fix per report: `if end < 0 { end = 0 }` in both paths of `strSliceImpl`, plus tests for `(0, -1)` and `(2, -5)` asserting `""`. Optional one-word doc touch-up while there: the `end` param doc says "clamped to length if too large" and could add "clamped to 0 if negative" — cosmetic, not required for the estimate.

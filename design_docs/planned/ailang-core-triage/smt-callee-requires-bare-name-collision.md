# internal/smt: `requires_unchecked` resolves callees by bare name across loaded modules (`std/string.concat` vs `std/list.concat`)

- **Date**: 2026-12-24
- **Class**: bug (`D-6` Symbiosis porting evidence)
- **Recommend**: design-doc
- **Searched**: `resolves callees by bare name`, `requires_unchecked` across `internal/smt/`
- **Estimate**: ~30–60 lines in `internal/smt/` + unit test importing both `std/string (concat)` and `std/list (map)`

## Why

Found live via `ailang verify` (`AILANG v1.5.0`) on `tools/symbiosis_contract_linter/rules.ail` during Symbiosis Queue Item 9a (`D-6`).

`tools/symbiosis_contract_linter/rules.ail` imports `concat` **only** from `std/string` (`import std/string (..., concat, formatFixed, ...)`), while importing non-colliding helpers from `std/list` (`import std/list (all, any, drop, filter, ...)` — `std/list.concat` is **not** imported).

When `ailang verify tools/symbiosis_contract_linter/rules.ail` runs:
- Both `ensures` obligations in `rules.ail` (`classifyLintStatus`, `isSftRecordEligible`) verify (`2/2 verified`, `0 skipped`),
- **However**, `generateBodyMutations` (which calls `formatFixed(v + 9999.0, 1)`, `requires { decimals >= 0 && decimals <= 1000 }`) and `auditRecordToSftEpisodes` (which calls `isSftRecordEligible(...)`, `requires { verified >= 0 && counterexample >= 0 }`) emit `requires_unchecked` caveats:

```text
calls reaching formatFixed (directly or through a helper) were not checked against their requires:
Function "generateBodyMutations" uses an unencodable builtin: std/string.concat;
Function "generateBodyMutations" calls std/string.concat, but another loaded module (std/list) also defines "concat" and the verifier resolves callees by bare name;
Function "generateBodyMutations" calls "concat" whose signature uses an unencodable type "list[a]"
```

Because `std/string` and `std/list` both export `concat` (`length` has the same overlap across `std/string`, `std/list`, and `std/array`), resolving callees by bare name across all loaded modules rather than by the Core AST's module-qualified global reference causes false `requires_unchecked` bailouts (which under `ailang verify --strict` become hard exit-1 failures).

## Suggested fix

1. Key the SMT call-graph / callee-requires lookup on `(modulePath, funcName)` from the resolved Core `VarGlobal` reference rather than bare `funcName` when module provenance is present.
2. Add an SMT encoding for `std/string.concat` over literal/list string arguments (unrolling fixed list literals `[a, b, c]` to `(str.++ a b c)`), eliminating the `unencodable builtin: std/string.concat` bailout in string-formatting callers.

### Fixed — In-package test coverage for `internal/ast/test_body_hygiene.go` (#2867)

- Added `internal/ast/test_body_hygiene_test.go` covering `InterpolationHygieneError`, `UnreadableInterpolationHole`, `findUnreadableInHole`, `interpHygieneWalker`, `InterpolationParts`, `walkPatternBinders`, and the `test_body_nested.go` binder/inspection helpers directly inside `internal/ast`.
- Raises `internal/ast/test_body_hygiene.go` in-package statement coverage from 0.0% to 100.0% (overall `internal/ast` coverage 35.3% → 60.6%), covering all 26 `Expr` node arms, lexical binder scoping/shadowing rules, NFC normalization mismatch handling, and unhandled-node guards.

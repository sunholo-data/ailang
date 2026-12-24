### Fixed — `TC_ARITY_001` explains tuple-parameter function types `((A, B)) -> C` vs `(A, B) -> C` (2026-12-23)

- Updated `TC_ARITY_001` in `internal/types` (#2891) so that when an N-parameter function type
  `(A, B) -> C` is called or unified with 1 matching tuple `(A, B)` (including through type
  aliases or enclosing pattern bindings), the `Suggestion:` line explains that `(A, B) -> C` takes
  separate arguments and shows `((A, B)) -> C` for a single tuple parameter instead of blaming
  partial application.
- Added the symmetric hint when a single-tuple function `((A, B)) -> C` is called or unified with
  separate arguments, suggesting `f((a, b))` or `(A, B) -> C` instead of telling the caller to
  remove an extra argument.

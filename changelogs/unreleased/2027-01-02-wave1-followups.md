### Fixed — v1 wave 1 match-exhaustiveness and release-gate follow-ups (#2215)

- `ailang check --json` now always emits `"warnings": []` when empty (matching `"errors": []`) so machine consumers see a stable schema (`cmd/ailang/check_output.go`, `cmd/ailang/check_warnings.go`).
- `exhaust.Describe` now preserves excluded literal ranges nested inside tuple, constructor, list, and record witness patterns (e.g. `(_ (any int other than 0), true)` instead of `(_, true)`), while keeping `exhaust.Render` parseable surface syntax (`internal/types/exhaust/render.go`).
- VM `RT002` match-failure diagnostics now report function scrutinees as `function` instead of `closure`, matching the evaluator (`internal/vm/match_fail.go`).
- `tools/ci/require_checks.sh` now surfaces HTTP/API errors instead of discarding stderr, stops immediately on permanent HTTP 404/422 responses, and tests both `skipped` and API-error fail-closed paths in `tools/ci/test_require_checks.sh`.

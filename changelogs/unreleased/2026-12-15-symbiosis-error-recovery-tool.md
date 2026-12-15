### Added — Per-error-code recovery rate analyzer (Symbiosis Clause 3)

- Added zero-dependency Python 3 analyzer `tools/finetune/error_recovery_rate.py` for measuring per-error-code recovery rates across `eval-suite` JSONs, `ailang chains` JSON exports, and `motoko` / `pi` / Claude Code session JSONL transcripts without survivorship bias (failing and abandoned episodes are included).
- Covers all 14 error-code prefixes defined in `internal/errors/codes.go` plus an `UNCODED` fallback with normalized first-line sub-grouping, per-turn deduplication, Wilson 95% confidence intervals, `n >= 5` routing cutoff, and D-FT-23-compliant model stratification.
- Added unit test suite `tools/finetune/test_error_recovery_rate.py` (9 tests, including an automated sync check against `internal/errors/codes.go`).

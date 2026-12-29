### Fixed — verifier diagnostics for nested tuple patterns (2026-12-29)

When verification skips a tuple pattern inside a record, the reason now names the tuple pattern and its field instead of showing the compiler's Go type.

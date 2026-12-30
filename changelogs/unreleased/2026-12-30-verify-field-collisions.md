### Fixed — `ailang verify` rejects duplicate field selectors for the same type (2026-12-30)

The verifier used to accept any repeated SMT name starting with `$fld_`.
It now reports a verifier error before calling Z3 if two selectors share a
name and input type, or if a selector collides with another kind of symbol.
Different records and their newtype wrappers can still share field names.

See [M-VERIFY-SYMBOL-IDENTITY](../../design_docs/planned/m-verify-symbol-identity.md).

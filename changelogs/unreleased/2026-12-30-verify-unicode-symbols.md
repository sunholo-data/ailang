### Fixed — `ailang verify` quotes non-ASCII function and parameter names for Z3 (2026-12-30)

Z3 rejected generated symbols such as `$f_hé` and `$p_π` with “unexpected
character”. The verifier now quotes non-ASCII names beginning with `$` when
sending them to Z3 and removes those quotes from counterexample input names
for replay. String literals and comments are unchanged.

Part of [M-VERIFY-SYMBOL-IDENTITY, Stage 2](../../design_docs/planned/m-verify-symbol-identity.md).

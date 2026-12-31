### Fixed

- Stop advertising `invariant` as a Verification keyword in the active teaching prompt (`v0.16.21`) and reserved-keywords reference, remove the unreachable `ast.InvariantKind` / `core.InvariantKind` contract kinds and `ContractContext.CheckInvariant`, and report `PAR_INVARIANT_RESERVED` when `invariant` appears in contract position (pointing to `requires`/`ensures`) while keeping it reserved in the lexer (#2298).

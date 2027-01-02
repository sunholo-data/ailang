### Fixed — `ailang verify` qualifies function symbols by module (2026-12-30)

`ailang verify` previously refused to verify functions whenever two reachable
modules defined a function with the same bare name (e.g. `foo.clamp0` and
`bar.clamp0`, or a local `helper` shadowing an imported `helper`). The SMT
encoder now introduces an explicit `Symbol` type and qualifies imported
function, spec, requires, and facts symbols by module path (`$f_<module>.<name>`,
`$spec_<module>.<name>`, `$req_<module>.<name>`, `$facts_<module>.<name>`),
resolves every call strictly within its target module, and removes the
bare-name callee refusal gate.

Part of [M-VERIFY-SYMBOL-IDENTITY, Stage 2](../../design_docs/planned/m-verify-symbol-identity.md) (#3017).

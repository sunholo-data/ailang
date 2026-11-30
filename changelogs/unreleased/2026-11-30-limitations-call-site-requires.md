### Fixed — limitations name the real call-site `requires` gap

`docs/LIMITATIONS.md` and the site limitations page said `verify` never proves an uncontracted caller
meets a callee's `requires`, and cited `#2404`, an unrelated effect-row issue. Since `5a56d4c58`,
every call in a verified function (helpers included) is checked (`requires_violation`). The remaining
gap is narrower: a caller with no `ensures`, including a `requires`-only one, is skipped, so its calls
are unchecked. The stability table and the v1.0.0 roadmap now say the same.

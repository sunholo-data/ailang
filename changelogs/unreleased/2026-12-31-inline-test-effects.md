### Fixed — Inline test diagnostics explain declared effects (#3028)

`ailang test` now explains why a declared effect blocks even a case that skips the effect. The 1.0 upgrade guide shows how to test the decision in a pure helper and run the effectful caller separately.

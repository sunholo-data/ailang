### Fixed — Motoko harness comparisons could count a peer run more than once (2026-12-29)

`ailang-eval harness-kpi` now matches runs by benchmark, language, trial, seed and evaluation mode. A single pi or opencode result could previously contribute multiple wins or losses against Motoko runs with different seeds or modes. The three-way benchmark count now requires a matching run across all three harnesses. Detailed JSON pairs include the evaluation mode and nonzero seed.

See [Motoko mission row 23](../../design_docs/motoko-mission.md#queue).

### Added — `Clock`, `FS`, and `Net` parameterised effect modes (2026-12-23)

- Ported `Clock`, `FS`, and `Net` to the closed parameterised-effect schema (`design_docs/planned/v1_1_0/m-effect-clock-net-fs-modes.md`, Phase 5 of `M-EFFECT-REFINEMENT`):
  - `Clock`: `mode ∈ {wall, pinned}` (default `mode=wall`); `pinned` subsumes `wall` on the validation path, registers `deterministic` in `internal/replay`, uses virtual time when `AILANG_SEED` is provided, and fails loudly with `CLOCK_PINNED_NO_SEED` when unset.
  - `FS`: `mode ∈ {real, fixture}` (default `mode=real`); `fixture` subsumes `real`, registers `deterministic` in `internal/replay`, confines filesystem operations to `AILANG_FS_SANDBOX`, and fails loudly with `FS_FIXTURE_NO_SANDBOX` when no sandbox root is configured.
  - `Net`: `mode ∈ {live, recorded}` (default `mode=live`, composable with `scope=public`); `recorded` subsumes `live`, registers `deterministic` in `internal/replay`, and refuses live network fallback with `NET_RECORDED_NOT_SUPPORTED` until a recorded-response engine is configured.
- Wired non-default `Clock`, `FS`, and `Net` frame modes across both the tree-walking evaluator (`internal/eval`) and the bytecode VM (`internal/gen/lower`, `internal/bytecode`, `internal/vm`) for full `--strict-bytecode` parity while preserving byte-identical bare-effect stdlib interfaces.

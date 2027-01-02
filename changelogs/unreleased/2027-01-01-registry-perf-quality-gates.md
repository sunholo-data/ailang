### Added

- Static bytecode and kernel performance quality checks (`PUB032` refusal breakdown, `PUB040`–`PUB042`) in `ailang pkg quality` and `registry-validator` (`M-REGISTRY-PERF-QUALITY-GATES` Phases 1–2):
  - **`PUB032` refusal breakdown**: `ailang pkg quality` now statically inspects WASM numeric kernel eligibility (zero execution, zero WebAssembly instantiation) and surfaces grouped, count-sorted refusal categories (e.g. `CLOSURE`, `RECORD`, `EFFECT_MODE`) in both human output and `--json`.
  - **`PUB040` (`info`)**: Detects linear non-tail self-recursion via static bytecode inspection (`OpCall` / `OpCallDirect` vs `OpTailCall` / `OpTailCallDirect`), skipping multi-branch recursion and non-replaceable effect frames.
  - **`PUB041` (`warn`, blocks under `--strict`)**: Detects quadratic `acc ++ ...` / `concat(acc, ...)` accumulator updates in self-recursive functions and forwards `LIST_TAKE_AFTER_FLATMAP` pipeline warnings into `QualityReport.Perf`.
  - **`PUB042` (`info`)**: Flags exported self-recursive functions declaring external effects (`IO`, `Net`, `FS`, `AI`, `Process`, `Stream`) without an `@limit` budget.

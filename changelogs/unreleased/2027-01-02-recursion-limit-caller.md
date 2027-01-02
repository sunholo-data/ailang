### Fixed

- `RT_REC_003` (`max recursion depth exceeded`) now names the recursing function, its source file and line, and the first caller outside the recursive cycle on both the bytecode VM (including compiled WASM fallback) and `--evaluator`, while keeping `eval.ErrorText` path-free for program `Result` values (#2991).

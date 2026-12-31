### Fixed — `RT_REC_003` names the recursing function and caller (2026-12-31)

`RT_REC_003` (max recursion depth exceeded) now reports the recursing function with its source location and the first caller outside the recursion cycle (for example, `in deep.count (deep.ail:3), called from deep.helper (deep.ail:4)`) on both the bytecode VM and the tree-walking evaluator, including across cross-engine and dependency-module calls. Program data returned through `eval.ErrorText` continues to omit source places so `Err(...)` values remain engine- and path-independent (#2991).

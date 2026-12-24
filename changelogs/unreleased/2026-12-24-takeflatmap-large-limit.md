### Fixed — `takeFlatMap` crashed or used too much memory with a large limit (2026-12-24)

`std/list.takeFlatMap(n, f, xs)` reserved room for `n` results before it called `f`. A very large `n`
ended in a Go panic, and a merely large one reserved memory it did not need. Room is now reserved by
the length of `xs`. Affects every release since v0.10.0 on both engines, so `--evaluator` did not
help. `takeMap` was not affected.

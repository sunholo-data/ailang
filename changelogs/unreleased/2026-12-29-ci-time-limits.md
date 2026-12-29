### Fixed — CI failures from tight time limits (2026-12-29)

`vm-parity --tests` now allows 3 minutes for one file instead of 1, the type checker's work-budget test allows 90 seconds instead of 20, and lint allows 10 minutes instead of 5. These limits only catch hangs, and busy runners went past them, or close to them, without a bug.

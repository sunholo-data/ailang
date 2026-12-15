### Fixed — `ailang test` skips contract properties on effectful functions instead of failing them (#2588)

A property generated from `ensures` on a function such as `read(path) ! {FS}` ran in the pure test harness. It could never get its capability, so it always failed, and its hint pointed at `ailang test --caps FS`, a flag that does not exist.

It is now skipped with the new skip kind `effectful`. The reason names the capabilities and the two routes that do work: `ailang verify` to check the contract statically, and `ailang run --caps <effects>` to exercise it from an entry. Row variables (`! {e}`) and ghost effects (`Debug`) do not count as needing a capability. A suite in which nothing ran still reports `NO TESTS RAN` and exits 1.

### Fixed — a reserved keyword in a pattern names the keyword (#2751)

`let (a, exists, c) = ...` reported the generic `PAR_LET_PATTERN` ("only irrefutable tuple/record patterns…"), which sent the writer after the pattern's shape instead of the name. It now reports `PAR_RESERVED_KEYWORD` as the only diagnostic, as parameters and plain `let` already do. The same applies to lambda parameter patterns and match arms. A match arm such as `(a, send) => …` previously parsed with no error at all.

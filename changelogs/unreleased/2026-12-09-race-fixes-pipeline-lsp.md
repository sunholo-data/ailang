### Fixed — data races found by the first nightly race run (m-v1-release-gates M7)

- **Concurrent compiles checked one package against another's manifest.** The package being compiled (its `ailang.toml`, `module_prefix` map and name) lived in three package-level variables in `internal/pipeline`, so two compiles in one process (`serve-api`, the LSP, parallel tests) overwrote each other's. One package's `[effects].max` could be checked against the other's: a package allowed `IO` failed with "effect ceiling violation in package t/denied", every time, when compiled beside one that was not. Each run now carries its own package context. The regression test (`TestPackageContext_ConcurrentCompilesKeepTheirOwnCeiling`) compiles two such packages concurrently; before the fix all 8 rounds gave the wrong verdict, with or without `-race`.
- **LSP:** the diagnostics client was set by `Server.Run` while request handlers already read it; it is now read under a lock.
- Four tests that assert a time or allocation budget skip under `-race` (`testutil.SkipUnderRace`), because the detector inflates both; they still run in the normal test job.

### Added — `race-core` CI job

- CI runs `make race-core` (the language core and bytecode VM under `-race`, after `make race-control`) on every push and pull request with code changes, as the `race-core` check, required on dev from 2026-12-09 after it and the full nightly race run were both clean.

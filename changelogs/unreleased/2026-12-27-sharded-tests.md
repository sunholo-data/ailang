### Changed — `make test` runs the slowest packages split across processes (2026-12-27)

`cmd/ailang`, `internal/pipeline` and `internal/runner` change the environment and working directory in
their tests, so `go test` runs each one test at a time. `make test` now runs them through
`tools/ci/shardtest`, which splits each package across processes and gives each process its share of the
cores. It fails if any test does not report a result. On an 8-core laptop the three packages took 482 s,
against 704 s before. `make test-sharded` runs only these packages and lists the slowest tests. CI is
unchanged.

The coverage gate is now 70% (it was 29%; measured coverage is 73.3%). Thirteen tests with no content are
gone, and two that were skipped but pass run again. The `TestCheckBlowup` heap limit no longer counts
memory left by earlier tests.

`make test` passes locally again: four pi extension tests, and part of a fifth, still tested the mission
runner that #2911 removed. CI did not run that suite, so nothing
reported it; its `checks` job now does.

The agy keychain test no longer raises a macOS password dialog. It reads the lock state directly, so it
also runs on machines with no login session, where it used to skip.

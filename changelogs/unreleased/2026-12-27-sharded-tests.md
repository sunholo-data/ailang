### Changed — `make test` runs the slowest packages split across processes (2026-12-27)

`cmd/ailang`, `internal/pipeline` and `internal/runner` change the environment and working directory in
their tests, so `go test` runs each one test at a time. `make test` now runs them through
`tools/ci/shardtest`, which splits each package across processes and gives each process its share of the
cores. It fails if any test does not report a result. On an 8-core laptop the three packages took 209 s,
against 704 s before (482 s from the split, the rest from the telemetry and cache changes below). `make test-sharded` runs only these packages and lists the slowest tests. CI is
unchanged.

The coverage gate is now 70% (it was 29%; measured coverage is 73.3%). Thirteen tests with no content are
gone, and two that were skipped but pass run again. The `TestCheckBlowup` heap limit no longer counts
memory left by earlier tests.

`make test` passes locally again: four pi extension tests, and part of a fifth, still tested the mission
runner that #2911 removed. CI did not run that suite, so nothing
reported it; its `checks` job now does.

The agy keychain test no longer raises a macOS password dialog. It reads the lock state directly, so it
also runs on machines with no login session, where it used to skip.

Tests no longer export telemetry. Every `ailang` process a test started inherited a developer's
`OTLP_GOOGLE_CLOUD_PROJECT` and OTLP endpoint, sent the test's spans there and waited: 0.35 s for each run,
and 2 s inside `make test`, which blocks the network, against 0.04 s without them. The corpus check for
unqualified nominal types takes 22 s, was 61 s, and now also covers types read from the compile cache.

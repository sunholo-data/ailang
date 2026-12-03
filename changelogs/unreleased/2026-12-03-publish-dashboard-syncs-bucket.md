### Fixed — publishing the benchmark dashboard now makes it live

`tools/publish-unified-dashboard.sh` wrote `docs/static/benchmarks/latest.json` but never
uploaded it to `gs://ailang-multivac-dev-benchmarks`. The benchmark page reads that bucket
first (through the dashboard's `/benchmarks/` route) and uses the in-build copy only when
the bucket is unreachable. So the v1.0.0 baseline and the "Which model to use" section were
published and deployed but not shown: the page kept serving the 2026-11-24 snapshot, because
only the paused local-model loop synced the bucket. The script now first carries over any
history entry that only the bucket has (keyed by version; there were 10, v0.54.19 to
v0.60.6), then regenerates, then uploads. It fails loudly if it cannot read, merge or upload.
`BENCH_BUCKET_SYNC=0` publishes locally only, the same opt-out the local-model loop uses.

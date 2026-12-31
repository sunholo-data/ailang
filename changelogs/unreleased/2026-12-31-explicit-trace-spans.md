### Fixed

- `--emit-trace jsonl` now includes explicit `std/trace.spanStart` and `spanEnd` pairs at the default trace tier. Automatic function calls still require deep tracing (#2146).

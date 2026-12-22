### Added — Game of Life benchmarks and browser demo

- `make perf-sweep` now banks `vm_lifescalar` and `vm_lifepacked` (`ns/op`, `B/op`): a per-cell and a
  bit-packed Game of Life on the bytecode VM.
- New browser demo at `/demos/life/`, running the `sunholo/life` package in WebAssembly.
- Design doc: `design_docs/planned/v1_4_1/m-life-workload.md`.

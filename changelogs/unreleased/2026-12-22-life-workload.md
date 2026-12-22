### Added — Game of Life benchmarks and verification demo

- `make perf-sweep` now banks `vm_lifescalar` and `vm_lifepacked` (`ns/op`, `B/op`): a per-cell and a
  bit-packed Game of Life on the bytecode VM.
- New demo at https://www.sunholo.com/ailang-demos/life/: a fast bitwise rule that Z3 proves equal to
  Conway's, next to a broken one it rejects. Source: `life/` in `sunholo-data/ailang-demos`.
- Design doc: `design_docs/planned/v1_4_1/m-life-workload.md`.

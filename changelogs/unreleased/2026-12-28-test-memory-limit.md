### Added — a test process may not use more than 4 GB

- `testutil.LimitMemory` ends a test process that goes over its limit. The packages with random programs, large values or
  machine code use it: `runner`, `kernel`, `vm`, `eval`, `builtins`, `bytecode`. On 2026-12-25 three copies of one random
  test, which kept every compiled engine until the end, took about 100 GB each and brought a machine down.

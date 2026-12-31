### Fixed — `sin`, `cos`, `tan`, `exp` and `pow` in compiled code on ARM (2026-12-31)

Moving these functions into the compiled module had made them 25 to 45% slower on ARM than in v1.10.0, because WebAssembly's trapping float-to-integer conversion is slow there. Compiled code now uses the saturating conversion after its own range check. On an Apple M4 Max they are 10 to 25% faster than in v1.10.0. Results are the same, bit for bit.

### Fixed — `parseElements`, `parseFold` and `parseFoldStep` on many small elements (2026-12-31)

Since v1.4.1 each matching element set up its own 28 KB of buffers. A scan now shares them. For 1,000 small elements `parseElements` is 4 times as fast and `parseFold` 6 times, and both allocate 1 MB instead of 28 MB.

### Fixed — `ailang --version | head -1` no longer fails under `pipefail` (2026-12-31)

The version was printed line by line, so a reader that stopped after the first line ended it with a broken pipe. That stopped `make perf-sweep` before it measured anything.

### Changed — Website speed figures cover v1.10.0 (2026-12-31)

The home page shows how fast AILANG runs, and the speed page has rows for v1.9.0 and v1.10.0.

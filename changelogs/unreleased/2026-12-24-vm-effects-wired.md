### Changed — 56 more built-ins run on the bytecode VM (2026-12-24)

The default engine handed any function that used one of these to the evaluator. They now run on the VM,
so `--strict-bytecode` accepts them too:

- `std/rand`, `std/trace`, `std/game`, `getPid` in `std/env` and `assetPath` in `std/package`
- `std/tar` and `decompressFile` in `std/gzip`
- `std/sharedindex`, and `std/sharedmem` except compare-and-swap
- sending, receiving and draining messages in `std/cognition`, but not `subscribeMsg`
- in `std/ai`: text, JSON, image and speech calls, and `callStream`; not the `step` family or media input
- the Ollama embedding calls behind `std/embedding`

Output, errors, traces, capability checks and `@limit` budgets are the same as on the evaluator. A random
seed gives the same sequence on both engines. An error raised on the VM also names the function and line.

53 built-ins still need the evaluator. Design: `design_docs/planned/v1_7_0/m-vm-full-coverage.md`, package A.

### Fixed — `ailang test` skips contract properties on effectful functions instead of failing them (#2588)

A property generated from `ensures` on a function such as `read(path) ! {FS}` ran in the pure test harness. It could never get its capability, so it always failed, and its hint pointed at `ailang test --caps FS`, a flag that does not exist.

It is now skipped with the new skip kind `effectful`. The reason names the capabilities and the two routes that do work: `ailang verify` to check the contract statically, and `ailang run --caps <effects>` to exercise it from an entry. Row variables (`! {e}`) and ghost effects (`Debug`) do not count as needing a capability. A suite in which nothing ran still reports `NO TESTS RAN` and exits 1.

### Fixed — a reserved keyword in a pattern names the keyword (#2751)

`let (a, exists, c) = ...` reported the generic `PAR_LET_PATTERN` ("only irrefutable tuple/record patterns…"), which sent the writer after the pattern's shape instead of the name. It now reports `PAR_RESERVED_KEYWORD` as the only diagnostic, as parameters and plain `let` already do. The same applies to lambda parameter patterns and match arms. A match arm such as `(a, send) => …` previously parsed with no error at all.

### Fixed — stale pointers in a diagnostic and a std/ai comment

- `CTR004` (`--verify-contracts` with `--bytecode`) told users to track #1956, which is closed. It now names the open #2616 and `design_docs/planned/m-runtime-contract-parity.md`.
- The `StreamChunk` docs in `std/ai.ail` said reasoning-token counts surface via `StepResult.reason_tokens`. No such field exists. The docs now say no separate reasoning count reaches the program, and point at #2601. This is a comment change only; the interface is unchanged (`make verify-stdlib`).

### Fixed — `ailang check --package` accepts the entry-module prelude `println` (#2587)

The package check's scan for unresolved names did not know the prelude. An entry module using the documented auto-imported `println` therefore failed `check --package` with "references \"println\" which is not yet defined", while `run` and plain `check` accepted it. The scan now treats the prelude surface (`pipeline.PreludeSurface()`, the same list the type checker injects) as resolvable.

### Fixed — Gemini: the results of a parallel tool call go back in one content (#2586)

The Gemini lane turned each tool-result message into its own user content with one `functionResponse` part. After a model turn with N parallel function calls, Vertex refused the next `step()` because the number of function response parts did not match the function call parts. Gemini 3.8 Flash makes parallel calls on the first step of ordinary questions, so every such turn failed. Consecutive tool results, both `role: "tool"` and user-role with a `tool_call_id`, now share one user content. A result that follows anything else starts a new content.

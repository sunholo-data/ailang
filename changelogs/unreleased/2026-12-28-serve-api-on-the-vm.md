### Changed — `serve-api` and Go embedding run on the bytecode VM (2026-12-28)

Requests to `ailang serve-api` and calls through `pkg/embed` now run on the engine that `ailang run` uses. A request
that computes `fib(20)` is about 65 times faster, and a trivial one costs the same. A server with 28 modules needs about
370 MB instead of 610 MB after its start. `--evaluator` (in Go: `Engine.UseEvaluator`) runs requests on the evaluator.

- Arguments are checked against the types that the function declares. The error names the argument, such as
  `argument 1: expected Option[int], got int`. A record without a declared field is now an error also if the function
  does not use the field.
- `Engine.Call` on a module that does not type-check is an error. It ran without type checks before.
- `Engine.Preload` takes a whole pipeline result and replaces `Engine.PreloadModule`.
- `Engine.ListExports` no longer lists variants of functions that the compiler generates.

### Fixed — hot reload, imports and `Eval` in embedded engines (2026-12-28)

- `serve-api --watch` also reloads the modules that import a changed one. They kept using its old version before. A
  module that does not compile with the change keeps its previous version, which is logged.
- An embedded engine finds imports under its base directory, and no longer under the directory of the process.
- `Engine.Eval` evaluates an expression. It failed for each expression before.

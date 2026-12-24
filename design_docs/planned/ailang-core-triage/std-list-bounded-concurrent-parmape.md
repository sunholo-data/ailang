# std/list / runtime: bounded concurrent `parMapE` for batched `! {FS, Process, Net}` tools

- **Date**: 2026-12-24
- **Class**: language/runtime-gap (`D-6` Symbiosis porting evidence)
- **Recommend**: design-doc
- **Searched**: `parallel`, `parMap`, `mapE`, `CallEntrypointPrepared`, `Fork` across `std/list.ail`, `internal/parser/`, `internal/runtime/`, and `pkg/embed/`
- **Estimate**: medium (~150–250 lines across `internal/builtins/` or `internal/runtime/` + `std/list.ail` + determinism/error-propagation tests)

## Why

Found while porting `tools/finetune/ai_contract_linter.py` to AILANG (`tools/symbiosis_contract_linter/engine.ail`, Symbiosis Queue Item 9a, `D-6`).

1. Design pillar 3 of `ai_contract_linter.py` (`--parallel 4`, line 539: `concurrent.futures.ThreadPoolExecutor(max_workers=max(1, a.parallel))`) dispatches up to `N` functions concurrently against a 4-slot co-resident Ollama `:nvfp4` or vLLM server to amortize weight memory bandwidth (`~10–18 s`/package vs `~40–70 s` sequential), and runs independent scratch `ailang check --verify` subprocesses in parallel.
2. Attempting to name the config field `parallel` in `engine.ail` triggered `PAR_FIELD_NAME_EXPECTED: 'parallel' is a reserved keyword in AILANG (Reserved for the planned concurrency lane)`.
3. Meanwhile, `std/list.ail` (`mapE` / `foldlE`, lines 309–313) documents that all effectful combinators execute strictly sequentially left-to-right (`"A builtin cannot take an effectful callback yet, so these stay in AILANG"`). As a result, `--parallel N` in `tools/symbiosis_contract_linter` currently parses the flag for CLI compatibility (`concurrency: n`) and executes functions sequentially.

**Adjacent runtime support already exists:** `internal/runtime/entrypoint.go:88` (`CallEntrypointPrepared`) already forks the evaluator (`rt.evaluator.Fork()`), clones `EffContext`, binds `SetGoroutineEvaluator(reqEval)` per goroutine, and tears down owned child workers cleanly for concurrent `serve-api` requests.

## Suggested fix

Expose a bounded, order-preserving concurrent effect combinator (e.g. `parMapE[a, b, e](maxWorkers: int, f: a -> b ! {e}, xs: [a]) -> [b] ! {e}`) — or wire the reserved `parallel` lane — by running each task on a forked evaluator + cloned `EffContext` in a bounded worker pool (`maxWorkers >= 1`), returning results in deterministic input index order `[0..len(xs))` and aggregating capability budget counts back into the parent `EffContext`.

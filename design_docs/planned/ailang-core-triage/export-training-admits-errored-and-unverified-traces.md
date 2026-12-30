# cmd/ailang & internal/trace: `ailang export-training` exports crashed and contract-violating traces without compiler/Z3 re-check or Held-Out benchmark sealing

- **Date**: 2026-12-30
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `exportTraining`, `ExportTrainingData`, `ScoreTrace`, `scoreCompletion`, `scoreContractCoverage`, `TestExportTrainingData` across `cmd/ailang/` and `internal/trace/`
- **Estimate**: ~45–70 lines across `internal/trace/exporter.go`, `cmd/ailang/export_training.go`, and `internal/trace/exporter_test.go`

## Why

Found while auditing public `sunholo-data/ailang` training-data export surfaces for **Symbiosis Mission Clause 2** (*Compiler-graded self-training*, Queue Item 6: *"Tasks are generated, the 12B attempts them, and `ailang check`, `ailang verify` and `ailang test` keep only the attempts that pass... with no held-out task in its training data"*).

`ailang export-training` (`cmd/ailang/export_training.go` + `internal/trace/{exporter,scorer}.go`) currently filters traces **solely** by comparing the weighted average `ScoreTrace(events).Total` against `--min-score` (which defaults to `0.0` at `cmd/ailang/export_training.go:15`):

```go
// internal/trace/exporter.go:46-50
score := ScoreTrace(events)
if score.Total < cfg.MinScore {
    skipped++
    continue
}
```

Because `ScoreTrace` (`internal/trace/scorer.go:36-64`) is an additive weighted sum (`0.30*Completion + 0.25*Complexity + 0.20*ContractCoverage + 0.15*BudgetEfficiency + 0.10*EffectDiversity`) with **neutral `0.5` defaults** whenever `ContractChecks == 0` or `BudgetEvents == 0`, three unsound training-data leaks occur:

1. **Default `ailang export-training traces/` (`--min-score 0.0`) exports crashed `EventError` traces**:
   - Even a 1-event crash trace (`[{Event: EventError}]`, `HasErrors: true`, `ContractChecks: 0`, `BudgetEvents: 0`) receives `0.20 * 0.5 + 0.15 * 0.5 = 0.175 > 0.0` and is exported (`TestExportTrainingData_MultipleFiles` in `internal/trace/exporter_test.go:123` only skipped `bad.jsonl` because it passed `MinScore: 0.3`).
   - A multi-function trace (`5+` functions, depth `5`, `100` calls, `3` effects) that crashes at the end (`HasErrors: true`, `Completion = 0.0`) still scores **`0.25 + 0.10 + 0.075 + 0.10 = 0.525`**, passing `--min-score 0.5`.
2. **Even `--min-score 0.7` / `0.8` exports traces where 100% of runtime contract checks failed**:
   - When `ContractChecks > 0` and `ContractsPassed < ContractChecks` (e.g. `0/3` contracts passed) without an `EventError`, `scoreContractCoverage` returns `0.0`, while the remaining four components still sum up to **`0.30 + 0.25 + 0.00 + 0.15 + 0.10 = 0.800`**.
3. **No compiler/Z3 re-check at export time and no Held-Out benchmark seal**:
   - `resolveAndReadSource` (`internal/trace/exporter.go:116-143`) copies `.ail` source files verbatim without checking whether they still pass `ailang check` (violating `m-eval-finetuning-data-pipeline.md` §R4.4: *"Re-grade against today's compiler"*) or whether `moduleName` / path matches one of the 25 sealed Held-Out / retired benchmarks (`D-FT-17`).

## Suggested fix

1. **Reject errored and contract-violating traces unconditionally by default** in `ExportTrainingData` (`internal/trace/exporter.go`):
   - Skip any trace with `score.Stats.HasErrors` or `score.Stats.ContractsPassed < score.Stats.ContractChecks` unless an explicit opt-in flag (e.g. `--allow-errors` for DPO/negative-pair harvesting) is set on `ExportConfig` / `cmd/ailang/export_training.go`.
2. **Optional `--verify-source` & `--exclude-ids` flags**:
   - When `Source != ""`, optionally run the in-process pipeline typechecker (+ Z3 `verify` when contracts are present) so stale pre-v1.0 syntax traces cannot enter SFT/RL datasets, and reject module/file names matching a sealed benchmark blocklist.
3. **Add unit tests** in `internal/trace/exporter_test.go` verifying that:
   - Default `ExportConfig{}` (`MinScore: 0.0`) skips `HasErrors == true` traces even when `Complexity == 1.0`,
   - `ExportConfig{MinScore: 0.7}` skips `ContractChecks: 2, ContractsPassed: 1` traces by default.

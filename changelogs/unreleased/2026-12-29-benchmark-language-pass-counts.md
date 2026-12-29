### Fixed — benchmark pages lost passes in per-language success rates (2026-12-29)

`languageStats.successRate` in `docs/static/benchmarks/latest.json` was a running rate whose pass
count was recovered with `int(rate * (n-1))`. When that product landed just under a whole number a
pass was dropped for good. The exporter now counts passes as integers and divides once. The text
comparison report (`FormatComparison`) had the same truncation in its `passes/total` column.

Two published numbers were wrong and are corrected from the counts already in the file; no
evaluation was re-run:

| Benchmark (AILANG) | Before | After |
|---|---|---|
| `contract_rle_roundtrip` | 30/57 (52.6%) | 36/57 (63.2%) |
| `ssa_constant_fold` | 38/58 (65.5%) | 39/58 (67.2%) |

Re-exporting the banked results with the old and new code changes only this field: history, tiers,
tags, model, harness and rating figures were already counted with integers.

The copy on the live site was exported later, with the old code, from newer results; its next
publish with an updated `ailang-ops` corrects it.

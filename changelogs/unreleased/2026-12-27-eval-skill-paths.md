### Fixed — eval skills find the moved harness and model registry (2026-12-27)

The eval skill scripts looked for `internal/eval_harness` and `internal/modelreg`, which are now
`pkg/evalsuite/eval_harness` and `pkg/modelreg`. `eval_lib.sh` refused to run, `fair_comparison.py`
found no dev models, and `run_eval_baseline.sh` silently treated the missing registry as an empty
model list. Skill docs and tool comments name the current paths.

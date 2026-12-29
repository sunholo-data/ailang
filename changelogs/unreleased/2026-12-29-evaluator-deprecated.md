### Deprecated — `--evaluator` (2026-12-29)

`--evaluator` on `ailang run`, `ailang test` and `ailang serve-api` still works, and now writes one line to stderr that says it is deprecated. A later release removes the evaluator from the program. The bytecode VM, the default since v1.6.0, gives the same results. If a program needs the evaluator, please report it. `run --quiet` and `AILANG_QUIET_WARNINGS=1` turn the notice off. For Go embedding, `Engine.UseEvaluator` goes at the same time. AILANG's own tests keep the evaluator, to check the VM.

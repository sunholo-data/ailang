### Fixed — `ailang verify --exercise` honors `--timeout` and stops non-terminating evaluations (2027-01-01)

- Added cooperative `context.Context` cancellation (`SetContext` + per-run atomic stop flag) to both the bytecode VM (`internal/vm`) and the tree-walking evaluator (`internal/eval`), with context propagation across VM↔evaluator interop and compiled kernels.
- Wired `ContractExerciser`'s stored `timeout` (`internal/testing/exercise.go`) into both `ExerciseRandom` and `ExerciseConcrete`, stopping evaluation cleanly on deadline instead of hanging or leaking background goroutines, and reporting `not_exercised` (`timed out after <limit>`) in `ailang verify --exercise` human and JSON output (`cmd/ailang/verify_exercise.go`).
- Upgraded `WitnessReplayer.ReplayStatus` (`internal/testing/witness_replay.go`) to use the same cooperative cancellation instead of detaching a leaking goroutine on timeout.
- Implements M-INTENT-ASSURANCE slice S1 (`m-verify-exercise-time-limit`, `TST-INTENT-17`, `design_docs/planned/v1_11_0/m-intent-assurance.md`).

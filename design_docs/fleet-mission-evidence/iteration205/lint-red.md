# Dev required `lint` red since 6a0f1dbec, fleet iteration 205 (2026-12-18) — recorded, triage design PR open, not a fleet pick

- CI run 50142731652 at 898853dc9, `lint` job 154619118063 (log 54,111 B): two `##[error]` lines, both forbidigo:
  `internal/eval_harness/agent_runner_multi_helpers.go:81:5` and `internal/eval_harness/agent_task.go:123:7`, `use of os.Getenv forbidden` (read through internal/config).
- Both lines read `AILANG_FORCE_AB_MICRORAG` and were introduced in c7141d2cf (M-EVAL-AILANG-12B-ROTATION; verified through history, since that commit has no checks of its own), pushed straight to dev with 6a0f1dbec.
  c7141d2cf has no check-runs of its own (0; it was not a push tip). The first red is 6a0f1dbec (`lint` failure; SonarCloud also failure). Lint was green at 110ca8211.
- `lint` is a required context on dev (branch protection: test, lint, build, docs-gate, checks, race-core), so every PR that includes these lines fails `lint` until dev is fixed. This fire's own record PR inherits it.
- Disposition: `internal/eval_harness/**` is outside fleet Authority, no ticket names it, and D-FLEET-17 = A routes dev reds to an attended fix, not to the fleet.
  Triage iteration 99 opened design-only PR #2825 (`[agent] design-doc-creator: Design only · triage 99 · eval_harness MicroRAG environment reads…`, 2026-12-17T21:08:47Z; one file, a design doc; open, not a fix, awaiting approval). The red persists on dev until a code fix lands.

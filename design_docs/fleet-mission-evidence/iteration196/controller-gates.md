# Iteration 196 — controller gates (outside every role's sandbox)

All runs at commit `a4b245c50e328d7afe5a20260cbd87e09e5317ba` in `~/.ailang-slots/ailang/fleet/exec-1`, under `env -i HOME PATH TMPDIR (USER)`.

| Gate | Result |
|---|---|
| `bash tools/launchd/test_mission_routing.sh` | `==== 155 passed, 0 failed ====` (base 146/0) |
| World repro after the fix | `reroute opus generator-equals-judge` |
| `make test-launchd-drivers` | `run-suites: all 66 suites passed`, rc 0 (log grep for `FAIL`: 0) |
| `.claude` vs `.agents` `gate-3-route.md` | `cmp` identical |

## Judge mutant-table correction (controller re-measure)
The judge's table reports M3 (drop the equality clause, keep the family clause) as killed, and M9 (drop the evaluator generator skip) as killing R40 and R46. Both disagree with the planner's and executor's drills. The controller re-measured both on scratch copies inside the judge slot (suite `RESOLVE` pointed at the copy), with an unmutated control:

| Mutant | Result |
|---|---|
| M3: equality clause removed | `155 passed, 0 failed`: survives. Equivalent mutant: `family(x) = family(x)` for identical strings. |
| M9: `if [ "$ROLE" = "evaluator" ]` → `if false` in the helper | `147 passed, 8 failed`: killed (the executor's set: R24, R27, R31, R35, R39, R41, R42, R45; not R40 or R46). |
| control (no mutation) | `155 passed, 0 failed` |

So those two rows of the judge's table are errors in its own harness. They do not change the verdict: every non-equivalent mutant is killed, by the executor's drill (9/9 plus 1 equivalent) and by the judge's.

## Metered spend
- Judge, `pi:openrouter/minimax/minimax-m3`: 95 assistant turns, 5,080,151 tok (mostly cache reads), traced cost $0.42. OpenRouter has billed about 4x the traced figure on cached pi runs before, so this is a lower bound. Fire budget $5.
- Executor (Anthropic subscription) and planner (Agent tool): metered $0.

### Fixed — agent eval task prompt showed a run command that could not work

The AILANG agent task prompt told the agent to run `ailang run … solution.ail`, `ailang check solution.ail`
and `ailang ai-check solution.ail`. The agent's working directory is the workspace root and the solution is
written to `benchmark/solution.ail`, so those commands fail with "file not found". Both the on-disk template
(`internal/eval_harness/templates/agent_task_ailang.txt`) and the built-in fallback now show
`benchmark/solution.ail`. Measured on 2026-11-28: a 12B model spent 20 runs on the bad path across four
benchmarks.

**Baseline boundary:** this changes the task prompt of every AILANG agent-mode eval. Agent-mode results banked
before this change are not directly comparable with results after it, most of all for weaker models.

### Fixed — import and module-load errors were banked as runtime errors

The eval runner and the agent grade probe each decided "did it compile?" from their own short list of
substrings ("parse error", "type error"). An import error such as `IMP010` matched neither, so the result was
banked with `compile_ok: true` and categorised `runtime_error`. Both now call one classifier,
`IsCompileFailure`, which also recognises "module loading error" and the compile-time error-code families
(PAR, MOD, TC, LDR, IMP, ELB, LNK, DSG). Compile rates reported before this change overcount by the number of
import and module-load failures.

### Fixed — Claude agent runs end at the result, not at the timeout

When an agent's test command hung, Claude Code moved it to the background rather than killing it. The claude
process then stayed alive after writing its result event, the executor read on until the run's timeout, and
the timeout path dropped the result. Measured on `claude-haiku-5-5`, `cp_60149`/python: it gave a 35/35-correct
solution at 7.5 minutes and was banked as `timeout` at 10. The executor now stops reading at the result event,
gives the process 10 s to exit, then kills its group and keeps the result.

### Fixed — workspace reap catches stragglers that left the workspace

The post-run reap matched leftover processes by working directory only. A hung `cd /tmp && python3
<workspace>/solution.py` from that run survived the reap and spun for over 10 minutes. The reap now also kills
processes whose command line names the workspace, as a whole path, so a sibling directory is not matched.

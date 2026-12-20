### Fixed — Gate 3 agy directives now reserve long gates for the controller

The agy prompt and Gate 3 recipe now keep individual shell calls under 7 minutes.
Shell heartbeats cannot reset the 10-minute idle watchdog. The controller runs
deferred gates and checks the worktree for completed edits after an idle kill.
Tracks `stall:gate-3:agy-executor-no-output-watchdog`.

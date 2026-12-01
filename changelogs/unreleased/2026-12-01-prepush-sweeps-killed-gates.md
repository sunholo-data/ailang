### Fixed — pre-push sweeps gate worktrees a killed push left behind

The pre-push gate's cleanup trap cannot run on SIGKILL, and Claude Code kills the Stop
hook's push at the hook's 70 s timeout while the gate needs a minute or two, so a killed
gate could still leave a repo checkout in `$TMPDIR`. Each pre-push run now first removes
`ailang-prepush.*` gates older than 30 minutes (a live gate is never that old: the Stop
hook bounds a push at 300 s).

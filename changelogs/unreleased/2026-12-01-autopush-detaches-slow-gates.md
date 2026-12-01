### Fixed — the Stop-hook auto-push no longer dies mid-gate

Claude Code kills a Stop hook after 70 s, but an auto-push that touches code runs the
pre-push `make ci-quick` gate for a minute or two. Such pushes were killed before they
finished: no outcome was logged, nothing was pushed, and the gate's worktree was left in
`$TMPDIR`. The 300 s push bound never got to fire (zero `TIMED OUT` lines ever logged).

`push_dev_on_stop.sh` now runs the push in its own session (`setsid`), out of reach of
that kill. The hook still waits for it for up to `AILANG_AUTOPUSH_WAIT` seconds of its
own run (default 50), so a quick push reports inline as before. A slower one prints
`⏳ pushing N commit(s) in the background`, logs its own outcome to `autopush.log`, and
the next turn end reports the result. While a push is running, later Stops do no fetch
or rebase; a worker that died without a result is reported and the push retried. New
arms W/X/X2/Y in `scripts/hooks/test_push_dev_on_stop.sh` (52 pass); dropping the
`setsid` or the wait deadline each turns arms red.

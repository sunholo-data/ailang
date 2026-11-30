### Fixed — pre-push gate no longer leaks a repo checkout when a push is killed

`scripts/hooks/pre-push` builds each pushed `dev` commit in a throwaway worktree under
`$TMPDIR`. Cleanup ran only at the end of the gate, so a push killed mid-gate (the Stop
hook's push timing out, a ^C) left the checkout behind: 53 accumulated in one day. The hook
now removes the worktree from an `EXIT`/`INT`/`TERM`/`HUP` trap, and
`scripts/hooks/test_pre_push.sh` kills a gate mid-build and asserts nothing is left.

### Fixed — a holder that dies after lending the GPU no longer deletes the borrower's rig lock

On 2026-11-30 the rotation filler's eval-suite lent the GPU to a pilot-5 fine-tune
and waited, silent, to take the lock back. After 101 minutes rig-watchdog killed it
as a "no-progress" wedge. The filler shell's EXIT trap then ran `rm -rf` on the lock
directory, which by then belonged to the fine-tune. The fine-tune trained for hours
with no lock, its lease revoked, while other jobs took the GPU beside it.

- Release only removes a lock that is still the caller's. Go's release checks the
  lease token, or the holder pid when no token was written. The shell's EXIT trap
  (`rig_lock_release_owned` in `tools/launchd/rig-lock.sh`) does the same, and
  `tools/finetune/collect_onpolicy.sh` calls it instead of removing the directory.
  A holder that lent and took its lock back carries the same token, so it still
  releases its own lock.
- `riglock.Checkpoint` does not lend a lock whose token is no longer this
  process's lease. Lending removes the directory, and that directory might now be
  someone else's.
- rig-watchdog no longer kills a rotation chunk as "no-progress" while it is the
  lender named in a live reclaim claim. The hard-max limit still applies.
- Tests: `internal/riglock/ownership_test.go` and
  `tools/launchd/test_rig_watchdog_lender.sh`. Each fix was reverted in turn, and a
  test failed every time (6/6 mutants caught).

### Fixed — Mission crash notices after a fast-forward (2026-12-07)

The mission driver now checks Git blame for a changed final log heading before reporting a late kill. Pulling an older record during a failed fire preserves the crash notice used by the next fire’s bookkeeping check.

This fixes driver:late-kill-misreads-ff-pulled-record-as-landed.

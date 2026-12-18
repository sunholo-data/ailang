### Fixed — pi runner's post-run fingerprint spawned one `git` per untracked file (2026-12-18)

`scripts/mission_pi_run.sh` fingerprints the worktree before and after pi runs, and hashed every
untracked file with its own `git hash-object`. A pi evaluator that left 12 disposable repo copies
under `.judge/` (~97k untracked files) kept the wrapper hashing for 15+ minutes after pi settled,
before it wrote its verdict. Readable, non-symlink regular files are now classified with shell
builtins and hashed in ONE `git hash-object --stdin-paths` call (20,000 files: 124 s → 1.3 s on
the rig). Every other entry keeps the per-entry route and its stand-in (dangling symlink, nested
repo, unreadable file), as do names that batch would misread: a newline, a leading `"` (it
C-unquotes) or a trailing CR (it strips), tested on the path the batch reads, prefix included. A batch that exits non-zero or answers short is redone
entry by entry, which prints the same lines, so nothing after a bad entry is hidden. What counts as
work is unchanged; no path is excluded. Ticket `slow:pi-run-untracked-fingerprint:per-file-hash`;
arms TEST 9.1–9.11 in `scripts/test_mission_pi_run.sh`.

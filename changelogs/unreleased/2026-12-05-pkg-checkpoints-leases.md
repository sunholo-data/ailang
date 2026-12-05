### Added — package checkpoints and leases for agents sharing one checkout (M-PKG-PARALLEL-AGENTS Sprint 3)

- A path dependency can resolve to its sibling's last **checkpoint** instead of its live source:
  `"demo/core" = { path = "../core", resolve = "checkpoint" }`, or for every path dependency
  `[workspace-resolution] default = "checkpoint"`. Registry and git dependencies refuse the key
  (they are immutable already). An unknown value is refused with the allowed spellings.
- `ailang.lock` gains `checkpoint_digest` / `checkpoint_dir` on checkpoint-resolved entries and is
  then written as schema `ailang.lock/v2`; a lock with no such entry stays `ailang.lock/v1`, so
  existing locks are byte-identical. Binaries older than this refuse a v2 lock rather than build a
  checkpointed dependency from live source.

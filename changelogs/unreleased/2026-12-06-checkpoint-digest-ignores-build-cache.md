### Fixed — identical package sources now always get the same checkpoint digest

`ailang pkg checkpoint` measures the interface by compiling the staged snapshot. That compile
writes a cache under `.ailang/`, holding temp paths and timestamps, and the digest hashed it, so
the same source digested differently every time. This broke three promises of the checkpoint
store (unreleased, Sprint 3):
- identical inputs did not publish nothing; HEAD advanced on every no-op checkpoint;
- a revert could not re-promote the earlier checkpoint;
- dependents saw a "change" (class A) when nothing had changed.

The digest now skips `.ailang/`. Checkpoints made by an earlier dev build fail verification
(MOD020): run `ailang pkg checkpoint` again. The tests had stubbed the measurement; the new
test simulates its cache. The swarm pilot's revert step found this.

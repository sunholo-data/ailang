### Added — package checkpoints and leases for agents sharing one checkout (M-PKG-PARALLEL-AGENTS Sprint 3)

- A path dependency can resolve to its sibling's last **checkpoint** instead of its live source:
  `"demo/core" = { path = "../core", resolve = "checkpoint" }`, or for every path dependency
  `[workspace-resolution] default = "checkpoint"`. Registry and git dependencies refuse the key
  (they are immutable already). An unknown value is refused with the allowed spellings.
- `ailang.lock` gains `checkpoint_digest` / `checkpoint_dir` on checkpoint-resolved entries and is
  then written as schema `ailang.lock/v2`; a lock with no such entry stays `ailang.lock/v1`, so
  existing locks are byte-identical. Binaries older than this refuse a v2 lock rather than build a
  checkpointed dependency from live source.
- The checkpoint store (`internal/pkg/checkpoint_store.go`, `checkpoint_head.go`): one immutable,
  content-addressed directory per checkpoint under `~/.ailang/state/checkpoints/<checkout-id>/<vendor>/<name>/`
  (override: `AILANG_CHECKPOINT_ROOT`), keyed by a digest over the package's files and its pinned
  dependency closure. A checkpoint is published by staging + directory rename, so a reader never
  sees half of one. `HEAD` advances under an exclusive `HEAD.lock`, so overlapping checkpoints of
  one package land on one ordered history (`HEAD.log`) with no lost or repeated entry; a lock left
  behind is reported with its age, never broken. Every read recomputes the digest first.
- New error codes: **MOD019** (checkpoint missing; names `ailang pkg checkpoint`), **MOD020**
  (checkpoint corrupt: altered, no `CHECKPOINT.json`, or a pinned dependency gone), **MOD021**
  (`pkg checkpoint` found a path dependency that would resolve live).
- **Package leases and a safe commit** (C3): `ailang pkg claim [<pkg>] --agent ID [--ttl 2h]`,
  `pkg release`, `pkg claims [--json]` and `pkg commit -m <msg> [--agent ID] [<pkg-dir>]`. A lease is
  a file beside the checkpoint store (`<root>/<checkout-id>/leases/<vendor>/<name>.json`, created
  with `O_EXCL`; every transition runs under a per-package lock, so concurrent claims or takeovers
  of an expired lease leave exactly one holder). A live lease of another agent refuses, naming the
  holder and expiry; your own is renewed; an expired one is taken over and the takeover is printed.
  `--agent` defaults to `AILANG_AGENT_ID`. Ownership is the nearest enclosing `ailang.toml`
  (`pkg.OwningPackage`), so `pkg commit` runs `git commit -- <pkgdir> ':(exclude)<nested-root>'…`:
  other staged paths stay staged and a nested package's staged and unstaged edits stay out of a root
  commit. It refuses under another agent's live lease, retries on `index.lock`, and adds no branch,
  merge or push. A Claude Code PreToolUse hook template that blocks writes outside the claimed
  package ships as `docs/internal/hooks/pkg-lease-guard.sh` (with a pi note); leases are advisory
  and not enforced inside AILANG.
- **`ailang pkg checkpoint [dir] [--dry-run] [--agent ID]`** snapshots the package, pins its whole
  dependency closure (every path dependency must itself resolve to a checkpoint: **MOD021**
  otherwise), type-checks and tests **the snapshot** — never the live tree — and publishes it. Red
  code publishes nothing; an edit made while it runs cannot reach the published bytes. `--dry-run`
  prints the change class and signature diff against HEAD (`deps changed` when only the closure
  moved, classed at least U). `ailang pkg checkpoints [dir|vendor/name] [--json]` lists the history.
- A dependent with `resolve = "checkpoint"` locks to one verified checkpoint and builds from it:
  its transitive entries come from the checkpoint's own pinned lock, and nothing is read from the
  sibling's live directory, so an agent mid-edit there cannot break it. Plain `ailang lock` keeps
  the locked checkpoint; **`ailang lock --refresh-checkpoints [--dry-run]`** moves to HEAD, the dry
  run printing each dependency's class and signature diff without writing.
- New guide: [Parallel agents in one checkout](/docs/guides/parallel-agents-one-checkout) — claim,
  checkpoint, `resolve = "checkpoint"`, refresh, `pkg docs` for a neighbour's interface, `pkg commit`,
  and when a worktree is still the right tool. `tools/pkgpar_shared_checkout.sh` is the acceptance
  run: three agents in one git checkout, one of them red throughout.

### Fixed — `ailang check --package` on a package inside a hidden directory checked nothing

- Source discovery skipped any directory whose name starts with `.`, **including the package root
  it was asked to check**, so a package under `~/.ailang/cache/…` (or any `.dir/`) reported
  success with zero files checked. Hidden directories are now skipped only below the root.

### Changed — publishing a package with checkpointed dependencies

- `ailang publish` now accepts the `resolve` key on path dependencies (it failed with
  "unsupported manifest spelling" before). A `resolve = "checkpoint"` dependency is pinned to the
  **lowest registry version with the locked checkpoint's content hash**; none is **PUB026**
  ("publish <dep> first") and nothing is published. A registry lookup failure is reported as such.
  Plain path dependencies are pinned to their local manifest version, as before.
- The guide now says when splitting work across package agents is worth it, and when it is not:
  what is measured (agents do not break each other), what is not (that a swarm finishes sooner), the
  four conditions for splitting, the shape of a lead-plus-package-agents swarm, and what is not built
  yet (no orchestrator, advisory leases, no checkpoint notifications, manual moves).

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
  content-addressed directory per checkpoint under `~/.ailang/checkpoints/<checkout-id>/<vendor>/<name>/`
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

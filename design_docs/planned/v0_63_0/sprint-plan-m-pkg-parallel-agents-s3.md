# Sprint Plan: M-PKG-PARALLEL-AGENTS Sprint 3 (Phase 3: checkpoints and leases)

**Design:** [M-PKG-PARALLEL-AGENTS, C2, C3 and Phase 3](m-pkg-parallel-agents.md#implementation-plan)  
**Sprint JSON:** `.ailang/state/sprints/sprint_M-PKG-PARALLEL-AGENTS-S3.json`  
**Created:** 2026-12-05  
**AILANG prompt version loaded:** v0.16.21

## Scope and readiness

- This is the sprint that makes "N agents, one checkout" real. C2 (checkpoints) is the build isolation a worktree used to give: a dependent compiles against its dependency's last green checkpoint, never its live tree. C3 (leases) is the edit isolation: one agent per package, declared and listable.
- **Unblocked 2026-12-05.** Phase 0 closed: the 10-minute shared-checkout run found one race (a package walk losing to a sibling's temp-file + rename write), fixed in `d513ebeeb` (`pkg.SkipVanished`), then ran 106,710 commands with 0 failures. That fix covers `copyPackageContents`, which the checkpoint snapshot reuses.
- **Rulings (design freeze 2026-11-25), not gates:**
  - D2: checkpoint resolution is **opt-in**: `{ path = "../core", resolve = "checkpoint" }` per dependency, or repo-wide `[workspace-resolution]` in the dependent's manifest. Live stays the default.
  - D3: checkpoints live in a **separate content-addressed store** with no version numbers.
  - D4: `ailang pkg commit` is a **thin helper**: `git commit -- <pkgdir>` with nested-root excludes, bounded `index.lock` retry, and refusal on another agent's lease. No branch, merge or push semantics.
- **Agent-resolved here:**
  - **D6, lease store: a file store beside the checkpoint store**, `~/.ailang/checkpoints/<checkout-id>/leases/<vendor>/<name>.json`, created with `O_CREATE|O_EXCL`. It is keyed by the same checkout ID as checkpoints, because a lease is a fact about one checkout. It sits outside every package directory and outside the repo, so it is never hashed (V20) and never committed. The messaging store was rejected: a send to a `pkg:` inbox dispatches a task (V22), and the hub needs only a read view. Mirroring leases to the hub is future work.
  - **Checkpoint GC: none this sprint.** `pkg checkpoints <pkg>` reports the store's size. A GC rule (keep anything a lock references, plus the last N) follows once real stores exist.
- **No human-decision gates.** D1–D4 and D7 are ruled; D6 and GC are agent decisions recorded above.
- Sprint 4 (`pkg move`) is independent of this sprint. It owns the C5 checkpoint branches: writing `resolve = "checkpoint"` when the source uses checkpoints.

## Estimate and sequencing

**Four working days, seven executor sessions of 60–90 minutes each, about 1,670 changed lines including about 680 lines of tests.** Risk is high: this changes what dependents compile against, touches the lock schema, and adds a store that must be atomic under concurrent writers. The design estimates 3–4 days. Sprint 1 budgeted about 930 lines across six sessions, and Sprint 2 about 730 lines across six milestones. This sprint is larger and more cross-cutting than either, so the upper end applies, with day 4 reserved for the shared-checkout acceptance run and gate failures.

| Day | Sessions | Exit point |
| --- | --- | --- |
| 1 | M1, M2 | `resolve` and lock v2 parse and validate. The store publishes, verifies and orders checkpoints under concurrency. |
| 2 | M3, M4 | `pkg checkpoint` validates the snapshot and publishes. A checkpoint-resolved dependent stays green while the live dependency is red. |
| 3 | M5, M6 | Publishing pins the matching registry version or refuses with PUB026. Leases and `pkg commit` work. |
| 4 | M7 | Three agents in one checkout, no worktrees, stay green. Guide written, gates green. |

## M1_RESOLVE_AND_LOCK_V2 — Declare checkpoint resolution and record it ✅

**Dependencies:** none. **Estimate:** 110 implementation + 90 test lines.

- Add `Resolve string` to `pkg.Dependency` (`internal/pkg/manifest.go`, 606 lines: put parsing in a companion `manifest_resolve.go`). Accept `"live"` and `"checkpoint"`, and refuse any other value with a targeted error. Accept `resolve` only on path dependencies. Parse `[workspace-resolution] default = "checkpoint"` and let a per-dependency value override it. The manifest loader silently accepts unknown keys today (V33), so this is the one place an older binary could build live while a newer one builds checkpointed. The lock schema closes that gap.
- Extend `LockedPackage` with `CheckpointDigest` and `CheckpointDir`, the absolute store path. Write `schema: ailang.lock/v2` exactly when some entry carries a checkpoint digest, otherwise v1. This binary reads both. Older binaries already refuse v2 (V35) without overwriting it. Bump nothing else in the schema.
- **Acceptance:** Unit tests cover a valid `resolve`, an unknown value refused, `resolve` on a registry dependency refused, workspace default plus a per-dependency override, a v1/v2 round trip, and v1 still written when no checkpoint is present. Existing lock tests pass unchanged.

## M2_CHECKPOINT_STORE — Content-addressed store with an ordered HEAD ✅

**Dependencies:** none (parallel with M1). **Estimate:** 170 implementation + 140 test lines.

- `internal/pkg/checkpoint_store.go`. **Checkout ID:** sha256 of the absolute `git rev-parse --show-toplevel` of the source package, or of the package directory outside git. Compute it once, from the source, never from a snapshot path. **Layout:** `~/.ailang/checkpoints/<checkout-id>/<vendor>/<name>/{<digest>/, HEAD, HEAD.lock}`, with `AILANG_CHECKPOINT_ROOT` (registered in `internal/config`) as the test override.
- **Digest:** sha256 over the staged files plus `ailang.toml` in canonical form (path dependencies in source-relative spelling) plus the pinned closure (registry version and hashes, or a dependency checkpoint's digest, per dependency). Record the `.ail` content hash and interface hash v2 alongside it. They are recorded, not keyed.
- **Publish:** write into `.tmp-<random>/` in the same directory, write `CHECKPOINT.json` last, then `os.Rename` to `<digest>/`. If the directory already exists, discard the temp directory and leave HEAD alone. **HEAD:** `O_CREATE|O_EXCL` on `HEAD.lock` with bounded backoff, then read `{digest, seq, prev_digest}` and write it back by temp file + rename. Report a lock older than the timeout; never break it silently.
- **Read:** recompute the stored directory's digest before use. A mismatch, a missing `CHECKPOINT.json` or a missing pinned dependency is **MOD020**. A missing directory is **MOD019**, naming `ailang pkg checkpoint`. Register both codes through the existing error-code workflow.
- **Acceptance:** TST-PKGPAR-25: two concurrent publishers with different content both land, the `prev_digest` chain holds both in one total order, and no `seq` repeats. TST-PKGPAR-18: HEAD selection ignores mtimes and `CHECKPOINT.json` times. Identical inputs publish nothing and leave HEAD unmoved. A file altered after publish gives MOD020.

## M3_PKG_CHECKPOINT — Snapshot, validate the snapshot, measure, publish ✅

**Dependencies:** M1, M2. **Estimate:** 180 implementation + 120 test lines.

- `ailang pkg checkpoint [--dry-run]` in `cmd/ailang/pkg_checkpoint.go`, plus `ailang pkg checkpoints <pkg>`, which prints the history from HEAD's chain, newest first, with the store's size. Register both in `pkgSubcommands`.
- **Steps:** (1) Snapshot the publishable file set with `copyPackageContents` and `shouldStageFile` into the store's temp directory. (2) Pin every dependency immutably: registry and git as locked, and each path dependency to its HEAD checkpoint digest. A path dependency that would resolve live fails with **MOD021**, naming the dependency and both fixes. Write the pinned closure into the snapshot as its own lock (v2, with absolute store directories), never via `RewritePathDeps`. (3) Run `check --package` and package tests with the snapshot as root, resolving only through the pinned closure. (4) Measure content hash, interface hash v2 and signatures from the snapshot. (5) Publish via M2. A red step 3 removes the temp directory and publishes nothing.
- `--dry-run` runs steps 1–4 and prints the class and signature diff against HEAD (the C4 classifier). It never publishes and never moves HEAD.
- **Acceptance:** TST-PKGPAR-17: a type error written to the live tree after the snapshot (test hook between steps 1 and 2) still publishes a checkpoint whose bytes equal the snapshot; written before the snapshot, nothing is published. TST-PKGPAR-08 (second half): red code publishes nothing. TST-PKGPAR-20: the snapshot validates with `core` resolved only through its digest, never `../core`. TST-PKGPAR-21: a manifest-only change publishes a new digest, and `--dry-run` reports `deps changed`, classed U. TST-PKGPAR-22 (second half): a live path dependency gives MOD021.

## M4_CHECKPOINT_RESOLUTION — Dependents build against the checkpoint ✅

**Dependencies:** M1–M3. **Estimate:** 150 implementation + 130 test lines.

- In `ResolveDependenciesFrom` (`internal/pkg/resolver.go`, 420 lines: add `resolver_checkpoint.go`), a `resolve = "checkpoint"` path dependency locks to that package's HEAD digest and directory. The checkpoint's pinned closure enters the dependent's flat lock as the transitive entries. A clash with other pins is the existing conflict error, never a silent pick.
- `PackageLoader.packageDir` serves a checkpoint entry from `CheckpointDir`, after the M2 read-side verification, and never from the live directory. `ValidateContentHashesFrom` compares against the checkpoint, not the live tree, so live drift in a checkpointed dependency is expected and does not warn. There is no fallback to live source anywhere.
- `ailang lock --refresh-checkpoints` advances each checkpoint-resolved dependency to its HEAD. `--dry-run` prints, per dependency, the class and signature diff from the locked digest to HEAD, without writing. Checkpoints send no messages (V22).
- **Acceptance:** TST-PKGPAR-07: `app` with `resolve = "checkpoint"` stays green on `check` and `run` after `core`'s live source gains a type error. TST-PKGPAR-08 (first half): no checkpoint gives MOD019 naming `ailang pkg checkpoint`. TST-PKGPAR-22: `app` → `core` → `base` stays green when `base` goes red live. TST-PKGPAR-15: a dependent runs `check` in a loop while the dependency checkpoints 200× with alternating valid edits, giving 0 failures and no partial reads. A refresh dry run reports B for an added function.

## M5_PUBLISH_CHECKPOINT_DEPS — Pin the registry version that matches ✅

**Dependencies:** M4. **Estimate:** 90 implementation + 80 test lines.

- `RewritePathDeps`' regex matches only a bare `{ path = "…" }`, so a `resolve` key makes publish fail with "unsupported manifest spelling" (V34). Accept the `resolve` spelling, and for checkpoint dependencies pin the **lowest registry version whose recorded content hash equals the locked checkpoint's content hash**. Equal bytes make the lowest choice deterministic.
- If no registry version matches, refuse with **PUB026** ("checkpointed dependency <pkg> has no registry version with content sha256:…; publish <pkg> first"). Nothing is published, and there is no fallback to latest or to the local manifest version. Distinguish "no match" from a registry lookup failure. Put the code in `internal/pkg/publish_rewrite_checkpoint.go`.
- **Acceptance:** TST-PKGPAR-24 (a)–(d), on a scratch registry fixture: exact match pinned; checkpoint ahead of the registry gives PUB026 with nothing published; two matching versions pin the lowest; a newer registry version with different content is not chosen. Plain path-dependency publishing is unchanged.

## M6_LEASES_AND_COMMIT — Declared ownership and a safe commit ✅

**Dependencies:** M2 (checkout ID). **Estimate:** 150 implementation + 110 test lines.

- `ailang pkg claim <pkg> --agent ID [--ttl 2h]`, `pkg release <pkg> --agent ID` and `pkg claims` in `cmd/ailang/pkg_lease.go`, over the D6 store in `internal/pkg/lease.go`. A claim is `O_EXCL` create. An expired lease may be taken over, and the takeover is printed. A live lease held by another agent refuses, naming the holder and expiry. A release by a non-holder refuses.
- **Ownership is the nearest enclosing `ailang.toml`:** a package's files are those under its directory minus every nested package root (`IsNestedPackageRoot`). Expose `pkg.OwningPackage(path)` for the hook.
- `ailang pkg commit -m <msg> [--agent ID]` runs `git commit -- <pkgdir> ':(exclude)<nested-root>'…`, retrying on `index.lock` with bounded backoff, and refuses on another agent's live lease. It adds no branch, merge or push behaviour (D4).
- Ship the PreToolUse hook template as `docs/internal/hooks/pkg-lease-guard.sh`, plus a pi equivalent note. It refuses a write outside the claimed package's owned files. It is documented, not enforced inside AILANG.
- **Acceptance:** TST-PKGPAR-13 in full: refusal under another agent's lease; with no lease, only `<pkgdir>` is committed and other staged paths stay staged; a root package with a nested child leaves the child's staged and unstaged edits out of the root commit (V36). Concurrent claims on one package leave exactly one winner. TTL expiry and takeover are covered.

## M7_ONE_CHECKOUT_ACCEPTANCE — Three agents, one checkout, and the guide ✅

**Dependencies:** M1–M6. **Estimate:** 90 guide/changelog + 60 test/script lines.

- Turn the Phase 0 harness into `tools/pkgpar_shared_checkout.sh` (bash 3.2, rc captured per command): three sibling packages with `resolve = "checkpoint"`, three "agents" each holding a lease on their package, each editing and checkpointing its own package while running `check` and `run` against the others. Agent A leaves a type error for the whole run. Pass bar: 0 hard failures for B and C, and B and C see A's work only after A checkpoints. Record the numbers in the design doc's Verification Log.
- Write `docs/docs/guides/parallel-agents-one-checkout.md` (with `reviewed`/`reviewBy` frontmatter): claim, checkpoint, `resolve = "checkpoint"`, `lock --refresh-checkpoints --dry-run`, `pkg docs vendor/name/module` to read a neighbour's interface, `pkg commit`, and when a worktree is still the right tool (cross-package edits of the same files, long-lived history). Any `ailang` block passes `make check-doc-samples` or is tagged. Add a dated changelog fragment opening with `### `.
- **Acceptance:** the script's run passes the bar above, the guide passes the doc gates, and the design doc's Phase 3 boxes and Success Criteria lines for TST-PKGPAR-07, -08, -15 and the guide are ticked with evidence.

## Validation and syntax checklist

- Each milestone runs `make test-changed`, `make lint`, `make check-file-sizes` and `make check-changelog`. M4 and M7 also run `make verify-examples` and `make check-doc-samples`. Never `make test` (CI runs it). Map executable tests to their TST-PKGPAR IDs in names or comments, and cover the refusing branch of every new check.
- New env var `AILANG_CHECKPOINT_ROOT` goes in the `internal/config` registry (forbidigo blocks raw `os.Getenv`). New error codes MOD019, MOD020, MOD021 and PUB026 go through the existing code registry. MOD016 is already taken by Phase 2.
- Companion files keep growing files below 800 lines: `manifest_resolve.go`, `resolver_checkpoint.go`, `publish_rewrite_checkpoint.go`, `checkpoint_store.go`, `lease.go`, `pkg_checkpoint.go`, `pkg_lease.go`. `pkg_commands.go` (671 lines) gets only the `--refresh-checkpoints` flag wiring, with the logic in `pkg_lock_refresh.go`.
- **AILANG fixtures** (small `.ail` packages in Go testdata): **contracts:** skip, since fixtures exist to type-check or fail on purpose, not to carry invariants. **Effects:** include `! {IO}` in one fixture `run` entry so `run` is exercised, not only `check`. **Inline tests:** include one `test "…" { … }` block in the dependency fixture so snapshot validation demonstrably runs package tests (TST-PKGPAR-17).
- Registry searches for `checkpoint`, `lease`, `snapshot` and `git commit` returned nothing reusable. Registry reuse for M1–M7 is `none`: these milestones extend Go package, CLI and loader internals.

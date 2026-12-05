---
title: Parallel agents in one checkout
reviewed: 2026-12-05
reviewBy: 2027-03-05
---

# Parallel agents in one checkout

Several agents can work in the same checkout when each owns a package. Packages give you the
three things a worktree per agent would otherwise provide:

| You need | Packages give you |
|----------|-------------------|
| **Edit isolation**: two agents never write the same file | a lease per package (`ailang pkg claim`) |
| **Build isolation**: my half-finished edit does not break your build | checkpoints (`resolve = "checkpoint"`) |
| **Commit isolation**: my commit does not take your staged files | `ailang pkg commit` |

The commands below are Experimental (see [Stability](/docs/reference/stability)).

## 1. Claim your package

```bash
ailang pkg claim packages/core --agent agent-b --ttl 2h
ailang pkg claims                 # who holds what, and until when
ailang pkg release packages/core --agent agent-b
```

A lease is advisory. A live lease held by another agent refuses the claim and names the holder
and expiry. Your own lease is renewed. An expired lease is taken over, and the takeover is
printed. `--agent` defaults to `AILANG_AGENT_ID`.

A package owns the files under its directory, minus any nested package (the nearest enclosing
`ailang.toml` wins). To make the lease bite, install the PreToolUse hook template from
`docs/internal/hooks/pkg-lease-guard.sh`: it refuses an agent's write outside the package it claimed.

## 2. Build against your neighbours' checkpoints, not their live files

Declare the dependency as checkpoint-resolved:

```toml
[dependencies]
"demo/base" = { path = "../base", resolve = "checkpoint" }

# or, for every path dependency of this package:
[workspace-resolution]
default = "checkpoint"
```

A checkpoint-resolved dependency builds from the last **checkpoint** its owner published, never
from the live directory. The owner can leave the package red for an hour and your `check` and
`run` stay green.

The owner publishes a checkpoint when the package is in a state worth sharing:

```bash
ailang pkg checkpoint --agent agent-a            # snapshot, check the snapshot, publish
ailang pkg checkpoint --dry-run                  # what would change for dependents
ailang pkg checkpoints                           # history, newest first
```

`pkg checkpoint` copies the package, checks and tests **the copy**, and publishes it only if it is
green. Red code publishes nothing, and an edit made while it runs cannot reach the published
bytes. Every path dependency of the package must itself resolve to a checkpoint (error `MOD021`
otherwise), because a checkpoint pins its whole dependency closure.

Checkpoints live outside the repository, in `~/.ailang/checkpoints/<checkout>/` (override with
`AILANG_CHECKPOINT_ROOT`). They are never committed. Each one is re-hashed before anything is
built from it: a missing checkpoint is `MOD019`, an altered one `MOD020`.

## 3. Pick up newer work when you choose to

Plain `ailang lock` keeps the checkpoint your lock already names, so nothing moves under you.
To see what your neighbours have published since:

```bash
ailang lock --refresh-checkpoints --dry-run   # per dependency: class A/B/C/U and the signature diff
ailang lock --refresh-checkpoints             # take it
```

A checkpoint whose own dependencies moved but whose signatures did not is reported as
`deps changed` and classed at least U (review). Checkpoints send no messages; poll at your own
cadence.

To read a neighbour's interface without reading its source:

```bash
ailang pkg docs demo/base/util                 # one module's types, signatures, effects, contracts
ailang pkg docs demo/base --signatures         # every exported module, one line per export
```

## 4. Commit only your package

```bash
ailang pkg commit -m "core: add octo" --agent agent-b
```

This runs `git commit` with a pathspec of your package's directory, excluding every nested
package. Other agents' staged files stay staged, and a nested package's staged and unstaged edits
stay out of a root commit. It refuses while another agent holds a live lease on the package, and
retries when git's `index.lock` is busy. It does not add untracked files (stage new files with
`git add` first), and it never branches, merges or pushes.

## Publishing

When you publish a package whose dependencies are checkpoint-resolved, each such dependency is
pinned to the **registry version with the checkpoint's bytes**: the lowest version whose content
hash equals the checkpoint in your lock. If none matches, publish refuses with `PUB026`: publish
the dependency first.

## When a worktree is still the right tool

- **One change spans several packages' files at once.** Leases are per package; a cross-package
  refactor is one agent's job, done in its own worktree.
- **Long-lived history.** A branch you will keep for days, review as a unit, or abandon belongs in
  a worktree, not in a shared checkout.
- **Anything outside packages.** Checkpoints and leases cover package directories only.

## What this was measured on

`tools/pkgpar_shared_checkout.sh` runs three agents in one git checkout. Agent A leaves its package
red for the whole run, except once, halfway, when it checkpoints a visible change. B edits, checks
and checkpoints `core` in a loop; C refreshes, checks and runs `app`. Pass bar: zero hard failures
for B and C, A's red tree never publishes, and C sees A's change only after A checkpoints it. The
design doc's Verification Log records the numbers.

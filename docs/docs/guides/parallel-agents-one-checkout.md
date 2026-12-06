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

Checkpoints live outside the repository, in `~/.ailang/state/checkpoints/<checkout>/` (that is,
`$AILANG_STATE_DIR/checkpoints`; override the whole store with `AILANG_CHECKPOINT_ROOT`). They are never committed. Each one is re-hashed before anything is
built from it: a missing checkpoint is `MOD019`, an altered one `MOD020`.

## 3. Pick up newer work when you choose to

Plain `ailang lock` keeps the checkpoint your lock already names, so nothing moves under you.
To see what your neighbours have published since:

```bash
ailang lock --refresh-checkpoints --dry-run   # per dependency: class A/B/C/U and the signature diff
ailang lock --refresh-checkpoints --dry-run --json   # the same, as JSON for a harness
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

## Should you split the work across package agents?

**Not by default.** What has been measured is that the mechanism is safe: agents in one checkout do
not break each other's builds (0 hard failures in 10,287 commands while a neighbour stayed red; see
below). What has **not** been measured is the payoff: nobody has yet shown that N package agents
finish a real task faster, cheaper or better than one agent. Treat the rules below as the current
best judgement, not as results.

### Split the work when all four hold

1. **The task cuts along package lines.** You can write each agent's brief naming one package
   directory, and its change stays inside it.
2. **The interfaces between those packages are settled, or change only by adding things.** Each
   agent uses its neighbours through their checkpoints and `ailang pkg docs`, not their source. An
   added function shows up as class B in `lock --refresh-checkpoints --dry-run`; a removed or changed
   one shows up as C and needs a decision.
3. **Each package's share is substantial.** Think tens of minutes of work, not a one-line edit. Below
   that, claiming, checkpointing and refreshing cost more than they save.
4. **The packages can progress at the same time.** A dependent can work against its dependency's last
   checkpoint while the dependency moves on. If every agent is waiting on one package, you have one
   agent's worth of work.

### Keep it to one agent (or a worktree) when

- **The change cuts across packages**: renaming an API five packages use, a refactor that touches the
  same files in several places. Leases are per package; this is one agent's job.
- **The interface is still being designed.** Two agents negotiating an API through checkpoints is
  slower than one agent writing both sides, then splitting.
- **The important files are outside every package**: generated goldens, root docs, CI config, a
  shared changelog. Leases and checkpoints do not cover them, so give them one owner.
- **The project is small**: two or three small packages fit in one agent's context.
- **You want history you can review or abandon as a unit.** That is a branch, in a worktree.

### Shape of a swarm that works

- **One lead.** It splits the task by package, owns every file outside a package, decides on any
  class-C interface change, and at the end refreshes every lock and runs the whole build and tests.
- **One agent per package.** Each one runs: `pkg claim` → edit → `check` / `test` → `pkg checkpoint`
  → `pkg commit`. It reads neighbours with `pkg docs <vendor/name> --signatures`, not their source.
- **Checkpoint when green and worth sharing**, not on every edit. **Refresh at the start of a unit of
  work** (`lock --refresh-checkpoints --dry-run`, then take it), not continuously: nothing moves under
  an agent until it asks.

The case for AI agents in particular is **context**. A package agent carries its own package plus its
neighbours' interfaces, not the whole codebase. That is also the claim most worth measuring.

### What this sprint helps with

| Situation | Without it | With it |
|-----------|------------|---------|
| Several agents in one repo, each on its own package | A worktree per agent and a merge at the end | One checkout; each agent commits only its package |
| One agent spends an hour mid-refactor with a red package | Every dependent's `check` goes red too, and other agents start "fixing" it | Dependents build from the last green checkpoint |
| A dependency changes often | Dependents get every change the moment it is saved | Dependents choose when to take changes, and see the class and signature diff first |
| Publishing a package whose dependencies were built locally | The published version could name a dependency version with different bytes | Pinned to the registry version with the exact bytes tested, or `PUB026` |
| Single-agent work | — | Little; a checkpoint is a verified save point, nothing more |

### Not built yet: plan around these

- **Nothing launches or assigns package agents.** You (or a lead agent) start them and hand each one
  its package. The coordinator still gives every task its own worktree.
- **Leases are advisory.** Without the PreToolUse hook an agent can still write outside its package.
- **Checkpoints send no notifications.** Agents poll with `lock --refresh-checkpoints --dry-run`.
- **Moving code between packages is manual.** A re-export keeps the old import path working, but
  nothing writes the facade and the migration for you yet; `pkg move` is next on the roadmap.
- **The concurrency runs above were on macOS only.** Windows has the unit tests, not a load run.

## What this was measured on

`tools/pkgpar_shared_checkout.sh` runs three agents in one git checkout. Agent A leaves its package
red for the whole run, except once, halfway, when it checkpoints a visible change. B edits, checks
and checkpoints `core` in a loop; C refreshes, checks and runs `app`. Pass bar: zero hard failures
for B and C, A's red tree never publishes, and C sees A's change only after A checkpoints it. The
design doc's Verification Log records the numbers.

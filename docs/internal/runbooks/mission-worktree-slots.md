---
title: Mission worktree slots
description: Where mission worktrees live, how a slot is reused and released, and how to read or restore a salvage.
tier: internal
reviewed: 2026-11-30
reviewBy: 2027-02-28
---

# Mission worktree slots

Mission recipes do not create a new worktree for each iteration. They take a **slot**: a worktree
at a fixed path that the next fire resets in place. Because the path stays the same, Go's build
cache keys stay the same too. A reset rewrites about 1% of the files, and Go rebuilds only the
packages that changed. Design: `design_docs/planned/v0_64_2/m-mission-worktree-slots.md`.

**Why:** on 2026-11-30 the rig was 33 GB from full. Per-fire worktree paths had grown the shared Go
cache (`~/Library/Caches/go-build`) to 225 GB, at about 65 GB a day.

## Where things are

| What | Where |
|---|---|
| Slots | `~/.ailang-slots/<repo>/<mission>/<role>-<n>` (`exec` and `judge` have 2 each, every other role 1) |
| A slot's lock | `<slot>.lock/owner`: the fire id, driver PID, its start time, the role and the epoch |
| Mission Go cache | `~/.cache/ailang-mission-go` (exported by `tools/launchd/mission-control.sh`) |
| Slot log | `~/.ailang/state/slots/slots.log` |
| Salvaged work | `~/.ailang/state/slots/<repo>_<mission>_<role>-<n>/salvage-<ts>/` (the slot id) |
| Pinned detached commits | `refs/salvage/slots/<slot>/<ts>` in the mission's repo |

Commands, all in `tools/launchd/mission-worktree.sh`:

```bash
bash mission-worktree.sh acquire MISSION ROLE SHA [BRANCH]   # pending PATH | busy | failed:*
bash mission-worktree.sh wait PATH 45                        # ready | pending | failed:*
bash mission-worktree.sh held "$MISSION_FIRE_ID" ROLE        # the slots this fire holds
bash mission-worktree.sh release-fire "$MISSION_FIRE_ID"     # what the driver's EXIT trap runs
```

## Lifecycle

1. **Owner.** A slot belongs to the *fire*, meaning the driver process named in `MISSION_FIRE_ID`.
   It does not belong to the tool call that acquired it. A lock is taken over only when that
   driver is provably dead: its PID is gone, or the PID now has a different start time.
2. **Reset.** Acquiring an existing slot salvages any uncommitted work (below), then runs
   `checkout --detach --force <SHA>` and `clean -ffdx`. `wait` answers `ready` only once `HEAD` is
   the SHA and `git status` is empty. Otherwise it answers `failed:not_clean_after_reset` and
   removes the slot, so the next acquire starts from a fresh checkout.
3. **Release.** The driver releases all of a fire's slots when it exits, including on TERM, INT
   and HUP. After a SIGKILL, the next acquire reclaims them.
4. **Fallback.** If `acquire` answers `busy` or there is no fire owner (for example, an attended
   run of the skill), the recipe falls back to the old per-iteration `add` at a sibling of the
   repo and prints `SLOT FALLBACK`. That works, but it is the slow path: cold builds and new
   cache keys.

Sweeps and audits never touch slots. `scripts/worktree_sweep.sh` protects `~/.ailang-slots/`, and
`acquire` refuses a slot root under `/tmp`, under any sweep-protected prefix, or under
`~/dev/sunholo-data`, where the weekly checkout audit deletes idle trees.

## Reading and restoring a salvage

Each `salvage-<ts>/` folder holds:

- `INFO`: `path`, `head`, `branch` and, when a detached commit was pinned, `ref`;
- `staged.patch` (`git diff --binary --cached`) and `unstaged.patch` (`git diff --binary`), kept
  separate so a change staged and then reverted in the file is not lost;
- `index`: a byte copy of the worktree's index, taken before any git command ran;
- `untracked.tar`: untracked files, excluding ignored ones.

To restore, use a tree at the INFO `head`, for example a scratch worktree, never the shared main
checkout:

```bash
S=~/.ailang/state/slots/<slot>/salvage-<ts>
git worktree add --detach ../restore-<ts> "$(sed -n 's/^head=//p' "$S/INFO")"
cd ../restore-<ts>
git apply --index "$S/staged.patch" && git apply "$S/unstaged.patch" && tar -xf "$S/untracked.tar"
```

Use `--index`, not `--cached`: the unstaged patch is relative to the staged content.

If the slot's `HEAD` was a detached commit that no branch or remote contained, it is also pinned:
`git log refs/salvage/slots/<slot>/<ts>`. To keep it, run
`git branch <name> refs/salvage/slots/<slot>/<ts>`.

## Disk checks

```bash
du -sh ~/.cache/ailang-mission-go ~/Library/Caches/go-build ~/.ailang-slots
grep 'mission GOCACHE' /tmp/ailang-mission-<mission>.log | tail -3   # size per fire
```

At 40 GiB (`MISSION_GOCACHE_NOTICE_GB`) a fire runs one bounded age trim before its controller
starts (D-FLEET-55 = A): under the cache-wide lock `~/.ailang/state/mission-gocache.lock`, it
deletes Go cache entries older than 72 hours in the hex buckets. Go's own trim still drops entries
unused for 5 days. `grep 'mission GOCACHE trim' /tmp/ailang-mission-<mission>.log` shows each
pass (`trigger=`, `result=`, `remaining=`). A fire that loses the lock logs `skip reason=busy`. A
pass that fails, or leaves the cache at or above the cap because the working set is younger than
72 hours, sends one inbox notice per mission and outcome per day. A full wipe
(`GOCACHE=~/.cache/ailang-mission-go go clean -cache`, only when no mission is building) is still
the attended last resort; every next build is then cold. A mission cache that keeps growing means
recipes are not using slots: look for `SLOT FALLBACK` in the controller transcript. Design:
`design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md`.

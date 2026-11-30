# Iteration 155: rig disk full, and what one test run did to shared state

## The disk

- At 07:20 CET `git worktree add` for the judge failed at 91% with `No space left on device`.
- `df -k /System/Volumes/Data`: 885 GiB used and about 496 MB free, falling to 147–156 MB during the run. By 07:45 it was 11.4 GB free. This fire deleted nothing, so whatever freed the space was outside this iteration.
- `du -skx` for the largest directories:

| Directory | Size |
|---|---|
| `~/Library/Caches/go-build` | **219 G** |
| `~/.ollama` | 119 G |
| `~/.cache/huggingface` | 91 G |
| `~/dev/sunholo-data` | 89 G |
| `~/.ailang` | 64 G |
| `~/go` | 21 G |
| `~/.ailang-driver-pin` | 13 G (53 worktrees) |

- The fleet deleted nothing. It sent `[urgent]` controlplane message `inbox_1796020025974_a0c2aea9` ([disk-alert.md](disk-alert.md)), and the controller confirmed the body landed with `--peek --json`.

## What `make test-launchd-drivers` did under ENOSPC

The controller ran it from the build worktree `~/.ailang-driver-pin/.fleet-i155-wt`. Its verdict is **UNMEASURED**: 17 of 63 suites failed, and there are 63 ENOSPC lines in the log ([list](launchd-drivers-enospc.txt)). The changed suite `test_pin_root.sh` PASSED inside the same run.

At least one suite also wrote outside its lab:

1. **A real commit on the build branch.** `85f617334` "A", author `test <test@test>`, 07:24:36, adding file `f`.
   - Source: `tools/launchd/test_mission_base.sh` `scratch_clone()`. When `d=$(mktemp -d …)` fails, `d` is empty and `( cd "$d" && git config user.email test@test && … git commit -qm A && git update-ref refs/remotes/origin/dev HEAD && git symbolic-ref refs/remotes/origin/HEAD … )` runs against the caller's checkout, because `cd ""` is a successful no-op in bash.
2. **The shared clone's config.** `~/dev/sunholo-data/ailang/.git/config` gained local `user.email=test@test` and `user.name=test`. Every linked worktree shares that file, including Mark's main checkout and every mission pin, so all their commits would have been authored `test@test`.
3. **The shared remote-tracking ref.** `refs/remotes/origin/dev` was set to `85f617334`, while the remote's `dev` was `40f2fc8c0`.
4. **V1's real heartbeat.** `~/.ailang/state/mission-v1-heartbeat` gained two lines, `06:23:48Z gate-3` and `gate-2`. V1 is disabled (kill switch present; its 07:17 fire skipped), and the reversed order matches a test, not a fire. The likely writer is `test_mission_heartbeat.sh`, which also failed in that run; this is unconfirmed.

Scans: no other worktree HEAD and no other commit since 07:20 is authored `test@test` (`git log --all --since … --author=test@test` found only `85f617334`). No `origin/main` ref was created, and `origin/HEAD` still points at `origin/dev`.

## Repairs (each restores the pre-run state; each verified)

- Branch: `git reset --keep 77baf3230` on the unpushed branch. The tree was clean, and `f` is gone.
- Identity: `git config --local --unset user.email` and `--unset user.name`. Both now resolve to `~/.gitconfig`'s bot identity, the one `77baf3230` was authored with at 07:18.
- **Controller error, then repaired:** the controller also ran `git config --local --remove-section user`, which deleted the clone's pre-existing `user.signingkey`. Commits then failed with `either user.signingkey or gpg.ssh.defaultKeyCommand needs to be configured`.
  - `77baf3230` was signed `G` by `SHA256:7Io3lw8fO8a9SDatEC0YrPiB+ugrZRCs5lKkdrVRy3Y`, which is `~/.ssh/id_ed25519_signing.pub` (`ssh-keygen -lf`).
  - The key was restored as `user.signingkey /Users/voightkampff/.ssh/id_ed25519_signing.pub`. The next commit `97ebe9216` is signed `G` by the same fingerprint.
  - The original value's exact spelling (absolute path, `~`, or key text) is unknown. It is functionally identical.
- Ref: a plain `git fetch --quiet origin` in the clone moved `refs/remotes/origin/dev` back to `40f2fc8c0`, which equals `git ls-remote origin refs/heads/dev`.
- Heartbeat: truncated back to its first 9 lines, which end with V1's 2026-09-14 `complete`. The pre-repair copy was kept for the record.

## Why this is not fixed here, and where it goes

- One item per iteration. And `ailang mission ticket file` refuses the fleet mission: `ticket: the fleet mission works tickets; it does not file them`.
- The text of the ticket that would have been filed is in [unfiled-ticket-mission-base-leak.txt](unfiled-ticket-mission-base-leak.txt). It goes to Mark as a decision ask instead (D-FLEET-50).
- Unmeasured: whether any of the other 15 suites that failed under ENOSPC wrote outside their labs.

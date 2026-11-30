# Fleet iteration 157 — gates

Fire `fleet-1796072111-73267`, attempt 1. Base `f3a55e2ff660cc04a8aa3974188c9be24bf2ec11` @ 2026-11-30T20:56:08Z (Gate 1, `mission-base.sh record gate1`).

## Gate 0 — preflight

- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent (armed).
- gh: `sunholo-voight-kampff`, active.
- Billing tripwire: CLEAN.
- Pin worktree tree: clean.
- Routing note empty (undegraded). `MISSION_OVER_RATION=google` (no role uses it).
- Directives (`mission_directives.sh --issue 2504`): 0 allowlisted of 4 comments; watermark file absent, so the whole issue was read. rc 0.
- Self-notices (`mission_gate0_self_notices.sh`, #2504 + `-prev` #2445): rc 0, 0 crash notices, control 852:10 ok. Two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`; 1 hit each), the same two iteration 156 reported. Key names are only in the private notice.

## Gate 1 — observe

- `git fetch origin`: rc 0. Pin HEAD = origin/dev = `f3a55e2ff`.
- Skill drift: `SKILL.md` and all 13 `resources/*.md`, both the resolved symlink copy and the CWD copy, `cmp` equal to origin/dev, file by file. The control (a one-byte stream against `SKILL.md`) fired.
- Open PRs by the fleet account: no `fleet/*` branch open. The i156 record is on origin/dev (log heading `## 156`).
- Ledger: `mission_decisions.sh --check` rc 0, 50 rows. OPEN: D-FLEET-44/45/46/48/49/50/51 (unchanged since 156).
- Tickets: 21 open, all 21 unchanged on signature, `slots_lost`, `last_seen` and `blocking` against iteration 156's `tickets.json` ([diff](ticket-diff.txt)). The newest `last_seen` is `2026-11-30T07:56:53Z`, before iteration 156 ran.

### Dev health at `f3a55e2ff`

- `commits/<sha>/check-runs`: 16 checks. NOT-GREEN: `lint` **failure**. Pending at read time: `test`, `test-windows`, `checks`, the three `Build *` jobs, `launchd drivers (bash 3.2)`, `ailang-core-dev`.
- Required contexts on `dev` (`branches/dev/protection/required_status_checks`): `test`, `lint`, `build`, `docs-gate`, `checks`. So `lint` is **required**.
- The failing step is `make shellcheck-autopush` (`make/code-health.mk:36`), job `142172449628` in CI run `46510569055`:
  `scripts/hooks/test_pre_push.sh` line 85, `SC2010 (warning): Don't use ls | grep`.
- First-party reproduction on the rig (ShellCheck 0.11.0, `-S warning`): HEAD rc 1 with that one finding; the parent's copy of the same file rc 0. The finding is introduced by `f3a55e2ff` (`fix(hooks): pre-push removes its gate worktree on any exit, including a kill`), an attended direct push to `dev` at 20:50Z.
- Scope: `scripts/hooks/*` is a harness path (`tools/launchd/githooks/pre-push` `_scope_is_harness`, line 19). Product loops are refused there, so V1, the repo's owning mission, cannot fix this red from its loop. Only the fleet or an attended session can.
- An attended session is active in the main checkout (`~/dev/sunholo-data/ailang`: local commit `9b7a1439f` not yet pushed, files of `f3a55e2ff` written 21:50 CET). It authored the red commit.
- No commit after `f3a55e2ff` on origin/dev at 21:00Z, and no open PR mentioning `test_pre_push`, SC2010 or shellcheck.
- SonarCloud: not required, not re-measured this fire (iteration 156 recorded it red).

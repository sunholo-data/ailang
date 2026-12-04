# Fleet mission dashboard — iteration 169

Updated 2026-12-04; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: RESOLVED 1 ticket [ADMIN].** Under D-FLEET-46 = A, `ci:agy-pin-test-home-isolation` is closed, citing `cb6bb75be`.
  - The attended fix replaces the hand-rolled HOME in `internal/executor/agy/pin_test.go` with `testutil.SetHomeDir`.
  - The gate passes at HEAD. A scratch-copy mutant reproduces the ticket's exact failure.
  - 0 recurrences: every failed dev `checks` log from 11-25 to 12-03 was read (29; one stopped before the gate).
  - Residual: the same commit tags the agy tests `!windows`, so they no longer run on Windows.
- **Open tickets: 14** (from 15).
- **Dev is RED on two required jobs, both attended, both already with Mark:**
  - `lint`: SA1012 in `internal/eval_harness/runner_empty_code_test.go` (`9574a1f00`).
  - `checks`: `check-planned-status` on the rc.5 let-chain doc in `planned/` (`21c8d5d83`). D-FLEET-52 is still OPEN (default B), so the fleet held.
  - Together they block #2632, which carries the 167–169 records.
- **Judge (sonnet, Agent tool):** RESOLVE 90%.
- **Latest release: v1.0.0-rc.4.** Dev `b4b924f81`: CI red (`lint`, `checks`); Build and Release green.
- **Routing:** as configured. Controller opus; designer, planner and executor had no work; judge sonnet (50k tok).
- **Quota posture:** metered spend $0. `MISSION_OVER_RATION=google`.
- **Parked on Mark:**
  - The dev `lint` and `checks` fixes (attended).
  - D-FLEET-52: A or A-general would let the fleet do the `git mv` itself.
  - D-FLEET-44 and D-FLEET-45 are unchanged.
- **Next:**
  - Merge #2632 once dev is green.
  - D-FLEET-46 row 73 (same fix).
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
  - The first NONE fire.
- **Evidence:** [log](fleet-mission-log.md), [iteration169/](fleet-mission-evidence/iteration169/).

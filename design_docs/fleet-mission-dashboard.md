# Fleet mission dashboard — iteration 170

Updated 2026-12-04; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: RESOLVED 1 ticket [ADMIN].** Under D-FLEET-46 = A, `ci:modelreg-qwen-slug-pricing-mismatch` is closed, citing `cb6bb75be`.
  - The attended fix gives `or-qwen3-8-27b` the same rate as `pi-or-qwen3-8-27b` in `internal/modelreg/models.yml`.
  - The test passes at HEAD. A scratch-copy mutant reproduces the ticket's exact failure.
  - 0 recurrences: every failed dev `test` log from 11-25 to 12-04 was read (37).
  - Residual: the chosen vendor rate is not owner-verified; `make verify-model-pricing` is the networked check.
- **Open tickets: 13** (from 14).
- **Dev is RED on two required jobs, both attended, both already with Mark:**
  - `lint`: SA1012 in `internal/eval_harness/runner_empty_code_test.go` (`9574a1f00`).
  - `checks`: `check-planned-status` on the rc.5 doc in `planned/` (`21c8d5d83`). D-FLEET-52 is still OPEN (default B), so the fleet held.
  - Together they block #2632, which carries the 167–170 records.
- **Judge (sonnet, Agent tool):** RESOLVE 90%.
- **Latest release: v1.0.0-rc.4.** Dev `b63f78721`: CI red (`lint`, `checks`); Build and Release green.
- **Routing:** as configured. Controller opus; designer, planner and executor had no work; judge sonnet (54k tok).
- **Quota posture:** metered spend $0. `MISSION_OVER_RATION=google`.
- **Parked on Mark:**
  - The dev `lint` and `checks` fixes (attended).
  - D-FLEET-52: A or A-general would let the fleet do the `git mv` itself.
  - D-FLEET-44 and D-FLEET-45 are unchanged.
- **Next:**
  - Merge #2632 once dev is green.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes (the last D-FLEET-46 row).
  - The codex-lane `completed_at` fix, attended.
  - The first NONE fire.
- **Evidence:** [log](fleet-mission-log.md), [iteration170/](fleet-mission-evidence/iteration170/).

# Fleet mission dashboard — iteration 168

Updated 2026-12-03; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: RESOLVED 1 ticket [ADMIN].** Under D-FLEET-46 = A, `ci:verify-gap-map-workflow-wiring` is closed, citing `cb6bb75be`.
  - The attended fix is the ticket's own option 2: a one-target documented exemption. The guard is unchanged for every other target.
  - The test passes at HEAD. A `go test -overlay` mutant without the exemption reproduces the ticket's exact failure.
  - 0 recurrences in dev CI from 11-25 to 12-03. All 37 failed `test` jobs from 11-25 to 11-30 were read; one run's job list returned 502.
- **Open tickets: 15** (from 16).
- **Dev is RED on two required jobs, both attended, both handed to Mark:**
  - `lint`: SA1012 in `internal/eval_harness/runner_empty_code_test.go` (`9574a1f00`, 12 runs).
  - **New:** `checks`: `check-planned-status` on `design_docs/planned/v1_0_0/m-let-chain-equation-body.md` (`21c8d5d83`). D-FLEET-52 is still OPEN (default B), so the fleet held.
  - Together they block #2632, which carries the 167 and 168 records.
- **Judge (sonnet, Agent tool):** RESOLVE 90%.
- **Latest release: v1.0.0-rc.4.** Dev `86379b35f` (one data-only commit after `57b5ad65c`): CI red (`lint`, `checks`); Build and Release green.
- **Routing:** controller opus. The codex planner and executor are over the daily ration and were handed to opus and haiku; neither was needed. Judge sonnet (54k tok).
- **Quota posture:** metered spend $0. `MISSION_OVER_RATION=codex openrouter google`.
- **Parked on Mark:**
  - The dev `lint` and `checks` fixes (attended).
  - D-FLEET-52: the original case was overtaken, and a new instance is live. A or A-general would let the fleet do this `git mv`.
  - D-FLEET-44 and D-FLEET-45 are unchanged.
- **Next:**
  - Merge #2632 once dev is green.
  - D-FLEET-46 rows 72 and 73 (same fix), one per fire.
  - Row 78 once M-MISSION-WORKTREE-SLOTS closes.
  - The codex-lane `completed_at` fix, attended.
  - The first NONE fire.
- **Evidence:** [log](fleet-mission-log.md), [iteration168/](fleet-mission-evidence/iteration168/).

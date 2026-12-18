# Fleet iteration 168 — gates and evidence (2026-12-03)

Fire `fleet-1796327529-76029`, attempt 1. Pin = origin/dev `57b5ad65c` (drift 0).

## Gate 0
- Kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing CLEAN.
- Routing: designer `claude:claude-opus-5-5`, planner `opus`, executor `claude:claude-haiku-5-5`, evaluator `sonnet` (agent-tool). The driver's routing note: the codex `gpt-6.2-sol` planner and executor lanes are over the daily ration (probe rc=75), so they were handed to opus and haiku. `MISSION_OVER_RATION=codex openrouter google`.
- Running skill: `SKILL.md` plus 13 resources match origin/dev per file at the resolved symlink target, and the pin is origin/dev.
- Directives: 0 allowlisted on #2504 (23 comments). There is no watermark file, so the whole issue was read.
- Self-notices: 0 crash notices. The same 2 transcript-scan notices on #2445 as iterations 156–167 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`) are already in the log. Control 852:10 ok.

## Gate 1
- Base `57b5ad65cbac3b3855d5bee9af11ebaf72d8dc96` recorded at 19:53:11Z (gate1).
- Open fleet PR: #2632 `fleet/i167-record`, which carries iteration 167's record. That record is this iteration's Gate-1 input, and this record stacks on it.
- Dev CI at `57b5ad65c`: `Build and Release` success, Docs deploy success, **`CI` failure**: 22 check runs, 2 not green.
  - **`lint`** has failed on 12 consecutive runs since attended `9574a1f00` with the same SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31`. It was handed to Mark at 167.
  - **`checks` is a NEW red**: `make check-planned-status` reports `design_docs/planned/v1_0_0/m-let-chain-equation-body.md` (`**Status**: Implemented on dev for rc.5`). The doc came from attended `21c8d5d83` (13:32Z), and the failing job is 144518327345. This is a different doc from D-FLEET-52's original case, which `a66b85410` cleared. D-FLEET-52 is still OPEN with default B, so the fleet does not touch it. Handed to Mark: `user` inbox `inbox_1796328250704_00593ad3`, [text](dev-red-handoff.txt).
- Driver idle snapshot: `tickets=16 ledger=51 open=3 directives=0 inbox=56 required=5 red=2`.

## Gate 2
- 167's Next:
  - (1) Merge i167: blocked, because dev is red.
  - (2) Codex-lane fix: still has no attended taker.
  - (3) Row 78 `disk-full:rig-data-volume`: re-measured, not resolvable. `sprint_M-MISSION-WORKTREE-SLOTS.json` is still `in_progress` (M1–M3 pass, M4 `passes=null`, last written 11-30 10:10), and D-FLEET-46 A resolves row 78 only once that sprint closes.
  - (4) The NONE fire: not observable, because the snapshot changed (red 1 → 2, tickets 17 → 16).
- Pick: queue row 71, `ci:verify-gap-map-workflow-wiring` (triage 55, 11-24). It is one of three rows (71–73) parked at 137 on the D-FLEET-46 question with attended fix `cb6bb75be`. D-FLEET-46 = A (12-01) resolves this class one per fire. Rows 72 and 73 stay for later fires.
- Clause map: **1** UNMEASURED; **2** one ticket closed, filed 11-24 (9 days, not a turnaround win); **3** MET (15 open); **4** NONE fire unobserved; **5** preserved (no code landed).
- At HEAD `57b5ad65c`:
  - `cb6bb75be` is an ancestor of origin/dev, in v0.61.1+. For this ticket it adds one entry, `"verify-gap-map"`, to `notWiredIntoCIVerify` in `internal/cihygiene/gate_wiring_test.go:45`, with the reason "developer-local verification sweep across eight sibling downstream repositories (not checked out in CI)". That is the ticket's own option 2, a documented operator-only exemption. The guard is unchanged for every other target.
  - `go test -count=1 -run TestVerifyTargetsAreWiredIntoAWorkflow -v ./internal/cihygiene/` gives PASS.
  - Mutation, with the tree untouched: the same test through `go test -overlay` with the exemption line removed fails (rc=1) with `gate_wiring_test.go:195: verify-shaped make targets are not wired into any workflow: verify-gap-map`, which is the ticket's exact failure.
- Dev CI since the fix (controller):
  - 11-25..11-30: 144 `CI` runs (95 success, 48 failure, 1 cancelled). All 37 failed `test` jobs were read in full. In 36 of them `internal/cihygiene` is `ok`. In the 37th (11-26, `cc58e9a8a`) it failed on `TestGoTestTimeoutIsDerived`, a different test. `TestVerifyTargetsAreWiredIntoAWorkflow` has 0 hits in all 37 logs. Positive control: the `tools/verify-gap-map` package `ok` line is present in all 37. One run's job list (46039438471) returned HTTP 502 and was not read.
  - 11-30..12-03 (judge): of 100 runs, 0 had a failed `test` job.

## Gate 3
- Designer, planner and executor were not spawned, because a D-FLEET-46 resolution is bookkeeping. Resolver answers: planner `opus fail-closed:env-pin`, evaluator `agent-tool sonnet declared:alias-pin`.
- Evaluator: sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 53,607 tok, 6 tool calls. Verdict RESOLVE 90% ([judge](judge.md)).
- Resolved `ci:verify-gap-map-workflow-wiring` with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`: "resolved … 1 occurrence(s), replied to triage". Open tickets 16 → 15, and the signature is gone from the open list.

## Gate 3b
- Record-only. The record PR is blocked by dev's required `lint` and `checks` reds, neither from this PR.

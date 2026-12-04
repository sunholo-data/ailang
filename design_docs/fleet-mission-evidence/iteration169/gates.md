# Fleet iteration 169 — gates and evidence (2026-12-04)

Fire `fleet-1796350144-41618`, attempt 1. Pin = origin/dev `b4b924f81` (drift 0).

## Gate 0
- Kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing CLEAN.
- Routing env: designer `claude:claude-opus-5-5` (recipe), planner `codex:gpt-6.2-sol` (recipe), executor `codex:gpt-6.2-sol` (recipe), evaluator `sonnet` (agent-tool). `MISSION_OVER_RATION=google`. No routing note this fire.
- Running skill: `SKILL.md` plus 13 resources match origin/dev per file, at both the resolved symlink target and the pin's CWD copy (silent drift loop over both bases).
- Directives: 0 allowlisted on #2504 (24 comments). No watermark file, so the whole issue was read.
- Self-notices: 0 crash notices. The same 2 transcript-scan notices on #2445 as iterations 156–168 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`), already in the log. Control 852:10 ok.

## Gate 1
- Base `b4b924f8176336875ca2087d78275b429d4294e7` recorded at 02:09:59Z (gate1).
- Open fleet PR: #2632 `fleet/i167-record` (head `34f72ded6`), which carries the 167 and 168 records. That is this iteration's Gate-1 input, and this record stacks on it as `fleet/i169-record`.
- Dev CI at `b4b924f81` (three commits after 168's `86379b35f`: dashboard and docs): `Build and Release` success, Docs deploy success, **`CI` failure**: 22 check runs, 2 not green, both the same as at 168.
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31` (attended `9574a1f00`), job 144610329680. Already with Mark.
  - `checks`: `make check-planned-status` still reports the `**Status**: Implemented on dev for rc.5` doc in `planned/` (attended `21c8d5d83`), job 144610329450. Already with Mark; D-FLEET-52 still OPEN (default B), so the fleet held.
- Driver idle snapshot: `tickets=15 ledger=51 open=3 directives=0 inbox=55 required=5 red=2`.

## Gate 2
- 168's Next:
  - (1) Merge #2632: blocked; dev is still red on both required jobs.
  - (2) Row 72 under D-FLEET-46 = A: picked.
  - (3) Row 78: re-measured, not resolvable. `sprint_M-MISSION-WORKTREE-SLOTS.json` is still `in_progress`, last written 11-30 10:10. The codex-lane fix (165) still has no attended taker.
  - (4) NONE fire: not observable (the snapshot changed: tickets 16 → 15).
- Pick: queue row 72, `ci:agy-pin-test-home-isolation` (triage 55, 11-24 16:06Z, 1 slot). Attended fix `cb6bb75be`.
- Clause map: **1** UNMEASURED; **2** one ticket closed, filed 11-24 (10 days, not a turnaround win); **3** MET (14 open); **4** NONE fire unobserved; **5** preserved (no code landed).
- At HEAD `b4b924f81`:
  - `cb6bb75be` is an ancestor of origin/dev (`git describe --contains` → `v0.61.1`). In `internal/executor/agy/pin_test.go` it replaces `t.Setenv("HOME", home)` with `testutil.SetHomeDir(t, home)`, adds the `testutil` import, and adds `//go:build !windows` (also on `agy_test.go`, `subscription_token_test.go`, `termination_test.go`).
  - `/bin/bash scripts/check_home_isolation.sh` → `2596 _test.go files; fixture matches: 3; live exemptions: 1`, `home isolation gate: OK`, rc=0.
  - Mutation on a scratch copy (`HOME_ISOLATION_ROOT=<mktemp>` holding a copy of `internal/executor/agy/`, tree untouched): unmutated control → OK rc=0; with the line reverted → rc=1, `hand-rolled HOME override outside internal/testutil/home.go (use testutil.SetHomeDir): internal/executor/agy/pin_test.go:39`, the ticket's exact message (line 36 then, 39 now after the 3-line header).
  - `go test ./internal/executor/agy/ -run TestDefaultAgyPath_PrefersPinnedInstall -count=1` → PASS.
  - The gate enumerates files with `find` (`scripts/check_home_isolation.sh:53`), a text scan, so the `!windows` tag does not hide the file from it.
- Dev CI since the fix (controller): `gh run list --workflow CI --branch dev --created 2026-11-25..2026-12-04 --limit 400` → 222 runs (07:16Z 11-25 .. 21:23Z 12-03), 79 failed. Every failed run's `checks` job log was read (29 jobs, 130–181 KB each, ANSI-stripped). 0 `hand-rolled HOME` hits and 0 `agy/pin_test.go` hits in all 29. Positive control: the gate's two output lines are present in 28 of 29. The 29th (run 45694963982, 11-25 20:26Z, head contains the fix) stopped earlier at `check-boundaries`, so the gate never ran there; it is not counted as clean.

## Gate 3
- Designer, planner and executor were not spawned: a D-FLEET-46 resolution is bookkeeping, with nothing to design, plan or build. Resolver answers: designer `recipe claude:claude-opus-5-5 declared:provider-pin`, planner `agent-tool opus fail-closed:no-doc` (the role is pinned `codex:gpt-6.2-sol`), executor `recipe codex:gpt-6.2-sol declared:provider-pin`, evaluator `agent-tool sonnet declared:alias-pin`.
- Evaluator: sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 50,435 tok, 4 tool calls. The brief gave the question and the ticket's evidence, not the controller's method or results. Verdict RESOLVE 90% ([judge](judge.md)).
- Judge claim re-checked before use: "the gate is a text scan regardless of build tags". Confirmed: `find "$SCAN_ROOT"` at `scripts/check_home_isolation.sh:53`.
- Resolved `ci:agy-pin-test-home-isolation` with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`: "resolved … 1 occurrence(s), replied to triage", rc=0. Open tickets 15 → 14, and the signature is gone from the open list (count 0).

## Gate 3b
- Record-only. The record PR (#2632, carrying 167–169) is blocked by dev's required `lint` and `checks` reds, neither from this PR.

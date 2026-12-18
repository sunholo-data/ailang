# Fleet iteration 170 — gates and evidence (2026-12-04)

Fire `fleet-1796372598-72227`, attempt 1. Pin = origin/dev `b9f303103` at start (drift 0).

## Gate 0
- Kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing CLEAN.
- Routing env: designer `claude:claude-opus-5-5` (recipe), planner `codex:gpt-6.2-sol` (recipe), executor `codex:gpt-6.2-sol` (recipe), evaluator `sonnet` (agent-tool). `MISSION_OVER_RATION=google`. No routing note this fire.
- Directives: 0 allowlisted on #2504 (25 comments). No watermark file, so the whole issue was read.
- Self-notices: 0 crash notices. The same 2 transcript-scan notices on #2445 as iterations 156–169 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`), already in the log. Control 852:10 ok.

## Gate 1
- Base `b9f30310363054e31b42ab1730b7f401e5c89ab2` recorded at 08:24:10Z (gate1).
- Running skill: `SKILL.md` plus 13 resources match origin/dev per file at both the resolved symlink target and the pin's CWD copy (28 of 28 same, 0 drift).
- Open fleet PR: #2632 `fleet/i167-record` (head `787bec2a3`), carrying the 167–169 records. That is this iteration's Gate-1 input; this record stacks on it as `fleet/i170-record`.
- Dev CI at `b9f303103`: `Build and Release` success, Docs deploy success, **`CI` failure**. 22 check runs; not green: `lint`, `checks` (both unchanged from 169) and `SonarCloud Code Analysis` cancelled (not required).
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31` (attended `9574a1f00`). Already with Mark.
  - `checks`: `make check-planned-status`, the `**Status**: Implemented on dev for rc.5` doc still in `planned/` (attended `21c8d5d83`). Already with Mark; D-FLEET-52 is still OPEN (default B), so the fleet held.
- Tickets: 14 at the start.

## Gate 2
- 169's Next:
  - (1) Merge #2632: blocked; dev is still red on both required jobs.
  - (2) Row 73 under D-FLEET-46 = A: picked.
  - (3) Row 78: not re-measured this fire (one resolution per fire under D-FLEET-46 A).
  - (4) NONE fire: not applicable (a pick was made).
- Pick: queue row 73, `ci:modelreg-qwen-slug-pricing-mismatch` (triage 55, 11-24 16:06Z, 1 slot, blocking none). Attended fix `cb6bb75be`.
- Clause map: **1** UNMEASURED; **2** one ticket closed, filed 11-24 (10 days, not a turnaround win); **3** MET (13 open); **4** NONE fire unobserved; **5** preserved (no code landed).
- At HEAD:
  - `git merge-base --is-ancestor cb6bb75be origin/dev` → ancestor. In `internal/modelreg/models.yml` it changes `or-qwen3-8-27b` from `0.000425`/`0.00255` to `0.000035`/`0.0015` per 1K, the `pi-or-qwen3-8-27b` rate.
  - `go test -count=1 -run TestModels_PricingIsSlugConsistent ./internal/eval_harness/` → `ok`, rc=0.
  - Mutation on scratch copies. The test reads `../modelreg/models.yml` relative to its working directory. So: `go test -c` once, then run the binary from `<tmp>/ctl/internal/eval_harness` (unmutated copy) and `<tmp>/mut/internal/eval_harness` (the two `or-qwen3-8-27b` rate lines restored to `0.000425`/`0.00255`; `diff` shows exactly those 2 lines). The tree was untouched. Control → PASS rc=0. Mutant → rc=1, `"openrouter|qwen/qwen3.8-27b" has 2 different recorded prices across 2 entries … in=0.000425 out=0.00255 <- [or-qwen3-8-27b] / in=3.5e-05 out=0.0015 <- [pi-or-qwen3-8-27b]`, the ticket's exact failure.
- Dev CI since the fix (controller): `gh run list --workflow CI --branch dev --created ">=2026-11-25T07:15:00Z" --limit 500` → 226 runs (earliest 2026-11-25T07:16:00Z, latest 2026-12-04T08:25:06Z), 82 failed. Of the 82 failed runs, the `test` job failed in 37 and passed in 45. All 37 failed `test` logs were read (ANSI-stripped, 100–362 KB each).
  - 0 hits for `TestModels_PricingIsSlugConsistent` or `qwen3.8-27b` in all 37.
  - Positive control: each of the 37 carries the `ok … internal/eval_harness` package line (37/37), so the package ran and passed. The filed job 138560725486 (pre-fix) gives 4 hits for the same pattern.
  - Instrument note: the first package-line pattern (`ok +github…`) read 0 in all 37 because the log separates with a tab. The fixed pattern (`ok[[:space:]]+…`) read 1 in all 37. The first zero was an instrument failure, not a reading.

## Gate 3
- Designer, planner and executor were not spawned: a D-FLEET-46 resolution is bookkeeping, with nothing to design, plan or build. Resolver answers: designer `recipe claude:claude-opus-5-5 declared:provider-pin`, planner `agent-tool opus fail-closed:no-doc` (role pinned `codex:gpt-6.2-sol`), executor `recipe codex:gpt-6.2-sol declared:provider-pin`, evaluator `agent-tool sonnet declared:alias-pin`.
- Evaluator: sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 54,340 tok, 10 tool calls, 318 s. The brief gave the question, the ticket text and a required CI date range (and asked it to print the earliest `createdAt` it got back, per iteration 169's friction 1), not the controller's method or results. Verdict RESOLVE 90% ([judge](judge.md)).
- Judge claims re-checked before use: dev had moved to `b63f78721` (a docs-only commit, `tools/thirdparty-bench/summarize.py` and docs); `git diff b9f303103 origin/dev -- internal/modelreg/models.yml internal/eval_harness/models_pricing_consistency_test.go` is empty, and both qwen rows read `0.000035`/`0.0015` at `b63f78721`. `make verify-model-pricing` exists (`Makefile:315`, needs network).
- Resolved `ci:modelreg-qwen-slug-pricing-mismatch` with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`: "resolved … 1 occurrence(s), replied to triage", rc=0. Open tickets 14 → 13, and the signature is gone from the open list.

## Gate 3b
- Record-only. The record PR (#2632, now carrying 167–170) is blocked by dev's required `lint` and `checks` reds, neither from this PR.

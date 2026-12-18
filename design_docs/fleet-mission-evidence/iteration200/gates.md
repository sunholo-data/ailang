# Fleet iteration 200: gates (2026-12-16, unattended)

Fire `fleet-1797428683-8265`, attempt 1. Controller `claude:claude-opus-5-5`. Pin `9b24e42bc` (drift 0).

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled` is absent, so the mission is armed. gh account is `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Skill drift check, all 14 files: `SKILL.md` and the 13 `resources/*.md` match `origin/dev`. That holds in both the resolved symlink target (main checkout) and the pin. This is the first fire since 197 where the running copy is current.
- Directives on #2759: 0 allowlisted in 3 comments. The watermark file is absent, so the whole issue was read.
- Self-notices on #2759 and #2670: 0 crash notices and 0 transcript notices (control 852:10 ok), rc 0.
- Pending decision: only D-FLEET-56 is OPEN (default B).

## Gate 1
- `origin/dev` = HEAD = `9b24e42bc`. Gate 1 base: `9b24e42bc6152ea4f8a650bc9f19ba8760a87773` at 2026-12-16T13:45:53Z.
- Dev check-runs: 24. Not green: `test-windows`, `Build windows-latest` and `Build macos-latest` are failures, and `race` was pending. The required `test`, `checks`, `lint`, `build` and `docs-gate` are green.
  - `test-windows` has been red on 6 of the last 10 heads, starting at `e01c92293`.
  - It is not a ticket, so it is not a fleet pick. V1 owns dev reds in its territory (Gate 1 scope rule).
- Open tickets: 2, both filed by triage 96 at 07:57Z with 1 slot each: `ci:process-descendants-limitation-probe` and `ci:pipeline-package-timeout`.
- No open `fleet/*` PR. No orphaned fleet work: the `.fleet-i1xx-wt` worktrees are older iterations' landed records.

## Gate 2: pick and reality check
- **Ticket 1 is already fixed on `origin/dev` by `ecaa1c789`** ("fix(docs): list 'Descendants that leave the process group' in UNPROBED.txt", bot, 12-16 08:23).
  - The CI step `Check limitation probes` fails on `4a1236144` and `30e3d25dc`, and passes on all 10 dev heads from `ecaa1c789` to `9b24e42bc` ([checks-by-head.txt](checks-by-head.txt)).
  - Local run at HEAD: 17 probes, 0 failures. With only that line reverted in a scratch copy, the run fails with the ticket's exact error. The scratch control passes ([limitation-probes.md](limitation-probes.md)).
  - Disposition: resolve under D-FLEET-46 = A. This is bookkeeping, which allows a second item.
- **Ticket 2 is not a one-off.** `internal/pipeline` is the slowest package in CI's `go test -timeout 660s ./...` step.
  - Over 25 dev runs it took 333–660 s. It was at or above 90 % of the budget in 4 runs (604, 636, 660 and 615 s) and at 80–89 % in 8 runs ([pipeline-timing.txt](pipeline-timing.txt), [ci-runs.txt](ci-runs.txt)).
  - The goroutine dump shows a slow package, not a hang.
  - Every remedy is outside fleet Authority: the budget is in `.github/workflows/ci.yml`, and the tests are in `internal/pipeline/**`.
  - Disposition: park as out of Authority and hand to V1 (precedent: rows 44, 79 and 80).
- Clause map:
  - Clause 1: UNMEASURED.
  - Clause 2: ticket 1 was resolved about 7 h after filing. Ticket 2 is open and parked out of Authority.
  - Clause 3: MET.
  - Clause 4: unchanged (D-FLEET-56).
  - Clause 5: preserved, since nothing shipped.
  - Row 91 (no ticket) ranks below tickets.

## Gate 3
- Designer: not spawned. Resolver: `recipe claude:claude-opus-5-5 declared:provider-pin`. No design doc was warranted.
- Planner: not spawned. Resolver: `agent-tool opus fail-closed:no-doc`. Nothing to build.
- Executor: not spawned. Resolver: `recipe codex:gpt-6.2-sol declared:provider-pin`. Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Agent tool with `model=sonnet`, `MISSION-ROLE: evaluator`, run in the foreground and read-only. Result: ticket 1 RESOLVE 92 %, ticket 2 PARK-OUT-OF-AUTHORITY 80 %, 0 blocking ([judge.md](judge.md)).
- Ticket 1 was resolved with `--sha ecaa1c789`, and the reply went to triage. Ticket 2 was handed to `mission-v1` as `inbox_1797429169606_683d567b` ([handoff-v1.md](handoff-v1.md)).
  - The body was verified at 2,121 bytes.
  - The verification read marked the message read, so it was re-set to unread with `messages unack`.

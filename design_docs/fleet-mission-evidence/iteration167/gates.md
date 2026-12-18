# Fleet iteration 167 — gates and evidence (2026-12-03)

Fire `fleet-1796305079-932`, attempt 1. Pin `0baeaf336` (2 commits behind origin/dev `7d3dd7a9f`; neither touches the skill).

## Gate 0
- Kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing CLEAN.
- Routing: designer `claude:claude-opus-5-5`, planner/executor `codex:gpt-6.2-sol`, evaluator `sonnet` (agent-tool). `MISSION_OVER_RATION=openrouter google`. Routing note empty.
- Directives: 0 allowlisted on #2504 (22 comments); no watermark file (whole-issue read).
- Self-notices: 0 crash notices; the same 2 transcript-scan notices on #2445 as iterations 156–166 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`). Control 852:10 ok.

## Gate 1
- Base recorded `7d3dd7a9f35b70ab1d94fa01a8687b4f7fd3073b` at 13:38:52Z (gate1) and 13:43:06Z (gate4).
- Skill drift: SKILL.md + 13 resources match origin/dev per file, at the resolved symlink target and in the pin.
- No open fleet PR.
- Dev CI at `7d3dd7a9f`: `Build and Release` success; Docs deploy success (at `0baeaf336`); **`CI` failure — required `lint`**, 18 check runs, 1 not green. Red on 10 consecutive dev CI runs since `9574a1f00` (09:56Z); last green `edf6d893e`. Only error: `internal/eval_harness/runner_empty_code_test.go:6:31: SA1012` (nil Context), from attended `9574a1f00`. Outside fleet scope; handed to Mark (`user` inbox `inbox_1796305441626_98773a2c`, [text](dev-red-handoff.txt)).
- Driver idle snapshot: `tickets=17 ledger=51 open=3 directives=0 inbox=57 required=5 red=1`.

## Gate 2
- Pick: iteration 166's Next item 2, queue row 68 `quorum:claude-p-ration-usage-429` under D-FLEET-46 = A. Item 1 (V1 codex-lane fix) has no taker: V1 still disabled. Item 3 (NONE fire) not observable this fire: the snapshot changed (dev went red, tickets 19 → 17).
- At HEAD: `0222baeb9` is an ancestor of origin/dev and in `v0.60.6`..`v0.64.1`. `anthropicSeatRefused` = `a.Blocked() && a.State != "unknown"`, unchanged; later commits to `design_quorum.go` are the pool change `c100bd445` and the OpenAI seat `41c628b94`. `go test ./cmd/ailang/ -run AnthropicSeat -count=1 -v` → `PASS TestAnthropicSeatRefused_UnreadableIsNotExhausted`.
- Precondition still live: `ailang mission quota --bucket anthropic` → `provider usage: unknown [ENFORCED] — Anthropic usage endpoint returned HTTP 429; CLI fallback also failed`.
- Quorum artifacts (`~/.ailang/state/mission-quorum{,-world,-repos}`), split by file mtime at the merge (2026-11-16 09:37Z):

| Window | files | `@claude-p` seats | present | absent `quota` with `Anthropic bucket blocked by the mission ration` |
|---|---|---|---|---|
| 2026-10-21 → merge | 125 | 11 | 0 | 11 |
| merge → 2026-12-03 | 40 | 12 | 12 | 0 |

  Post-merge seats: 6 in `stapledons-godot` (the ticket's own repo), 6 in `world`; 6 `claude-sonnet-5@claude-p`, 6 `claude-fable-5-2@claude-p` (pool change 11-25). All 12 carry a verdict and tokens (7,419/1,253 to 48,469/4,722).
  Controls: the ticket's own artifact `kerr-black-holes-2026-10-21T22-57-14Z.json` carries the error verbatim; other models still show absent after the merge (7 quota, 2 unreachable, 1 invalid, 1 not-allowlisted), so the parser sees absences. The 7 post-merge `mission ration` strings are all codex seats.

## Gate 3
- Designer, planner, executor: not spawned; a D-FLEET-46 resolution is bookkeeping.
- Evaluator: sonnet, Agent tool, foreground, read-only, RESOLVE 86% ([judge](judge.md)).
- Resolved `quorum:claude-p-ration-usage-429` with `--sha 0222baeb94bd8951c55bb14ce34033195de08258`; replied to stapledon. Open tickets 17 → 16.

## Gate 3b
- Record-only. The record PR is blocked by dev's required `lint` red (not from this PR).

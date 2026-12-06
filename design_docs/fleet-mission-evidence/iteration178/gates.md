# Iteration 178 — Gates 0–2 readings (fire fleet-1796588328-69407, controller claude:claude-opus-5-5)

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent (armed).
- gh: `sunholo-voight-kampff`, active. Billing tripwire: CLEAN.
- Directives: `mission_directives.sh --issue 2504` → 0 allowlisted directives in 35 comments (watermark file absent; whole issue read).
- Self-notices (`mission_gate0_self_notices.sh`, issues 2504 + 2445): rc 1, one crash notice — the 12-05 17:29Z rc=143 kill of iteration 174, already credited at 175. The same two transcript-scan notices on #2445 (`fleet-1795741616-87106`, `fleet-1795874975-65601`) as 156–177; key names only in the private controlplane notice. Control 852:10 ok.
- Routing env: designer `claude:claude-opus-5-5` (recipe), planner `codex:gpt-6.2-sol` (recipe), executor `codex:gpt-6.2-sol` (recipe), evaluator `sonnet` (agent-tool). `MISSION_ROUTING_NOTE` and `MISSION_OVER_RATION` empty; `MISSION_ANTHROPIC_AVAILABLE=1`.

## Gate 1
- Skill drift: SKILL.md and all 13 `resources/*.md` byte-identical to origin/dev at the resolved symlink target (`~/dev/sunholo-data/ailang/.claude/skills/mission-control`) and at the pin CWD copy.
- Base (`mission-base.sh record gate1`): `92569f680398c7fd6350e94f6f3377a8f875ff3e` @ 2026-12-06T20:19:54Z. The pin worktree was at `2b344adf6` (one commit behind); moved detached to origin/dev before reading code.
- Open PRs by the bot account: no `fleet/` branch open.
- Dev CI at `92569f680`: CI / Build and Release in progress at read time. Last completed runs (`2b344adf6`): only `test-windows` (CI) and `Build windows-latest` failed — `TestContentHashToleratesConcurrentAtomicWrites` (`walk_test.go:96`, 46 of 1326 and 83 of 1939 hashes) plus `TestLeaseConcurrent{Takeover,Claims}OneWinner`. Row 80's test, out of fleet scope; non-required.
- Tickets: 14 open (13 from iteration 177's set, unchanged) + 1 new: `idle-fingerprint:controller-inbox-ack-rewakes-next-fire` (stapledon 151, 12-06 15:10Z, 1 slot, blocking none). [ticket diff](ticket-diff.txt), [tickets.json](tickets.json).

## Gate 2
- Index grep (`inbox`, `idle-fingerprint`): rows 126, 142–146, 162, 176 — no prior work on this ticket. `git log origin/dev --grep` for the signature: none.
- Died-mid-flight traces: no open `fleet/` PR; fleet slots hold only earlier landed residue.
- Reproduction (first-party, `/tmp/ailang-mission-stapledon.log`): `09:34:19 idle snapshot … 53d704cd… head=7d3b689 ledger=173 open=3 directives=0 inbox=1 red=0` (iteration 150, recorded) then `16:07:05 idle snapshot … 3ba48fc5… head=7d3b689 ledger=173 open=3 directives=0 inbox=0 red=0` (iteration 151, a full fire). Only `inbox` differs. At HEAD, `--record` promotes `head -1` of the pending file unchanged (`tools/launchd/lib/idle-fingerprint.sh` lines 39–55), so the defect is real.
- Admissibility: `tools/launchd/**`, mechanical (an idle-skip input, not routing, lane order, quota or billing): not HD-2a; same class as rows 76, 77, 81.
- Clause map: 1 UNMEASURED; 2 this ticket moves it (filed 12-06 15:10Z); 3 MET; 4 woken fire (new ticket), correctly not idle; 5 preserved by the done-gate.

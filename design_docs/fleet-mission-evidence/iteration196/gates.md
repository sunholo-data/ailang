# Iteration 196 — gates evidence (controller `claude:claude-opus-5-5`)

Fire `fleet-1797128676-76147`, attempt 1, profile `fleet`, work profile `full`.

## Gate 0 — preflight
- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent (armed).
- gh: `sunholo-voight-kampff` active.
- Billing tripwire: CLEAN.
- Skill drift: SKILL.md and all 13 `resources/*.md` at the resolved symlink target `~/dev/sunholo-data/ailang/.claude/skills/mission-control` match `origin/dev` per file. The pin CWD is at origin/dev `285f332a5` (drift 0).
- Directives: `mission_directives.sh --issue 2670` → 0 allowlisted directives in 19 comments (watermark file absent: whole-issue read).
- Self-notices (`mission_gate0_self_notices.sh`, control `852:10 ok`): the same two #2504 crash notices (12-05 rc=143, 12-07 rc=1), already credited at 175 and 180. 0 transcript notices.
- Ledger: `mission_decisions.sh --check` → valid, 54 rows. OPEN D-FLEET-54 and D-FLEET-55, unchanged.
- Weekly external-issue sweep: not due (the last rotation was 12-07; iteration 181 ran the sweep; the next rotation is Monday 12-14).
- `MISSION_ROUTING_NOTE`: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-sonnet-5-5`.
- `MISSION_OVER_RATION`: `codex google`.

## Gate 1 — observe
- `git rev-parse HEAD origin/dev` → both `285f332a5cac4297f2a0a64b03af0013a6756ef1`. Gate 1 base recorded `285f332a5…@2026-12-13T02:26:06Z`.
- No open `fleet/` PR (`gh pr list --author @me`, filtered to `fleet`).
- Dev check-runs at `285f332a5`: 23. One NOT-GREEN: `Build and Release / Build ubuntu-latest` = failure (run 49021900202, job 150785266257).
  - Log (5.7 MB, ANSI stripped): `--- FAIL: TestRunPolicy_SupervisorProvenance (10.31s)`, `run_policy_hardening_test.go:546: forge exit 3: … exceeded timeout_ms (10s); worker process group killed`.
  - `285f332a5` is iteration 195's record-only merge (docs paths only). `CI` itself was success on the same SHA. The 7 previous `Build and Release` runs on dev are all success.
  - Disposition: re-ran the failed job only (`gh run rerun 49021900202 --failed`) → `Build ubuntu-latest` success, run conclusion success. A transient 10-second-timeout flake in `cmd/ailang` (V1 territory; fleet does not own repo reds). Dev green.
- Open tickets: 2.
  - `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (row 87, parked on D-FLEET-54, unchanged).
  - NEW `resolver:evaluator-reroute-ignores-over-ration` (world 524, 12-12 23:09Z, 1 slot, blocking none).

## Gate 2 — pick
- Pick: the new ticket. Fleet-admissible (`tools/launchd/**`).
- Mechanical, not HD-2a. The fix enforces two rules already in force: the resolver's 2026-09-29 ration-gate header (a lane on an over bucket is never spawned) and generator ≠ judge. List order, the bucket map, thresholds and the env inputs are unchanged.
- Clause map: 1 UNMEASURED; 2 this ticket (filed 12-12 23:09Z) is routable now and moves it, while row 87 is ruling-gated on D-FLEET-54; 3 MET; 4 a woken fire, correctly not idle; 5 kept by the done-gate.
- Index grep (`resolve-role-spawn|over-ration|generator-equals-judge|resolver`): no prior attempt at this defect.
- Died-mid-flight traces: none for this pick. Old `.fleet-i1xx-wt` worktrees are earlier iterations' and unrelated.
- First-party reproduction at `285f332a5` (env -i):
  - `MISSION_OVER_RATION="codex openrouter google"`, executor `claude:claude-sonnet-5-5`, evaluator `sonnet`, fallback `pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus` → `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` (wrong: openrouter over ration).
  - Control (openrouter in budget) → the same line (correct).
  - Fallback `claude:claude-sonnet-5-5,opus` → `reroute claude:claude-sonnet-5-5 generator-equals-judge` (wrong: the reroute recreates the collision).

## Gate 3 — route
- Designer: not spawned. No design doc is warranted for a one-function fix; the plan carries the design (precedent 142, 145, 176, 178, 180).
- Planner: resolver `agent-tool opus fail-closed:env-pin`. Agent tool `model=opus`, `MISSION-ROLE: planner`, foreground, read-only. 111,435 tok, 27 tool calls, 1,036 s.
- Exec slot: `~/.ailang-slots/ailang/fleet/exec-1`, branch `fleet/i196-evaluator-reroute-ration`, base `285f332a5` (no drift since Gate 1).
- Executor: resolver `recipe claude:claude-sonnet-5-5 declared:provider-pin`. Probe through `mission_scoped_run.sh claude-role -- claude-sub` → `ok`, rc 0. Real run backgrounded, 30-min bound: 137 s, 10 turns, 613,933 tok (cache-read 549,715), rc 0, no deviations.
- Controller commit: `a4b245c50`.
- Judge slot: `~/.ailang-slots/ailang/fleet/judge-1`, detached at `a4b245c50`.
- Evaluator: resolver `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` (the executor family collides with the `sonnet` pin; openrouter is in ration this fire). Under the fixed resolver the answer is the same.
  - Probe: the bare documented form (`pi --mode json --no-session --no-tools --no-extensions`) → `ok`, rc 0. The `mission_scoped_run.sh pi-role -- pi …` form refused with `unsupported role lane` (rc 64); `mission_pi_run.sh` applies pi-role itself.
  - Run through `mission_pi_run.sh`, `--max-seconds 2400`: verdict `ok`, rc 0, 226 s, 94 tool executions, 0 provider errors. Handshake acked (`session_protocol_ack` → `acked=true`).
  - **PASS 95, 0 blocking.**

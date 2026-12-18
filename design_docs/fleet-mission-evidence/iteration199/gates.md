# Iteration 199 — Gates 0–2 evidence

Fire `fleet-1797289040-51715`, attempt 1. Controller `claude:claude-opus-5-5` (session).

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent → armed.
- gh: `sunholo-voight-kampff` active.
- Billing tripwire: CLEAN.
- Directives: `mission_directives.sh --issue 2670` → 0 allowlisted directives in 24 comments (watermark file absent; whole-issue read). rc 0.
- Self-notices (`mission_gate0_self_notices.sh`, issues 2670 + prev 2504): rc 1 on the same two #2504 crash notices (comment ids 7442201587, 7471677060), already credited at 175 and 180; control 852 expect 10 got 10; 0 transcript notices.
- Routing note (driver): planner and executor codex lanes over daily ration (probe rc 75) → opus / `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex openrouter`.
- Weekly external-issue sweep DUE (first fleet fire after the 12-14 07:00 rotation; #2670 created 12-07): [issue-sweep.md](issue-sweep.md) — 157 enumerated = search total 157; 0 new queue items.

## Gate 1
- Pin HEAD = origin/dev = `9ed54dcaa9a4de40165e029788a565f6aaa974ed`; Gate 1 base recorded 2026-12-14T22:58:57Z.
- Skill drift (per-file, both copies): the pin copy (CWD) matches origin/dev on all 14 files. The RESOLVED symlink target (`~/dev/sunholo-data/ailang`, the main checkout: 95 behind origin/dev, 4 ahead, dirty tree) differs on SKILL.md, gate-2-pick, gate-3-route, gate-4-record, gate-5-retro; the other 9 match. The resolved copy is the OLDER vintage (codex model names, missing #2726's evaluator-reroute sentence, #2729's re-screen paragraph, #2731's pi probe note, and 198's own rule-(c) fix). Followed the origin/dev (pin) copy, per origin SKILL.md rule (c) as fixed at iteration 198.
- Open PRs by the bot account: none on a `fleet/*` branch (all `coordinator/*`, `world/*`, `triage/*`, `v1/*`, `docs/*`, `feat/*`, `fix/*` — not this mission's).
- Dev CI at `9ed54dcaa`: 22 check-runs; at Gate 1 three were still pending (`launchd drivers (bash 3.2)`, `Build macos-latest` ×2), none red. Docs-Deploy success.
- Slot traces: exec-1 on `fleet/i198-pi-probe-provider-refusal` (landed), exec-2 untracked `.snap/`, plan-1 untracked `plan_iter184.md`, record-1 on `fleet/i198-record` (landed) — leftovers of landed iterations, no unfinished work.

## Gate 2
- Ticket queue (`ailang mission ticket open --json`): one ticket, `prune:iter-state-deletes-live-plan-scratch` (world 535, 12-14T19:02Z, 1 slot, blocking none).
- Ledger: OPEN = D-FLEET-56 only (not a pick).
- Clause map: 1 UNMEASURED; 2 (median turnaround ≤48 h) — this ticket open ~4 h, non-policy → moves it; 3 MET (the only open ticket is the pick; row 91 open without a ticket); 4 unchanged (D-FLEET-56); 5 preserved by the done-gate.
- Reality check at HEAD: `_mc_prune_iter_state` (`tools/launchd/mission-control.sh:2577-2617`) ranks by the top-level dir mtime (`stat -f %m`). `/tmp/ailang-mission-world.log` lines 27/158/222: `iter-state: pruned 2 … (kept 5)` 12-14 11:56:53 and 19:57:27, `pruned 1` 23:56:59. `~/.ailang/state/world-iter528` absent. World runs this repo's driver (plist → `~/dev/sunholo-data/ailang/tools/launchd/mission-control.sh`, pin-re-exec to `~/.ailang-driver-pin/world` at origin/dev). Defect present; reach = origin/dev.
- Already landed? `git log origin/dev --grep 'prune|iter-state|plan-scratch|keep-marker' -i`: only #2635 (`920bbd24f`, the prune itself). Not fixed.
- Mechanical vs HD-2a: disk retention of per-iteration scratch; no routing, lane order, quota/ration threshold or billing guard → mechanical.
- Designer: not spawned. A one-function driver fix with a bounded marker contract needs no design doc; the plan carries the design (precedent 196, 198).

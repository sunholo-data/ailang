# Iteration 198 — Gates 0–2 evidence

Fire `fleet-1797187552-24956`, attempt 1. Controller `claude:claude-opus-5-5` (session).

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent → armed.
- gh: `sunholo-voight-kampff` active.
- Billing tripwire: CLEAN.
- Directives: `mission_directives.sh --issue 2670` → 0 allowlisted directives in 22 comments (watermark file absent; whole-issue read). rc 0.
- Self-notices (`mission_gate0_self_notices.sh`, issues 2670 + prev 2504): rc 1 on the same two #2504 crash notices (12-05 rc 143, 12-07 rc 1), already credited by iterations 175 and 180; control 852 expect 10 got 10; 0 transcript notices.
- Routing note (driver): planner and executor codex lanes over daily ration (probe rc 75) → opus / `claude:claude-sonnet-5-5`. `MISSION_OVER_RATION` = `codex openrouter google`.

## Gate 1
- Pin HEAD = origin/dev = `5f934fb1be2e35f8c37b8b91b56e301bbf1f783e`; Gate 1 base recorded 2026-12-13T18:47:02Z.
- Skill drift: SKILL.md and 9 of 13 `resources/*.md` match origin/dev at both the pin and the resolved symlink target (`~/dev/sunholo-data/ailang`, the main checkout, 87 commits behind origin with 4 unpushed commits and a dirty tree). gate-2-pick, gate-3-route, gate-4-record and gate-5-retro differ: the RESOLVED copy is the OLDER vintage (codex model names; gate-5's re-screen-fire paragraph from #2729 missing; gate-3's evaluator-reroute sentence from #2726 missing). This fire followed the origin/dev (pin) copy — the mission-agreed rules — because SKILL.md is identical in both, so rule (c)'s premise does not pick a side, and the resolved copy is strictly behind.
- No open `fleet/*` PR. Dev CI: CI success, Build and Release success @ 5f934fb1b; Docs-Deploy success @ ae361e927; check-runs total 20, none red.
- Slot traces: exec-1/exec-2 carry an untracked `.snap/`, plan-1 an untracked `plan_iter184.md` — leftovers of landed iterations, no unfinished work.

## Gate 2
- Ticket queue (`ailang mission ticket open --json`): one ticket, `probe-false-green:pi-ollama-429-rc0` (stapledon 169, 1 slot, blocking none) = queue row 90.
- Ledger: valid, 55 rows; OPEN: D-FLEET-56 only (not a pick).
- Clause map: 1 UNMEASURED; 2 (median turnaround ≤48 h) — row 90 open ~16 h, non-policy → moves it; 3 MET; 4 unchanged (D-FLEET-56); 5 preserved by the done-gate.
- Reality check at HEAD: `_mc_probe_pi` (`tools/launchd/lib/lane-probe.sh:149-160`) ends in the bounded pi call → returns pi's rc only. Defect present.
- Live repro attempt: `pi --mode json … --model ollama/kimi-k3.1-pro:cloud` and `ollama/deepseek-v4.1-flash:cloud`, each bounded 120 s with perl alarm → both rc 142 (alarm), 0 bytes. Inconclusive (neither a repro nor a refutation); the ticket's shape is carried by the real capture `tools/launchd/testdata/pi-ndjson/quota-429-ollama-session-limit.ndjson`.
- Mechanical vs HD-2a: probe classification (rc 2 = unusable, as `_mc_probe`/`_mc_probe_agy`), no lane order / ration / threshold change → mechanical.
- Weekly issue sweep: not due (last 12-07; next after the 12-14 rotation).

# Fleet iteration 166 — gates and evidence (2026-12-03)

Fire `fleet-1796290017-11434`, attempt 1. Pin = origin/dev = `04fa116fc`, drift 0.

## Gate 0
- Kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing CLEAN.
- Routing: designer `claude:claude-opus-5-5`, planner/executor `codex:gpt-6.2-sol`, evaluator `sonnet` (agent-tool). `MISSION_OVER_RATION=google`. Routing note empty.
- Directives: 0 allowlisted on #2504 (21 comments); no watermark file (whole-issue read).
- Self-notices rc 0: 0 crash notices; 2 transcript-scan notices on #2445, the same as iterations 156–165 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`). Control 852:10 ok.

## Gate 1
- `git rev-parse HEAD origin/dev` both `04fa116fca722367212cdc33f12c822e40bcc588`. Base recorded 09:27:50Z.
- Skill drift: 28 of 28 files (SKILL.md + 13 resources, at the resolved symlink target and in the pin) match origin/dev.
- No open fleet PR (#2630 merged as `5e4079f66`).
- Dev CI: `CI`, `Build and Release`, Docs deploy success at `04fa116fc`; check-runs total 24, none not-green.

## Gate 2
- Tickets: 19 open, the same set as 165. Top by slots (`reporting:daneel-reports-not-declared-triage`, 20) is outside fleet scope (multivac config).
- 165 Next item 1: the `mission-v1` message `inbox_1796266719701_28bca885` is unread; `~/.ailang/state/mission-control.disabled` exists (V1 disabled).
- Driver log: `idle snapshot taken for fleet-1796290017-11434 (b4d384346ff4… tickets=19 ledger=51 open=3 directives=0 inbox=59 required=5 red=0)`, byte-identical to 165's.

## Ticket re-check (D-FLEET-46 = A, D-FLEET-40 = A)
- At HEAD: `ad2148b23` is an ancestor of origin/dev, `v0.60.6`, `v0.64.1`. `go test ./internal/coordinator/ -run 'Requeue|ReQueue|Shutdown' -count=1 -v`: `TestTaskClaimedDuringShutdownIsRequeued` PASS, `TestTransientDispatchErrorRequeuesAfterShutdown` PASS. `dbe4b26a3`, `3f9a0c092`, `face88a3f` are ancestors of origin/dev.
- Code identity in prod: the `Failed to dispatch task %s to Cloud Run Job` Printf is line 443 in `ad2148b23^` and line 445 in `ad2148b23`, `v0.60.6` and `v0.64.1`. Prod revisions `00262-tzn` (created 2026-11-18T09:01Z) and `00273-m4w` (2026-11-26T17:59Z) log it at `:445`.
- Prod since release ([prod-shutdown-strands.txt](prod-shutdown-strands.txt), [prod-counts.txt](prod-counts.txt)): two strands, both recovered (task-207a73de 11-21, task-a12e45ac 11-30). 0 stale-detector failures, 0 publish failures, 0 failed re-queues since 11-03.
- Log retention: `gcloud logging buckets list` shows the 30-day bucket; dated probes found coordinator lines on 10-20 and 11-03 but none on 10-25 or 11-01, so the reliable window starts about 11-03. The fix's release (11-18) is inside it.
- Not used: 0 `Container terminated on signal` lines in `cloud_run_job` logs since 11-03 (no in-window positive control).

## Resolution
- `ailang mission ticket resolve <sig> --resolution … --sha ad2148b2339567e3937df6970869829689478a3e` for both signatures: rc 0, each `replied to attended`. `ailang mission ticket open --count`: 17.

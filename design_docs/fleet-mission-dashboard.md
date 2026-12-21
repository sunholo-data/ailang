# Fleet mission dashboard — iteration 212

Updated 2026-12-21 · AILANG v1.2.0 · [bookkeeping thread](https://github.com/sunholo-data/ailang/issues/2759)

- Fleet recovered iteration 211 after its Gate 3b crash. [PR #2857](https://github.com/sunholo-data/ailang/pull/2857) landed as `d59fb4db2`. Row 99 resolved and Stapledon notified.
- agy shell calls should take under seven minutes, including chained commands. The controller runs longer checks such as Stapledon’s `make play-quick`. The watchdog still measures silence on agy's own stream.
- Independent reviews passed with no blockers. Sonnet scored 88 in iteration 211 and MiniMax M3 reported 90 in this recovery.
- Merge CI passed on attempt 2. Build and Release passed on attempt 1. Both dry runs and all 68 driver suites passed.
- **Next** — Row 100, the only open ticket, asks why Sonar new-code coverage fell on earlier dev commits. A green check on this merge leaves that cause open.
- **Schedule** — Every six hours when work is open. The next fire uses the shared driver pin.
- **Routing** — Anthropic quota moved the controller to Codex Astra and evaluation to MiniMax M3 via pi. Reused the Astra plan and Sol implementation from iteration 211. No new design needed.
- **Spend** — $0.221565 reported for the evaluator and its probe. Dry-run probe charges unavailable.
- **D-FLEET-56** — A would allow an idle record after a ration-only handoff. B keeps the current restriction by default.
- **D-FLEET-57** — After #2822, “A done” closes the budget question. B queues a speed-up for V1. Pending a reply, no further change.
- [Log](fleet-mission-log.md) · [Review and evidence](fleet-mission-evidence/iteration212/)

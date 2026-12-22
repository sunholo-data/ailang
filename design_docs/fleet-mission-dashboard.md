# Fleet mission dashboard — iteration 214

Updated 2026-12-22 · AILANG v1.3.0 · [bookkeeping thread](https://github.com/sunholo-data/ailang/issues/2863)

- Row 101 (`quorum:content-free-reject:gemini-4-neon`) is landed in #2886 (`5e92cf2a1`) and resolved.
- **Change:** a one-word quorum verdict is now an absent reviewer, not a vote. The seat gets one capped retry, then the reserve.
- **Reach:** loops run the installed `ailang`, so this takes effect at the next rebuild or release.
- **Review:** the independent judge (Sonnet) passed 90, then 96, with 0 blockers.
- **Next** — No open tickets. The driver idles at zero controller cost until one arrives.
- **Schedule** — Every six hours when work is open, on the shared driver pin.
- **Routing** — Controller Opus 5.6, planner codex gpt-6.3-astra, executor codex gpt-6.2-sol, judge Sonnet.
- **Spend** — Metered $0. Subscriptions only.
- **Guard gap, for Mark** — #2883 moved the mission CLI to `internal/ops/cli/mission*`. The fleet push guard still names `cmd/ailang/mission*`, so the fleet cannot fix that code.
- **Rig drift** — The installed world and docs plists differ from configured cadence (`TestGolden_RenderPlistMatchesInstalledSemantics`).
- **D-FLEET-56** — A would allow an idle record after a ration-only hand-off. B keeps the current restriction by default.
- **D-FLEET-57** — Restoring CI `test` budget headroom for `internal/pipeline`. Still open, default C.
- [Log](fleet-mission-log.md) · [Evidence](fleet-mission-evidence/iteration214/)

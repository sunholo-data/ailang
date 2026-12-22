# Fleet mission dashboard — iteration 215

Updated 2026-12-22 · AILANG v1.4.0 · [bookkeeping thread](https://github.com/sunholo-data/ailang/issues/2863)

- Row 102 (`ci:sonar-new-code-coverage-dev`) is resolved as a diagnosis. No code changed.
- **Cause:** the platform split moved old code, which SonarCloud counted as new. The v1.4.0 tag then reset the window, so today's green is an empty pass.
- **For a product owner:** #2897. The CI coverage filter drops six tested packages, two new packages have no tests, and someone must choose whether `internal/ops/cli` counts toward coverage.
- **Review:** the independent judge (Sonnet) failed round 1 at 58 and passed round 2 at 89.
- **Next** — No open tickets. The driver idles at zero controller cost until one arrives.
- **Schedule** — Every six hours when work is open, on the shared driver pin.
- **Routing** — Controller Opus 5.6, planner codex gpt-6.3-astra, executor codex gpt-6.2-sol, judge Sonnet.
- **Spend** — Metered $0. Subscriptions only.
- **Guard gap, for Mark** — #2883 moved the mission CLI to `internal/ops/cli/mission*`. The fleet push guard still names `cmd/ailang/mission*`, so the fleet cannot fix that code.
- **D-FLEET-56** — A would allow an idle record after a ration-only hand-off. B keeps the current restriction by default.
- **D-FLEET-57** — Restoring CI `test` budget headroom for `internal/pipeline`. Still open, default C.
- [Log](fleet-mission-log.md) · [Evidence](fleet-mission-evidence/iteration215/)

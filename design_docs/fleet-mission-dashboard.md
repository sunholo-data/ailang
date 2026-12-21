# Fleet mission dashboard — iteration 213

Updated 2026-12-21 · AILANG v1.2.0 (v1.3.0 release prep on dev) · [bookkeeping thread](https://github.com/sunholo-data/ailang/issues/2863)

- Row 100 (`ci:sonar-new-code-coverage-dev`) is resolved as a measured diagnosis under D-FLEET-53 = A. No code fix exists.
- **Cause:** the reds were real uncovered new code, not lost reports. `internal/ast/test_body_hygiene.go` (from #2855) is tested only from other packages, so CI's per-package profile reads 0/203.
- **Why dev went green:** the v1.2.0 tag rolled Sonar's `previous_version` window. No tests were added.
- **Hand-off:** the product test gap is filed as #2867. Its owner, V1, has been disabled since 09-14.
- **Review:** the independent judge (Opus) passed 84, then 90 after the hand-off moved off the disabled V1 inbox, with 0 blockers.
- Weekly issue sweep: 24 open issues, 0 new queue items.
- **Next** — No open tickets. The driver idles at zero controller cost until one arrives.
- **Schedule** — Every six hours when work is open, on the shared driver pin.
- **Routing** — Codex was over its daily ration. Controller Opus, executor Sonnet (claude recipe), judge Opus (rerouted from Sonnet for generator ≠ judge).
- **Spend** — Metered $0. Subscription only.
- **D-FLEET-56** — A would allow an idle record after a ration-only hand-off. B keeps the current restriction by default.
- **D-FLEET-57** — Restoring CI `test` budget headroom for `internal/pipeline`. Still open, default C.
- [Log](fleet-mission-log.md) · [Evidence](fleet-mission-evidence/iteration213/)

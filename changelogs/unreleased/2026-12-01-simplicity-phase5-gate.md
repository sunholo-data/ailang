### Changed — v1.0.0 Simplification Program (Phase 5 / Gate G5) (2026-12-01)

Release-gate measurement diff for the v1.0.0 Simplification Program ([M-V1-SIMPLIFICATION](design_docs/planned/m-v1-simplification-program.md)), comparing the Phase 0 baseline (`2026-09-14`, `a21e5b24b`) against the pre-release snapshot (`2026-11-30`, `ee21d99b1`) via `make simplicity-metrics`.

| Metric | Phase 0 (2026-09-14) | v1.0.0 (2026-11-30) | Gate | Status |
|---|---:|---:|---:|---|
| Core closure leak roots (`sqlite3`, `otel`, `grpc`, `websocket`, `gcp`) | 5 | 0 | 0 | PASS |
| Core closure platform packages | 4 | 0 | 0 | PASS |
| Top-level visible CLI commands (`ailang --help`) | 89 | 17 | ≤ 20 | PASS |
| Visible commands with `--help` exit 0 | ~70% | 100% (73/73) | 100% | PASS |
| Independent backend-switch env vars | 6 | 1 | ≤ 1 | PASS |
| Root `sprint_*` files | 0 | 0 | 0 | PASS |
| Dependabot open alerts (critical / high / medium / low) | — | 0 / 0 / 0 / 0 | 0 | PASS |
| Core closure non-leaf internal packages | 41 (total) | 40 (63 incl. 23 leaves) | ≤ 36 | Waived (1.x) |
| `os.Getenv` sites outside `internal/config` | 388 | 5 | 0 | Waived (1.x) |
| Env vars documented | 11% (24) | 95% (283/295) | 100% | Waived (1.x) |
| `internal/` packages missing `// Package` comment | 17 | 14 | 0 | Waived (1.x) |
| Skill trees (`.agents/skills` vs `.claude/skills`) | 2 | 2 (generated copy + CI gate, D5) | 1 | Waived (D5) |
| Always-on instruction surface (`CLAUDE.md` + rules + skill descriptions) | 26,780 B | 29,633 B | ≤ 25,600 B | Waived (1.x) |
| Tracked files (`git ls-files`) | 24,829 | 31,524 | < 8,000 | Waived (D6: baselines stay tracked) |
| `make test-core` wall time | n/a | 237 s | < 15 s | Waived (1.x) |
| Unreachable functions ratchet (`deadcode`) | — | 1,455 | ≤ 1,301 | Waived (1.x) |

All security-boundary and user-facing CLI gates (zero core leak roots, zero platform packages in the language core closure, 17 visible top-level commands, 100% `--help` coverage, single storage-plane switch) passed. Physical binary split (Phase 3b, `ailang-ops`) and the remaining internal-hygiene / test-speed targets are waived for v1.0.0 and tracked for `1.x`.

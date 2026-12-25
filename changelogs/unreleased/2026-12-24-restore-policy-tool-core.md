### Fixed — Restore `policy-tool` and `policy-check` to core `ailang` binary (#2990) (2026-12-24)

`ailang policy-tool` and `ailang policy-check` are core capability/confinement commands used by `ailang-world` and sandboxed hosts, not fleet-ops commands. Restored `pkg/policytool` (backed by public `pkg/fileguard`, `pkg/policy`, `internal/proctree`, and `internal/config`) and wired both `policy-tool` and `policy-check` back into the core `ailang` binary (`-tags ailang_lang`) so `PATH=/usr/bin:/bin ailang policy-tool --help` and `ailang policy-check --help` succeed without `ailang-ops`.

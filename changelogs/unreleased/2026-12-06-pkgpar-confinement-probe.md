### Added — `tools/pkgpar_confinement_probe.sh`

A probe for the package-swarm experiment (TST-SWARMX-03). It checks that a per-agent macOS
`sandbox-exec` profile lets an agent write only its own package, scratch space, and its own
checkpoint-store and lease entries:
- **`ailang` mode** (no model): the package commands succeed inside a worker sandbox, and
  claiming or checkpointing a sibling, shell writes and `launchctl submit` are refused.
- **`agent <executor> <model>` mode:** one agent turn tries native-tool and shell writes outside
  its package, and the filesystem gives the verdict.

First run, 2026-12-06: Claude Code, Codex, agy and the ailang workflow are confined; pi is
pending because its lanes were out of quota.

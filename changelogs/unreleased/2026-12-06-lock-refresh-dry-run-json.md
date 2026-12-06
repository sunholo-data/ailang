### Added — `ailang lock --refresh-checkpoints --dry-run --json`

The refresh dry run can now print JSON. It gives one entry per checkpoint dependency:
- `name` and `status`: `new`, `current` or `change`;
- the locked and HEAD digests;
- the change `class` (A/B/C/U) and `deps_changed`;
- the `added` and `removed` signatures.

A harness reads the class from this instead of parsing the text. The text output is unchanged.
`--json` without `--dry-run` is refused. This is TST-SWARMX-07 of the package-swarm experiment.

### Fixed — the refresh dry run no longer fails in a dependency diamond

Take a package that depends on a shared dependency both directly and through another
checkpoint, for example report → parse → model plus report → model. When the shared
dependency checkpointed a breaking change, `lock --refresh-checkpoints --dry-run` used to fail
with "dependency conflict" and report nothing, in exactly the case agents poll it for.

It now compares each direct dependency's HEAD with the lock and reports the class. It also
states that the refresh itself would be refused now, as `refresh_error` in `--json`. The real
refresh is still refused. The swarm pilot's mock run found this.

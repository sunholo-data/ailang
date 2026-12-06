### Added — `ailang lock --refresh-checkpoints --dry-run --json`

The refresh dry run can now print JSON. It gives one entry per checkpoint dependency:
- `name` and `status`: `new`, `current` or `change`;
- the locked and HEAD digests;
- the change `class` (A/B/C/U) and `deps_changed`;
- the `added` and `removed` signatures.

A harness reads the class from this instead of parsing the text. The text output is unchanged.
`--json` without `--dry-run` is refused. This is TST-SWARMX-07 of the package-swarm experiment.

### Fixed — `ailang lock --refresh-checkpoints --dry-run` writes nothing for a package with no dependencies

For a package with no dependencies, the dry run printed the plain "No dependencies to resolve"
text, ignored `--json`, and generated `ailang.lock`, so a dry run wrote a file. It now reports
an empty refresh (`{"dependencies": [], "written": false}` under `--json`) and writes nothing.
The swarm harness's refresh cascade starts from exactly these packages, at the bottom of the
dependency graph.

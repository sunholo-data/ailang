### Added — pkgpar pilot: motoko worker lane and private-ollama routing

- `tools/pkgpar_swarm/pilot.sh` accepts `motoko:<ollama-model>` ladder lanes: motoko headless
  with `PILOT_MOTOKO_PROFILE` (default `ollama_12b`) from `PILOT_MOTOKO_REPO` (default
  `~/dev/mk-12b`), the ft-compact-v1 teaching in the system role, the repository root as workdir,
  and a per-attempt profile whose SolverJudge checks the package's done-state (no todo body,
  `ailang check --package .`, HEAD moved). Receipts parse motoko's session JSONL.
- `PILOT_OLLAMA_URL` points both local lanes (pi and motoko) at another ollama, e.g. a private
  multi-slot 16k-context server, so parallel workers are not serialised by the rig's single slot.
- With `PILOT_RIG_LOCK=wait` the pilot posts a cooperative-yield request
  (`PILOT_YIELD_SECS`, default 3 h) before queueing and clears it on exit.
- Chess run 9 (interim) in `design_docs/planned/v0_63_0/m-pkg-swarm-escalation-experiment.md`:
  AILANG 12B does not yet hold tier 0 as a package worker (trained only on
  `benchmark/solution.ail` episodes); the Haiku control replicates run 8.

# Mission Dashboard — Motoko

*Snapshot, overwritten every iteration. History lives in the charter STATUS stamps and the log.*
**Last refreshed**: 2026-12-30 (iteration 40 — World episode `sched-20261230t023708z-2808b5a4`)

## Where the mission is

**Rig & anchor status**: Evals on the rig now run `~/dev/mk-20261228` (`sunholo/main-dst-20261228` @ `7004de52` = upstream `main` `dd3cf752` + carried eval profiles + `ailang.lock` on v1.7.0 + `compaction_ai` crash fix PR #372 + Qwen4 35B-A3B local profile at `context_limit: 131072`, `MOTOKO.md` §§23–25). Note the 2026-12-29 local eval boundary: Qwen4 35B-A3B replaced qwen3.8 27B and Ollama moved `0.40.19 -> 0.40.25`; never pool local rows across `2026-12-29`.

**Iteration 40 (2026-12-30)**: Closed the motoko main (ABI 8.0) resolved-config and `context_limit_resolved` telemetry/guard gap on `sunholo-data/ailang` (Row 22a + Clause 4):
- Pure Z3-verified AILANG rules `tools/motoko/resolved_config_rules.ail` (`5/5` obligations verified via `ailang verify`, `0` caveats) + `pkg/embed` parity and 33-row active `models.yml` profile/context-envelope audit (`tools/motoko/resolved_config_rules_test.go`).
- `pkg/executor/motoko` now extracts `resolved_profile` and `resolved_extensions` from ABI 8.0 host `session_start`, `motoko_commit` and `cumulative.compaction_ai_applied` from `state_delta`/`run_summary`, and `resolved_context_limit` + `resolved_context_limit_source` from step-0 `context_limit_resolved`, and refuses pre-flight any repo profile loading `compaction_ai` without `agent.context_limit > 0`.
- `pkg/evalsuite/eval_harness` banks `*int` `resolved_context_limit` + `resolved_context_limit_source` and quarantines blind/`*_absent` sessions via `AssertResolvedContextLimit` / `AssertMotokoResolvedConfig`; `pkg/modelreg` `Validate()` requires explicit `motoko_profile` on every `agent_cli: "motoko"` entry.

## Queue top

1. **Row 23** [IN-SPRINT — instrument landed; live reading `[RIG-NEEDED]`] — `ailang-eval harness-kpi` (`pkg/evalsuite/eval_analysis/harness_kpi.go`) is committed and supports `--preset local-qwen4`; needs one host run against banked post-`2026-12-29` Qwen4 rotation rows + one cloud 3-harness cohort to record the first dashboard reading.
2. **Row 22a** [LANDED — iteration 40] — `mk-20261228` profile `context_limit` pins (`262144` / `131072` / `16384`) + anchor ABI 8.0 `context_limit_resolved` parser, pre-flight `compaction_ai` guard, `eval_harness.AssertResolvedContextLimit`, `modelreg` Clause 4 validator, and Z3-verified `resolved_config_rules.ail` (`33/33` active `models.yml` motoko rows passing).
3. **Row 24** [NEXT rig run] — `ailang_tools` paired on/off A/B on local Qwen4 35B-A3B over a benchmark set with headroom under `rig.lock`.
4. **Row 27** — upstream hygiene (only 1 carried profile/lane commit + cherry-picked PR #372 remain on `mk-20261228`, down from 12 on 2026-10-01; see `MOTOKO.md` §§22–24).
5. **Row 20** [PARKED on release/promote] — cloud motoko executor end-to-end verification in test (`MOTOKO.md` §22 moved `Dockerfile.agent-motoko` pin to `8e66888a`).
6. **Row 25** — executor-lane design + gate trial (`motoko:<model>` on World `ailang-code` profile first).
7. **Row 28** [PARKED — after row 25] — ACP worker mode for AILANG World `host/swarm` preserving the `16k` `ollama_12b` envelope.

## Parked on Mark — 1 open decision

- **`D-MOTOKO-RESTART-1`** — launchd `dev.ailang.mission-motoko` kill switch (`~/.ailang/state/mission-motoko.disabled`) remains Mark's alone to remove; confined World schedule iterations do not touch launchd or host kill switches.

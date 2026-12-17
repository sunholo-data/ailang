# Symbiosis Mission — iteration log (append-only)

One entry per mission-control iteration, newest LAST (append). Fixed template — keep every
section, write "none" rather than omitting. Same template as
[v1-mission-log.md](v1-mission-log.md) and [motoko-mission-log.md](motoko-mission-log.md); do not
diverge it, so cross-mission comparisons parse.

```markdown
## N — YYYY-MM-DD — <headline>
**Picked**: <backlog item + why it was top>
**Reality check**: <what git/code verification of the doc's status found>
**Shipped**: <commits/branches/PRs, evaluator result + score, or "parked: reason">
**Routing evidence**: model=<m> task-class=<design|plan|execute|evaluate|mechanical>
  round1-score=<n> rounds=<n> corrections=<n>
  provider=<p> agent=<a> cost=<$<n>|quota-bucket:weekly-fable|quota-bucket:weekly-opus|unknown>
**Ruled out**: <hypotheses/approaches refuted this iteration — the anti-re-chase ledger>
**Retro lane**: <skill-fix: file+change | process-fix: change | backlog: new doc | none>
**Next**: <what iteration N+1 should pick up>
```

---

## 1 — 2026-12-15 — Clause 3 measurement spec landed; transcript measurement blocked on preset confinement (D-5)
**Picked**: Queue item 1 (`[NEXT]` — Recovery rate for each error code, clause 3), top item after ratification (`D-1`/`D-2`/`D-4` RESOLVED).
**Reality check**: Verified directly in confined World episode `sched-20261215t110458z-7dc6a25e` (preset `ailang-docs-agy`, base `0ec9ccf`) that (a) raw 12B and Opus eval transcripts are not in the git worktree (`.gitignore` excludes `eval_results/` except `baselines/` up to `v0.13.0` and `performance_tables/`; transcripts live on the host under `eval_results/finetune-pilot5/`, `~/.claude/projects/*/*.jsonl`, `~/.pi/agent/sessions/*/*.jsonl`, `~/dev/mk-*/.motoko/logfile/*.jsonl`, and `~/.ailang/state/observatory.db`), and (b) `ailang-docs-agy` runs `workspace-exec` with `read_fence: true`, `network: none`, and only 6 docs commands (`docs-sync`, `docs-test-benchmarks`, `docusaurus-build`, `grep`, `ls`, `verify-examples`), while `ailang-cli` refuses `op: "chains"`. Neither `python3` nor `go test` can run in this preset. Also verified two methodological traps in `tools/finetune/extract_traj.py`: its `ERRTXT` regex covers only 4 of the 14 error-code prefixes defined in `internal/errors/codes.go`, and its `episodes()` helper drops failing episodes (which would introduce survivorship bias if reused unmodified for recovery rates). No recovery rates were measured in this iteration.
**Shipped**: `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-rate.md` (Clause 3 measurement spec, full 14-prefix + `UNCODED` taxonomy from `internal/errors/codes.go`, anti-survivorship-bias event definitions, Wilson 95% CI + `n >= 5` routing floor, exact host command & expected output); `design_docs/symbiosis-mission.md` updated with `STATUS 2026-12-15` stamp, `D-5` (OPEN) in the decision ledger, and queue item 1 spec/command notes; `design_docs/symbiosis-mission-log.md` created. No code or tools changed (no untested scripts committed).
**Routing evidence**: model=gemini-4-neon task-class=design
  round1-score=n/a rounds=1 corrections=0
  provider=google agent=agy cost=unknown
**Ruled out**: Reusing `tools/finetune/extract_traj.py`'s `episodes()` or `ERRTXT` directly for Clause 3 (drops failing episodes → survivorship bias; misses 10 of 14 error-code prefixes in `internal/errors/codes.go`). Measuring Clause 3 inside the `ailang-docs-agy` preset without host transcript access or `python3`/`go` exec grants.
**Retro lane**: process-fix: `D-5` opened for Mark — `symbiosis-mission` is scheduled on `ailang-docs-agy`, which cannot run `python3`/`go test` or read host transcripts for non-GPU measurement/tooling work (clauses 1 and 3).
**Next**: Once Mark rules on `D-5` (or runs the host command attended), implement and unit-test `tools/finetune/error_recovery_rate.py`, run it on existing 12B and Opus transcripts, bank the ranked recovery table, and route the 5 lowest-recovery codes (`n >= 5`) to `design_docs/planned/ailang-core-triage/`.

---

## 2 — 2026-12-15 — Clause 3 analyzer implemented and unit-tested; awaiting `[ATTENDED-RUN]` on host transcripts
**Picked**: Queue item 1 (`[NEXT]` — Recovery rate for each error code, clause 3), unblocked for in-repo tool development by `D-5` RESOLVED (`ailang-symbiosis-agy` preset with `py-test-file` / `py-test-finetune`).
**Reality check**: Verified in World episode `sched-20261215t112333z-5d37993d` (preset `ailang-symbiosis-agy`, base `8414251`) that `workspace-exec py-test-file` runs `/opt/homebrew/bin/python3 -B -m unittest` without PyYAML installed. Importing `tools/finetune/extract_traj.py` directly fails with `ModuleNotFoundError: No module named 'yaml'` because `extract_traj.py` imports `extract_lang.py` which imports `yaml`. Therefore `tools/finetune/error_recovery_rate.py` was built strictly zero-dependency (Python 3 stdlib only, inlining the session-parser mappings) so it runs cleanly under system `python3` both in World and on the host. No host transcripts were accessed (per `D-5`); no recovery numbers were measured in this iteration.
**Shipped**: `tools/finetune/error_recovery_rate.py` (zero-dependency Clause 3 analyzer supporting `--eval-dir`, `--chains-json`, `--motoko-glob`, `--pi-glob`, `--claude-glob`, all 14 error-code prefixes from `internal/errors/codes.go` + `UNCODED` sub-grouping, anti-survivorship-bias episode segmentation, per-turn deduplication, Wilson 95% CI, `n >= 5` routing cutoff, D-FT-23 model stratification, and `$HOME`-scrubbed failure excerpts); `tools/finetune/test_error_recovery_rate.py` (9/9 unit tests passing via `workspace-exec py-test-file`, including automated sync verification against `internal/errors/codes.go`); updated `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-rate.md`, `design_docs/symbiosis-mission.md` (queue item 1 flagged `[ATTENDED-RUN]` with exact host command; queue item 2 promoted to `[NEXT]`; `STATUS 2026-12-15` stamp added, 3 stamps retained), `design_docs/symbiosis-mission-log.md`, and `changelogs/unreleased/2026-12-15-symbiosis-error-recovery-tool.md`.
**Routing evidence**: model=gemini-4-neon task-class=execute
  round1-score=n/a rounds=1 corrections=1
  provider=google agent=agy cost=unknown
**Ruled out**: Importing `tools/finetune/extract_traj.py` directly inside zero-dependency stdlib tools (pulls in `extract_lang.py` -> `yaml`, which is absent in system `python3` / `ailang-symbiosis` sandbox).
**Retro lane**: none
**Next**: Queue item 2 (`[NEXT]` — Staleness gate across the three versions, clause 1): record the three versions (language, teaching prompt, harness profile) in `tools/finetune/build_model_card.py` / model card and design/implement the path-filtered staleness gate. In parallel, Mark runs the `[ATTENDED-RUN]` host command for queue item 1 to bank the Clause 3 baseline and route the 5 lowest-recovery error codes.

> **Attended review of iteration 2 (2026-12-15, Claude).** Ran the `[ATTENDED-RUN]` command on the host. The tool works, but finds no AILANG 12B data: the trained tag is mislabelled, motoko verification is not counted, and the held-out run transcripts were not found. The three faults are listed under queue item 1 in the charter. The baseline is not banked. The next iteration must fix these before clause 1.

---

## 3 — 2026-12-17 — Fixed all 3 Clause 3 attended-review faults + durable Motoko session banking
**Picked**: Queue item 1 (`[NEXT]` — Recovery rate for each error code, clause 3), re-queued at the top after attended review of Iteration 2 found three faults preventing AILANG 12B data from appearing in the host run.
**Reality check**: Verified all three faults directly against repo ground truth in World episode `sched-20261217t081852z-0bda12aa` (base `c4aec4b`): (1) `normalize_stratum` checked `"p5g2d"`/`"g2d"` before falling back to `"gemma" in cleaned -> "base-12b-untrained"`, so published Ollama tags `ollama/marked/ailang-gemma-4-12b:{v1.1.0,v1.0.0,latest,nvfp4}` (from `tools/finetune/publish_ailang_12b.sh` and `tools/pkgpar_swarm/pilot.sh`) were mislabelled as untrained base; (2) in Motoko v2 (`internal/executor/motoko/testdata/session_motoko_main_success.jsonl` and `tools/finetune/build_g2d_motoko_mix.py`), `BashExec` passes `{"cmd": "ailang", "args": [...]}` (previously `args` was dropped, leaving `"ailang"` which missed `VERIFY_RE`), `EditFile` passes plural `edits: [{"old", "new"}]`, and `motoko-ext-ailang-tools` executes `ailang check` inline on `.ail` `WriteFile`/`EditFile` (`ailang check: OK` / `ailang check: FAILED`, `fmt: NOT formatted` parse errors), whereas sandbox/guard/0-match `WriteFile`/`EditFile` refusals do not run `ailang check`; (3) `tools/finetune/run_g2d_motoko.sh` hardcoded `/tmp/mk-ollama-12b` and `/tmp/mk-ollama-12b-bin` without copying `session_*.jsonl` into `$out_dir` or calling `ailang chains import-motoko`, while `pilot7d` `RunMetrics` rows (`internal/eval_harness/metrics.go`, `internal/executor/motoko/parser.go`) hold compact `tool_call: <Tool> <args>` lines with no tool results. No host transcripts were read (`D-5`) and no GPU work was run; recovery rates remain unmeasured in this episode.
**Shipped**: Updated `tools/finetune/error_recovery_rate.py` (`marked/ailang-*` and `Sunholo/ailang-*` version/quant tag normalization separating `v1.1.0` vs `v1.1.0-nvfp4` vs `v1.0.0`; Motoko v2 `BashExec` `args`, `ailang_check` text/`--json`, `ext_tool` inline check classification, `WriteFile`/`EditFile` refusal exclusion, `dp7_verifier_rejected` compiler errors; multi-`--eval-dir` `pilot7d` `call_only_strata` summary without fabricating error-code exposures; `session_id`/SHA-256 deduplication; `--no-excerpts` flag and deterministic sorted JSON); updated `tools/finetune/run_g2d_motoko.sh` (refuses `/tmp` Motoko paths, snapshots `$MOTOKO_REPO/.motoko/logfile/`, copies new `session_*.jsonl` files into `$out_dir/sessions/`, and imports each via `ailang chains import-motoko`); committed reference fixtures in `tools/finetune/testdata/error_recovery/` and expanded `tools/finetune/test_error_recovery_rate.py` (`13/13` passing under `workspace-exec py-test-file`); updated `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-rate.md`, `design_docs/symbiosis-mission.md` (`STATUS 2026-12-17`, `[ATTENDED-RUN]` + `[GPU-NEEDED]` commands, queue tags), `design_docs/symbiosis-mission-log.md`, and `changelogs/unreleased/2026-12-17-symbiosis-clause3-fault-fixes.md`.
**Routing evidence**: model=gemini-4-carbon task-class=execute
  round1-score=n/a rounds=1 corrections=1
  provider=google agent=agy cost=unknown
**Ruled out**: Deriving error-code exposures from `pilot7d` `agent_transcript` lines (`internal/executor/motoko/parser.go` records truncated `tool_call:` summaries only; tool results lived in `/tmp/mk-ollama-12b/.motoko/logfile/` and were wiped). Counting `WriteFile`/`EditFile` `exit_code != 0` as compiler failures without inline check markers (misclassifies sandbox `EPERM`, `WriteFile refused:` read-before-overwrite guards, and `EditFile` 0-match refusals as `UNCODED` compiler errors). Relying on `mtime` alone instead of pre/post logfile directory snapshotting when banking Motoko sessions from a shared `~/dev/mk-12b` worktree.
**Retro lane**: none
**Next**: Attended host execution of queue item 1's `[ATTENDED-RUN]` analyzer command (and `[GPU-NEEDED]` fresh `marked/ailang-gemma-4-12b:v1.1.0` held-out Core run via `tools/finetune/run_g2d_motoko.sh eval_motoko_core`) to bank the Clause 3 baseline and route top-5 error codes, unblocking queue item 2 (AILANG port, `D-6`). If the next scheduled tick fires before item 1's baseline is banked, take queue item 3 (`[NEXT]` — Clause 1 staleness gate across the three versions).


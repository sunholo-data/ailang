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

## 3 — 2026-12-17 — Fixed all three Clause 3 analyzer faults; ready for `[ATTENDED-RUN]` and `[GPU-NEEDED]` held-out log banking
**Picked**: Queue item 1 (`[NEXT]` — Recovery rate for each error code, clause 3), fixing the three faults flagged by the 2026-12-15/16 attended review before proceeding to clause 1.
**Reality check**: Verified in confined World episode `sched-20261217t132312z-4d23b01c` (base `c4aec4b`) against real motoko v2 schemas (`internal/executor/motoko/parser.go`, `internal/executor/motoko/testdata/session_motoko_main_success.jsonl`, `tools/finetune/build_g2d_motoko_mix.py`, `tools/pkgpar_swarm/pilot.sh`, `internal/eval_harness/metrics.go`) why all three faults occurred: (1) `normalize_stratum` searched for substring `"ailang-12b-v1.1.0"`, which misses `ollama/marked/ailang-gemma-4-12b:{v1.1.0,v1.0.0,latest,nvfp4}` and falls through to `"gemma" in cleaned -> base-12b-untrained` (and similarly mislabels Round 9 `p5g2e`); (2) in motoko `ollama_12b` (`motoko-ext-ailang-tools`), verification happens primarily via inline `ailang check: OK/FAILED` banners and `payload.typecheck` on `.ail` `WriteFile`/`EditFile`/`EditDecl` results, structured JSON `ailang_check` envelopes, `dp7_verifier_rejected` events, and `BashExec` calls using `{"cmd": "ailang", "args": [...]}` (where `map_motoko` previously dropped `args`, leaving bare `"ailang"` which never matched `VERIFY_RE`); and (3) `eval-suite` `RunMetrics` rows in `~/models/finetune/pilot7d` bank compact plain-text `tool_call: <Tool> <truncated_json>` lines (or `pi` prose + `agent_tool_histogram`) without tool results, which `parse_jsonl_lines_auto` silently dropped. No host transcripts were accessed (`D-5`) and no GPU work was run; host recovery rates remain unmeasured in this episode.
**Shipped**: Updated `tools/finetune/error_recovery_rate.py` (fixing `marked/ailang-*` + `sunholo/ailang-*` version/quant tag normalization under `D-FT-23`, motoko v2 `ext_tool` inline typecheck + `payload.typecheck` + structured `ailang_check` + `BashExec {cmd, args}` + `dp7_verifier_rejected` verification while excluding `WriteFile` read-before-overwrite refusals, drifted `EditFile` match failures, and `denied_by_policy` refusals, plus multi-`--eval-dir` `call_only_eval` accounting for `pilot7d` rows with `verify_outcomes_banked: false`); committed fixtures `tools/finetune/testdata/session_motoko_v2_12b_pkg.jsonl` and `tools/finetune/testdata/pilot7d_motoko_call_only_row.json`; expanded `tools/finetune/test_error_recovery_rate.py` to 13/13 unit tests passing under `workspace-exec py-test-file` (including live verification against `internal/executor/motoko/testdata/session_motoko_main_success.jsonl`); updated `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-rate.md`, `design_docs/symbiosis-mission.md` (`[ATTENDED-RUN]` + `[GPU-NEEDED]` commands, queue tags, `STATUS 2026-12-17` stamp), `design_docs/symbiosis-mission-log.md`, and `changelogs/unreleased/2026-12-17-symbiosis-clause3-analyzer-fixes.md`.
**Routing evidence**: model=gemini-4-carbon task-class=execute
  round1-score=n/a rounds=1 corrections=0
  provider=google agent=agy cost=unknown
**Ruled out**: Inferring or fabricating intermediate verify outcomes from `pilot7d` call-only `agent_transcript` rows (tool results were wiped with `/tmp/mk-ollama-12b`; call-only rows must stay segregated in `call_only_eval` with `verify_outcomes_banked: false`). Treating every `.ail` `WriteFile`/`EditFile` result as a verify (plain Claude/pi writes have no inline typecheck, and motoko `WriteFile refused:` / failed `EditFile` substring matches do not run `ailang check` and can embed existing `.ail` comments mentioning error codes).
**Retro lane**: none
**Next**: Queue item 3 (`[NEXT]` — Staleness gate across the three versions, clause 1): record the three versions (language, teaching prompt, harness profile) in `tools/finetune/build_model_card.py`, enforce durable motoko session archival (`<out>/motoko_sessions/`) + `ailang chains import-motoko` in held-out eval scripts, and implement the path-filtered staleness gate. Once Mark runs item 1's `[ATTENDED-RUN]` host command to bank the Python recovery baseline (and optionally the `[GPU-NEEDED]` fresh Held-Out Core run with durable motoko logs), unblock Queue item 2 (port `error_recovery_rate.py` to AILANG under `D-6`).


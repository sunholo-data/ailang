# M-EVAL-LONG-HORIZON-PLE: A Long-Horizon AILANG-vs-Python Pilot on 3 Engineering Tasks from Physical-Engineering's Last Exam

**Status**: Planned. Track A (internal) is designed here; Track B (competition compliance) runs only if Track A is promising.
**Target**: v1_1_0
**Priority**: P1
**Estimated**: Track A about 4 working days, plus up to about 5 days of wall-clock runs (each run can take 6 hours)
**Dependencies**: access to the gated dataset `google/physical-engineerings-last-exam` (granted 2026-12-06); the Design Freeze items

## Problem Statement

Every AILANG-vs-Python number we hold comes from **short tasks**. They run for minutes, need one program,
and cost a few cents to a few dollars. In that regime AILANG costs more:

- Median agent cost: $0.42 for AILANG against $0.14 for Python (V5, Haiku 4.5, CP pack).
- Tessera pilot, 2026-12-05: Haiku 5.5 costs $0.77 against $0.30; gemini-4-hydrogen $2.51 against $1.71 (`tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md`).

There is one encouraging signal: on Tessera, Haiku 5.5 scores 6.00/8 in AILANG and 6.67/8 with Z3, against
5.33/8 in Python.

The claim we actually want to test is different. **AILANG pays off over longer projects, through more
reliable code**, because the teaching prompt is a fixed cost per task while the gain from types, effects
and contracts grows with project size. Short benchmarks cannot test that: on them the fixed overhead
dominates. Our maintenance-eval programme ([taskpack](../m-maintenance-eval-taskpack.md)) measures
change-reliability (H2 of the [advantage programme](../v0_55_0/m-eval-ailang-advantage-program.md)), but
on code-maintenance tasks we write ourselves. We have **no externally authored, independently graded,
multi-hour task** on which to compare the two languages.

**Physical-Engineering's Last Exam (PLE)** supplies one. It is an 85-task benchmark from Google Cloud AI
Research with Mercor, covering structural, civil, electrical and mechanical engineering. Its 29 dev tasks
are public under CC BY 4.0, **with their graders**. Each task:

- gives the agent up to 6 hours, with no network;
- asks for several linked deliverables in exact formats, from given templates (for example `seismic-diaphragm-shear`: a machine-readable `design_record.json`, a DXF with 7 named layers, an xlsx with 6 named sheets, a constraint register and a design-basis narrative);
- is re-analysed by the project's own protocol and scored 0–1. A package that is never written scores 0, a broken hard requirement caps an item at 0.4, and a constraint register that finds under 60% of the governing requirements loses that credit entirely.

The published baseline, Claude Opus 5.5 in Claude Code, scores 50.6% at $17.18 per task. These are the
long, failure-sensitive projects where the claim either shows up or does not.

**Impact:** a measured answer, from a task set we did not write, to whether AILANG's advantage appears at
long horizons. It is evidence for or against the programme's central thesis, and a third-party results page
in the pattern of Tessera.

## Two tracks

| | Track A: internal (this doc) | Track B: competition compliance (only if A is promising) |
|---|---|---|
| Runner | `ailang eval-suite --agent` on the Studio rig | Google's kit: `eval/run.py`, Harbor, Docker |
| Models | subscription or flat-rate lanes only (Claude Code OAuth, codex OAuth, Ollama Cloud) | one of the 11 `google-cloud/<id>` models through Google's Vertex proxy |
| Grading | PLE's own graders, run by `grade.py` | PLE's own graders, run by the kit |
| Spend | no API keys, no Vertex billing | Vertex billing to our GCP project |
| Docker | none | required |

**Mark, 2026-12-06:** no Docker and no API tokens. Start with our own runner and checks; move to
competition compliance only if the internal results look promising. Track B is a separate decision, and
nothing in Track A depends on it.

## Goals

**Primary goal:** Run the 3 selected PLE dev tasks through our own eval runner under two arms that differ
only in the language the agent writes its design model in (AILANG with contracts, against Python). Grade them
with PLE's graders and report score, run-to-run variance, failure modes and cost.

**Success metrics** (all descriptive; see "What this pilot can and cannot claim"):
- S1: mean reward per arm per task, 0–1, from the PLE graders run unmodified.
- S2: spread of reward across trials per arm per task. This is the reliability claim.
- S3: hard-requirement caps hit, and deliverables missing or rejected for format, per arm. Where a grader does not report these separately, S3 is the share of runs scoring 0.
- S4: tokens, turns, wall time and quota used per task (cost at list price where the lane reports one; on subscription lanes `cost > 0` is a list-price figure, not money spent).
- S5: arm compliance. The share of each AILANG-arm run's calculations that actually ran in AILANG, read from the transcript (`ailang chains chat`), because an arm that quietly falls back to Python measures nothing.

### What this pilot can and cannot claim

Three tasks with 3 trials per arm gives 9 paired runs per arm per model. Rewards are **continuous** (0–1).
`ailang eval-paired` pairs on `RunMetrics.Passed()` (`internal/eval_harness/metrics.go:343`), which is
pass/fail, and it withholds the p-value below 10 discordant pairs. So this pilot **does not test
significance**. It reports per-task distributions, and it decides whether to widen (more tasks, Track B) or
stop. A difference large enough to see in 9 pairs is large. A null result here means "not large", not "none".

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Which subscription or flat-rate lanes run the arms | Six-hour runs use real quota: 3 tasks × 2 arms × 3 trials = 18 runs per lane. Learnability and score both depend on the model | human | design | low |
| Where graders run: a local venv on the rig, or a Cloud Build job | PLE graders expect Harbor's container layout (`/tests`, `/logs/verifier`, the artifact path in `task.toml`). A container reproduces it exactly; a venv needs path mapping that may not match what the grader expects | human (recommended: Cloud Build) | design | med |
| The treatment variable: only the **design-model language** differs. Deliverable emission (xlsx/dxf/pdf) is Python in both arms | Isolates the language claim. Emitting in AILANG would measure library coverage (no xlsx/dxf in `std/`), not reliability | human (confirmed 2026-12-06 with the selection) | design | high |
| Keep PLE's fair-play rule in Track A: no person or agent reads grader files | Track A is not an entry, but reading graders would taint a later Track B entry and let prompts be tuned to the grader | human (recommended: keep) | design | high |
| Add an `input_dir` field to the benchmark spec | The task workspaces hold 24–26 binary files each (pdf, xlsx, dxf, png); `input_files` writes text only | agent | design | low |

### Design Freeze

Before Phase 1 begins:

- [ ] Mark picks the lanes (suggested: one Claude Code OAuth lane and one Ollama Cloud flat-rate lane through motoko, so the pilot also compares a frontier model with our own harness)
- [ ] Mark picks where graders run (suggested: Cloud Build in `europe-west3`, no local Docker)
- [ ] Mark confirms the fair-play rule holds in Track A
- [x] Treatment variable: design-model language only (2026-12-06)
- [x] Tasks: `seismic-diaphragm-shear`, `heat-rejection-life-cycle-cost`, `frame-extension-method` (`tools/thirdparty-bench/ple/SELECTION.md`, 2026-12-06)

## Solution Design

### Overview

Follow the Tessera third-party pattern (`tools/thirdparty-bench/tessera/`): fetch the external benchmark at a
pinned commit, commit nothing of its content, generate a benchmark spec for `ailang eval-suite --agent
--benchmark-dir`, and grade with the benchmark's **unmodified** graders through `grade_cmd`. The agent
runs as an ordinary eval-suite agent run, so every existing instrument applies: banked rows,
`error_category`, `ailang chains chat`, `eval-elo`, `eval-paired`, and the rig's quota accounting.

### One generic harness; specialization happens at run time

Each lane's harness (Claude Code, motoko and so on) is **the same program for every task**, and the arm
prompt is the same for every task. Any task-specific branch would turn the result into a measurement of our
tailoring, not of the language.

The tailoring therefore happens **inside the run**, and it is the treatment. In both arms the agent first
builds a task-specific design model from the brief: the domain types, the quantities, and the constraint
register as checks. It then writes deliverables from that model. In the AILANG arm, that task-specific
artifact is typed, effect-checked and contract-verified (`ailang check --verify`) before anything ships. In
the Python arm it is checked by asserts. The pilot measures which kind of self-built specialization holds up
better over a multi-hour task.

A stronger form, where the harness writes and loads its own task-specific **extensions** (checkers, unit
handling, deliverable validators) partway through a run, is Future Work.

### Architecture

**Components:**
1. **`fetch.sh`.** Downloads the 3 selected tasks at dataset commit `9ca4de83` into a scratch directory with the `huggingface_hub` Python API (`snapshot_download`, `allow_patterns` per task, `ignore_patterns=["*/tests/*", "*/solution/*"]`). That copy is what the agent side sees. Grader folders are fetched separately, only by `grade.py`, into a directory no agent workspace or prompt references.
2. **`gen.py`.** Writes one benchmark spec per task:
   - `input_dir`: the task's `environment/filesystem/<world>/` tree (new spec field, component 6).
   - `task_prompt`: the task's `instruction.md` with `/filesystem/<world>/` rewritten to the workspace root (3–5 references per task; V16), followed by the arm addendum.
   - `timeout: 21600` (the task's agent limit), `exec_timeout` set to the grader's `timeout_sec` (4,800 s for seismic).
   - `agent_env`: `PATH` with a pinned task venv first, so `python3` has the task's packages in both arms.
   - `grade_cmd`: `python3 grade.py <task> ${WORKSPACE} --lang ${LANG}`.
   - `languages: [ailang, python]`.
3. **The task venv.** Built once per task with `uv` from the task's own `requirements.txt` (or, for `frame-extension-method`, the `pip install` line in its Dockerfile), on Python 3.12, so the agent sees what the task image would give it. `ailang` is already on the rig's PATH.
4. **Arm addenda** (`ARM_PYTHON.md`, `ARM_AILANG.md`):
   - **`python`:** "Build a single design model in Python (`design.py`) holding every quantity, load case and constraint in the register; check every constraint in code before writing deliverables; write deliverables from that model only."
   - **`ailang`:** the same, with the design model in AILANG (`design.ail`): records and ADTs for the domain, each register constraint as a `requires`/`ensures` contract, `ailang check --verify` before any deliverable is written, and a JSON export (`design.json`) that the Python emission step reads. Contract guidance adapted from Tessera's `TASK_AILANG_CONTRACTS.md`.
   - In both arms, deliverable files are written by Python reading the design model's output.
5. **`grade.py`.** Collects `output/submission.zip` from the workspace and runs the task's PLE grader, then prints `GRADE_REWARD: <float>` and writes a JSONL row (task, lang, workspace, reward, grader exit code, duration) to a results file outside the repo. It exits 0 when a reward was produced, whatever its value, so the banked pass bit means "graded" and the reward lives in the JSONL. Two backends, chosen in the Design Freeze:
   - **Cloud Build (recommended):** submit the submission and the grader folder to a build that uses the grader's own `tests/Dockerfile` and runs `test.sh` in Harbor's layout. It reproduces the verifier container exactly, uses our GCP infrastructure, needs no local Docker, and calls no model (all three tasks are `checks`-graded, network off).
   - **Local venv:** install the grader's `requirements.txt` and run `test.sh` with Harbor's paths mapped to temporary directories. Cheaper, but it relies on Harbor's documented contract matching what the grader expects. Validated against the Cloud Build backend on one run before being trusted.
6. **`input_dir` in the benchmark spec** (`internal/eval_harness/spec.go`, `agent_validation.go`): a directory, relative to the spec file or absolute, copied into the workspace before the agent starts and re-seeded before grading like `input_files`, except for `solution_files`. Binary-safe. About 60 lines plus tests.
7. **`summarize.py`.** Joins the banked rows with the grader JSONL and writes S1–S5 per (lane, task, arm, trial), plus a markdown table. It reads no grader file.

### Fair play

PLE's `docs/rules.md` says graders "must never" be read or used by the harness, and entrants must not "inspect
grading scripts". Track A keeps the rule so that a later Track B entry is clean and so arm prompts cannot be
tuned to the grader:

- Grader folders are downloaded only by `grade.py`, into a directory outside every workspace, and run without being opened by a person or an agent.
- `summarize.py` and all friction analysis read only run outputs: rewards, transcripts and files.
- No grader content is committed, quoted, or fed to a model.
- Dataset content is fetched, never committed (as with Tessera). Results pages carry the CC BY 4.0 attribution.

Recorded incident: on 2026-12-06 a download wildcard caught 14 `tests/instruction.md` files. They were
deleted unread, and `fetch.sh` now excludes `*/tests/*` explicitly.

### Implementation Plan

**Phase 0: Setup and proof of one run** (~1 day)
- [x] Dataset access; task selection committed (`SELECTION.md`, 2026-12-06).
- [ ] Mark resolves the Design Freeze.
- [ ] `fetch.sh`, the task venvs, and `grade.py` with the chosen backend.
- [ ] Grade an **empty** submission for each task: it must score 0 cleanly, proving the grader runs end to end before any agent time is spent.
- [ ] Add `input_dir` to the spec with tests.

**Phase 1: The arms** (~1.5 days)
- [ ] `gen.py` and the two arm addenda.
- [ ] One smoke run per lane on one task, Python arm, with a short timeout: it must reach the grader and bank a row.
- [ ] Write `summarize.py`, including the S5 arm-compliance count.

**Phase 2: Pilot, 1 trial** (≤ 6 runs × 6 h per lane, worst case)
- [ ] Run 3 tasks × 2 arms × 1 trial per lane.
- [ ] Stop and report if either arm scores 0 on every task (a harness problem, not a language result), if S5 compliance is under 80% (the arm prompt is not working), or if a lane's quota would run out before Phase 3 finishes.

**Phase 3: Trials** (≤ 12 runs × 6 h per lane, worst case)
- [ ] Run trials 2 and 3 for both arms.

**Phase 4: Report** (~1 day)
- [ ] Write `RESULTS_v1_1_0.md` with the S1–S5 table and per-run rows.
- [ ] Classify every loss: deliverable format, requirement cap, crash or timeout, wrong numbers, harness. Route each to one PROGRAM.md lane.
- [ ] Recommend one of: widen Track A (more tasks or lanes), start Track B, or stop.
- [ ] Add a row to the advantage programme's scoreboard as a new hypothesis, H6 long-horizon reliability.

### Files to Modify/Create

- `tools/thirdparty-bench/ple/README.md`: what this is, how to reproduce, the fair-play rules, the CC BY 4.0 attribution (~120 lines)
- `tools/thirdparty-bench/ple/fetch.sh`: agent-side download at the pinned commit, excluding graders (~40 LOC)
- `tools/thirdparty-bench/ple/gen.py`: one benchmark spec per task (~150 LOC)
- `tools/thirdparty-bench/ple/grade.py`: runs the PLE grader (Cloud Build or local venv backend), prints `GRADE_REWARD`, appends JSONL (~200 LOC)
- `tools/thirdparty-bench/ple/cloudbuild-grade.yaml`: the grading build, if Cloud Build is chosen (~40 lines)
- `tools/thirdparty-bench/ple/ARM_PYTHON.md`, `tools/thirdparty-bench/ple/ARM_AILANG.md`: the arm addenda
- `tools/thirdparty-bench/ple/summarize.py`: S1–S5 rows and table; reads no grader files (~200 LOC)
- `tools/thirdparty-bench/ple/test_summarize.py`, `tools/thirdparty-bench/ple/test_grade.py`: fixture-based tests (~250 LOC)
- `tools/thirdparty-bench/ple/SELECTION.md`, `tools/thirdparty-bench/ple/SELECTION.ids`: done (2026-12-06)
- `tools/thirdparty-bench/ple/RESULTS_v1_1_0.md`: Phase 4 output
- `internal/eval_harness/spec.go`: `InputDir` field (~10 LOC)
- `internal/eval_harness/agent_validation.go`: copy `input_dir` at seed and re-seed time (~50 LOC)
- `internal/eval_harness/agent_validation_test.go`: tests for `input_dir` (~80 LOC)
- `changelogs/unreleased/2026-12-XX-ple-long-horizon-pilot.md`: changelog fragment

No parser, type-checker, runtime or stdlib change, so no Conflict Surface section. The one Go change is in
the eval harness's workspace seeding. It does not change the banked-row schema: the reward travels in a
sidecar JSONL.

## Examples

### Example 1: The same task, two arms, one lane

```bash
P=tools/thirdparty-bench/ple
bash $P/fetch.sh "$SCRATCH/ple"
python3 $P/gen.py "$SCRATCH/ple" "$SCRATCH/ple-bench"
ailang eval-suite --agent --benchmark-dir "$SCRATCH/ple-bench" \
  --benchmarks "$(cat $P/SELECTION.ids)" --langs ailang,python \
  --models <lane> --trials 3 --output "$SCRATCH/ple-results"
python3 $P/summarize.py "$SCRATCH/ple-results" "$PLE_GRADES_JSONL" > $P/RESULTS_v1_1_0.md
```

### Example 2: What the AILANG arm's design model is for

The task's constraint register (for `seismic-diaphragm-shear`, the governing requirements for diaphragm shear,
chord forces and wall anchorage) becomes contracts on the functions that compute them. `ailang check --verify`
must prove them, or the run fixes the model, before `design.json` is exported and any `.xlsx` or `.dxf` is
written. The Python arm is asked for the same discipline through asserts. S3 counts whether either arm still
hits the grader's 0.4 cap.

## Success Criteria

- [ ] An empty submission scores 0 on each of the 3 tasks through `grade.py` (TST-PLELH-08)
- [ ] `input_dir` copies a binary tree byte-for-byte and re-seeds it before grading, except `solution_files` (TST-PLELH-09, TST-PLELH-10)
- [ ] `gen.py` rewrites every `/filesystem/<world>/` reference in the prompt to the workspace (TST-PLELH-11)
- [ ] `summarize.py` produces S1–S5 for every (lane, task, arm, trial) and reports a missing run as reward 0, never as absent (TST-PLELH-01, TST-PLELH-02)
- [ ] `summarize.py` never opens a path under a grader directory (TST-PLELH-03)
- [ ] `fetch.sh` never writes a `tests/` path into the agent-side copy (TST-PLELH-04)
- [ ] The AILANG arm's runs reach S5 compliance ≥ 80%, or the pilot reports the arm invalid (TST-PLELH-06)
- [ ] `RESULTS_v1_1_0.md` reports the table, per-run rows, loss classes and a recommendation, with every number traceable to a banked row or a grader JSONL row
- [ ] No API key and no Vertex billing used; no local Docker
- [ ] Changelog fragment added

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-PLELH-01 | unit | Given fixture results where one trial has no grader row, when `summarize.py` runs, then that trial is reported as reward 0 and "missing", not dropped |
| TST-PLELH-02 | unit | Given fixture results for both arms, when `summarize.py` runs, then the per-task mean and spread match hand-computed values |
| TST-PLELH-03 | unit | Given a fixture tree with a grader directory, when `summarize.py` runs with file-open tracing, then no path under it is opened |
| TST-PLELH-04 | integration | Given `fetch.sh` run against the pinned commit, when the agent-side copy is listed, then it contains no path with a `tests/` component |
| TST-PLELH-06 | unit | Given a fixture transcript where the agent wrote `design.ail` but computed the results in a Python script, when the compliance count runs, then the run is marked non-compliant |
| TST-PLELH-08 | e2e | Given an empty `output/submission.zip` for each selected task, when `grade.py` runs, then it prints `GRADE_REWARD: 0` (or a reward below 0.05) and exits 0 |
| TST-PLELH-09 | unit | Given a spec whose `input_dir` holds a binary file, when the workspace is seeded, then the workspace copy is byte-identical |
| TST-PLELH-10 | unit | Given an agent that overwrote an `input_dir` file that is not a solution file, when the workspace is re-seeded for grading, then the original bytes are restored |
| TST-PLELH-11 | unit | Given an `instruction.md` with `/filesystem/<world>/` references, when `gen.py` builds the prompt, then none remain and each points at the workspace root |

## Deferred Decisions

- The exact arm-prompt wording — agent may choose, as long as both arms get structurally identical instructions.
- The S5 compliance heuristic (which transcript events count as "calculation in AILANG") — agent may choose; it must be written down in `summarize.py` and tested by TST-PLELH-06.
- Running 3 versus 5 trials in Phase 3 — agent may choose within the lanes' quota.
- Banking the reward as a proper row field instead of the sidecar JSONL — deferred; it changes the banked-row schema, which needs its own review.

## Non-Goals

- **Competition compliance (Track B).** Google's kit, Docker, Harbor and `google-cloud/<id>` models come only after Track A is promising. The Kaggle deadline is 2027-01-05.
- **API-key or Vertex-billed runs.** Track A uses subscription and flat-rate lanes only.
- **Cloud Run executors for the agent runs.** Prod jobs carry a 1-hour `taskTimeout` (memory: prod timeout inversion), below the 6-hour task limit. The rig runs 6-hour agent sessions today.
- **An AILANG-written harness.** See Future Work. Each lane's harness is held constant across arms.
- **The full 29-task dev set.** That is Phase 4's recommendation to make.
- **Statistical significance.** See "What this pilot can and cannot claim".
- **AILANG-native deliverable emission (xlsx/dxf/pdf).** This would test library coverage, not reliability.

## Timeline

**Week 1:** Phase 0 and Phase 1.
**Week 2:** Phase 2 and Phase 3 runs (wall-clock bound; the rig has 16 CPUs and each task asks for 4, so up to 2–3 runs at once if the rig lock and fleet memory allow), then Phase 4.
**Total: about 4 working days across 2 weeks.**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Both arms score near 0 on the chosen tasks (floor effect) | High | Phase 2 stop rule; the Phase 1 smoke run shows whether a lane reaches the grader with a package at all |
| The AILANG arm quietly does its calculations in Python | High | S5 compliance metric with a hard 80% threshold (TST-PLELH-06) |
| The local-venv grader does not match Harbor's layout and scores wrongly | High | Prefer Cloud Build; if the venv backend is used, check it against Cloud Build on the same submission first |
| Six-hour runs exhaust a subscription lane's quota mid-pilot | Med | The Phase 2 stop rule checks quota first; prefer the Ollama Cloud flat-rate lane for volume |
| Runs collide with ollama or the mission fleet on the rig (rig panic history) | Med | Hold the rig lock; fleet memory admission; at most 2 runs at once at first |
| A grader is timing-sensitive (rule (c) is unknowable without reading it) | Med | Swap in the next alternate from `SELECTION.md` if scores move with machine load; Cloud Build grading takes rig load out of the grading step |

## Verification Log

| # | Claim | Evidence | Status |
|---|---|---|---|
| V1 | 29 dev tasks are public with graders; 56 test tasks are hidden; 85 total | `google-research/ple` README and `docs/rules.md`, read 2026-12-05 | Confirmed (external) |
| V2 | Graders return 0–1; a missing deliverable scores 0; a broken hard requirement caps an item at 0.4 | `docs/rules.md`; `seismic-diaphragm-shear/instruction.md` | Confirmed (external) |
| V4 | Of the 29 dev tasks, 12 are `checks`, 14 `rubric` and 3 `checks-judge`; all 3 selected tasks are `checks` | Dataset card and `task.toml` (`grading = "checks"`), read 2026-12-06 | Confirmed |
| V5 | The selected tasks have agent and verifier `network_mode = "no-network"`, 4 CPU / 8 GB, agent limit 21,600 s | `task.toml` for each | Confirmed |
| V6 | Harness must not read graders; entrants must not inspect grading scripts | `docs/rules.md` | Confirmed (external) |
| V7 | Each selected task's environment is `python:3.12-slim` plus pinned pip packages plus a `/filesystem` tree (10–75 MB); no solver binaries or services | `environment/Dockerfile` and `requirements.txt` for each, read 2026-12-06 | Confirmed |
| V8 | `ailang check --verify` proves `requires`/`ensures` and exits 1 on a skipped or inconclusive contract | `ailang check --help` | Confirmed |
| V9 | `eval-paired` pairs on pass/fail (`RunMetrics.Passed()`), so it does not fit continuous rewards | `internal/eval_harness/metrics.go:343` | Confirmed |
| V10 | `std/` has no xlsx or dxf module | `ls std/`, 2026-12-05 | Confirmed |
| V11 | The rig has 16 CPUs and 128 GB | `sysctl -n hw.ncpu hw.memsize` | Confirmed |
| V12 | Short-task cost and score baselines quoted in the Problem Statement | V5 of the advantage programme; `tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md` | Confirmed |
| V13 | TST tag `PLELH` is unused elsewhere | `grep -rn "TST-PLELH-" .` → only this doc | Confirmed |
| V14 | The dev tasks are CC BY 4.0 | Dataset card | Confirmed |
| V15 | `input_files` writes text only (`os.WriteFile(fpath, []byte(content))`); the spec has no directory or binary input field | `internal/eval_harness/agent_validation.go` `seedInputFiles`; field list of `spec.go` | Confirmed |
| V16 | Each selected `instruction.md` has 3–5 `/filesystem` references; each task tree has 1 text file referencing `/filesystem` or `/workspace`; seismic and heat-rejection carry 26 and 24 binary inputs | `grep`/`find` over the agent-side copy, 2026-12-06 | Confirmed |
| V17 | `grade_cmd` passes on exit 0, gets `${WORKSPACE}`/`${LANG}` expansion, runs under `exec_timeout` (default 60 s), and parses only a `GRADE_HIDDEN:` line from stdout | `internal/eval_harness/agent_validation.go` `gradeWithCmd` | Confirmed |
| V18 | The agent wall clock comes from the spec's `timeout`, raised to the model's `hard_timeout_secs` | `EffectiveAgentTimeoutSecs`, `internal/eval_harness/agent_task.go`; `--agent-timeout` help | Confirmed |
| V19 | Prod Cloud Run executor jobs carry `taskTimeout: 3600` | memory: prod timeout inversion (2026-09-02) | Confirmed as of that date; not re-checked |
| P5 | Whether the selected tasks' graders are timing-sensitive | Unknowable without reading graders | **PENDING** (handled by the swap rule) |
| P8 | Each selected grader runs and scores an empty submission 0 under the chosen backend | Phase 0 | **PENDING** |
| P9 | The chosen lanes can hold a 6-hour session and produce a package | Phase 1 smoke runs | **PENDING** |

**Quorum:** trigger 1 (Design Freeze items) fires. Trigger 4 (external premises) is now narrow: the external
facts are read from the dataset itself, and P8 and P9 can only be closed by running. Run `design-quorum` after
Phase 0 closes P8, before Phase 2 spends lane quota.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language change. Runs are stochastic and are reported as distributions |
| A2: Replayability | +1 | Dataset commit, task venvs and specs are pinned; graders re-run on a kept submission |
| A3: Effect Legibility | 0 | No change |
| A4: Explicit Authority | 0 | No change. The AILANG arm runs with explicit `--caps` |
| A5: Bounded Verification | +1 | Measures whether contracts verified with `ailang check --verify` reduce hard-requirement failures at long horizons |
| A6: Safe Concurrency | 0 | No change |
| A7: Machines First | +1 | Tests the thesis that AILANG suits AI authors on the long tasks it was designed for |
| A8: Minimal Syntax | 0 | No change |
| A9: Cost Visibility | +1 | Tokens, turns, wall time and quota reported per arm |
| A10: Composability | +1 | Reuses the Tessera third-party pattern, `eval-suite --agent`, `grade_cmd` and the banked-row instruments; builds no parallel runner |
| A11: Structured Failure | +1 | Every loss is classified and routed to one PROGRAM.md lane |
| A12: System Boundary | 0 | No change |

**Net Score: +6** → **Decision: move forward.** No −1 on A1, A3, A4 or A7.

## Related Documents

- [M-EVAL-AILANG-ADVANTAGE](../v0_55_0/m-eval-ailang-advantage-program.md) — the programme this feeds. This pilot adds H6 (long-horizon reliability) and reports there
- [Maintenance eval taskpack](../m-maintenance-eval-taskpack.md) — owns H2 (change reliability) on our own tasks; this pilot is the externally authored counterpart
- [M-EVAL-FRONTIER-DISCRIMINATION](m-eval-frontier-discrimination.md) — records the Tessera pilot and the third-party-benchmark direction
- `tools/thirdparty-bench/tessera/` — the pattern this follows (fetch at a pinned commit, AILANG arm, unmodified grader through `grade_cmd`)
- [PROGRAM.md](../../PROGRAM.md) — §7 eval strategy; loss routing

## References

- PLE kit and rules: https://github.com/google-research/ple (`docs/rules.md`, `docs/models.md`, `docs/protocol.md`, `eval/README.md`)
- Dataset (CC BY 4.0, gated): https://huggingface.co/datasets/google/physical-engineerings-last-exam
- Benchmark leaderboard: https://ple-bench.com/leaderboard
- Competition: https://www.kaggle.com/competitions/physical-engineerings-last-exam (deadline 2027-01-05)
- Paper: Han et al., "PLE: Physical-Engineering's Last Exam", arXiv:2610.30537 (not yet read)

## Future Work

- **Track B: competition compliance.** Google's kit, `google-cloud/<id>` models through the Vertex proxy, Docker and Harbor, `artifacts/` and a Kaggle Writeup. Started only on a promising Track A.
- **An AILANG harness**, built on `std/ai.runTools` with a Python `taskbridge` shim, because `std/stream` is a WebSocket client only. Needed for a Track B entry written in AILANG.
- **Extensions written at run time.** The harness writes a task-specific checker or validator as an AILANG module, `ailang check` admits it only under a restricted `--caps` set, and it runs as a subprocess. That avoids motoko's build-time extension registry. Measure it as a third arm against the plain AILANG arm.
- **Cloud Run agent runs** once prod `taskTimeout` covers 6 hours, for parallelism beyond the rig.
- **A banked reward field** in place of the sidecar JSONL.
- **The full 29-task dev set**, if Phase 4 recommends it.

---

**Document created**: 2026-12-05
**Last updated**: 2026-12-06

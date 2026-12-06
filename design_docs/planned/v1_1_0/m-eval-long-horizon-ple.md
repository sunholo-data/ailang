# M-EVAL-LONG-HORIZON-PLE: A Long-Horizon AILANG-vs-Python Pilot on 2–3 Engineering Tasks from Physical-Engineering's Last Exam

**Status**: Planned. Phase 0 is a discovery gate; the doc names premises that stay PENDING until Phase 0 runs.
**Target**: v1_1_0
**Priority**: P1
**Estimated**: about 5 working days, plus up to about 5 days of wall-clock runs (these tasks run for hours)
**Dependencies**: access to the gated Hugging Face dataset `google/physical-engineerings-last-exam`; a GCP project billed for Vertex AI (the Design Freeze items)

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
are public **with their graders**. Each task:

- runs up to about 6 hours;
- produces several linked deliverables in exact formats (for example `.xlsx` schedules with named sheets, a `.dxf` with named layers, a calculations PDF and a design-basis markdown file);
- scores 0–1, where a missing or wrong-format deliverable scores 0 and a broken hard constraint caps the item at 0.4.

The published baseline, Claude Opus 5.5 in Claude Code, scores 50.6% at $17.18 per task. These are the
long, failure-sensitive projects where the claim either shows up or does not.

**Impact:** a measured answer, from a task set we did not write, to whether AILANG's advantage appears at
long horizons. It is evidence for or against the programme's central thesis, and a third-party results page
in the pattern of Tessera.

## Goals

**Primary goal:** Run 2–3 PLE dev tasks under two arms that differ only in the language the agent writes its
design model in (AILANG with contracts, against Python), and report score, run-to-run variance, failure modes
and cost.

**Success metrics** (all descriptive; see "What this pilot can and cannot claim"):
- S1: mean reward per arm per task, 0–1, from the PLE graders run unmodified.
- S2: spread of reward across trials per arm per task. This is the reliability claim.
- S3: hard-constraint caps hit, and deliverables missing or rejected for format, per arm.
- S4: cost per task (tokens at list price, cache reads included, matching the ple-bench.com leaderboard), turns and wall time.
- S5: arm compliance. The share of each AILANG-arm run's calculations that actually ran in AILANG, read from `trajectory.json`, because an arm that quietly falls back to Python measures nothing.

### What this pilot can and cannot claim

Three tasks with 3 trials per arm gives 9 paired runs per arm. Rewards are **continuous** (0–1).
`ailang eval-paired` pairs on `RunMetrics.Passed()` (`internal/eval_harness/metrics.go:343`), which is
pass/fail, and it withholds the p-value below 10 discordant pairs. So this pilot **does not test
significance**. It reports per-task distributions, and it decides whether a full dev-set run is worth paying
for. A difference large enough to see in 9 pairs is large. A null result here means "not large", not "none".

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Billing exception: dev runs pay for Vertex AI (agent model + Opus 5.5 judge) from our GCP project | Breaks the standing rule "agent evals never on API credits". PLE supplies no credits; the proxy bills the caller's project | human | design | low (a budget cap) |
| Which GCP project, and the budget cap | Gemini eval spend once billed PROD by mistake (memory: gemini-eval-billing seam); a cap is the only spend guard | human | design | low |
| Where runs execute: the Studio rig or a cloud amd64 VM | The rig is Apple silicon, and PLE says timed verifiers score lower under amd64 emulation. Each slot needs up to 6 CPU / 16.25 GB in Docker, alongside ollama and the mission fleet on a box that has panicked on memory (memory: rig-panic) | human | design | med |
| The treatment variable: only the **design-model language** differs. Deliverable emission (xlsx/dxf/pdf) is Python in both arms | Isolates the language claim. Emitting in AILANG would measure library coverage (no xlsx/dxf in `std/`), not reliability | human (recommended: yes) | design | high |
| Harness for the pilot: Google's sample harness with an arm prompt, or our own AILANG harness | The harness is held constant across arms either way. The sample harness gets data soonest; an AILANG harness doubles as a competition entry but adds build time before any data | human (recommended: sample harness for this doc; AILANG harness is Future Work) | design | med |
| The model: one allowed `google-cloud/<id>` model for both arms | Cost and learnability both depend on it. gemini-4-hydrogen did worse in AILANG on Tessera | agent, from Phase 0 cost/feasibility numbers, within the cap | design | low |

### Design Freeze

Before Phase 1 begins:

- [ ] Mark approves the billing exception and sets a cap (suggested: **$300** for the pilot, cheap model only, Opus judge only where the grader needs it)
- [ ] Mark names the GCP project the proxy bills (suggested: a dedicated project, not prod `ailang-multivac`)
- [ ] Mark picks the machine: the rig (with the selection rule below excluding timed verifiers, and the rig lock held) or a cloud amd64 VM (dedicated zero-role service account, never the default compute SA)
- [ ] Mark confirms the treatment variable (design-model language only)
- [ ] Mark confirms the sample harness for the pilot

## Solution Design

### Overview

Follow the Tessera third-party pattern (`tools/thirdparty-bench/tessera/`): fetch the external benchmark at a
pinned commit, commit nothing of its content, add an AILANG arm next to the native Python arm, and grade
both with the benchmark's **unmodified** graders. Here the grading machinery is PLE's own kit
(`google-research/ple`: `eval/run.py`, Harbor 0.20.0, Docker, a LiteLLM proxy to Vertex AI), and the arm is a
harness configuration rather than a stdio bridge.

### Architecture

**Components:**
1. **The PLE kit, used as-is.** `uv run python -m kit check <harness>` validates a harness. `uv run python eval/run.py <harness> --tasks a,b,c --trials N --env-file local.env` runs and grades it. `--regrade` re-scores a run. The kit records the dataset commit in `results.json`. We pin the kit commit in `fetch.sh`, and we pin the dataset commit with `--tasks-dir` over a download made at a recorded commit.
2. **One harness, two arm configurations.** Google's sample `custom-openai` harness (Python, MCP-aware), copied into `tools/thirdparty-bench/ple/harness/`, with an `ARM` environment variable choosing the system-prompt addendum:
   - **`python`:** "Build a single design model in Python (`design.py`) holding every quantity, load case and constraint in the task's register; check every constraint in code before writing deliverables; write deliverables from that model only."
   - **`ailang`:** the same instructions, with the design model in AILANG (`design.ail`): records and ADTs for the domain, each register constraint as a `requires`/`ensures` contract, `ailang check --verify` before any deliverable is written, and a JSON export (`design.json`) that the Python emission step reads. The arm carries the canonical teaching prompt (`ailang prompt`) as a cached system prefix, plus the contracts section of `TASK_AILANG_CONTRACTS.md` adapted from Tessera.
   - In **both arms**, deliverable files are written by Python reading the design model's output. That is the treatment-variable decision above.
3. **AILANG in the task container.** The design model runs where the inputs live, so `ailang` must exist in the task container. Phase 0 settles how (PENDING P4). The dataset card says tasks have "no internet access beyond model API calls", so an install over `exec` is ruled out. The options are, in order: `write_file` chunks (10 MB per write with `append`; the binary is 110,902,128 bytes, measured 2026-12-05, so about 11 writes); or running `design.ail` on the harness side and moving files with `read_file`/`write_file`.
4. **`summarize.py`.** Reads each run's `results.json`, `manifest.json` and per-task `trajectory.json`. It emits one JSON row per (task, arm, trial) with S1–S5, and a markdown table. It reads **no grader file** (fair play, below).
5. **Task selection, fixed before any arm runs** (Phase 0). From the dev-task table in `eval/README.md`, pick 2–3 tasks that:
   - (a) are graded `checks` (programmatic, no judge, so the judge is neither a cost nor noise);
   - (b) carry a constraint register or `paper_score` grading, so hard-constraint caps are observable;
   - (c) have no timed verifier;
   - (d) need no 17 GB MCP world image;
   - (e) span at least two disciplines;
   - (f) produce at least three deliverables.

   If fewer than 2 tasks meet all of these, relax (d) first, then (a); never relax (c) on the rig. The choice and the reason for each task are committed before Phase 2. Choosing after seeing results would be cherry-picking.

### One generic harness; specialization happens at run time

The harness is **one program for every task**. It must be: a competition entry is re-run unchanged on 56
hidden tasks, and per task it receives only `instruction`, `workdir`, `limits` and a list of MCP servers
(`docs/protocol.md`). Nothing can be hand-tailored to a task we have not seen, and the rules forbid tuning
against graders. For this pilot the same holds: the 2–3 selected tasks are run by the **same** harness in
both arms, with no task-specific code or prompt. Any task-specific branch would turn the result into a
measurement of our tailoring, not of the language.

The tailoring therefore happens **inside the run**, and it is the treatment. In both arms the agent first
builds a task-specific design model from the brief: the domain types, the quantities, and the constraint
register as checks. It then writes deliverables from that model. In the AILANG arm, that task-specific
artifact is typed, effect-checked and contract-verified (`ailang check --verify`) before anything ships. In
the Python arm it is checked by asserts. The pilot measures which kind of self-built specialization holds up
better over a multi-hour task.

A stronger form, where the harness writes and loads its own task-specific **extensions** (checkers, unit
handling, deliverable validators) partway through a run, is Future Work. It is the self-specializing-harness
thesis applied at run time: a model-written extension type-checks with a restricted capability set before it
loads, so the harness can extend itself without granting the new code ambient authority.

### Fair play and dataset terms

PLE's `docs/rules.md` says graders "must never" be read or used by the harness, and entrants must not "inspect
grading scripts". This pilot is not a competition entry, but we follow the same rule so the result is clean
and so a later entry is not tainted:

- The harness never opens `tasks/<id>/tests/`.
- `summarize.py` and all friction analysis read only run outputs: rewards, trajectories and files.
- No grader content is committed, quoted, or fed to a model.
- Dataset content is fetched, never committed (as with Tessera).
- The dataset's licence and terms are PENDING (P6). Publishing per-task results waits on them.

### Implementation Plan

**Phase 0: Access and discovery** (~1 day of work, plus the wait for Hugging Face approval)
- [ ] Request dataset access; set `HF_TOKEN`.
- [ ] Mark resolves the Design Freeze.
- [ ] Pin the kit commit in `fetch.sh`; install Harbor 0.20.0 (`uv tool install harbor==0.20.0 --with websockets`); start the proxy (`kit/model_proxy/start.sh`) against the chosen project.
- [ ] Run `kit check` on the **unmodified** sample harness; record pass/fail and its smoke timings.
- [ ] Probe one task container through `exec`: CPU architecture, Python version and installed packages (openpyxl, ezdxf, reportlab or equivalents), outbound network, free disk. This closes P3–P5.
- [x] Apply the selection rule; commit `SELECTION.md`. (2026-12-06: seismic-diaphragm-shear, heat-rejection-life-cycle-cost, frame-extension-method)
- [ ] Run the sample harness once on one selected task with the chosen model. Record wall time, tokens and cost. This is the per-run cost every later estimate is built from.

**Phase 1: The arms** (~2 days)
- [ ] Add the `ARM` switch and the two prompt addenda to the harness copy.
- [ ] Add the AILANG install path chosen in Phase 0.
- [ ] Mark the AILANG teaching prompt as a cache breakpoint; confirm `cache_read_tokens > 0` from turn 2 in the `usage` messages.
- [ ] Write `summarize.py`, including the S5 arm-compliance count.
- [ ] `kit check` passes for both arms.

**Phase 2: Pilot, 1 trial** (~1 day of work, ≤ 6 × 6 h wall worst case)
- [ ] Run 3 tasks × 2 arms × 1 trial.
- [ ] Stop and report if either arm scores 0 on every task (a harness problem, not a language result), if S5 compliance is under 80% (the arm prompt is not working), or if cost runs past 40% of the cap.

**Phase 3: Trials** (≤ 12 × 6 h wall worst case)
- [ ] Run trials 2 and 3 for both arms.
- [ ] `--regrade` any judge-graded task once, to see how much the judge moves the score.

**Phase 4: Report** (~1 day)
- [ ] Write `RESULTS_v1_1_0.md` with the S1–S5 table and per-run rows.
- [ ] Classify every loss: deliverable format, constraint cap, crash or timeout, wrong numbers, harness. Route each to one PROGRAM.md lane.
- [ ] Recommend one of: run the full 29-task dev set, stop, or change the arm.
- [ ] Add a row to the advantage programme's scoreboard as a new hypothesis, H6 long-horizon reliability.

### Files to Modify/Create

- `tools/thirdparty-bench/ple/README.md`: what this is, how to reproduce, the fair-play rules (~120 lines)
- `tools/thirdparty-bench/ple/fetch.sh`: clone `google-research/ple` at a pinned commit; download the dataset at a recorded commit to a scratch directory, never into the repo (~40 LOC)
- `tools/thirdparty-bench/ple/harness/`: the copied sample harness plus `ARM` switch, `submission.yaml`, and the two prompt addenda `ARM_PYTHON.md` and `ARM_AILANG.md` (~150 LOC changed over the sample)
- `tools/thirdparty-bench/ple/summarize.py`: S1–S5 rows and table; reads no grader files (~200 LOC)
- `tools/thirdparty-bench/ple/test_summarize.py`: fixture-based tests for `summarize.py` (~150 LOC)
- `tools/thirdparty-bench/ple/SELECTION.md`: chosen tasks and the reason each one meets the rule (Phase 0)
- `tools/thirdparty-bench/ple/RESULTS_v1_1_0.md`: Phase 4 output
- `changelogs/unreleased/2026-12-XX-ple-long-horizon-pilot.md`: changelog fragment

No Go, parser, type-checker or stdlib change. No Conflict Surface section is needed: nothing in the language pipeline is touched.

## Examples

### Example 1: The same task, two arms

```bash
P=tools/thirdparty-bench/ple
bash $P/fetch.sh "$SCRATCH/ple"                      # kit at pinned commit + dataset download
cd "$SCRATCH/ple/kit"
ARM=python uv run python eval/run.py "$OLDPWD/$P/harness" --tasks "$(cat $OLDPWD/$P/SELECTION.ids)" --trials 3 --env-file local.env
ARM=ailang uv run python eval/run.py "$OLDPWD/$P/harness" --tasks "$(cat $OLDPWD/$P/SELECTION.ids)" --trials 3 --env-file local.env
python3 "$OLDPWD/$P/summarize.py" runs/ > "$OLDPWD/$P/RESULTS_v1_1_0.md"
```

### Example 2: What the AILANG arm's design model is for

The task's constraint register (say "voltage drop ≤ 3%" and "derated ampacity ≥ design current") becomes
contracts on the function that sizes a cable. `ailang check --verify` must prove them, or the run fixes the
model, before `design.json` is exported and any `.xlsx` is written. The Python arm is asked for the same
discipline through asserts. S3 counts whether either arm still hits the grader's 0.4 cap.

## Success Criteria

- [ ] `SELECTION.md` committed **before** any Phase 2 run, with the rule applied per task (TST-PLELH-04)
- [ ] Both arms pass `kit check` (TST-PLELH-05)
- [ ] `summarize.py` produces S1–S5 for every (task, arm, trial) and flags a missing run as reward 0, never as absent (TST-PLELH-01, TST-PLELH-02)
- [ ] `summarize.py` never opens a path under a task's `tests/` directory (TST-PLELH-03)
- [ ] The AILANG arm's runs reach S5 compliance ≥ 80%, or the pilot reports the arm invalid (TST-PLELH-06)
- [ ] The AILANG teaching prompt is served from cache after turn 1 (TST-PLELH-07)
- [ ] `RESULTS_v1_1_0.md` reports the table, per-run rows, loss classes and a recommendation, with every number traceable to a run directory
- [ ] Total spend ≤ the cap Mark set
- [ ] Changelog fragment added

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-PLELH-01 | unit | Given a fixture run where one trial has no `results.json` entry, when `summarize.py` runs, then that trial is reported as reward 0 and "missing", not dropped |
| TST-PLELH-02 | unit | Given fixture runs for both arms, when `summarize.py` runs, then the per-task mean and spread match hand-computed values |
| TST-PLELH-03 | unit | Given a fixture tree with a `tests/` directory under a task, when `summarize.py` runs with file-open tracing, then no path under `tests/` is opened |
| TST-PLELH-04 | integration | Given `SELECTION.md` and the dev-task table, when the selection checker runs, then every chosen task meets rules (a)–(f) or names the rule it relaxed and why |
| TST-PLELH-05 | e2e | Given the harness with `ARM=python` and with `ARM=ailang`, when `kit check` runs, then both end with "ready to submit" |
| TST-PLELH-06 | unit | Given a fixture `trajectory.json` where the agent wrote `design.ail` but computed the results in a Python `exec`, when the compliance count runs, then the run is marked non-compliant |
| TST-PLELH-07 | integration | Given an AILANG-arm run's `usage` messages, when turn 2 onward is read, then `cache_read_tokens` > 0 |

## Deferred Decisions

- The exact arm-prompt wording — agent may choose, as long as both arms get structurally identical instructions.
- The S5 compliance heuristic (which trajectory events count as "calculation in AILANG") — agent may choose; it must be written down in `summarize.py` and tested by TST-PLELH-06.
- Running 3 versus 5 trials in Phase 3 — agent may choose within the cap.
- Whether results also bank into the observatory so `eval-elo` and `chains` can see them — agent may choose; standalone JSON is enough for this pilot.

## Non-Goals

- **Entering the Kaggle competition.** The deadline is 2027-01-05 and ranking is "to be announced". This pilot produces what an entry would need (a harness, dev artifacts and data), but submitting is a separate decision.
- **An AILANG-written harness.** See Future Work. The harness is held constant across arms, so its language does not affect this comparison.
- **The full 29-task dev set.** That is Phase 4's recommendation to make, priced from Phase 0–3 numbers.
- **Statistical significance.** See "What this pilot can and cannot claim".
- **AILANG-native deliverable emission (xlsx/dxf/pdf).** This would test library coverage, not reliability.

## Timeline

**Week 1:** Phase 0 (blocked on dataset access and the Design Freeze), Phase 1.
**Week 2:** Phase 2 and Phase 3 runs (wall-clock bound; at most two task slots at once on the rig, given 16 CPUs and 6 CPUs per slot), Phase 4.
**Total: about 5 working days across 2 weeks**, longer if dataset approval is slow.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Both arms score near 0 on the chosen tasks (floor effect) | High | Phase 2 stop rule. Phase 0's sample-harness run shows whether the chosen model can score at all before any arm is built |
| The AILANG arm quietly does its calculations in Python | High | S5 compliance metric with a hard 80% threshold (TST-PLELH-06) |
| Docker memory on the rig collides with ollama or the fleet (rig panic history) | High | Hold the rig lock; one slot at first; or use the cloud VM if Mark picks it |
| Cost overrun from 6-hour tasks | Med | Cap on the billing project; the Phase 2 stop at 40% of the cap; a cheap model |
| Judge noise on judge-graded tasks | Med | Selection rule (a) prefers `checks` tasks; `--regrade` once to measure the noise |
| Dataset terms forbid publishing results | Closed | The dev tasks are CC BY 4.0 (dataset card); results pages carry the attribution and citation |
| AILANG cannot be installed in the task container | Med | Three install paths, in order (component 3); the harness-side fallback always works |

## Verification Log

| # | Claim | Evidence | Status |
|---|---|---|---|
| V1 | 29 dev tasks are public with graders; 56 test tasks are hidden; 85 total | `google-research/ple` README and `docs/rules.md` ("Dev set (29 tasks): published, graders included"), read 2026-12-05 | Confirmed (external) |
| V2 | Graders return 0–1; a missing deliverable scores 0; a broken hard constraint caps an item at 0.4 | `docs/rules.md` | Confirmed (external) |
| V3 | Dev runs bill our own GCP project through a LiteLLM proxy to Vertex AI; no organiser credits found | README, `docs/models.md`, `eval/README.md` | Confirmed (external); "no credits" is a negative from the pages read only |
| V4 | The judge defaults to `claude-opus-5-5`; of the 29 dev tasks, 12 are `checks`, 14 `rubric` and 3 `checks-judge` | Hugging Face dataset card, read 2026-12-06 (the community-derived 13/13/3 count was wrong) | Confirmed (external) |
| V5 | Each task slot needs up to 6 CPU / 16.25 GB; timed verifiers score lower under amd64 emulation on Apple silicon | `eval/README.md` | Confirmed (external) |
| V6 | Harness must not read graders; entrants must not inspect grading scripts | `docs/rules.md` | Confirmed (external) |
| V7 | `ailang` binary is 110,902,128 bytes | `ls -la ~/go/bin/ailang`, 2026-12-05 | Confirmed |
| V8 | `ailang check --verify` proves `requires`/`ensures` and exits 1 on a skipped or inconclusive contract | `ailang check --help` | Confirmed |
| V9 | `eval-paired` pairs on pass/fail (`RunMetrics.Passed()`), so it does not fit continuous rewards | `internal/eval_harness/metrics.go:343`; advantage programme, "Decision rule" | Confirmed |
| V10 | `std/` has no xlsx or dxf module | `ls std/` (modules: zip, xml, json, … no xlsx/dxf), 2026-12-05 | Confirmed |
| V11 | The rig has 16 CPUs and 128 GB | `sysctl -n hw.ncpu hw.memsize` | Confirmed |
| V12 | Short-task cost and score baselines quoted in the Problem Statement | V5 of the advantage programme; `tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md` | Confirmed |
| V14 | 17 of the 29 dev tasks set `verifier_image = "task"` and must run through the kit's `eval/run.py`; the other 12 also run under standalone Harbor | Dataset card | Confirmed (external) |
| V13 | TST tag `PLELH` is unused | `grep -rn "TST-PLELH-" .` → empty | Confirmed |
| P1 | Dataset access is granted | Phase 0 | **PENDING** |
| P2 | The chosen model's per-run cost fits the cap | Phase 0 sample-harness run | **PENDING** |
| P3 | Task containers have Python and the emission libraries | Phase 0 probe | **PENDING** |
| P4 | `ailang` can be installed in the task container by chunked `write_file` (egress is ruled out: "no internet access beyond model API calls", dataset card) | Phase 0 probe | **PENDING** (narrowed) |
| P5 | Task containers are amd64; whether verifiers in the selected tasks are timed | Phase 0 probe and task table | **PENDING** |
| P6 | The dataset terms allow publishing per-task results | Dataset card: dev tasks are CC BY 4.0 | Confirmed (attribution required) |
| P7 | At least 2 dev tasks meet selection rules (a)–(f) | 3 chosen in `tools/thirdparty-bench/ple/SELECTION.md` (dataset commit `9ca4de83`), approved by Mark 2026-12-06; rule (c) is unknowable from the agent side and stays with P5 | Confirmed |

**Quorum:** triggers 1 (Design Freeze items) and 4 (load-bearing premises about external systems) fire.
P1–P7 can only be closed by actions outside this session (dataset access, a billed probe), so the quorum is
run **after Phase 0 closes them**, not before. That follows the design-doc-creator rule against spending
review rounds on objections the session cannot answer.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language change. Runs are stochastic and are reported as distributions |
| A2: Replayability | +1 | Kit commit, dataset commit and harness digest are pinned per run; `--regrade` re-scores without re-running |
| A3: Effect Legibility | 0 | No change |
| A4: Explicit Authority | 0 | No change. The AILANG arm runs with explicit `--caps` |
| A5: Bounded Verification | +1 | Measures whether contracts verified with `ailang check --verify` reduce hard-constraint failures at long horizons |
| A6: Safe Concurrency | 0 | No change |
| A7: Machines First | +1 | Tests the thesis that AILANG suits AI authors on the long tasks it was designed for |
| A8: Minimal Syntax | 0 | No change |
| A9: Cost Visibility | +1 | Cost per task reported per arm at list price, cache reads included |
| A10: Composability | +1 | Reuses the Tessera third-party pattern and PLE's own kit; builds no parallel grader |
| A11: Structured Failure | +1 | Every loss is classified and routed to one PROGRAM.md lane |
| A12: System Boundary | 0 | No change |

**Net Score: +6** → **Decision: move forward.** No −1 on A1, A3, A4 or A7.

## Related Documents

- [M-EVAL-AILANG-ADVANTAGE](../v0_55_0/m-eval-ailang-advantage-program.md) — the programme this feeds. This pilot adds H6 (long-horizon reliability) and reports there
- [Maintenance eval taskpack](../m-maintenance-eval-taskpack.md) — owns H2 (change reliability) on our own tasks; this pilot is the externally authored counterpart
- [M-EVAL-FRONTIER-DISCRIMINATION](m-eval-frontier-discrimination.md) — records the Tessera pilot and the third-party-benchmark direction
- `tools/thirdparty-bench/tessera/` — the pattern this follows (fetch at a pinned commit, AILANG arm, unmodified grader)
- [PROGRAM.md](../../PROGRAM.md) — §7 eval strategy; loss routing

## References

- PLE kit and rules: https://github.com/google-research/ple (`docs/rules.md`, `docs/models.md`, `docs/protocol.md`, `eval/README.md`)
- Dataset: https://huggingface.co/datasets/google/physical-engineerings-last-exam (gated)
- Benchmark leaderboard: https://ple-bench.com/leaderboard
- Competition: https://www.kaggle.com/competitions/physical-engineerings-last-exam (deadline 2027-01-05)
- Paper: Han et al., arXiv:2610.30537 (as cited by community repos; not yet read)

## Future Work

- **An AILANG harness**, built on `std/ai.runTools` with a Python `taskbridge` shim, because `std/stream` is a WebSocket client only. Run the same two arms through it. It doubles as a Kaggle entry if Mark wants one before 2027-01-05.
- **The full 29-task dev set**, if Phase 4 recommends it.
- **motoko as the harness**, for its deterministic replay of multi-hour failures.
- **Extensions written at run time.** The harness writes a task-specific checker or validator as an AILANG module, `ailang check` admits it only under a restricted `--caps` set, and it runs as a subprocess. That avoids motoko's build-time extension registry (`make registry_gen && make build`). Measure it as a third arm against the plain AILANG arm.
- **AILANG-native emission** through AILANG Parse, as a third arm once emission coverage for these formats is checked.

---

**Document created**: 2026-12-05
**Last updated**: 2026-12-05

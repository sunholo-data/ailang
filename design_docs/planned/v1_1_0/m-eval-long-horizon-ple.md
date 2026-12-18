# M-EVAL-LONG-HORIZON-PLE: Our Own AILANG Harness, on AILANG World, Measured on 3 Long-Horizon Engineering Tasks from Physical-Engineering's Last Exam

**Status**: Planned. Track A (internal) is designed here; Track B (competition compliance) runs only if Track A is promising.
**Target**: v1_1_0
**Priority**: P1
**Estimated**: Track A about 8 working days (harness, MCP client package, pilot), plus up to about 5 days of wall-clock runs; the World-side work is costed in its own doc
**Dependencies**: dataset access (granted 2026-12-06); the World doc [`w-external-harness-long-horizon`](../../../../ailang-world/design_docs/planned/w-external-harness-long-horizon.md) (in the `ailang-world` repo); the Design Freeze items

## Problem Statement

Two things are missing, and PLE lets us build and measure both at once.

**1. We have no harness of our own written in AILANG for long, multi-deliverable work.** motoko is experimental
and its core is frozen by design. Our other lanes (Claude Code, codex, pi, opencode) are other people's loops.
The question behind the self-specializing-harness program, whether AILANG is a good language to build agent
harnesses in, has not been tested on a task that takes hours.

**2. Every AILANG-vs-Python number we hold comes from short tasks.** They run for minutes, need one program,
and cost a few cents to a few dollars. In that regime AILANG costs more:

- Median agent cost: $0.42 for AILANG against $0.14 for Python (V5, Haiku 4.5, CP pack).
- Tessera pilot, 2026-12-05: Haiku 5.5 costs $0.77 against $0.30; gemini-4-hydrogen $2.51 against $1.71 (`tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md`).

There is one encouraging signal: on Tessera, Haiku 5.5 scores 6.00/8 in AILANG and 6.67/8 with Z3, against
5.33/8 in Python. The claim we want to test is that **AILANG pays off over longer projects, through more
reliable code**: the teaching prompt is a fixed cost per task, while the gain from types, effects and
contracts grows with project size. We have no externally authored, independently graded, multi-hour task to
test it on.

**Physical-Engineering's Last Exam (PLE)** supplies one. It is an 85-task benchmark from Google Cloud AI
Research with Mercor, covering structural, civil, electrical and mechanical engineering. Its 29 dev tasks
are public under CC BY 4.0, **with their graders**. Each task:

- gives the agent up to 6 hours, with no network;
- asks for several linked deliverables in exact formats, from given templates (for example `seismic-diaphragm-shear`: a machine-readable `design_record.json`, a DXF with 7 named layers, an xlsx with 6 named sheets, a constraint register and a design-basis narrative);
- is re-analysed by the project's own protocol and scored 0–1. A package that is never written scores 0, a broken hard requirement caps an item at 0.4, and a constraint register that finds under 60% of the governing requirements loses that credit entirely.

The published baseline, Claude Opus 5.5 in Claude Code, scores 50.6% at $17.18 per task.

**Impact:**
- A harness of our own, written in AILANG, with swappable model and tool backends. It is reusable beyond PLE, and it is the core of a competition entry if Track B happens.
- A native AILANG MCP client package. No AILANG program can call an MCP server over HTTP today (V20).
- The first long-horizon eval for AILANG World, with World as the tool and trace layer under an external harness.
- A measured answer, on tasks we did not write, to whether AILANG's advantage appears at long horizons.

## Two tracks

| | Track A: internal (this doc) | Track B: competition compliance (only if A is promising) |
|---|---|---|
| Harness | **ours, in AILANG** | the same harness |
| Model backend | Ollama Cloud (flat rate) while the harness is built and proven; switchable by one profile name to the Gemini, OpenAI or Anthropic APIs once it works (metered, locked behind a spend guard) | Google's `google-cloud/<id>` models through the Vertex proxy |
| Tool backend | AILANG World, through its MCP endpoint (`/mcp/`) | PLE's `taskbridge` (`exec`/`read_file`/`write_file`) over the kit's Relay |
| Grading | PLE's own graders, run by `grade.py` | PLE's own graders, run by the kit |
| Spend | none until Track A works; then metered API runs only with an explicit cap. No Docker | Vertex billing; Docker and Harbor |

**Mark, 2026-12-06:**
- no Docker and no API tokens;
- start with our own runner and checks, and move to competition compliance only if the internal results look promising;
- build our own harness rather than measure someone else's; motoko is too experimental for this;
- World is the substrate;
- the native MCP client package and the harness in its own repo, as recommended;
- make it easy to switch to the Gemini API, codex/OpenAI and Anthropic API credits for tests later, but spend nothing there until we are sure this works; the rig's local models are likely too slow;
- all recommended decisions accepted (fair play kept, Cloud Build grading, repo `sunholo-data/ple-harness`); the World row queued (row 290, D-WORLD-144).

## Goals

**Primary goal:** Build a small, generic AILANG harness for long engineering tasks. Run it on the 3 selected
PLE dev tasks through AILANG World, with two arms that differ only in the language the agent writes its design
model in (AILANG with contracts, against Python). Grade the runs with PLE's graders.

**Success metrics** (all descriptive; see "What this pilot can and cannot claim"):
- S1: mean reward per arm per task, 0–1, from the PLE graders run unmodified.
- S2: spread of reward across trials per arm per task. This is the reliability claim.
- S3: hard-requirement caps hit, and deliverables missing or rejected for format, per arm. Where a grader does not report these separately, S3 is the share of runs scoring 0.
- S4: tokens, model calls, tool calls and wall time per task.
- S5: arm compliance. The share of each AILANG-arm run's calculations that actually ran in AILANG, read from World's provenance (which tool ran what), because an arm that quietly falls back to Python measures nothing.
- S6: harness health. Runs that ended because of a harness fault (crash, lost World session, budget exhausted) rather than the model's work, per run. Target 0 by Phase 3.

### What this pilot can and cannot claim

Three tasks with 3 trials per arm gives 9 paired runs per arm per model. Rewards are **continuous** (0–1).
`ailang eval-paired` pairs on `RunMetrics.Passed()` (`internal/eval_harness/metrics.go:343`), which is
pass/fail, and it withholds the p-value below 10 discordant pairs. So this pilot **does not test
significance**. It reports per-task distributions, and it decides whether to widen (more tasks, Track B) or
stop. A difference large enough to see in 9 pairs is large. A null result here means "not large", not "none".

A score from our harness on an Ollama Cloud model is **not comparable** with the paper's Claude Opus 5.5
baseline: model and harness both differ. The comparison that holds is between the two arms inside our harness.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| The harness is our own AILANG program, not motoko or an agent CLI | Decides what the pilot measures and what we keep afterwards | human (decided 2026-12-06) | design | high |
| Models: Ollama Cloud while building; Gemini, OpenAI and Anthropic APIs behind a spend guard afterwards; not the rig's local models | Claude and codex subscriptions work only inside their own CLIs (memory: Anthropic OAuth is Claude-Code-only, enforced), so metered tests need API credits; the rig's local models are too slow for six-hour multi-deliverable work | human (decided 2026-12-06) | design | low |
| World is the tool and trace layer | Gives call-level provenance, `why`, confinement without Docker, budgets and outcome records; costs the World-side work in its own doc | human (decided 2026-12-06) | design | high |
| A native AILANG MCP client package (`sunholo/mcp_client`) | The harness reaches World through it; it is reusable by any AILANG agent and unblocks motoko's `mcp-http` stub | human (decided 2026-12-06) | design | med |
| The harness lives in its own new public repo | A Track B entry must be a public repo; keeps harness code out of the language repo | human (decided 2026-12-06) | design | low |
| Which Ollama Cloud model(s) run the arms | Learnability and score depend on it | agent, from the Phase 2 smoke run, within the weekly limit | design | low |
| The treatment variable: only the **design-model language** differs; deliverable emission (xlsx/dxf/pdf) is Python in both arms | Isolates the language claim | human (confirmed 2026-12-06) | design | high |
| Keep PLE's fair-play rule in Track A: no person or agent reads grader files | Keeps a later Track B entry clean and stops prompts being tuned to the grader | human (recommended: keep) | design | high |
| Where graders run: a local venv on the rig, or a Cloud Build job | PLE graders expect Harbor's container layout; a container reproduces it exactly | human (recommended: Cloud Build) | design | med |

### Design Freeze

Before Phase 1 begins:

- [x] Our own AILANG harness, own repo; Ollama Cloud models; World underneath; native MCP client package (2026-12-06)
- [x] Treatment variable: design-model language only (2026-12-06)
- [x] Tasks: `seismic-diaphragm-shear`, `heat-rejection-life-cycle-cost`, `frame-extension-method` (`tools/thirdparty-bench/ple/SELECTION.md`, 2026-12-06)
- [x] The fair-play rule holds in Track A (2026-12-06)
- [x] Graders run in Cloud Build, `europe-west3`, no local Docker (2026-12-06)
- [x] Harness repo `sunholo-data/ple-harness`, Apache-2.0 (2026-12-06)
- [x] World side: row 290 queued, D-WORLD-144 RESOLVED (D-EXT-1 = A, D-EXT-2 = A conditional on M0) (2026-12-06)
- [ ] Before any metered run: Mark sets the per-provider cap and names the billing project for Gemini

## Solution Design

### Overview

```
 driver (run.sh / run.py)                          ┌── PLE grader (grade.py → Cloud Build or venv)
   │ prep worktree + venv, mint World episode      │
   ▼                                               │
 ple-harness (AILANG) ── std/ai (Ollama lane) ──▶ model
   │  stages · policies · contracts                │
   └── sunholo/mcp_client ──HTTP /mcp/ + Bearer──▶ ailang-worldd ── srt sandbox ──▶ worktree (task files, venv)
                                                        │
                                                        └── transition log · provenance · outcome record
```

The harness is a **generic** AILANG program: the same code and prompts for every task. The only per-task input
is the task's own brief. Tailoring happens inside the run: the agent builds a task-specific design model from
the brief (domain types, quantities, the constraint register as checks) and writes every deliverable from it.
In the AILANG arm that model is typed, effect-checked and contract-verified (`ailang check --verify`) before
anything ships. In the Python arm it is checked by asserts. The pilot measures which kind of self-built
specialization holds up better over a multi-hour task.

### Architecture

**Components:**

1. **`sunholo/mcp_client` (new AILANG package, in `ailang-packages`).** An MCP Streamable-HTTP client built on `std/net` (`httpRequest` for JSON-RPC POSTs) and `std/stream` (`ssePost`, for servers that reply as an SSE stream). Scope:
   - `initialize` and `notifications/initialized`;
   - `tools/list`, `tools/call`;
   - echo `Mcp-Session-Id` when issued; send `MCP-Protocol-Version` after initialize; send arbitrary headers (World needs `Authorization: Bearer <session token>`);
   - typed results: `Result[ToolResult, McpError]`, with `isError` results kept distinct from transport errors.

   Pure JSON-RPC encode/decode functions carry contracts and inline tests; the effectful client is a thin `! {Net}` shell. No stdio transport in v1 (motoko's Node bridge covers stdio).
2. **The harness (new AILANG program, own repo).**
   - **Loop:** `std/ai.step` with tool schemas; prompt caching where the lane supports it; a step budget, a wall-clock budget and a spend budget, all explicit.
   - **Model backend profiles** (`models.json` in the harness repo): a profile name maps to a model id, the provider lane, list prices per million input, output and cache-read tokens, `metered: true|false` and a default cap. One flag (`--profile`) switches a run between, for example, `ollama-cloud-<model>`, `gemini-api-<model>`, `openai-api-<model>` and `anthropic-api-<model>`. AILANG's provider factory already has the lanes: `local` (ollama, including ollama.com through the device key), `api-key` (Gemini, OpenAI, Anthropic) and `adc` (Vertex) (`internal/ai/factory/factory.go:34-40`). Every lane goes direct to the vendor, never through OpenRouter (memory: no first-party vendors via OpenRouter).
   - **Spend guard, in two places.** The driver refuses a `metered` profile unless the run passes `--allow-metered --max-usd N`, and records the profile, lane and cap in the run record. Inside the harness, a pure AILANG policy function with a contract (`spent_usd <= max_usd`) adds each step's cost from `StepResult`'s `input_tokens`, `output_tokens` and `cache_read_input_tokens` (`std/ai.ail:155`) at the profile's prices, and ends the run cleanly, with the current `submission.zip` kept, before the next call would cross the cap. Flat-rate profiles report the same list-price figure as `cost_list_usd`, labelled as not spent.
   - **Billing projects pinned per provider.** Gemini API runs bill the project the key belongs to (memory: Gemini eval billing seam; `ailang-gemini-agents`), never prod.
   - **Tool backend interface:** a record of functions (`exec`, `readFile`, `writeFile`, `listDir`), one implementation over World's MCP tools (`workspace-exec`, `workspace-list`, `ailang-read`, `ailang-write`, …), a second for PLE's `taskbridge` in Track B. The loop never names a backend.
   - **Stages:** read the brief and templates → write a deliverables manifest and a constraint list → build the design model (arm language) → verify (AILANG arm: `ailang check --verify`; Python arm: run the asserts) → emit deliverables with Python → check the manifest (every file present, named sheets and layers present) → write `output/submission.zip` early and improve it in place, as the briefs instruct.
   - **Policies in AILANG** (memory: policy decisions belong in AILANG): when to move stage, when to re-verify, when to stop. Pure functions with contracts.
   - **Trace:** `std/trace` spans per stage. These sit beside World's call-level record, so a loss can be read at both levels.
3. **The driver** (`run.py` in the harness repo, modelled on World's `scripts/trial/trial.py`):
   - prepares a git worktree per run from the agent-side task copy, with `/filesystem/<world>/` paths rewritten to the worktree root (3–5 references per task, V16), and builds the task venv from the task's own `requirements.txt` with `uv` (warmed outside the sandbox);
   - mints a World episode with a 6-hour lifetime and large budgets through a standing allowance, so no prompt is needed;
   - starts the harness with the session token in its environment, never on argv or in logs;
   - after the run, calls `grade.py`, records the reward with `ailang-worldd outcome record`, and captures `episode report --json` and `provenance --episode`.
4. **Arm addenda** (`ARM_PYTHON.md`, `ARM_AILANG.md`), unchanged in intent:
   - **`python`:** one design model in `design.py` holding every quantity, load case and constraint in the register, checked in code before any deliverable is written; deliverables written from that model only.
   - **`ailang`:** the same, in `design.ail`: records and ADTs for the domain, each register constraint as a `requires`/`ensures` contract, `ailang check --verify` before any deliverable is written, and a JSON export (`design.json`) that the Python emission step reads. Contract guidance adapted from Tessera's `TASK_AILANG_CONTRACTS.md`.
5. **`fetch.sh`** (in `ailang/tools/thirdparty-bench/ple/`): downloads the 3 tasks at dataset commit `9ca4de83` with `snapshot_download`, `ignore_patterns=["*/tests/*", "*/solution/*"]`. Grader folders are fetched separately, only by `grade.py`, into a directory no worktree or prompt references.
6. **`grade.py`** (same directory): collects `output/submission.zip`, runs the task's PLE grader, prints `GRADE_REWARD: <float>` and appends a JSONL row (task, arm, run, reward, grader exit code, duration). Two backends, chosen in the Design Freeze:
   - **Cloud Build (recommended):** builds the grader's own `tests/Dockerfile` and runs `test.sh` in Harbor's layout. It reproduces the verifier container exactly, needs no local Docker, and calls no model (all three tasks are `checks`-graded with network off).
   - **Local venv:** installs the grader's `requirements.txt` and runs `test.sh` with Harbor's paths mapped to temporary directories. Validated against Cloud Build on one submission before being trusted.
7. **`summarize.py`** (same directory): joins the grader JSONL with World's episode reports and the harness traces, and writes S1–S6 per (model, task, arm, run). Reads no grader file.

### What World must provide

Covered in the World doc. In short, the World-side gaps, each checked against World's source on 2026-12-06:
- Ordinary commands are capped at 9 s (`ExecMaxTimeoutMS = 9000`, `host/broker/exec_profile.go:33`). Cold imports of scipy or ifcopenshell and writing xlsx/dxf may not fit.
- The long lane (up to 30 min) runs on a snapshot whose writes are discarded (D-145-4), so a long run cannot produce deliverables.
- Session lifetime, launch deadline and per-grant budgets default to 3,600 s, 3,600 s and 50 calls. They are raisable (`--ttl`, `--budget`; app manifests allow lifetimes to 604,800 s and deadlines to 86,400 s; standing allowances cap at 12 h), but no run has used 6 hours.
- Switching the long lane on live is an attended step (republish transitions, restart worldd, grant `Workspace.ExecLong`).

**Not a gap:** an external harness attaches with a minted session token as `Authorization: Bearer` on `http://<addr>/mcp/` (`cmd/ailang-worldd/episode.go:587-591`), the same way World's own Claude launch does.

### Fair play

PLE's `docs/rules.md` says graders "must never" be read or used by the harness, and entrants must not "inspect
grading scripts". Track A keeps the rule:

- Grader folders are downloaded only by `grade.py`, into a directory outside every worktree, and run without being opened by a person or an agent.
- `summarize.py` and all friction analysis read only run outputs: rewards, World's record, harness traces and files.
- No grader content is committed, quoted, or fed to a model.
- Dataset content is fetched, never committed. Results pages carry the CC BY 4.0 attribution.

Recorded incident: on 2026-12-06 a download wildcard caught 14 `tests/instruction.md` files. They were
deleted unread, and `fetch.sh` excludes `*/tests/*` explicitly.

### Implementation Plan

**Phase 0: Grading proof** (~1 day)
- [x] Dataset access; task selection committed (`SELECTION.md`, 2026-12-06).
- [x] Mark resolves the remaining Design Freeze items (2026-12-06).
- [x] `fetch.sh` and `grade.py` with the Cloud Build backend (2026-12-06). `fetch.sh` verified: 3 tasks, 138 files, 0 paths under `tests/` or `solution/`. `grade.py` reproduces Harbor 0.20's separate-verifier contract, read from Harbor's source (`harbor/trial/trial.py` `_run_separate_verifier`, `harbor/verifier/verifier.py` `verify`, `harbor/models/trial/paths.py`): image built from `tests/`, each `artifacts` path restored at its original path, `test.sh` output to `/logs/verifier/test-stdout.txt`, `reward.json` before `reward.txt`, network off. No bind mounts (nested `docker run -v /workspace` dropped the files on Cloud Build, first attempt): inputs go in and outputs come out with `docker cp`, each stage writes its exit code to `status.txt`, and only `status.txt`, `reward.json` and `reward.txt` come back via the staging bucket. `test.sh`'s output never leaves the build, and the build log is not read. 11 unit tests pass. Graders sit in `~/.ailang/state/ple-graders/`, never opened.
- [x] A dedicated build service account `ple-grader@ailang-dev.iam.gserviceaccount.com` (only `roles/logging.logWriter`, plus `objectAdmin` on its own bucket `gs://ailang-dev-ple-grader`, `europe-west3`), created by Mark 2026-12-06. Never the default compute SA.
- [x] Grade an **empty** submission for each task: it must score 0 cleanly, proving the grader runs before any harness exists. **Done 2026-12-06:** all three score 0.0, every stage rc 0, about 2.5 minutes each (builds `f62da185…` and two more; rows in `~/.ailang/state/ple-grades.jsonl`). This proves the grader runs and writes a reward; it does not prove a correct package scores above 0 (no positive control exists without reading `solution/`). The Phase 2 smoke run is the first non-empty grade.

**Phase 1: `sunholo/mcp_client`** (~1.5 days, in `ailang-packages`)
- [x] Pure JSON-RPC encode/decode with contracts and inline tests (`ailang-packages` branch `feat/mcp-client`, 2026-12-06: 63 tests pass, 10 contracts verified by Z3).
- [x] The `! {Net}` client: initialize, list, call, headers, session ID. Integration: 8/8 against a real `ailang serve-api --mcp-http`, 8/8 against a strict stateful stub (session id, protocol header, 401 redaction), 2/2 unauthenticated against World (`AuthError(401)`).
- [ ] An integration test against a live `ailang-worldd` on loopback: list tools, call `workspace-list`.
- [ ] Published to the registry.

**Phase 2: The harness, Python arm only** (~3 days, own repo)
- [~] Loop, World tool backend, stages, policies, traces. **Update 2026-12-06 (ple-harness `98e509f`, private repo `sunholo-data/ple-harness`):** rungs R1–R6b of [m-ple-agent-advantage](m-ple-agent-advantage.md) built, 45 end-to-end stub tests; still local only, no real-model run. What blocks the first real run, by owner: that doc's "Before the first real run". Earlier status: **2026-12-06 (ple-harness `415eec2`, local only):** loop, stages, policies, spend guard, local backend and JSONL event log run end to end against a stub OpenAI-compatible model (8 loop tests). `spend.ail` and `policy.ail` verify under Z3; mutating the guard fails both Z3 and the cap test. The World backend type-checks but is unexercised: it waits on the attended World setup (PLE exec profile with a `py` command, daemon restart, launch presets, allowance grants).
- [~] The driver: worktree and venv prep, mint, run, grade, outcome record, report capture. **2026-12-06:** worktree copy, `/filesystem/` rewrite, uv venv from the task Dockerfile's pinned pip set, config, harness run, `grade.py` call and `record.json` work end to end with the stub (`test_driver_end_to_end_with_stub`). Minting, `outcome record`, `episode report` and `provenance` wait on the World setup; `--backend world` refuses until then.
- [ ] One smoke run on one task with a short budget: it must write a `submission.zip` that reaches the grader and a banked outcome record. Pick the Ollama Cloud model from this run.
- [x] Spend-guard tests (2026-12-06, `tests/test_driver.py`, `tests/test_loop.py`; 20/20 pass): a metered profile without `--allow-metered` is refused before any model call; a fixture run whose next step would cross `--max-usd` stops with its last `submission.zip` intact. These run against a stub provider, so they spend nothing.

**Phase 3: The AILANG arm** (~1 day)
- [ ] `ARM_AILANG.md`; `ailang check --verify` wired as a stage.
- [ ] One smoke run, as above.
- [ ] `summarize.py`, including the S5 compliance count from World's provenance.

**Phase 4: Pilot, 1 trial** (≤ 6 runs × 6 h, worst case)
- [ ] Run 3 tasks × 2 arms × 1 trial.
- [ ] Stop and report if either arm scores 0 on every task, if S5 compliance is under 80%, if S6 harness faults exceed 1 in 6, or if the Ollama weekly limit would run out before Phase 5 finishes.

**Phase 5: Trials** (≤ 12 runs × 6 h, worst case)
- [ ] Run trials 2 and 3 for both arms.

**Phase 6: Report** (~1 day)
- [ ] Write `RESULTS_v1_1_0.md` with the S1–S6 table and per-run rows.
- [ ] Classify every loss: deliverable format, requirement cap, crash or timeout, wrong numbers, harness, World. Route each to one lane: AILANG fix, harness change, World change.
- [ ] Recommend one of: widen Track A (more tasks or models), run the metered profiles (Gemini, OpenAI, Anthropic) on the same tasks with a cap, start Track B, or stop.
- [ ] Add a row to the advantage programme's scoreboard as a new hypothesis, H6 long-horizon reliability.

### Files to Modify/Create

In this repo (`ailang`):
- `tools/thirdparty-bench/ple/README.md`: what this is, how to reproduce, the fair-play rules, the CC BY 4.0 attribution (~120 lines)
- `tools/thirdparty-bench/ple/fetch.sh`: agent-side download at the pinned commit, excluding graders (~40 LOC)
- `tools/thirdparty-bench/ple/grade.py`: runs the PLE grader, prints `GRADE_REWARD`, appends JSONL (~200 LOC)
- `tools/thirdparty-bench/ple/cloudbuild-grade.yaml`: the grading build, if Cloud Build is chosen (~40 lines)
- `tools/thirdparty-bench/ple/summarize.py`: S1–S6 rows and table; reads no grader files (~220 LOC)
- `tools/thirdparty-bench/ple/test_summarize.py`, `tools/thirdparty-bench/ple/test_grade.py`: fixture-based tests (~250 LOC)
- `tools/thirdparty-bench/ple/SELECTION.md`, `tools/thirdparty-bench/ple/SELECTION.ids`: done (2026-12-06)
- `tools/thirdparty-bench/ple/RESULTS_v1_1_0.md`: Phase 6 output
- `changelogs/unreleased/2026-12-XX-ple-long-horizon-pilot.md`: changelog fragment

In `ailang-packages`:
- `packages/mcp_client/`: `ailang.toml`, `jsonrpc.ail` (pure), `client.ail` (`! {Net}`), tests (~500 LOC)

In the new harness repo:
- the harness (`.ail`), the driver, `ARM_PYTHON.md`, `ARM_AILANG.md`, `LICENSE` (Apache-2.0)

In `ailang-world`: see the World doc.

No change to the AILANG compiler, runtime or stdlib, so no Conflict Surface section. If the MCP client package
finds a gap in `std/net` or `std/stream`, that gap is routed to `ailang-core` as an AILANG fix.

## Examples

### Example 1: A pilot run

```bash
# once
bash tools/thirdparty-bench/ple/fetch.sh "$SCRATCH/ple"
# per run (in the harness repo)
python3 run.py --task seismic-diaphragm-shear --arm ailang --model <ollama-cloud-model> \
  --tasks-dir "$SCRATCH/ple" --world 127.0.0.1:7644 --run 1
# afterwards
python3 tools/thirdparty-bench/ple/summarize.py "$PLE_GRADES_JSONL" "$RUNS_DIR" > tools/thirdparty-bench/ple/RESULTS_v1_1_0.md
```

### Example 2: What the AILANG arm's design model is for

The task's constraint register (for `seismic-diaphragm-shear`, the governing requirements for diaphragm shear,
chord forces and wall anchorage) becomes contracts on the functions that compute them. `ailang check --verify`
must prove them, or the run fixes the model, before `design.json` is exported and any `.xlsx` or `.dxf` is
written. The Python arm is asked for the same discipline through asserts. S3 counts whether either arm still
hits the grader's 0.4 cap.

## Success Criteria

- [ ] An empty submission scores 0 on each of the 3 tasks through `grade.py` (TST-PLELH-08)
- [ ] `sunholo/mcp_client` lists and calls World's tools on loopback with a Bearer token (TST-PLELH-12, TST-PLELH-13)
- [ ] The driver rewrites every `/filesystem/<world>/` reference to the worktree root (TST-PLELH-11)
- [ ] One smoke run per arm reaches the grader and records an outcome in World (TST-PLELH-14)
- [ ] `summarize.py` produces S1–S6 for every (model, task, arm, run) and reports a missing run as reward 0, never as absent (TST-PLELH-01, TST-PLELH-02)
- [ ] `summarize.py` never opens a path under a grader directory (TST-PLELH-03)
- [ ] `fetch.sh` never writes a `tests/` path into the agent-side copy (TST-PLELH-04)
- [ ] The AILANG arm's runs reach S5 compliance ≥ 80%, or the pilot reports the arm invalid (TST-PLELH-06)
- [ ] The session token never appears in argv, logs or traces (TST-PLELH-15)
- [ ] Switching to a metered profile is one flag, and is refused without an explicit cap; the in-harness cap stops a run before it overspends (TST-PLELH-16, TST-PLELH-17, TST-PLELH-18)
- [ ] `RESULTS_v1_1_0.md` reports the table, per-run rows, loss classes and a recommendation, with every number traceable to a grader JSONL row or a World outcome record
- [ ] No API key, no Vertex billing, no local Docker
- [ ] Changelog fragment added

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-PLELH-01 | unit | Given fixture results where one run has no grader row, when `summarize.py` runs, then that run is reported as reward 0 and "missing", not dropped |
| TST-PLELH-02 | unit | Given fixture results for both arms, when `summarize.py` runs, then the per-task mean and spread match hand-computed values |
| TST-PLELH-03 | unit | Given a fixture tree with a grader directory, when `summarize.py` runs with file-open tracing, then no path under it is opened |
| TST-PLELH-04 | integration | Given `fetch.sh` run against the pinned commit, when the agent-side copy is listed, then it contains no path with a `tests/` component |
| TST-PLELH-06 | unit | Given a fixture provenance record where the agent wrote `design.ail` but computed the results in a Python script, when the compliance count runs, then the run is marked non-compliant |
| TST-PLELH-08 | e2e | Given an empty `output/submission.zip` for each selected task, when `grade.py` runs, then it prints `GRADE_REWARD: 0` (or a reward below 0.05) and exits 0 |
| TST-PLELH-11 | unit | Given an `instruction.md` with `/filesystem/<world>/` references, when the driver prepares the worktree, then none remain and each points at the worktree root |
| TST-PLELH-12 | unit | Given a JSON-RPC `tools/call` response with `isError: true`, when `mcp_client` decodes it, then the result is a tool error, not a transport error |
| TST-PLELH-13 | integration | Given a live `ailang-worldd` on loopback and a minted session, when `mcp_client` calls `tools/list` with the Bearer header, then `workspace-exec` is in the list; without the header, then the call is refused |
| TST-PLELH-14 | e2e | Given a smoke run on one task, when the driver finishes, then a `world/task-outcome/v1` object exists for the run and `grade.py` produced a reward |
| TST-PLELH-15 | integration | Given a smoke run, when argv, the driver log, the harness trace and World's episode report are searched for the session token, then it appears in none |
| TST-PLELH-16 | unit | Given a profile with `metered: true`, when the driver starts without `--allow-metered`, then it exits non-zero before any model call |
| TST-PLELH-17 | unit | Given a stub provider returning fixed token counts and `--max-usd 1.00`, when the next step's projected cost would cross the cap, then the harness stops without making that call and the last `submission.zip` is unchanged |
| TST-PLELH-18 | unit | Given each profile in `models.json`, when it is loaded, then its lane is one of `local`, `api-key` or `adc`, its prices are non-negative, and no profile routes a Google, OpenAI or Anthropic model through OpenRouter |

## Deferred Decisions

- The exact arm-prompt and stage-prompt wording — agent may choose, as long as both arms get structurally identical instructions.
- The S5 compliance heuristic (which provenance records count as "calculation in AILANG") — agent may choose; written down in `summarize.py` and tested by TST-PLELH-06.
- Running 3 versus 5 trials in Phase 5 — agent may choose within the Ollama weekly limit.
- The harness's stage boundaries and policies — agent may choose; they must be pure AILANG functions with contracts.
- The package name if `sunholo/mcp_client` is taken — agent may choose.

## Non-Goals

- **Competition compliance (Track B).** Google's kit, Docker, Harbor and `google-cloud/<id>` models come only after Track A is promising. The Kaggle deadline is 2027-01-05.
- **Metered runs before the harness works.** The Gemini, OpenAI and Anthropic profiles exist and are tested from Phase 2, but no metered run happens until Phase 6 recommends one and Mark sets a cap.
- **The rig's local models.** Too slow for six-hour, multi-deliverable work.
- **motoko as the harness.** Too experimental for a measurement we want to trust.
- **An MCP stdio transport in `mcp_client` v1.** motoko's Node bridge covers stdio.
- **The full 29-task dev set.** That is Phase 6's recommendation to make.
- **Statistical significance.** See "What this pilot can and cannot claim".
- **AILANG-native deliverable emission (xlsx/dxf/pdf).** This would test library coverage, not reliability.

## Timeline

**Week 1:** Phase 0, Phase 1, start Phase 2. World-side work runs in parallel (its own doc).
**Week 2:** Phase 2 and Phase 3, then Phase 4 runs.
**Week 3:** Phase 5 runs (wall-clock bound), Phase 6.
**Total: about 8 working days across 3 weeks.**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| The World-side gaps are not closed in time (9 s exec cap, discarded long-run writes) | High | Phase 2's smoke run measures whether the 9 s lane suffices once the venv is warm; the World doc orders its milestones by that measurement |
| An Ollama Cloud model cannot hold a 6-hour, multi-deliverable task | High | Phase 2 smoke run picks the model; the stages force an early `submission.zip` so a partial run still scores |
| Both arms score near 0 (floor effect) | High | Phase 4 stop rule |
| The AILANG arm quietly does its calculations in Python | High | S5 compliance with a hard 80% threshold (TST-PLELH-06), read from World's provenance |
| Harness faults dominate the losses | Med | S6 and the Phase 4 stop rule; every loss is routed to harness, World or AILANG |
| The Ollama weekly limit runs out mid-pilot | Med | Phase 4 stop rule checks it first; pause, or switch profile to a metered API only with Mark's cap |
| A metered profile overspends | Med | Refused without `--allow-metered --max-usd`; the in-harness guard stops before the cap (TST-PLELH-16/17); per-provider billing projects |
| The local-venv grader does not match Harbor's layout | High | Prefer Cloud Build; otherwise check the venv backend against Cloud Build first |
| Runs collide with ollama or the mission fleet on the rig | Med | Hold the rig lock; fleet memory admission; at most 2 runs at once at first |
| A grader is timing-sensitive (rule (c) is unknowable without reading it) | Med | Swap in the next alternate from `SELECTION.md` if scores move with machine load |

## Verification Log

| # | Claim | Evidence | Status |
|---|---|---|---|
| V1 | 29 dev tasks are public with graders; 56 test tasks are hidden; 85 total | `google-research/ple` README and `docs/rules.md`, read 2026-12-05 | Confirmed (external) |
| V2 | Graders return 0–1; a missing deliverable scores 0; a broken hard requirement caps an item at 0.4 | `docs/rules.md`; `seismic-diaphragm-shear/instruction.md` | Confirmed (external) |
| V4 | Of the 29 dev tasks, 12 are `checks`, 14 `rubric` and 3 `checks-judge`; all 3 selected tasks are `checks` | Dataset card and `task.toml`, read 2026-12-06 | Confirmed |
| V5 | The selected tasks have agent and verifier `network_mode = "no-network"`, 4 CPU / 8 GB, agent limit 21,600 s | `task.toml` for each | Confirmed |
| V6 | Harness must not read graders; entrants must not inspect grading scripts | `docs/rules.md` | Confirmed (external) |
| V7 | Each selected task's environment is `python:3.12-slim` plus pinned pip packages plus a `/filesystem` tree (10–75 MB); no solver binaries or services | `environment/Dockerfile` and `requirements.txt`, read 2026-12-06 | Confirmed |
| V8 | `ailang check --verify` proves `requires`/`ensures` and exits 1 on a skipped or inconclusive contract | `ailang check --help` | Confirmed |
| V9 | `eval-paired` pairs on pass/fail, so it does not fit continuous rewards | `internal/eval_harness/metrics.go:343` | Confirmed |
| V10 | `std/` has no xlsx or dxf module | `ls std/`, 2026-12-05 | Confirmed |
| V11 | The rig has 16 CPUs and 128 GB | `sysctl -n hw.ncpu hw.memsize` | Confirmed |
| V12 | Short-task cost and score baselines quoted in the Problem Statement | V5 of the advantage programme; `tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md` | Confirmed |
| V13 | TST tag `PLELH` is unused elsewhere | `grep -rn "TST-PLELH-" .` → only this doc | Confirmed |
| V14 | The dev tasks are CC BY 4.0 | Dataset card | Confirmed |
| V16 | Each selected `instruction.md` has 3–5 `/filesystem` references; seismic and heat-rejection carry 26 and 24 binary inputs | `grep`/`find` over the agent-side copy, 2026-12-06 | Confirmed |
| V20 | No AILANG program can call an MCP server over HTTP today: `internal/mcp_client` is a Go client used only by the CLI (`cmd/ailang/mcp_status.go`, `internal/prompt/fresh.go`); `std/` has no MCP module; motoko's `motoko-ext-mcp` calls MCP through a Node bridge over stdio and stubs `mcp-http` ("requires AILANG M-SERVE-API-LIVE-TOOL-REGISTRY (not yet available)") | `grep -rln mcp_client`; `ls std/`; `motoko-ext-mcp/mcp.ail:197-198` | Confirmed |
| V21 | `std/net` has `httpRequest`; `std/stream` has `ssePost` | `std/net.ail`; `std/stream.ail:221` | Confirmed |
| V22 | `std/ai` has an Ollama lane, including ollama.com through the `ollama signin` device key | `internal/ai/factory/factory.go:37,261` | Confirmed |
| V23 | World's MCP endpoint takes `Authorization: Bearer <session token>` on `http://<addr>/mcp/` | `ailang-world/cmd/ailang-worldd/episode.go:587-591` | Confirmed |
| V24 | World's ordinary exec is capped at 9,000 ms; the long lane defaults to 1,800,000 ms and never writes the live worktree | `host/broker/exec_profile.go:33`; `cmd/ailang-worldd/main.go:659`; `w-workspace-exec-long-run-lane.md:327` (D-145-4) | Confirmed |
| V26 | AILANG's provider factory has `api-key`, `oauth`, `adc`, `local` and `config-driven` lanes; `StepResult` returns `input_tokens`, `output_tokens`, `cache_read_input_tokens` and `cache_creation_input_tokens` per call | `internal/ai/factory/factory.go:34-40`; `std/ai.ail:155` | Confirmed |
| V25 | World session lifetime and per-grant budget default to 3,600 s and 50; allowances cap at 12 h; app manifests allow lifetimes up to 604,800 s | `cmd/ailang-worldd/episode.go:228,240`; `host/approval/allowance.go:41`; `host/appmanifest/manifest.go:105-106` | Confirmed |
| P5 | Whether the selected tasks' graders are timing-sensitive | Unknowable without reading graders | **PENDING** (swap rule) |
| P8 | Each selected grader runs and scores an empty submission 0 under the chosen backend | Phase 0: three Cloud Build runs, 2026-12-06, reward 0.0, all stages rc 0 | Confirmed |
| P9 | An Ollama Cloud model, in our harness, can produce a package that reaches the grader | Phase 2 smoke run | **PENDING** |
| P10 | The 9 s exec lane suffices for warm Python emission steps, or World's long-lane write-back lands first | Phase 2 smoke run; World doc | **PENDING** |

**Quorum:** trigger 1 (Design Freeze items) fires. Run `design-quorum` after Phase 0 closes P8 and before
Phase 4 spends Ollama quota.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language change. Runs are stochastic and are reported as distributions |
| A2: Replayability | +1 | Dataset commit, venvs and harness commit pinned; World records every call; graders re-run on a kept submission |
| A3: Effect Legibility | +1 | The harness declares its effects (`AI`, `Net`, `Trace`); every tool effect is brokered and recorded by World |
| A4: Explicit Authority | +1 | The harness acts only through a minted World session with scoped, budgeted grants |
| A5: Bounded Verification | +1 | Measures whether contracts verified with `ailang check --verify` reduce hard-requirement failures at long horizons; harness policies carry contracts |
| A6: Safe Concurrency | 0 | No change |
| A7: Machines First | +1 | An agent harness written in AILANG, tested on the long tasks AILANG was designed for |
| A8: Minimal Syntax | 0 | No change |
| A9: Cost Visibility | +1 | Tokens, model calls, tool calls and wall time per run |
| A10: Composability | +1 | Reuses `std/ai`, World's broker and records, the Tessera third-party pattern; the MCP client package is reusable by any AILANG agent |
| A11: Structured Failure | +1 | Typed MCP errors; every loss classified and routed to one lane |
| A12: System Boundary | +1 | The harness's boundaries (model, tools) are explicit, swappable backends |

**Net Score: +9** → **Decision: move forward.** No −1 on A1, A3, A4 or A7.

## Related Documents

- [w-external-harness-long-horizon](../../../../ailang-world/design_docs/planned/w-external-harness-long-horizon.md) (in `ailang-world`; queue row 290, D-WORLD-144) — the World-side work this depends on
- [M-SERVE-API-LIVE-TOOL-REGISTRY](m-serve-api-live-tool-registry.md) — the planned AILANG doc motoko's `mcp-http` stub waits on; `mcp_client` is the client half
- [M-EVAL-AILANG-ADVANTAGE](../v0_55_0/m-eval-ailang-advantage-program.md) — the programme this feeds (new hypothesis H6)
- [Maintenance eval taskpack](../m-maintenance-eval-taskpack.md) — owns H2 (change reliability) on our own tasks
- [M-EVAL-FRONTIER-DISCRIMINATION](m-eval-frontier-discrimination.md) — the Tessera pilot and the third-party-benchmark direction
- [PROGRAM.md](../../PROGRAM.md) — the self-specializing-harness program; loss routing

## References

- PLE kit and rules: https://github.com/google-research/ple (`docs/rules.md`, `docs/models.md`, `docs/protocol.md`, `eval/README.md`)
- Dataset (CC BY 4.0, gated): https://huggingface.co/datasets/google/physical-engineerings-last-exam
- Benchmark leaderboard: https://ple-bench.com/leaderboard
- Competition: https://www.kaggle.com/competitions/physical-engineerings-last-exam (deadline 2027-01-05)
- Paper: Han et al., "PLE: Physical-Engineering's Last Exam", arXiv:2610.30537 (not yet read)

## Future Work

- **Track B: competition compliance.** The `taskbridge` tool backend, the `google-cloud/<id>` model backend, a Python `taskbridge` shim (AILANG's `std/stream` is a WebSocket client only), `artifacts/` and a Kaggle Writeup.
- **Extensions written at run time.** The harness writes a task-specific checker or validator as an AILANG module, `ailang check` admits it only under a restricted `--caps` set, and it runs through World. Measure it as a third arm.
- **A stdio transport in `mcp_client`**, replacing motoko's Node bridge.
- **The full 29-task dev set**, if Phase 6 recommends it.

---

**Document created**: 2026-12-05
**Last updated**: 2026-12-06

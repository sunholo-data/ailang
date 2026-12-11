# M-FINETUNE-ROUND9-PKG-SWARM: Teaching AILANG 12B In-Place Multi-Package Swarm Work (`v1.2.0`)

**Status**: Planned (ready for execution when quota refreshes; 2026-12-11)
**Target**: v1.2.0 (`AILANG 12B v1.2.0` / Round 9 `g2e` + `motoko-ext-ailang-tools` + `tools/pkgpar_swarm`)
**Priority**: P1 (Direct follow-up to `AILANG 12B v1.1.0` & Chess Run 9)
**Estimated**: 1.5–2 days (~350 LOC harness/generator code + ~2.5 GPU-hours on M4 Max; `$0` metered API spend)
**Dependencies**:
- `AILANG 12B v1.1.0` (`g2d`, `75.0%` Held-Out Core in Motoko `ollama_12b`, `32614ebd`)
- Motoko `ollama_12b` profile PR ([sunholo-voight-kampff/motoko_agent#13](https://github.com/sunholo-voight-kampff/motoko_agent/pull/13), `7809c481`)
- Package swarm escalation harness (`6b9dfac26`, [m-pkg-swarm-escalation-experiment.md](../v0_63_0/m-pkg-swarm-escalation-experiment.md))

## Related Documents

- [m-pkg-swarm-escalation-experiment.md](../v0_63_0/m-pkg-swarm-escalation-experiment.md) — Chess Runs 1–9 (`c9h` Haiku `21/21` baseline vs `c9m2` `AILANG 12B v1.1.0` interim findings).
- [m-finetune-round7-ailang-12b.md](./m-finetune-round7-ailang-12b.md) — Round 7 (`g1b` / `g2b` / `g2c`) architecture and `D-FT-27` promotion & warm-start rules.
- [docs/docs/finetuning/field-notes.md](../../../docs/docs/finetuning/field-notes.md) — Field Notes 33–36.
- [docs/docs/finetuning/parallel-swarms.md](../../../docs/docs/finetuning/parallel-swarms.md) — `16k`-context `4×` parallel serving & `60–75s` fast-escalation physics.

---

## Problem Statement

`AILANG 12B v1.1.0` (`g2d`) matches Untrained Gemma 4 12B + the Full `27k` Teaching Prompt on the frozen `2 × 12` single-file Held-Out Core suite (`18/24 = 75.0%` `pass@1`, `10/12 = 83.3%` `pass@2`, `42.4s` passing median, `0.00%` dropped tool calls). However, when deployed as the Tier-0 worker in **Chess Run 9 (`c9m` / `c9m2`)** — where a Frontier Lead writes exported signatures, Z3 `requires`/`ensures` contracts, and `unreachable("todo: ...")` bodies across an 8–15 package repository and asks parallel workers to fill in their assigned package's `todo` bodies and run `ailang pkg checkpoint` — `v1.1.0` scored **`0` green checkpoints** (escalating every package cleanly to Haiku so all stages still passed hidden tests, but stretching wall-clock time under a `300s` Tier-0 timeout).

### Verified First-Party Root-Cause Audit (`2026-12-11`)

Auditing all three training mixes (`mix-pilot7-g2b`, `mix-pilot7-g2c`, `mix-pilot7-g2d`) alongside all 20 raw session JSONLs in `~/.ailang/state/pkgpar-pilot/c9m2-F/agents/*.raw` confirmed **three independent causes** (all fixable, none a 12B reasoning ceiling):

| # | Root Cause | Measured Evidence | Share of Failures |
|---|---|---|---|
| **RC-1** | **`100.0%` `benchmark/` path prior + `g2d` Step-0 overwrite reflex** | Across `g2b` (`3,848` paths), `g2c` (`1,253` paths), and `g2d` (`1,438` paths), **`6,539 / 6,539` (`100.0%`)** of multi-turn agent tool-call paths target `benchmark/...` (`0` edit an existing multi-package repo; only `2/958` `g2d` rows mention `ailang.toml`). Furthermore, because `eval-suite` starts with an empty workspace, `read`-first episodes dropped from **`99.3%` (`403/406` in `g2c`) to `26.2%` (`148/565` in `g2d`)** — training `g2d` to skip `ReadFile` and `WriteFile` from scratch on Step 0. *(Note: `g2b` static code DOES contain `1,151` `import pkg/...` examples, so package syntax is already in the weights.)* | Caused `s1-cli`, `s2-cli`, `s2-game`, `s3-cli` to overwrite `<pkg>/<pkg>.ail` without reading its `import pkg/chess/...` header, then revert to `benchmark/solution.ail`. |
| **RC-2** | **Harness `motoko_agent_header()` hardcoded `benchmark/solution.ail` & urged `WriteFile`** | Every tool example in PR #13's `motoko_agent_header()` named `"path": "benchmark/solution.ail"` and instructed `"Prefer WriteFile over repeated failed EditFile calls"`, reinforcing RC-1 on the wire. | Directly steered failed Step-1 repairs toward `benchmark/solution.ail` (sandbox-denied). |
| **RC-3** | **`5–7` workers launched onto `4` Ollama slots (`:11436`) → `stream: idle timeout` + `89 GB` dual-Ollama contention + `300s` Tier-0 cap** | In `c9m2` Stages 3 & 4, **`5` workers (`s3-fen`, `s3-game`, `s3-san`, `s3-movegen`, `s4-cli`) *did* call `ReadFile("<pkg>/<pkg>.ail")` on Step 0 (`36–67` tok)**, and **`2` workers (`s4-divide`, `s4-material`) wrote compiling package modules (`ailang check --package .` passed!)**. However, Stages 3 & 4 fanned out `5` and `7` concurrent workers against `4` Ollama slots (while `:11434` also pinned `31.6 GB` `qwen3.8:27b`), starving queued streams for `>60s` until `ollama stream: idle timeout` aborted and retried them to the `300s` (`PI_SECS`) ceiling. | Killed `5/5` Step-0 `ReadFile` successes in Stages 3–4 and turned failed `12B` probes into `300s` penalties instead of `75s` fast escalations. |

---

## Goals & Non-Goals

### Primary Goals
1. **Rung 1 (`0` GPUh — Harness & Concurrency Fix):** Eliminate blind existing-file clobbering, `"benchmark/solution.ail"` prompt steering, and `>4`-worker Ollama queue idle-timeouts; cap Tier-0 `12B` attempts at **`75–90s`** per [parallel-swarms.md](../../../docs/docs/finetuning/parallel-swarms.md) so `12B` escalations never add `300s` tail latency.
2. **Rung 2 (`~2.5` GPUh — Zero-Leak Package-Worker SFT `g2e` → `AILANG 12B v1.2.0`):** Train `AILANG 12B` on `350–450` verified multi-package `ReadFile → EditFile todo bodies → ailang check --package . → ailang pkg quality / checkpoint` trajectories synthesized from **non-benchmark** Studio packages (`0` `task-chess` / `task-inventory` / `PLE` contamination), warm-started from `g2b` (1 hop, obeying `D-FT-27`).
3. **Dual Promotion Bar (`D-FT-27`):**
   - **Single-file Held-Out Core (`2 × 12` Motoko `ollama_12b`):** **`≥ 18/24` (`75.0%`)** and **`< 0.5%`** dropped tool calls (no regression from `v1.1.0`).
   - **Held-out Multi-Package Swarm (`task-chess` Arm F, `12B → Haiku → Opus`):** **`≥ 50%` (`≥ 11/21`) Tier-0 packages checkpointed green at `$0` by `AILANG 12B`** (including `≥ 75%` of `<100`-LOC leaf/adapter packages such as `material`, `divide`, `lan`, `board`, `cli`) with total 5-stage wall-clock **`≤ 1,500s`** (matching or beating `c9h` Haiku-only `1,436s`).

### Non-Goals / Hard Constraints
- **NEVER train on `c9h` (`task-chess`) or `task-inventory` or `PLE-Bench` transcripts/packages.** `task-chess` and `task-inventory` are held-out multi-package swarm benchmarks; training on Haiku's 21 `c9h` solutions would invalidate the benchmark (`D-FT-H`).
- **No AILANG compiler changes required:** `ailang check --package .`, `ailang pkg quality`, and `ailang pkg checkpoint` already behave accurately.
- **Respect `D-FT-27` `≤ 2` warm-start ceiling:** Warm-start `g2e` from **`g2b`** (`~/models/finetune/pilot5/g2b/adapters/adapters.safetensors`), NOT stacked on top of `g2d`.

---

## Solution Design

### Component 1 — Motoko `motoko-ext-ailang-tools` Package-Worker Hardening (`0` GPUh)

In `packages/motoko-ext-ailang-tools/register.ail` and `.motoko/config/ollama_12b/ailang_tools.json`:
1. **Task-Neutral `motoko_agent_header()`:**
   - Replace every `"benchmark/solution.ail"` example with neutral `<target.ail>` (`"Use the exact relative path named in the task, e.g. pkg/mod.ail or benchmark/solution.ail"`).
   - Replace unconditional `"Prefer WriteFile..."` with the two-case rule:
     - *New file (does not exist yet):* write with `WriteFile`.
     - *Existing file (e.g. package with `unreachable("todo: ...")` stubs):* **always `ReadFile` first** to preserve its `module` declaration, `import pkg/...` lines, exported signatures, and `requires`/`ensures` contracts, then fill bodies with `EditFile` (or `WriteFile` preserving the exact read header/signatures).
2. **Deterministic Read-Before-Overwrite Guard (`"require_read_before_overwrite": true`, default `false` for backward compat, `true` in `ollama_12b`):**
   - When `WriteFile` targets a path that **already exists on disk** (`fileExists(resolved)`), check whether this session has previously read that path (tracked via a lightweight `.motoko_read_ledger` marker in `TMPDIR` keyed by `MOTOKO_SESSION_ID` + canonical relative path, or pure state).
   - If unread, **refuse the blind overwrite** (`exit_code = 1`, file untouched on disk) and return the existing file's current contents directly in the tool result:
     `"WriteFile refused: <path> already exists and has not been read yet. Preserve its module header, imports, exported signatures, and contracts below, and replace only the todo bodies (using EditFile or WriteFile):\n\n<existing content>"`
   - *Why this works immediately:* Even if an older `v1.1.0` checkpoint fires a Step-0 `WriteFile("cli/cli.ail")`, the clobber is blocked and Step 0 turns into an automatic `ReadFile("cli/cli.ail")`!

### Component 2 — `tools/pkgpar_swarm/pilot.sh` Concurrency & Fast-Escalation Tuning (`0` GPUh)

1. **Match Worker Fan-Out to Ollama Decode Slots (`PILOT_LOCAL_CONCURRENCY=${PILOT_LOCAL_CONCURRENCY:-4}`):**
   - In `pilot.sh`'s parallel wave spawner, cap concurrent `pi:*` / `motoko:*` background worker jobs to `PILOT_LOCAL_CONCURRENCY` (`4`, matching `OLLAMA_NUM_PARALLEL=4` on `:11436`). When Stage 4 has `7` packages, `4` run immediately at full batch bandwidth (`0s` queue stall) and the remaining `3` start as the first `15–40s` workers finish — completely eliminating the `>60s` queue starvation that triggered `ollama stream: idle timeout` in `c9m2` Stages 3 & 4!
2. **Dual-Ollama VRAM Hygiene & Stream Idle Headroom:**
   - Before starting a `PILOT_OLLAMA_URL` (`:11436`) run under `rig.lock`, unload resident non-embedding LLMs on `:11434` via leased `POST /api/generate {"keep_alive": 0}` so `:11434` doesn't hold `31.6 GB` `qwen3.8:27b` alongside `:11436`'s `12B` pool.
   - Export `AILANG_STREAM_IDLE_TIMEOUT=180s` (or equivalent transport timeout) to `motoko` children so heavy 4-slot concurrent prefill bursts never false-trigger stream-idle retries.
3. **Enforce the `75–90s` Tier-0 Fast-Escalation Cap (`PILOT_TIER_SECS="90 300 600"`):**
   - Per [parallel-swarms.md](../../../docs/docs/finetuning/parallel-swarms.md#why-the-60s--8-turn-fast-escalation-cutoff-doubles-effective-swarm-throughput), `>90%` of passing `AILANG 12B` runs finish in `20–75s`; capping Tier-0 at `90s` (instead of `300s`) cuts the time penalty of escalating `>1,700`-ELO packages (`movegen`) by **`3.3×`**.

### Component 3 — Contamination Quarantine (`tools/finetune/heldout.json`)

Extend `tools/finetune/heldout.json` + `extract_lang.py` + `split_long_modules.py` with:
- `"pkg_swarm_heldout": ["task-chess", "task-inventory", "examples/chess"]` (plus path/hash exclusions on `tools/pkgpar_swarm/task-*` and `~/.ailang/state/pkgpar*`)
- `"ple_heldout"` path exclusion for any PLE-Bench task-solution directory (while keeping generic `ple-harness` infrastructure eligible for future Stage-1 corpus runs).

### Component 4 — Zero-Leak Package-Worker Trajectory Generator (`tools/finetune/synth_pkg_episodes.py`) & Round 9 Mix (`build_g2e_pkg_mix.py`)

Build `350–450` compiler- and checkpoint-verified multi-turn episodes in Motoko `ollama_12b` AND `pi` lean formats from real Studio packages (`ailang-packages`, `ailang-world`, `ailang-parse`, `docparse`, `stapledons-godot`, `mk-20261027`):

1. **Automatic `todo`-Stub Extraction from Real Multi-Module Packages:**
   - Select `.ail` modules (`20–260` LOC) inside real packages with `ailang.toml` (prioritizing the `262` modules containing `requires`/`ensures` contracts and `import pkg/...` dependencies).
   - Parse top-level `export func` / `export pure func` declarations; replace `1–3` function bodies with `unreachable("todo: <concise spec>")` while leaving `module ...`, `import pkg/...`, `type` definitions, `requires`/`ensures` contracts, and helper functions intact.
   - Verify the stubbed package passes `ailang check --package .` and create an initial `ailang pkg checkpoint` in a temp checkpoint store.
2. **Four Trained Package-Worker Habits (`synth_pkg_episodes.py`):**
   - **Habit P1 — Clean Read → In-Place `EditFile` → Package Check → Checkpoint (`~200` episodes):**
     `ReadFile("<pkg>/<mod>.ail")` → `<|channel>thought` noting exact `module`, `import pkg/...`, contracts, and `todo` targets → `EditFile` replacing `unreachable("todo: ...")` (receiving inline `ailang check: OK`) → `BashExec {"args": ["pkg", "checkpoint", "--agent", "<id>", "<pkg>"], "cmd": "ailang"}` → concise completion summary.
   - **Habit P2 — Read Upstream Dependency Signatures First (`~75` episodes):**
     `ReadFile("<pkg>/<mod>.ail")` → `ReadFile("<dep>/<dep>.ail")` (or `BashExec ailang pkg docs <dep> --signatures`) → `EditFile` → `ailang pkg checkpoint`.
   - **Habit P3 — Compiler / Z3 `PUB006` Counterexample Repair Inside a Package (`~75` episodes):**
     First `EditFile` triggers a real `ailang check --package .` or `ailang verify` / `ailang pkg quality` Z3 counterexample → second `EditFile` fixes the body in place without altering exported signatures → `ailang pkg checkpoint`.
   - **Habit P4 — `SolverJudge` "Forgot to Checkpoint / Left `todo`" Recovery (`~50` episodes):**
     Teaches immediate compliance with `pilot.sh`'s `verify.sh` bounce message (`"Not done: the package compiles but is not checkpointed..."`).
3. **Balanced `mix-pilot9-g2e` (`~1,000` train / `~120` valid, warm-start from `g2b`, `1` epoch @ `lr=5.0e-6`):**
   - `40%` (`~400`) new multi-package episodes (`Motoko` `ollama_12b` + `pi` lean, paths varied across real `<pkg>/<mod>.ail` directories — zero `benchmark/solution.ail`!)
   - `35%` (`~350`) single-file `Motoko ollama_12b` + `pi` episodes from `mix-pilot7-g2d` (preserving the `75.0%` Held-Out Core score!)
   - `25%` (`~250`) `v1.0.0`-verified Z3 contract & stdlib/corpus replay items from `g2b`.

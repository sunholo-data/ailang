---
name: ailang-pkg-swarm
description: "Coordinate multi-agent AILANG package swarms across parallel modules in a shared checkout using AILANG 12B local workers, ELO complexity routing, Z3 interface contracts, and ailang pkg checkpoints. Use when user asks to run a package swarm, compose multi-package AILANG systems in parallel (like examples/chess), route subtasks across AILANG 12B / 27B / frontier tiers by ELO, configure 16k-context parallel Ollama or MLX serving on 24GB laptops or the 128GB Studio rig, or orchestrate ailang pkg claim, checkpoint, quality, and commit."
---

# AILANG Package Swarm Coordinator

Coordinate a frontier/architect **Lead** plus parallel **Package Workers** (defaulting to `$0` local **AILANG 12B** `v1.0.0` at Tier 0) inside a single shared checkout, gated exclusively by executable package verification (`ailang pkg quality`, `ailang pkg checkpoint`, and Class-A/B/C interface checks).

## Why Package Swarms Work in AILANG

1. **Bounded context per worker**: Each worker carries only its own package plus neighbour signatures (`ailang pkg docs <vendor/name> --signatures`), keeping total context inside `3k–8k` tokens where **AILANG 12B** (`2k` `ft-compact-v1` prompt) runs at `3.26×–4.68×` speed and `3.03×` parallel decode throughput.
2. **Snapshot isolation in one checkout**: Dependents declare `resolve = "checkpoint"` in `ailang.toml`, so they build against the last green snapshot of upstream packages rather than live in-progress edits (`723/723` red checkpoints refused in `V38`).
3. **Executable escalation gates (never model self-confidence)**: Escalation fires strictly on failed `ailang pkg checkpoint`, Z3 contract counterexamples (`ailang pkg quality --json`), Class-C unapproved breaking signature changes, or integration test failures.

---

## 1. Local Serving Configuration (`16k` Context Is Mandatory)

Never run parallel `AILANG 12B` workers under uncapped `131k` context (`57–78 GB` VRAM, `1.26×` collapsed batching). Cap `OLLAMA_CONTEXT_LENGTH=16384` so Gemma 4 12B's `5:1` hybrid sliding-window attention keeps 4-stream loaded VRAM at **`29 GB`**:

| Hardware | Mode | Serving Environment | Concurrent Workers & Throughput |
|---|---|---|---|
| **`16–24 GB` Apple Silicon Laptop** *(e.g. Base M2)* | Laptop Solo (`7.3 GiB` 4-Bit + LoRA) | `mlx_lm.server --model mlx-community/gemma-4-12b-it-4bit --adapter-path ./lora --chat-template-args '{"enable_thinking": true}'` (`7.4–8.9 GB` peak Metal RAM; `11.4 GiB` fused / `12 GB` `mxfp8` swaps on 24 GB desktop) | `1` local agent (`~30–38 tok/s` prefill, `~5.2–6.8 tok/s` decode on base M2 `100 GB/s`; pair with `pi --append-system-prompt ft-compact-v1.md --no-skills --no-extensions`) |
| **`32 GB+` Apple Silicon Laptop / Desktop** | `32 GB+` Solo / Pair | `OLLAMA_NUM_PARALLEL=1..2 OLLAMA_CONTEXT_LENGTH=16384` (`marked/ailang-gemma-4-12b`) or `Sunholo/ailang-gemma-4-12b-mlx-4bit` (`11.4 GiB` fused 8-bit/4-bit) | `1–2` package agents (`~24–54 tok/s` net `/api/chat` output on Pro/Max Silicon) |
| **`128 GB` Mac Studio (`M4 Max`)** | **Mode A — Pure `12B` Compose** | `OLLAMA_NUM_PARALLEL=8 OLLAMA_CONTEXT_LENGTH=16384 OLLAMA_FLASH_ATTENTION=1 OLLAMA_KV_CACHE_TYPE=q8_0` (`~45–50 GB` GPU) | **`12–16` live package agents** interleaved across `8` GPU slots (`~178 tok/s` pure decode ceiling; `~85–95 tok/s` net `/api/chat`) |
| **`128 GB` Mac Studio (`M4 Max`)** | **Mode B — Co-Resident `12B + 27B`** *(Recommended)* | `4` slots `marked/ailang-gemma-4-12b:v1.0.0` (`16k` ctx = `29 GB`) + `1–2` slots `Qwen3.8 27B` (`32k` ctx = `~42 GB`) → **`~71 GB` total GPU** | **`6–8` live `12B` package agents** (`76.2 tok/s` net `/api/chat`, `162.6 tok/s` pure decode) + **`0.0s`-reload `27B` Local Architect** |

> **Why `N` GPU slots drive `1.5×–2× N` package agents:** Each worker spends `~35–45%` of its turn on CPU verification (`ailang check --strict-bytecode`, `ailang test`, Z3 `ailang pkg quality`, `ailang pkg checkpoint`), naturally interleaving CPU and GPU work.

---

## 2. ELO Complexity Routing & Decomposition Rules

Classify every package brief by estimated **AILANG-ELO difficulty** before dispatching workers:

| Tier | Worker Configuration | Target Complexity Band | Typical AILANG Package Shape | Gate & Fast-Escalation Rule |
|---|---|---|---|---|
| **Tier 0A** | **`1 × AILANG 12B`** (`2k` `ft-compact-v1` prompt, `16k` ctx, `$0`) | **`≤ 1,450` ELO** (`87–100%` pass) | Pure helpers, record/ADT transforms, `Option`/`Result` adapters, CLI glue, version-cascade upgrades, unit test tables | Must pass `ailang pkg quality` + `ailang pkg checkpoint`. If unverified at **`6` turns (`~45s`)**, spawn a 2nd `12B` trial |
| **Tier 0B** | **`2 × AILANG 12B` (`Best-of-2`)** (`temp=1.0`, parallel, `$0`) | **`1,450 – 1,675` ELO** (`71–100%` pass on `<100` LOC) | BST/data-structure invariants, recursive divide-and-conquer (`merge_sort`), SSA/AST passes, `IO`/`FS` capability pipelines | Take first trial with green `ailang pkg checkpoint`. **Hard cutoff at `8` turns / `60–75s`** → escalate immediately to Tier 1 |
| **Tier 1** | **Local `27B` Architect** (`Qwen3.8 27B` / future `AILANG 31B`) or **Subscription Small** (`Haiku 5.5` / `GLM-5.3 Flash`) | **`1,675 – 2,200` ELO** | Precedence-climbing grammars, backtracking solvers, multi-rule stateful parsers (`>100` LOC), cross-rule game variants (`Chess960` `movegen`) | Starts clean from the package's last green checkpoint + exact compiler/Z3 failure receipt |
| **Tier 2 / Lead** | **Frontier Lead** (`Opus 5.5` / `Gemini 4` / `GPT-6`) | **`> 2,200` ELO** | Multi-package DAG architecture, `export type`/`export func` stubs, Z3 `requires`/`ensures` contracts, cross-package integration | Never writes worker bodies unless Tier 1 escalates; authors stubs + contracts + acceptance oracle |

### Two Mandatory Lead Decomposition Rules for `12B` Success

1. **Author `todo` interface stubs + Z3 `requires`/`ensures` contracts up front**:
   In multi-package experiments (`examples/chess` Runs 7–8), having the Lead write exact exported signatures, `requires`/`ensures` contracts, and placeholder `todo` bodies across affected packages eliminated **100% of Class-C breaking-change disputes** (`30` contracts written, `0` class-C refusals across 7 concurrent packages) and cut total frontier cost by **`42%–58%`**.
2. **Split `>100`-LOC stateful string/JSON parsers into `<70`-LOC pure helpers with inline `tests [...]`**:
   `AILANG 12B` solves `<100`-LOC algebraic/recursive modules up to `1,661` ELO at `100%`, but loses brace/index tracking on monolithic `100+`-LOC 4-rule string slicers (`config_file_parser`, `contract_roman_numeral`). Split tokenizing, line parsing, validation, and formatting into separate `<70`-LOC pure functions with inline `tests [(input, expected)]` blocks before dispatching Tier 0.

### Why the `60–75s` / `8`-Turn Cutoff Is Non-Negotiable

Over **90%** of passing `AILANG 12B` agent runs finish in **`21s–71s` (`4–10` turns; `34.0s–36.7s` median on `v1.0.0`)**. Almost every unverified run still spinning at `90s` runs to timeout (or burns 14 minutes on a single package). Hard-capping Tier-0 attempts at **`60–75s` / `8` turns** captures `>90%` of `$0` local wins while cutting wasted GPU tail time by `6×`.

---

## 3. Step-by-Step Swarm Execution Protocol

### Phase A — Lead Setup (Read-Only / Interface Stubbing)

1. **Check whether the task warrants a swarm**:
   - Use a swarm when **4+ packages** can execute in parallel layers or when each package body is **3×–10× longer than its brief** (saving frontier output + avoiding monolithic context growth).
   - Stay **solo** on tiny `<100`-LOC changes where writing briefs costs as many frontier tokens as writing the code directly.
2. **Pin path dependencies to checkpoints** in downstream `ailang.toml` files:
   ```toml
   [dependencies]
   "vendor/board" = { path = "../board", resolve = "checkpoint" }
   ```
3. **Write exported types, Z3 contracts, and `todo` bodies**, then publish an initial baseline checkpoint per package in topological order:
   ```bash
   ailang pkg checkpoint <pkg-dir> --agent lead
   ```
4. **Verify every cross-cutting package is included**: Before fan-out, run `ailang pkg tree` / `ailang pkg affected-by <pkg>` so cross-cutting invariants (e.g., `fen` king-count rules in Antichess) are not omitted from the parallel brief set.

### Phase B — Parallel Package Worker Loop (`1` OS-Confined Worker per Package)

Launch workers concurrently across independent DAG layers (`AILANG_AGENT_ID=worker-<pkg>`, `AILANG_CHECKPOINT_ROOT` explicitly exported into the worker's allowlisted environment):

```bash
# 1. Lease the package in the shared checkout
ailang pkg claim <pkg-dir> --agent "$AILANG_AGENT_ID" --ttl 30m

# 2. Read upstream neighbour interfaces (signatures only — never load full repo source!)
ailang pkg docs <vendor/upstream> --signatures

# 3. Implement functions (<70-100 LOC pure units) and verify fast on CPU
ailang check --strict-bytecode <pkg-dir>
ailang test <pkg-dir>

# 4. Run local registry-grade quality + Z3 contract verification (<1s)
ailang pkg quality --json <pkg-dir>

# 5. Publish atomic green snapshot (refuses red code; moves checkpoint HEAD only if green)
ailang pkg checkpoint <pkg-dir> --agent "$AILANG_AGENT_ID"

# 6. Stage & commit ONLY files owned by this package, then release lease
git add <pkg-dir>
ailang pkg commit -m "feat(<pkg>): implement brief" --agent "$AILANG_AGENT_ID" <pkg-dir>
ailang pkg release <pkg-dir> --agent "$AILANG_AGENT_ID"
```

> **Confinement note:** `ailang pkg claim` leases are cooperative. When running autonomous CLI harnesses (`pi`, `codex`, `claude`, `agy`) side-by-side in one checkout, wrap each worker in an outer OS write-sandbox (`sandbox-exec` / `sandbox-runtime` or AILANG World package scope) allowing writes **only** to `<pkg-dir>/`, `<checkpoint-store>/<cid>/<ns>/<pkg>/`, and `leases/<ns>/<pkg>.json`.

### Phase C — Automatic Cascade, Escalation & Integration

1. **Escalation rollback**: If a Tier-0 `AILANG 12B` worker hits `60–75s` / `8` turns without a green `ailang pkg checkpoint`, or `ailang pkg quality --json` reports a Z3 counterexample (`PUB006`), **restore `<pkg-dir>` cleanly from its last green checkpoint directory** (deleting untracked scratch files) and pass **only** the brief + exact compiler/Z3 diagnostic to Tier 1 (`27B` / `Haiku`). Never pass a failed worker's broken edits forward.
2. **Check interface change class** before refreshing dependents:
   ```bash
   ailang lock --refresh-checkpoints --dry-run
   ```
   - **Class A / Class B** (implementation-only or additive exports/contracts): safe to cascade automatically.
   - **Class C** (breaking signature/type/effect change not approved by Lead): refuse and escalate/re-brief.
3. **Refresh unbriefed dependents automatically** (prevents diamond deadlocks without spending agent tokens) and run end-to-end integration tests + `ailang verify` on the root entrypoint.

---

## Reference Docs

- Throughput, memory physics & ELO bands: `docs/docs/finetuning/parallel-swarms.md`
- Leaderboard & model placement: `docs/docs/benchmarks/os-model-leaderboard.md`
- Multi-package chess escalation experiments: `design_docs/planned/v0_63_0/m-pkg-swarm-escalation-experiment.md`
- Package creation & `ailang.toml` conventions: `.claude/skills/ailang-packages/SKILL.md`

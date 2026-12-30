# M-SYMBIOSIS-WORLD-SWARM-12B: `AILANG 12B` Package Swarm & Paired Worker Replay on AILANG World `host/swarm`

**Status**: Planned (Zero-GPU `D-6` AILANG planner, Z3 invariants, and preflight landed `2026-12-30`; live daemon + Ollama run `[GPU-NEEDED]`)
**Target**: `v1.1.0+` (Symbiosis Mission — Queue Item 8, Clauses 1 & 4)
**Priority**: P1 (Medium)
**Traces to**: [symbiosis-mission.md](../../symbiosis-mission.md) (Clauses 1 & 4, Queue Item 8), [m-pkg-swarm-escalation-experiment.md](../v0_63_0/m-pkg-swarm-escalation-experiment.md) (Arm `WA` baseline & measurement caveat), [m-symbiosis-world-episode-data-source.md](m-symbiosis-world-episode-data-source.md)

---

## 1. Problem Statement & Cross-Layer Reality Check (`2026-12-30`)

Symbiosis Queue Item 8 asks to run the `pkgpar_swarm` `AILANG 12B` pilot as a declarative `world/swarm/v1` specification on AILANG World's `host/swarm` (`PR #949`):
- Frontier `agy` or `claude` (`D-4`) for hard packages (`> 1,350` ELO),
- Local `AILANG 12B v1.1.0` (`marked/ailang-gemma-4-12b:v1.1.0`, `$0`) through `opencode acp` on Ollama for packages `<= 1,350` ELO,
- Recording language, teaching-prompt, and harness versions with each result (**Clause 1**), and
- Replaying the **identical plan** (same task split, disjoint `package:<dir>` write scopes, wave order, and canonical briefs) with a second worker model (e.g. `claude-haiku-5-5`) for a paired comparison without re-planning (`World → experiments` join).

Auditing the live repository and World daemon (`sched-20261230t012308z-1f43a66e`, daemon interpreter `AILANG v1.8.0` `0779af9`, worktree `std/VERSION` `v1.10.0`) uncovered **four concrete cross-layer join constraints** that would silently invalidate an unguarded GPU run:

### Join Finding 1 — `opencode` `~100k` framework prompt vs `AILANG 12B` `16k` envelope (Harness ↔ Model)

- `symbiosis-mission.md:74, 585` (drafted `2026-12-16`) picked `opencode acp` because neither `motoko` nor `pi` exposes an ACP server yet.
- Measured data in `pkg/modelreg/models.yml:5129-5159` (`M-EVAL-AILANG-12B-ROTATION`, landed `2026-12-17`), `.agents/skills/local-ollama-eval/SKILL.md:52, 188`, and `docs/docs/finetuning/parallel-swarms.md:21-46` establishes:
  1. Standard `opencode` injects **`~100,000` tokens of framework prompt** (`~109k` observed input tokens per trial, of which the teaching prompt is `~3k`).
  2. `AILANG 12B v1.1.0` was fine-tuned strictly at **`16,384` context** under `prompts/ft-compact-v1.md` (`6,406` bytes / `6,381` chars, `~1.8k` tokens, `sha256:8452d11df9ee263effa20dce37d75cb6c77caf9faac1ea1958004c20c21dc87b`) and must be served with `OLLAMA_CONTEXT_LENGTH=16384` (`29 GB` 4-stream VRAM, `76.2 tok/s`, `3.23×` batching speedup).
  3. Under `OLLAMA_CONTEXT_LENGTH=16384`, a `~100k` `opencode` prefix **overflows the `16k` window by `~6.1×`** (`pkg/modelreg/models.yml:5159`: *"opencode is intentionally omitted (its ~100k framework prompt overflows 16k)"*). Uncapping Ollama to `131,072` balloons single-stream VRAM from `13 GB → 57–78 GB`, collapses 4-stream throughput gain from `3.23× → 1.26×`, incurs a `42–90 s` cold prefill (`4–15 min` under contention), and takes `12B v1.1.0` out of its trained `16k` `ft-compact-v1` distribution (`75.0%` in Motoko `ollama_12b` vs `13.9%–58.3%` out-of-profile).
- **Mitigation & Guardrail**:
  - Added an explicit **Step-0 Turn-1 token-envelope preflight** (`check12BContextEnvelope` in `tools/pkgpar_swarm/world_swarm_rules.ail`): before spending GPU time on a 7-package swarm, run a 1-turn `opencode acp` probe with native tools stripped (`MCP`-only) and verify actual Ollama prompt token count `<= 12,288` (`16,384 - 4,096` generation/repair reserve). If `opencode acp` still injects `> 12,288` tokens, record `blocked_acp_context_overflow` cleanly rather than misattributing `100k → 16k` prompt truncation to "`12B` cannot do package swarms" (Symbiosis Guardrail: *"Never conclude 'the model can't'"*).
  - Routed **Row 28** to [motoko-mission.md](../../motoko-mission.md) per the Boundaries table: add ACP worker mode (or MCP-only `host/swarm` adapter) to `motoko` preserving `--profile ollama_12b` (`<= 8,192` Turn-1 input tokens inside `16,384`).

### Join Finding 2 — World MCP `ailang-cli {op: "prompt"}` overflows `16k` (World ↔ Model)

- `tools/pkgpar_swarm/world_pilot.py:217-220` (Arm `WA`, solo Claude Opus) instructs the World agent: *"before writing any code, call `ailang-cli` with `op \"prompt\"` and read its output"*.
- Live broker probes in World episode `sched-20261230t012308z-1f43a66e` (`AILANG v1.8.0`) verified:
  - `ailang-cli {op: "prompt", flags: {compact: "true"}}` → `refused: op prompt does not admit flag --compact (admitted: none)`.
  - `ailang-cli {op: "prompt", flags: {version: "ft-compact-v1"}}` → `refused: op prompt does not admit flag --version (admitted: none)`.
  - Calling `ailang-cli {op: "prompt"}` with no flags returns the active full prompt `prompts/v0.16.21.md` (**`124,736` bytes / `~31,184` tokens**) — **1.9× `AILANG 12B`'s entire `16,384`-token context window** in Turn 1.
- **Mitigation**: `world_swarm_plan.ail` pre-injects `prompts/ft-compact-v1.md` (`6,406` bytes / `~1,600–1,800` tokens) + upstream compact+contract dependency interfaces + package brief directly into every `tier0_12b` worker prompt (`turn1_estimated_tokens ≈ 3,900`, leaving `> 12,000` tokens of `16k` headroom) and sets `forbid_full_prompt_op: true` with an explicit negative instruction in the worker prompt. *(World-side request for `mission-world`: admit `compact` / `version` flags on `ailang-cli` `op: "prompt"`.)*

### Join Finding 3 — World MCP `ailang-cli` omits `lock` and `pkg` (World ↔ Swarm)

- Live probes confirmed `ailang-cli {op: "lock"}` and `ailang-cli {op: "pkg"}` remain refused (`not an ailang-cli op`).
- Therefore `host/swarm` runs use the same host-side dependency pre-locking as `tools/pkgpar_swarm/world_pilot.py:240-251` (`new_packages()` creates directories from `requests/r<k>.new`, wires `cli/ailang.toml` path dependencies, and runs `ailang lock` on the host before minting), while worker isolation inside the shared worktree comes from World's brokered disjoint `package:<dir>` write scopes (`D-WORLD-145 = A`) plus `ailang-check` + `ailang-verify` + `ailang-cli` (`op: "test"`).
- Per `m-pkg-swarm-escalation-experiment.md:932-933` (*Measurement caveat*), World swarm arms (`WF`) are compared only against World arms (`WA` solo Opus: Stage 4 = `304 s`, `$1.12`, `35` World calls; all 5 stages = `1,420 s`, `$5.44`, `185` calls) and paired World replays (`WF-12b` vs `WF-haiku`).

### Join Finding 4 — World daemon interpreter pin drift (`v1.8.0` vs `std/VERSION` `v1.10.0`)

- The live World daemon (`sched-20261230t012308z-1f43a66e`) runs `AILANG v1.8.0` (`0779af9`), while `dev` `std/VERSION` is `v1.10.0` (e.g. `std/bytes.ail:34` references `_bytes_to_string_checked`, added post-`v1.8.0`).
- `tools/pkgpar_swarm/{world_swarm_rules,world_swarm_plan}.ail` avoid post-`v1.8.0` stdlib modules so they type-check, Z3-verify, and execute cleanly on **both** World's `v1.8.0` binary and `dev` (`go test`).

---

## 2. `D-6` AILANG Tooling Architecture (`tools/pkgpar_swarm/`)

All new planning, routing, provenance, and paired-replay logic is written in pure/narrow-cap AILANG (`! {}` and `! {IO, FS}` — zero `Env` capability required, so it executes directly inside confined World `ailang-run` policy `["FS", "IO"]`):

1. **`tools/pkgpar_swarm/world_swarm_rules.ail`** (`! {}`, **`7/7` Z3-verified obligations, `0` caveats, `0` uncontracted**):
   - `estimateTokensFromBytes(byteCount)` — conservative ceiling for preflight context-budgeting.
   - `routePackageTier(estimatedElo, thresholdElo)` — routes `<= thresholdElo` (default `1,350`) to `"tier0_12b"` and `> thresholdElo` to `"frontier"`.
   - `isD4AllowedFrontierHarness(harness)` — enforces Mark's `D-4` ruling (`"claude"` or `"agy"` only).
   - `check12BContextEnvelope(frameworkPromptTokens, briefTokens, contextLimitTokens, minGenReserveTokens)` — proves disjoint classification into `"ok_16k_envelope"`, `"overflow_context_window"`, `"insufficient_generation_headroom"`, or `"out_of_trained_16k_envelope"`.
   - `isValidClause1Pin(...)` — proves Clause 1 three-version provenance completeness (`language_version`, `prompt_version`, 64-hex `prompt_sha256`, `harness_version`, `model_tag`).
   - `isValidPairedReplay(...)` — proves Arm A and Arm B share `plan_digest`, positive matching disjoint `package:<dir>` scope counts, identical frontier model, complete Clause 1 pins, and strictly different tier-0 worker models.
   - `pairedWorkerDeltaBps(passA, passB, totalTier0Pkgs)` — signed basis-point delta in `[-10000, +10000]`.

2. **`tools/pkgpar_swarm/world_swarm_plan.ail`** (`! {IO, FS}`, tested by `world_swarm_plan_test.ail` `8/8` + `world_swarm_test.go`):
   - Consumes `tools/pkgpar_swarm/testdata/chess_r4_world_swarm_manifest.json` (`task-chess` Stage 4: 6 independent Wave-1 analysis packages + Wave-2 `cli` integration) and `prompts/ft-compact-v1.md`.
   - At `threshold_elo = 1350`, routes **3 Wave-1 leaf packages** (`package:material` `1,150`, `package:divide` `1,250`, `package:epd` `1,320`) to `tier0_12b` and **4 harder packages** (`package:lan` `1,480`, `package:attacks` `1,520`, `package:pins` `1,600`, Wave-2 `package:cli` `1,750`) to `D-4` frontier (`claude` or `agy`).
   - Computes a model-independent canonical `plan_digest` (`sha256:2362e4f2b96ab79b962e1ec69195c0fabca272b97a7811fdb5ee8ec3f482a59c` on `chess_r4_world_swarm_manifest.json`) that remains **byte-identical** when replaying the plan with `claude-haiku-5-5` as the Arm B tier-0 worker control.

---

## 3. Measurement Status

- **Offline invariants & planner (`MEASURED` in World `sched-20261230t012308z-1f43a66e`)**:
  - `ailang-verify tools/pkgpar_swarm/world_swarm_rules.ail`: `7/7` Z3-proved, `0` caveats.
  - `ailang test tools/pkgpar_swarm/world_swarm_plan_test.ail`: `8/8` passed.
  - `go test ./tools/pkgpar_swarm/... ./internal/diag/...`: PASS (`0.466s`, `TestNoOpsTreesInPublicRepo` PASS).
  - Live `ailang-run` (`caps: ["IO", "FS"]`): `paired_replay_valid: true`, `plan_digest: sha256:2362e4f2b96ab79b962e1ec69195c0fabca272b97a7811fdb5ee8ec3f482a59c`, `max_tier0_turn1_tokens: ~3,914 <= 12,288` (assuming lean ACP framework overhead `~1,800` tokens).
- **Live rig & daemon measurements (`UNMEASURED` — `[GPU-NEEDED]`, attended)**:
  - Actual `opencode acp` Turn-1 input token count on Ollama `:11436` with native tools disabled (`<= 12,288` vs `~100k` overflow),
  - Arm A (`AILANG 12B v1.1.0` tier-0) vs Arm B (`claude-haiku-5-5` tier-0 replay) package pass rates, hidden-oracle score (`oracle.py grade 4`), wall-clock time, and frontier token cost vs Arm `WA` (`304 s`, `$1.12`).

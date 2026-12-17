# M-SYMBIOSIS-ERROR-RECOVERY-RATE: Per-Error-Code Recovery Measurement (Clause 3)

**Status**: All 3 attended-review faults fixed & unit-tested (2026-12-17, `tools/finetune/error_recovery_rate.py`, `tools/finetune/run_g2d_motoko.sh`, `tools/finetune/test_error_recovery_rate.py`, 13/13 passing on committed Motoko v2 + `pilot7d` fixtures in `tools/finetune/testdata/error_recovery/`); no recovery numbers measured yet — awaiting `[ATTENDED-RUN]` on host transcripts (D-5) and `[GPU-NEEDED]` fresh log-banked `v1.1.0` held-out run
**Target**: v1.1.0
**Mission**: [Symbiosis Mission](../../symbiosis-mission.md) — Clause 3, Queue item 1
**Dependencies**: Existing 12B and Opus eval transcripts on the host (`eval_results/finetune-pilot5/`, `~/.claude/projects/*/*.jsonl`, `~/.pi/agent/sessions/*/*.jsonl`, `~/dev/mk-*/.motoko/logfile/*.jsonl`, `~/.ailang/state/observatory.db`). **No GPU required.**

## Goal

Measure a **recovery rate for each AILANG error code** from existing AILANG 12B and Opus eval transcripts: how often the model's next verification attempt fixes the error code it was shown. Route the 5 lowest-recovery codes (meeting the minimum exposure threshold) to the AILANG-fix lane (`design_docs/planned/ailang-core-triage/`) with transcript evidence attached, then re-measure after fixes land.

Clause 3 is done when at least 3 codes have before-and-after rates, their recovery has improved, and Opus has not regressed ("no language change for one model's sake").

## Why numbers are not measured in this iteration

Checked directly in World episode `sched-20261215t110458z-7dc6a25e` (preset `ailang-docs-agy`, 2026-12-15):

1. **Transcripts are not in the git worktree.** `.gitignore` (lines 131–133) excludes raw `eval_results/` except `eval_results/baselines/` (newest committed is `v0.13.0`, predating AILANG 12B) and `eval_results/performance_tables/`. Raw 12B and Opus transcripts live on the host:
   - `eval_results/finetune-pilot5/` (agent and single-shot runs, including `g2d` / `g2c`)
   - `~/.claude/projects/*/*.jsonl` (Claude Code / Opus)
   - `~/.pi/agent/sessions/*/*.jsonl` (`pi` harness)
   - `~/dev/mk-*/.motoko/logfile/*.jsonl` (`motoko` harness, per `tools/finetune/extract_traj.py`)
   - `~/.ailang/state/observatory.db` (queried by `ailang chains`)
2. **Confinement of `ailang-docs-agy`.** `workspace-exec` runs with `read_fence: true`, `network: none`, and only 6 docs commands (`docs-sync`, `docs-test-benchmarks`, `docusaurus-build`, `grep`, `ls`, `verify-examples`). `ailang-cli` rejects `op: "chains"`. Neither `python3`, `go test`, nor `ailang chains` can run in this preset.

Flagged for Mark as `D-5` in `design_docs/symbiosis-mission.md`.

## Error-Code Taxonomy (Grounded in `internal/errors/codes.go`)

`tools/finetune/extract_traj.py` currently matches only 4 prefixes (`PAR|TC|IMP|LDR`). `internal/errors/codes.go` (`ErrorRegistry`) defines **14 prefixes**, all of which the recovery script must extract:

| Prefix | Phase | Registered range |
|---|---|---|
| `TST` | typecheck (inline tests) | `TST001`–`TST002` |
| `PAR` | parser | `PAR001`–`PAR015`, `PAR022`, `PAR999` |
| `MOD` | module | `MOD001`–`MOD021` |
| `EXT` | elaborate (removed `extern`) | `EXT004` |
| `BC` | bytecode | `BC001` |
| `CTR` | runtime (contract) | `CTR004` |
| `LDR` | loader | `LDR001`–`LDR006` |
| `IMP` | import | `IMP001`–`IMP012` |
| `DSG` | desugar | `DSG001`–`DSG003`, `DSG010` |
| `TC` | typecheck | `TC001`–`TC010` |
| `ELB` | elaborate | `ELB001`–`ELB006` |
| `LNK` | link | `LNK001`–`LNK005` |
| `EVA` | eval | `EVA001`–`EVA005` |
| `RT` | runtime | `RT001`–`RT010` |
| `UNCODED` | fallback | Failing verification output matching `\bError\b|\berror:` with no registered code |

Regex for extraction:
```python
CODE_RE = re.compile(r"\b(?:TST|PAR|MOD|EXT|BC|CTR|LDR|IMP|DSG|TC|ELB|LNK|EVA|RT)\d{3}\b")
```

Tracking `UNCODED` is mandatory: as `design_docs/planned/ailang-core-triage/tuple-fst-snd-undefined-variable-hint.md` shows, high-impact diagnostics (such as bare `Error: type error ... undefined variable: fst`) may omit a code or hint. Sub-grouping `UNCODED` by normalized first error line catches those gaps.

## Metric Specification

### Anti-survivorship-bias requirement

`tools/finetune/extract_traj.py`'s `episodes(steps)` yields **only passing episodes** (correct for SFT target extraction, wrong for recovery measurement). Measuring recovery on passing episodes alone inflates every rate by dropping sessions where a model got stuck on an error code until timeout or turn cap. The recovery analyzer **must include both passing and failing episodes**.

### Event definitions

Within a single task episode (delimited by user task start or session boundary):

1. **Verification call**: a tool call running `ailang check`, `ailang run`, `ailang test`, or `ailang ai-check` (bash command matching `VERIFY`, or motoko native tools `ailang_check` / `ailang_run`).
2. **Exposure `(episode, verify_idx, code)`**: a failing verification call (`is_error == True` or `CODE_RE` / `ERRTXT` match) emits `code`. Deduplicate codes *within* a single verification tool output (e.g., three `TC001` diagnostics in one `ailang check` call = 1 exposure of `TC001`, plus a separate `raw_occurrences` counter).
3. **Next-attempt code recovery (`recovered_next`)**: look ahead to the **next** verification call in the same episode that follows at least one `.ail` `write`/`edit`:
   - `1` if that next verification call does **not** emit `code`.
   - `0` if that next verification call still emits `code`, **or** if the episode ends with no subsequent `.ail` edit + verification (unrecovered abandonment / timeout).
4. **Next-attempt full-pass recovery (`passed_next`)**: `1` iff that next verification call succeeds cleanly (exit 0 and no `ERRTXT`/`CODE_RE`).
5. **Episode-level recovery (`recovered_episode`)**: `1` iff any subsequent verification call in the same episode succeeds cleanly.

### Stratification & statistical floor

- **Separate strata**: never pool models. Report at least:
  - `ailang-12b-v1.1.0` (`g2d`, motoko + pi)
  - `ailang-12b-v1.0.0` (`g2c`, if transcripts present, for trend check)
  - `claude-opus` (frontier comparator for the "Opus must not get worse" guardrail)
- **Uncertainty**: report Wilson 95% confidence interval for `recovered_next / exposures`.
- **Routing floor**: only codes with `exposures >= 5` in the target stratum are eligible for the top-5 lowest-recovery routing list (prevents a `0/1` fluke from crowding out a `2/20` systematic trap). All codes with `exposures < 5` still appear in an appendix table.
- **Sealed held-out guardrail**: this analysis is **read-only**. Held-out eval transcripts are included in the recovery measurement (we want to see what hurts on held-out tasks), and **no transcript text is ever written to any training mix**.

## Implementation & Execution Contract

### Shipped files

- `tools/finetune/error_recovery_rate.py` — zero-dependency Python 3 Clause 3 analyzer:
  - **Model tag normalization (Fault 1 fix)**: maps `marked/ailang-gemma-4-12b:{v1.1.0,v1.0.0,latest,nvfp4,v1.1.0-nvfp4}` (with `ollama/`, `ollama-rig/`, `pi:` prefixes), `Sunholo/ailang-gemma-4-12b*`, and `motoko-g2d-{mxfp8,nvfp4}` to clean D-FT-23 strata (`ailang-12b-v1.1.0`, `ailang-12b-v1.1.0-nvfp4`, `ailang-12b-v1.0.0`), keeping `base-12b-untrained` strictly for untrained Gemma 4 12B tags.
  - **Motoko v2 verification paths & refusal exclusion (Fault 2 fix)**: counts `BashExec` (`cmd` + `args` arrays), `ailang_check` / `ailang_run` / `ailang_verify` (text and `--json`), inline `ext_tool` checks on `.ail` `WriteFile`/`EditFile` (`ailang check: OK` / `ailang check: FAILED`, `fmt: NOT formatted` parse errors, `payload.typecheck`), and `dp7_verifier_rejected` compiler diagnostics, while excluding `WriteFile`/`EditFile` refusals (`EPERM` sandbox denials, `denied_by_policy`, `WriteFile refused:` read-before-overwrite guards, `EditFile: old matched 0 occurrences`) from both edits and verifies.
  - **Call-only `pilot7d` reader & session deduplication (Fault 3a fix)**: supports multiple `--eval-dir` flags; summarizes `pilot7d` call-only `RunMetrics` rows (`eval_g2d_motoko_ollama12b`, `eval_g2d_motoko_nvfp4`, `eval_g2d_pi_core`, `eval_g2d_standard_core`) under `call_only_strata` without fabricating error-code exposures, upgrades automatically when `<suite>/sessions/session_*.jsonl` is banked, and deduplicates sessions by `session_id` / SHA-256 across `--eval-dir` and `--*-glob`.
- `tools/finetune/run_g2d_motoko.sh` — **durable Motoko session banking (Fault 3b fix, Clause 1 prerequisite)**: refuses `/tmp` `MOTOKO_REPO`/`MOTOKO_SHIM_DIR`, snapshots `$MOTOKO_REPO/.motoko/logfile/` before each `eval-suite` run, copies newly created `session_*.jsonl` logs into durable `$out_dir/sessions/`, and imports each session via `ailang chains import-motoko`.
- `tools/finetune/testdata/error_recovery/` — committed Motoko v2 (`native_tool_calls`/`native_tool_results`), `pilot7d` call-only, and Claude comparator fixtures (also serving as the reference fixture suite for the D-6 AILANG port).
- `tools/finetune/test_error_recovery_rate.py` — 13/13 unit tests passing via `workspace-exec py-test-file`.

### Exact host command (`[ATTENDED-RUN]`, no GPU)

Outputs containing private Claude Code session excerpts stay in gitignored `.ailang/state/symbiosis/` until reviewed (pass `--no-excerpts` when generating a git-safe summary without excerpts):

```bash
python3 -m unittest tools/finetune/test_error_recovery_rate.py

python3 tools/finetune/error_recovery_rate.py \
  --eval-dir eval_results/finetune-pilot5 \
  --eval-dir "$HOME/models/finetune/pilot7d" \
  --motoko-glob "$HOME/dev/mk-*/.motoko/logfile/*.jsonl" \
  --pi-glob "$HOME/.pi/agent/sessions/*/*.jsonl" \
  --claude-glob "$HOME/.claude/projects/*/*.jsonl" \
  --min-exposures 5 \
  --out-md .ailang/state/symbiosis/error_recovery_baseline_2026_12.md \
  --out-json .ailang/state/symbiosis/error_recovery_baseline.json
```

### Fresh held-out Core run with tool results banked (`[GPU-NEEDED]`)

```bash
NAME_MXFP8=marked/ailang-gemma-4-12b:v1.1.0 \
MOTOKO_REPO="$HOME/dev/mk-12b" \
P7D="$HOME/models/finetune/symbiosis_v1_1_0_heldout" \
  bash tools/finetune/run_g2d_motoko.sh eval_motoko_core
```

Then re-run `error_recovery_rate.py` adding `--eval-dir "$HOME/models/finetune/symbiosis_v1_1_0_heldout"` so the Clause 3 baseline covers both chess-swarm (`c9m`) package-mode recovery and held-out Core benchmark recovery.

### Expected output

1. **Ranked Markdown table** per model stratum (`ailang-12b-v1.1.0`, `claude-opus`), sorted ascending by `next_attempt_recovery_rate` for `exposures >= 5`:
   ```markdown
   | Rank | Code | Phase | Exposures | Next-attempt recovery | 95% Wilson CI | Full-pass next | Episode recovery | Opus next-attempt |
   ```
2. **Top-5 routing dossiers**: for each of the 5 lowest-recovery codes (`exposures >= 5`), create a triage note in `design_docs/planned/ailang-core-triage/<code-slug>.md` (following `tuple-fst-snd-undefined-variable-hint.md`) containing:
   - measured 12B vs Opus recovery rate and exposure count,
   - 2–3 anonymized transcript excerpts (error message shown + model's failed next edit),
   - concrete proposed diagnostic rewrite or trap removal in `internal/`.

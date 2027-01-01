---
title: Self-Improving Eval Loop
description: M-EVAL-LOOP closed feedback loop — AI self-repair, prompt A/B testing, failure analysis, automated fixes, and frozen cohorts
tier: internal
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# M-EVAL-LOOP: Self-Improving AI Feedback Loop

M-EVAL-LOOP turns AILANG benchmarking into a closed cycle from failure capture to verified compiler, stdlib, and prompt improvements.

```mermaid
flowchart LR
    E["1. Eval<br/>Run benchmarks"] --> A["2. Analyze<br/>Cluster failures & draft docs"]
    A --> I["3. Iterate & Fix<br/>Update language / stdlib / prompt"]
    I --> V["4. Validate<br/>make eval-diff vs baseline"]
    V --> T["5. Track<br/>Update matrices & frozen cohorts"]
    T -.-> E
```

## Core Capabilities

| Capability | Command or Make target | What It Produces |
|---|---|---|
| **AI self-repair** | `ailang eval --benchmark fizzbuzz --model claude-sonnet-4-5 --self-repair` | Single-shot retry guided by `PAR_001`, `TC_REC_001`, `TC_INT_001`, `EQ_001`, `CAP_001`, `MOD_001` hints |
| **Prompt A/B testing** | `eval-prompt-ab` (see below) | Two result directories, one per teaching prompt, with self-repair off |
| **Fix validation** | `eval-diff` (see below) | Per-benchmark delta (`Fixed`, `Broken`, `Still passing/failing`) |
| **Failure analysis** | `ailang eval-analyze -results eval_results/current -dry-run` | Categorized compile/runtime/logic clusters and design-doc proposals |
| **JSONL & matrix export** | `eval-summary` (`DIR`) / `eval-matrix` (`DIR`, `VERSION`) | Machine-readable `summary.jsonl` and `performance_tables/*.json` |
| **Auto-improve** | `make eval-auto-improve` / `make eval-auto-improve-apply` | Generates `.eval_auto_improve_task.md`, runs tests, diffs results (dry-run by default) |

## End-to-End Validation Workflow

From the repository root, run `make eval-prompt-list` to see the registered [teaching prompts](../../prompts/index.md). Use the IDs exactly as listed. For example, the ID for `prompts/v0.3.0.md` is `v0.3.0-baseline`.

The following comparison requires `ailang-ops` and model credentials. **Both runs are metered.** The wrapper runs every benchmark twice with the same model, language and seed. Only the prompt changes.

```bash
make eval-prompt-ab A=v0.3.0-baseline B=v0.3.0-hints MODEL=gpt5-mini LANGS=ailang
```

To measure a compiler or library fix instead, keep the prompt fixed. Choose fresh baseline names and use the same suite settings for both metered runs.

```bash
make eval-baseline EVAL_VERSION=before_fix
# Apply the fix, then run the tests.
make test
make eval-baseline EVAL_VERSION=after_fix

before=eval_results/baselines/before_fix
after=eval_results/baselines/after_fix
ailang eval-analyze -results "$after" -dry-run
make eval-diff BASELINE="$before" NEW="$after"
make eval-matrix DIR="$after" VERSION=current
```

<details>
<summary>All Makefile targets & jq analysis snippets</summary>

```bash
# Self-repair & suite runs
make eval                            # Single benchmark (mock)
make eval-suite                      # Full suite, all models
make eval-suite-repair               # Full suite with self-repair

# Prompt versioning
make eval-prompt-list                # Available prompt versions
make eval-prompt-hash                # Compute SHA256 hashes

# Design-doc generation & auto-improve
make eval-analyze                    # Generate design docs (deduped)
make eval-analyze-fresh              # Force new docs (no dedup)
make eval-to-design                  # eval -> analyze pipeline

# Query summary.jsonl
jq -s 'map(select(.stdout_ok == true)) | length' summary.jsonl
jq -s 'group_by(.err_code) | map({code: .[0].err_code, count: length})' summary.jsonl
jq -s 'map(select(.repair_used == true)) | {total: length, success: map(select(.repair_ok == true)) | length}' summary.jsonl
```

</details>

## Freezing a Baseline Cohort

The **cost-per-verified-success** KPI is computed over an immutable cohort frozen under one `--baseline` ID:

```bash
# 1. Freeze and run verified cohort (METERED)
ailang eval-suite --agent --langs ailang --verify \
  --models agent_suite \
  --benchmarks contract_bst_validate,contract_leap_year,contract_matrix_determinant,contract_rle_roundtrip,contract_roman_numeral,contract_sorted_merge,prompt_injection \
  --baseline v1.0 --seed 42 --no-rig-lock

# 2. Reproduce KPI from banked chains
ailang chains stats --cost-per-verified-success --baseline v1.0 --json --strict
```

| Rule | Details |
|---|---|
| `--verify` required | Prevents `zero_denominator` before spending budget |
| ID syntax | `^[A-Za-z0-9][A-Za-z0-9.-]*$` (no `_`, `%`, or `/`; stored as `<baseline>/<taskID>/<mode>[/<cond>]`) |
| Cohort manifest | Writes `<output-dir>/cohort_manifest.json` with `models[]` from [`models.yml`](https://github.com/sunholo-data/ailang/blob/dev/pkg/modelreg/models.yml), `cohort_hash`, and `chain_id`. Re-freeze under a new ID rather than mutating a published one |
| Cost-provenance caveat | Subscription `claude` CLI logs list-price equivalents while OpenRouter lanes (`opencode`, `codex`) bill real dollars; inspect `executors[]` in the manifest before quoting blended totals |

## References

- [Design Document](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/M-EVAL-LOOP_self_improving_feedback.md)
- [CHANGELOG](https://github.com/sunholo-data/ailang/blob/dev/CHANGELOG.md)
- [Benchmarking Guide](../benchmarking.md)

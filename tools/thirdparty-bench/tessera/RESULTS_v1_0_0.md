# Tessera Benchmark — AILANG Arm Pilot Report (v1.0.0)

**Date:** 2026-12-05
**Upstream benchmark:** [`scidonia/vericode-benchmark`](https://github.com/scidonia/vericode-benchmark) (Tessera, Apache-2.0), pinned at `5e65628148f19ec1dcf939a1bc91206bd3a62af4`
**AILANG version:** `v1.0.0-rc.4`
**Scoring gate:** Tessera's unmodified blind property gate (`gate.check.run_targeted`, 8 hidden tapes `C1–C3` & `T1–T5`, 3× deterministic replay, 0 violations for pass)

---

## 1. Motivation & Arm Design

In Tessera's published rounds, all three arms (`raw`, `TLA+`, `Lean`) produce a Python executable (`impl.py`), so formal verification lives beside the executable rather than *as* the executable.

To test whether a purely functional, statically typed, effect-tracked language with built-in Z3 contracts (`requires`/`ensures`) can close that gap, we added an **AILANG arm** using a frozen Python↔AILANG JSON-lines bridge (`bridge_impl.py` + `tessera/types.ail` + `tessera/bridge.ail`):

- **Zero protocol logic in Python:** The frozen bridge is re-seeded at grade time and only translates generator yields/resumes into pure functional state transitions in `tessera/protocol.ail`.
- **Same blind gate:** Every AILANG submission is graded by Tessera's exact Python `gate.check.run_targeted` (all 8 hidden tapes × 3× deterministic replay run in ~2.5s).
- **Calibration:** A hand-written pure-AILANG reference (`tessera/protocol_ref.ail`) scores **8/8 PASS** with exact step-count parity (`75, 58, 64, 36, 38, 38, 41, 28`) and 3× bit-identical replay; the unimplemented stub scores **0/8**.

We tested three arms across two models (`claude-haiku-5-5` via Claude Code, `agy-gemini-4-hydrogen` via Antigravity), **3 trials per cell (18 runs total)**:
1. **`python` (`raw`):** Standard Tessera Python arm (`impl.py`).
2. **`ailang`:** Pure AILANG (`tessera/protocol.ail`, ADTs + exhaustive pattern matching + explicit state threading).
3. **`ailang+Z3`:** Same as `ailang`, plus `TASK_AILANG_CONTRACTS.md` instructing the agent to encode key protocol invariants (`prepareTs`, `chooseCts`, fencing, visibility) as `requires`/`ensures` and verify with `ailang check --verify`.

---

## 2. Summary Results

Means are computed over **graded runs** (`n` shown explicitly); ungraded harness/timeout drops are reported separately and never silently dropped or counted as `0/8`.

| Model | Arm | Graded | Mean / 8 | Tapes Passed | 8/8 | Med Duration | Med Turns | Avg Cost (list-equiv) | Failed Tapes (graded runs) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---|
| `claude-haiku-5-5` | `python` (`raw`) | 3/3 | **5.33** | 16 / 24 | 0/3 | 609s | 17.0 | $0.30 | `T1`(3), `C1`(2), `T5`(1), `C3`(1), `T3`(1) |
| `claude-haiku-5-5` | `ailang` | 3/3 | **6.00** | 18 / 24 | 0/3 | **572s** | 27.0 | $0.77 | `T1`(3), `C1`(2), `T4`(1) |
| `claude-haiku-5-5` | `ailang+Z3` | 2/3 | **7.00** | 14 / 16 | 0/2 | 881s | 30.0 | $0.86 | `T1`(2) *(+1 20m timeout)* |
| `agy-gemini-4-hydrogen` | `python` (`raw`) | 3/3 | **7.67** | 23 / 24 | **2/3** | **484s** | 25.0 | $1.71 | `T1`(1) |
| `agy-gemini-4-hydrogen` | `ailang` | 2/3 | **7.50** | 15 / 16 | **1/2** | 654s | 45.5 | $2.51 | `C1`(1) *(+1 `agy` idle kill)* |
| `agy-gemini-4-hydrogen` | `ailang+Z3` | 2/3 | **7.00** | 14 / 16 | 0/2 | 774s | 51.5 | $2.88 | `C1`(2) *(+1 `agy` perm deny)* |

*For reference, Scidonia's published 18-run baseline (`docs/gen_final_infographic.py`, n=6 per arm): `raw` Python `5.67/8` (0/6 at 8/8, $1.21), `TLA+` `5.83/8` (0/6 at 8/8, $2.19), `Lean` `6.17/8` (2/6 at 8/8, $1.78).*

---

## 3. Per-Run Breakdown

| Model | Arm | Trial | Score | Failed Tapes | Turns | Duration | Cost (list-equiv) | Status / Note |
|---|---|---:|---|---|---:|---:|---:|---|
| `claude-haiku-5-5` | `python` | 1 | 5/8 | `C1, T1, T5` | 14 | 609s | $0.26 | graded |
| `claude-haiku-5-5` | `python` | 2 | 7/8 | `T1` | 17 | 596s | $0.33 | graded |
| `claude-haiku-5-5` | `python` | 3 | 4/8 | `C1, C3, T1, T3` | 27 | 893s | $0.31 | graded |
| `claude-haiku-5-5` | `ailang` | 1 | 6/8 | `C1, T1` | 38 | 1025s | $1.09 | graded |
| `claude-haiku-5-5` | `ailang` | 2 | 7/8 | `T1` | 27 | 478s | $0.57 | graded |
| `claude-haiku-5-5` | `ailang` | 3 | 5/8 | `C1, T1, T4` | 25 | 572s | $0.64 | graded |
| `claude-haiku-5-5` | `ailang+Z3` | 1 | 7/8 | `T1` | 33 | 949s | $0.87 | graded |
| `claude-haiku-5-5` | `ailang+Z3` | 2 | 7/8 | `T1` | 27 | 814s | $0.84 | graded |
| `claude-haiku-5-5` | `ailang+Z3` | 3 | — | — | 35 | 1200s | $0.23 | **timeout** (20m wall-clock cap) |
| `agy-gemini-4-hydrogen` | `python` | 1 | 7/8 | `T1` | 25 | 484s | $1.71 | graded |
| `agy-gemini-4-hydrogen` | `python` | 2 | **8/8** | — | 25 | 480s | $1.61 | **total correctness** |
| `agy-gemini-4-hydrogen` | `python` | 3 | **8/8** | — | 27 | 503s | $1.83 | **total correctness** |
| `agy-gemini-4-hydrogen` | `ailang` | 1 | — | — | 11 | 375s | $0.27 | **idle_killed** (`agy` silent 5m34s) |
| `agy-gemini-4-hydrogen` | `ailang` | 2 | **8/8** | — | 51 | 677s | $2.67 | **total correctness** |
| `agy-gemini-4-hydrogen` | `ailang` | 3 | 7/8 | `C1` | 40 | 631s | $2.35 | graded |
| `agy-gemini-4-hydrogen` | `ailang+Z3` | 1 | 7/8 | `C1` | 47 | 685s | $2.63 | graded |
| `agy-gemini-4-hydrogen` | `ailang+Z3` | 2 | 7/8 | `C1` | 56 | 864s | $3.14 | graded |
| `agy-gemini-4-hydrogen` | `ailang+Z3` | 3 | — | — | 9 | 323s | $1.24 | **api_error** (`agy` `write_file` soft-deny) |

---

## 4. Key Observations & Threats to Validity

1. **Pure AILANG achieves 8/8 total correctness:** `agy-gemini-4-hydrogen` passed all 8 hidden tapes (`C1–C3`, `T1–T5`, 3× identical replay, 0 violations) in pure AILANG with no Python fallback.
2. **Strongest AILANG lift is on the weaker model (`claude-haiku-5-5`):**
   - `python` `5.33/8` → `ailang` `6.00/8` (+0.67/8, faster median duration 572s vs 609s) → `ailang+Z3` `7.00/8` (+1.67/8 on graded runs, eliminating `C1`, `C3`, `T3`, `T4`, and `T5`).
3. **Near parity on the stronger model (`agy-gemini-4-hydrogen`) — with a clean failure-mode split:**
   - Python (`7.67/8`, `[7, 8, 8]`) vs AILANG (`7.50/8`, `[8, 7]`) is within noise at `n=2` vs `n=3` (one more `8/8` ties Python at `7.67/8`).
   - Across all 4 graded AILANG runs on Hydrogen, **AILANG passed `T1` (slot starvation) 4/4 times (100%)** and failed only `C1` (partial-apply recovery), whereas Python's sole failure was `T1`.
4. **Why 3 runs were ungraded:**
   - Two `agy` drops were **harness/infra faults**, not protocol failures: `t1` (`ailang`) was killed by the executor's 5m30s no-output idle watchdog at turn 11, and `t3` (`ailang+Z3`) aborted at turn 9 due to an `agy` `write_file` permission soft-deny.
   - One Haiku drop (`t3`, `ailang+Z3`) was a genuine **20m wall-clock timeout** at turn 35 while iterating on contracts and tests.
5. **Cost asymmetry:** AILANG runs used ~1.5–2.5× the list-equivalent cost of Python primarily because AILANG's agent harness currently injects the full 124 KB teaching prompt into the system prompt vs. 2 KB for Python.
6. **Sample size:** This is a 3-trial pilot (`n=2–3` graded per cell). Extending to `n=6` per arm (matching Scidonia's 6-run design) is recommended before drawing statistical conclusions.

---

## 5. Reproduction

All tooling lives in `tools/thirdparty-bench/tessera/` in [`sunholo-data/ailang`](https://github.com/sunholo-data/ailang):

```bash
T=tools/thirdparty-bench/tessera
W=$(mktemp -d)
bash $T/fetch.sh $W/repo
python3 $T/gen.py $W/repo $W/bench

ailang eval-suite --agent --benchmark-dir $W/bench --benchmarks tessera \
  --langs ailang,python --models claude-haiku-5-5,agy-gemini-4-hydrogen --trials 3 --output $W/raw_ailang

ailang eval-suite --agent --benchmark-dir $W/bench --benchmarks tessera_contracts \
  --langs ailang --models claude-haiku-5-5,agy-gemini-4-hydrogen --trials 3 --output $W/contracts
```

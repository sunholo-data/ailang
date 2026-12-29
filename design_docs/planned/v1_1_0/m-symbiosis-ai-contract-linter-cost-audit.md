# M-SYMBIOSIS-AI-CONTRACT-LINTER-COST-AUDIT: Cloud Run GPU vs. Mac Studio Executor Cost & Latency Audit

**Status**: Design audit complete (2026-12-28, Symbiosis Iteration 7; `$0`, zero GPU spend)
**Mission**: [symbiosis-mission.md](../../symbiosis-mission.md) — Queue Item 9(d) (Clauses 2 & 4)
**Related**:
- [m-registry-async-publish.md](m-registry-async-publish.md) (async `/publish` & single-pass validation)
- [ADR-003-open-core-repository-boundary.md](../../decisions/ADR-003-open-core-repository-boundary.md) (public `sunholo-data/ailang` vs. private `sunholo-data/ailang-ops` boundary)
- [m-pkg-autonomous-cascade-safe.md](../../implemented/v0_16_0/m-pkg-autonomous-cascade-safe.md) (`ailang-cascade` IAM-restricted Pub/Sub topic)

---

## Executive Summary

**Decision:** Keep **no Cloud Run GPU** provisioned by default (reaffirming Mark's 2026-12-17 ruling). Run `ai_contract_linter` (`marked/ailang-gemma-4-12b:nvfp4`, `Best-of-2`, Z3 + body-mutation non-vacuity referee) strictly as an **asynchronous post-publish Mac Studio Executor job** consuming IAM-restricted `ailang-cascade` events at **`$0.00` marginal cloud spend** and **`0 s` cold start**.

**Key quantitative findings (separating measured vs. modeled numbers):**

1. **The synchronous `/publish` invariant is non-negotiable (`cmd/registry-validator/`):** `POST /publish` stays 100% deterministic, CPU-only, and bounded (`checkWallCap = 200 s`, `verifyWallCap = 120 s`, `1 GiB` CPU container). Adding LLM synthesis to `/publish` would break determinism and risk HTTP timeouts.
2. **The charter's `~$0.002/pkg` Cloud Run GPU estimate holds only in the warm/batched regime:** With modeled GCP Cloud Run `1× NVIDIA L4` billing (`~$0.00028/s` composite GPU+CPU+RAM list rate — **UNMEASURED on GCP**), a warm `3–5 s` batched inference + Z3 run (`~6–8 s` billed) costs **`~$0.0017–$0.0023/pkg`**. However, under **sporadic traffic (`< 10 pkgs/day`, spaced `> 15 min` apart)**, every publish incurs a modeled **`18–25 s` scale-to-zero cold start** plus idle tail (`~26–55 s` billed total), raising real cost to **`~$0.007–$0.015/pkg`** while delivering **no latency advantage** (`25–45 s` wall time) over a co-resident Mac Studio Executor (`~10–50 s`, `0 s` cold start, `$0`).
3. **Always-warm Cloud Run GPU (`min-instances = 1`) has a steep fixed floor (`~$650–$840/mo`):** It loses to scale-to-zero (`min-instances = 0`) until sustained volume exceeds **`~4,000–6,000 packages/day`** (`>70%` continuous duty cycle).
4. **Multi-tenant untrusted-code isolation — not throughput — is the most likely first trigger for Cloud Run GPU:** The Mac Studio Executor easily absorbs up to **`~150–300 packages/day`** within a `10–15%` GPU duty-cycle budget alongside existing mission evals. Before hitting that throughput ceiling, onboarding untrusted external publishers (whose `.ail` tests/Z3 runs should not execute on the Studio host) would justify **scale-to-zero Cloud Run `1× L4` (`min-instances = 0`, `max-instances = 2`)** at just **`$3–$30/mo`** for `10–100 external packages/day`.

---

## 1. Grounded Baseline Measurements (What Is Measured vs. Unmeasured)

Every number used in this audit is explicitly tagged **MEASURED** (verified from committed repo code or banked PoC records) or **MODELED / UNMEASURED** (derived from published list rates or charter engineering estimates; not yet benchmarked live on GCP).

### 1.1 Measured Repo & PoC Facts

| Parameter | Value | Source & Verification |
|---|---|---|
| Synchronous `/publish` validator limits | `checkWallCap = 200 s`, `verifyWallCap = 120 s`, `checkRSSHeadroom = 128 MiB` (`1 GiB` Cloud Run CPU instance, `2 vCPU`, concurrency `80`) | **MEASURED** — `cmd/registry-validator/bounded.go:19-30`, `cmd/registry-validator/validate.go:118`, `m-registry-async-publish.md:17` |
| Synchronous `/publish` observed wall times (large package: `sunholo/ailang_parse@0.71.0`, `93` exports / `872` sigs / `108` contracts) | Parse/auth/deps `0.04 s`; `ailang check` `26 s` Studio / `50–70 s` Cloud Run; `ailang verify` `>100 s` Studio / `120 s` Cloud Run cap; `InterfaceHashV2` `32.6 s` batched Studio; GCS upload `0.48 s` | **MEASURED** — `m-registry-async-publish.md:21-33` |
| `ai_contract_linter` PoC yield (`06cbf753`, 2026-12-17) | `12` live uncontracted `export pure func` across `ailang-packages` (`auth`, `gcs-storage`, `deontic`, `testing-utils`, `gemini-live`) & `stapledons-godot/sim`: **`8/12` raw → `7/12` (`58.3%`) non-vacuous Z3-verified specs** (`6` Z3-proved `ensures`, `4` passing boundary `tests`, **`0` false positives**) | **MEASURED** — `design_docs/symbiosis-mission.md` Queue item 9 (`06cbf753`, `Best-of-2` `:nvfp4`) |
| `ai_contract_linter` PoC per-function latency on Mac Studio | **`10.6–36.0 s` / function** (`Best-of-2`, co-resident alongside `qwen3.8:27b` on `128 GB` M4 Max) | **MEASURED** — `design_docs/symbiosis-mission.md` Queue item 9 (`06cbf753`) |
| `AILANG 12B :nvfp4` resident memory | **`8.5 GB` Metal RAM** (`6.6%` of `128 GB` Mac Studio unified memory) | **MEASURED** — `design_docs/symbiosis-mission.md` Queue item 9c |
| `4`-slot concurrent `12B` stability on Studio | `PILOT_LOCAL_CONCURRENCY=4` (`4`-slot `:11436`), `0` `stream: idle timeout`s (`8+ → 0`) | **MEASURED** — Round 9 `g2e` Field Note 37 (`design_docs/symbiosis-mission.md` Queue item 5) |
| Ecosystem uncontracted pure-function density | `std/`: `211` `export pure func` across `51–58` modules (only `2` `ensures` clauses currently in `std/audio.ail:185` and `std/math.ail:198`, verified `2026-12-28` via `workspace-search`); `1,525+` uncontracted `export pure func` across `std/` + `ailang-packages` (`46` pkgs), `ailang-parse`, `daneel` (`14` pkgs), `mk-20261217` | **MEASURED** — `m-finetune-corpus-v2.md:50`, `workspace-search` on `std/` (`409aab7`) |
| `ailang-cascade` Pub/Sub trigger security | IAM-restricted to Coordinator SA publisher only (`roles/pubsub.publisher`); public MCP/clients cannot inject events | **MEASURED** — `m-pkg-autonomous-cascade-safe.md:25,100` |
| Single Z3 proof latency (small pure function) | `5.7 ms` (`1/1` Z3 obligation proved via `ailang-verify`) | **MEASURED** — Iteration 6 (`tools/symbiosis_world_data`, `symbiosis-mission-log.md:93`) |

### 1.2 Modeled / Unmeasured Parameters (Explicit Assumptions)

No GCP Cloud Run GPU instance was provisioned or benchmarked in this `$0` audit. All Cloud Run GPU figures below are **MODELED** and must be spot-checked against live `gcloud` SKU pricing and a single 5-minute cold-start smoke test **only if** a switch-over trigger (Section 4) fires.

| Parameter | Modeled Range (Midpoint) | Basis & Caveat |
|---|---|---|
| Cloud Run `1× NVIDIA L4` (`24 GB` VRAM) + `4 vCPU` + `16 GiB` RAM composite rate (`us-central1`, on-demand) | `$0.00024–$0.00033 / s` (**`$0.00028 / s`**, `~$1.01/hr`) | **UNMEASURED** — GCP Cloud Run GPU public list order-of-magnitude (`L4` GPU + `4 vCPU` + `16 GiB` RAM; exact SKU varies by region/commitment; verify in Cloud Billing before spend) |
| Scale-to-zero cold start (`min-instances = 0`, `1× L4` + GCS volume mount of `~8.5 GB` `:nvfp4` weights) | **`18–25 s`** (midpoint `22 s`) | **UNMEASURED** — Charter item 9(d) baseline; assumes container image cached on Cloud Run + GCS FUSE / fast weight load into L4 VRAM (without GCS caching or with larger containers, can reach `35–60 s`) |
| Cloud Run post-request idle billing tail (`min-instances = 0`, instance-based GPU billing) | **`5–15 s`** (midpoint `10 s`) | **UNMEASURED** — Cloud Run GPU bills for full instance lifetime including scale-down grace window |
| Warm batched vLLM on `1× L4` (`Best-of-2`, `4–8` concurrent sequences) | **`3–5 s` / small package** (`4–6` uncontracted fns), or **`~0.8–1.2 s` / fn** batched + Z3 verify (`~0.1–0.5 s` / fn) | **UNMEASURED** — Charter item 9(d) baseline for small packages; scales linearly with uncontracted function count above batch width (`~8–16` concurrent prompts on `24 GB` L4 with `8.5 GB` weights + `~12 GB` KV cache) |
| Typical package workload (`N_fn` uncontracted `export pure func`s) | Small: **`4` fns**; Typical median: **`10` fns**; Large (`ailang_parse`-class): **`50` fns** (capped per run via `--max-funcs`) | **MODELED** from `ailang-packages` (`46` pkgs / `166` files) & PoC (`12` fns across `6` pkgs) |
| Mac Studio incremental electricity cost | `~50 W` active delta over idle × `30 s` ≈ `0.00042 kWh` ≈ **`$0.00015 / pkg`** (at `$0.35/kWh`) | **MODELED** — Studio is already owned and powered on 24/7 for the mission fleet |

---

## 2. Analytical Cost & Latency Model

Let:
- `N_fn` = number of uncontracted `export pure func` targets linted per published package (with a hard per-publish cap, e.g., `N_fn <= 25`, to prevent mega-packages from monopolizing workers).
- `lambda` = published packages per day (`pkgs/day`).
- `C_gpu` = composite Cloud Run `1× L4` instance price per second (`$0.00028/s` midpoint).
- `T_cold` = scale-to-zero cold-start time (`22 s` midpoint, range `18–25 s`).
- `T_tail` = idle scale-down tail per wake (`10 s` midpoint, range `5–15 s`).
- `T_warm(N_fn)` = active inference + Z3 + mutation-check wall time on a warm `1× L4`:
  `T_warm(N_fn) ~= 1.0 s + 0.9 s * N_fn`
  (gives **`4.6 s`** for a `4`-fn small package — matching the charter's `3–5 s` warm figure — and **`10.0 s`** for a `10`-fn typical package).
- `T_studio(N_fn)` = active wall time on Mac Studio (`4×` concurrent slots, mean `20 s`/fn from the measured `10.6–36.0 s` co-resident range):
  `T_studio(N_fn) ~= ceil(N_fn / 4) * 20 s`
  (gives **`10–20 s`** for `3–4` fns — matching the charter's `10–18 s/package` — and **`~60 s`** for `10` fns).

### 2.1 Per-Package Cost Equations

1. **Mac Studio Async Executor (Option 1 — Default):**
   - Cloud spend: **`$0.00 / mo`** (`~$0.00015 * 30 * lambda` incremental electricity).
   - **Duty-cycle constraint** (sharing the rig with mission evals under `rig.lock`):
     `Duty_studio(lambda, N_fn) = (lambda * T_studio(N_fn)) / 86400`
     At `N_fn = 10` (`T_studio ~= 60 s`), keeping linter load within a **`15%` Studio GPU duty-cycle budget** (`3.6 hr/day` of burst slots, yielding gracefully whenever `rig.lock` is held by an eval/training run) supports:
     `lambda_max_studio = (0.15 * 86400) / 60 = 216 packages/day`
     (Range: **`144–360 pkgs/day`** for `T_studio in [36 s, 90 s]`; for small `4`-fn packages at `18 s`, **`720 pkgs/day`** at `15%` duty cycle.)

2. **Cloud Run `1× L4`, Scale-to-Zero `min-instances = 0` (Option 2):**
   Let `k >= 1` be the average number of packages served per cold wake (for sporadic publishes with `15 min` idle timeout, `k ~= 1`; for bursts/batched digests, `k >= 5`).
   - `T_bill_per_pkg = (T_cold + T_tail) / k + T_warm(N_fn)`
   - `Cost_cr0_per_pkg = C_gpu * T_bill_per_pkg`
   - **Isolated small package** (`N_fn = 4, k = 1`): `T_bill = 32 + 4.6 = 36.6 s` → **`$0.0102/pkg`** (range `$0.006–$0.015`).
   - **Warm-batched small package** (`N_fn = 4, k = 10`): `T_bill = 3.2 + 4.6 = 7.8 s` → **`$0.0022/pkg`** *(matches charter's `~$0.002/pkg`!)*.
   - **Isolated typical package** (`N_fn = 10, k = 1`): `T_bill = 32 + 10.0 = 42.0 s` → **`$0.0118/pkg`**.
   - **Warm-batched typical package** (`N_fn = 10, k = 10`): `T_bill = 3.2 + 10.0 = 13.2 s` → **`$0.0037/pkg`**.

3. **Cloud Run `1× L4`, Always-Warm `min-instances = 1` (Option 3):**
   - `Cost_cr1_per_mo >= 730 hr * 3600 s/hr * C_gpu ~= $736/mo` (range **`$631–$867/mo`**)
   - Plus overflow instances if burst concurrency exceeds `1× L4` capacity (`~360` typical `10`-fn pkgs/hr).

---

## 3. Break-Even & Sensitivity Comparison (`10`-Function Typical Package)

| Daily Volume (`lambda`, pkgs/day) | Typical Traffic Regime | Studio Async Executor (Cloud $/mo, Wall p50, Duty %) | Cloud Run `1× L4` `min=0` (Modeled $/mo, Wall p50) | Cloud Run `1× L4` `min=1` (Modeled $/mo, Wall p50) | Winner |
|---:|---|---|---|---|---|
| **1 / day** (`30/mo`) | Internal dev (current scale) | **`$0/mo`**, `~30–60 s`, `0.07%` | `$0.35/mo` (`k=1`), `~32 s` | `$736/mo`, `~10 s` | **Studio** (`$0`, zero infra ops) |
| **10 / day** (`300/mo`) | Early external adopters | **`$0/mo`**, `~30–60 s`, `0.7%` | `$3.50/mo` (`k=1`), `~32 s` | `$736/mo`, `~10 s` | **Studio** (or **`min=0`** if untrusted code isolation required) |
| **50 / day** (`1.5k/mo`) | Active ecosystem | **`$0/mo`**, `~30–60 s`, `3.5%` | `$13.40/mo` (`k~=1.5`), `~25 s` | `$736/mo`, `~10 s` | **Studio** (internal) / **`min=0`** (untrusted external) |
| **200 / day** (`6k/mo`) | Approaching Studio `15%` cap | **`$0/mo`**, `~60 s` (queueing under `rig.lock`), **`13.9%`** | `$34–$53/mo` (`k~=3`), `~18 s` | `$736/mo`, `~10 s` | **Transition zone → `min=0`** |
| **500 / day** (`15k/mo`) | High external adoption | Exceeds `15%` Studio cap (`34.7%` duty; contends with evals) | **`$67–$90/mo`** (`k~=8`), `~13 s` | `$736/mo`, `~10 s` | **Cloud Run `min=0`** (`8–11×` cheaper than `min=1`) |
| **2,000 / day** (`60k/mo`) | Heavy registry scale | Saturated (`139%` > 1 Studio) | **`$185–$240/mo`** (`k>=20`), `~11 s` | `$736/mo`, `~10 s` | **Cloud Run `min=0`** |
| **5,000 / day** (`150k/mo`) | Continuous saturation | N/A | `~$460–$560/mo` (`~60%` duty) | `~$736/mo` (`<10 s` p95) | **`min=0`** still cheaper; **`min=1`** breaks even at `~6,000–7,000 pkgs/day` |

### Key Takeaways from the Sensitivity Table

1. **Cold-start amortization is the whole story for `min=0`:** Below `~50 pkgs/day`, `~75%` of billed Cloud Run GPU seconds are spent on cold start + idle tail, not inference (`~$0.011/pkg` vs `~$0.0022/pkg` warm). Even so, total monthly spend for `min=0` stays remarkably small (`$3.50–$53/mo` across `10–200 pkgs/day`) **if and only if** `min-instances = 0` and `max-instances` is hard-capped (e.g., `max-instances = 2` to prevent runaway spend from a publish storm).
2. **`min-instances = 1` is almost never justified:** Paying **`$736/mo`** solely to shave `~18–25 s` off an **asynchronous** background job (PR / registry quality card) that humans or agents inspect minutes later is poor value. Unless a paid enterprise tier explicitly purchases a `< 10 s` real-time contract-lint API SLA, `min-instances` stays `0` even after migrating to Cloud Run.
3. **Why Studio Executor wins today:** At current internal + early-external volume (`< 10 pkgs/day`), Studio costs **`$0/mo`**, avoids maintaining a GPU container image + GCS weight-sync pipeline + Cloud Run GPU quota, has **`0 s` cold start** when co-resident (`8.5 GB` of `128 GB`), and feeds verified `(function, contract, tests)` triples straight into the local Clause 2 self-training pool (item 9e) without cloud egress.
4. **Why `m-verify-result-cache-proof-replay` (#2772) + `m-registry-async-publish` (M1) multiply both options:** Because every `Best-of-2` proposal runs `ailang check --verify` + a Z3 body-mutation non-vacuity pass (3–5 compiler/Z3 invocations per function), caching Z3 proofs and single-pass package checking shrinks the CPU/Z3 tail on both Studio and Cloud Run.

---

## 4. Explicit Switch-Over Triggers (Decision Policy)

Do **not** provision Cloud Run GPU resources until at least one of the following measurable triggers is met and approved by Mark:

| Trigger ID | Condition | Recommended Action | Est. Cloud Spend |
|---|---|---|---|
| **T0 (Default — Now)** | Internal/trusted packages, `< 150 pkgs/day`, Studio `p95` async turnaround `< 10 min` | Run **Mac Studio Async Executor** (Queue item 9c, in `ailang-ops`) subscribed to `ailang-cascade` with `rig.lock` yield and `--max-funcs 25` cap | **`$0 / mo`** |
| **T1 (Throughput / Rig Contention)** | 7-day rolling publish rate **`> 150 pkgs/day`** OR Studio async linter queue **`p95 > 10 min`** for 3 consecutive days due to `rig.lock` contention | Stand up **`ailang-ai-linter`** on Cloud Run `1× L4`, **`min-instances = 0`**, `max-instances = 2`, GCS weight volume mount; keep `/publish` untouched | **`~$30–$90 / mo`** |
| **T2 (Untrusted Multi-Tenant Code)** | External third-party publishers enabled for automatic post-publish contract linting (running `ailang test` / Z3 on untrusted code must not touch the Studio host) | Route **external-namespace** `ailang-cascade` events to Cloud Run `1× L4` (**`min-instances = 0`**, `max-instances = 2`, network-egress-disabled sandbox); keep `sunholo/*` on Studio (`$0`) | **`~$3–$30 / mo`** (for `10–100` external pkgs/day) |
| **T3 (Always-Warm Pool)** | Sustained volume **`> 6,000 pkgs/day`** OR paid interactive `< 10 s` SLA contract covering `>$800/mo` COGS | Evaluate `min-instances = 1` (or multi-tenant vLLM batch server) after live GCP benchmark | **`~$736+ / mo`** |

### Guardrails Required Before Any Cloud Run GPU Rollout (T1/T2)
1. **Live 5-minute measurement gate before enabling:** Measure actual `T_cold` (GCS volume mount vs. baked image), actual `T_warm`, and current `us-central1` L4 SKU billing on one real package (`sunholo/deontic`) and update Section 1.2's modeled cells with measured numbers.
2. **Hard spend ceiling:** Set Cloud Run `max-instances = 2`, per-request timeout `180 s`, `--max-funcs 25` per package, and a GCP Billing budget alert at `$50 / mo`.
3. **Zero impact on `/publish`:** `cmd/registry-validator` stays CPU-only and never blocks on `ailang-ai-linter`; failures in the async linter only skip attaching a quality card / PR and never fail package publication.

---

## 5. Post-ADR-003 Handoff Notes for Queue Items 9(a) & 9(c)

During Iteration 7 (`2026-12-28`, `v1.6.4` `409aab7`), repository verification confirmed that **M-PLATFORM-SPLIT Stage 3C-2 (2026-12-24, `v1.6.0`, ADR-003)** extracted `tools/finetune/` (including the Python reference oracle `tools/finetune/ai_contract_linter.py` and `test_ai_contract_linter.py`), `internal/ops/`, `cmd/ailang-ops/`, `deploy/`, and `docker/` from public `sunholo-data/ailang` into private `sunholo-data/ailang-ops`, enforced in CI by `internal/diag/ops_boundary_test.go` (`TestNoOpsTreesInPublicRepo`).

- **Queue item 9(a) (`D-6` AILANG port of `ai_contract_linter.py`):** Blocked in `sunholo-data/ailang` pending **`D-8`** because the Python reference oracle lives in `sunholo-data/ailang-ops`. Once Mark rules on `D-8`, either port directly in `sunholo-data/ailang-ops` against `tools/finetune/ai_contract_linter.py` (Option A) or design a clean public language-core contract-lint library in `sunholo-data/ailang` without SFT/finetune dependencies (Option B).
- **Queue item 9(c) (Async post-publish Studio Executor worker):** Because coordinator/executor/PubSub runtime code now lives exclusively in `sunholo-data/ailang-ops`, the Studio Executor worker wiring belongs in `sunholo-data/ailang-ops` under `D-8`, consuming `ailang-cascade` and invoking the `ailang` binary (`check`, `verify`, `test`) as a subprocess.

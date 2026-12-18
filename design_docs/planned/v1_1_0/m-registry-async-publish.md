# M-REGISTRY-ASYNC-PUBLISH: Asynchronous Registry Publish & Single-Pass Validation

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (blocks releases of growing packages such as `sunholo/ailang_parse` at 99+ exported modules / 108+ contracts)
**Estimated**: 2.5–3 days (3 milestones, each independently shippable)
**Dependencies**: Complements [m-verify-result-cache-proof-replay.md](m-verify-result-cache-proof-replay.md) (Z3 proof caching)
**Author**: Antigravity session, 2026-12-15 (following `inbox_1797334306442_583c276e`)

---

## Problem Statement

Publishing a package to the AILANG registry (`POST /publish` on `ailang-registry-validator`) is currently **100% synchronous** inside a single HTTP request, behind **two coupled 300-second timeouts**:

1. Cloud Run `ailang-registry-validator` (`ailang-registry`, 2 vCPU, 1 GiB RAM): `timeoutSeconds = 300`.
2. CLI client (`cmd/ailang/pkg_publish.go`): `pkg.HTTPClient(..., 5*time.Minute)` (raised to 10m + `--timeout` / `AILANG_PUBLISH_TIMEOUT` in the v1.0.2 quick fix).

Inside `handlePublish` (`cmd/registry-validator/main.go`), every upload runs **three separate full-package compiler passes sequentially**:

| Step | Work | Observed / Estimated Cost on `sunholo/ailang_parse` |
|---|---|---|
| Steps 1–5.5 | Multipart parse, tarball extract, manifest, auth, resolve 5 deps | **0.04 s** (Cloud Run logs `11:25:56.640` → `11:25:56.682`) |
| Step 6 | `ailang check --package .` (`checkWallCap = 200s`) | **26 s** on Mac Studio → **~50–70 s** on 2-vCPU Cloud Run |
| Step 8 | `ailang verify --package . --json --wall-cap 120s` (108 contracts) | **>100 s** on Mac Studio → **~120 s** (`verifyWallCap`) on Cloud Run |
| Step 9 | `pkg.InterfaceHashV2` (pre-fix: **99 sequential cold `internal-dump-iface` subprocesses**; post-M0 batch: **32.6 s** on Mac Studio for 93 modules / ~314 KB JSON) | **~100–150 s** pre-fix on Cloud Run (**both `0.72.0` attempts hit Cloud Run's 300 s 504 here**, `v2=fail reason="context canceled"`); ~55–75 s batched |
| Step 11 | GCS upload (`package.tar.gz`, `metadata.json`, `AGENT.md`, `index.json`) | **0.48 s** (Cloud Run logs `09:26:35.510` → `09:26:35.994`) |

### Incident Evidence (2026-12-15)

- `sunholo/ailang_parse@0.71.0` (727 KB, 93 exports, 872 signatures, 22/108 contracts verified): `POST /publish` returned `200` in **266.05 s** (4m26s — 89% of the 300 s ceiling).
- `sunholo/ailang_parse@0.72.0` (767 KB, +5.5%, 99 exports, 967 signatures): two attempts in GitHub Actions (`sunholo-data/ailang-parse` run `49525961819`) both died at **300.00 s** with Cloud Run `504` (`The request has been terminated because it has reached the maximum request timeout`) while inside `InterfaceHashV2`.
- This is the **second** scaling ceiling hit by `ailang-registry-validator` (first was the 512 MiB OOM kills on `crew_core` / `crew_lab` in #1811, fixed by `bounded.go` + 1 GiB RAM).

### Why the v1.0.2 Quick Fix Alone Is Not Enough

The v1.0.2 quick fix buys immediate headroom by:
- Batching `InterfaceHashV2` into a single `internal-dump-iface --batch` subprocess instead of `N` cold subprocesses,
- Adding per-step timing logs (`check`, `verify`, `v2`, `gcs`, `total`) and early `ctx.Err()` bailout,
- Exposing `--timeout` / `AILANG_PUBLISH_TIMEOUT` (default `10m`) and raising Cloud Run `timeoutSeconds` to `600`.

However, synchronous HTTP `POST /publish` remains a structural bottleneck as packages grow to 150–300+ modules and 200+ contracts:
1. **Triple compilation tax:** `check`, `verify`, and `InterfaceHashV2` each re-parse and re-typecheck the entire package graph in separate subprocesses.
2. **Long-lived HTTP connections are fragile:** CI runners, NAT gateways, corporate proxies, and Cloud Run load balancers drop idle 5–10 minute HTTP connections even when the server is healthy, leaving publishers unsure whether the publish succeeded.
3. **No progress visibility:** During a 3–8 minute upload, `ailang publish` prints `Uploading to https://registry.ailang.sunholo.com...` and appears hung.

---

## Goals & Non-Goals

### Goals
1. **Decouple upload from validation** via an asynchronous publish job protocol (`POST /publish` → `202 Accepted` + `GET /publish/jobs/<id>` polling) with real-time phase progress (`queued` → `checking` → `verifying` → `hashing` → `uploading` → `succeeded` / `failed`).
2. **Eliminate redundant compilation** by computing `check` + `InterfaceHashV2` in a **single compiler pass** (`ailang check --package . --emit-ifaces-out <path>`), cutting server-side CPU and wall time roughly in half before Z3 even starts.
3. **Preserve 100% backward compatibility** with existing `v1.0.x` CLI clients (old clients without `Accept: application/vnd.ailang.publish-async+json` or `?async=1` continue to get synchronous `200`/`4xx` responses).
4. **Preserve immutability and retry safety:** a failed, timed-out, or crashed job never leaves a partial version in GCS, and concurrent publishes of the same `vendor/name@version` are serialized/deduplicated cleanly.

### Non-Goals
- Changing the v2 interface hash algorithm (`sha256:ifacev2:` must remain byte-identical so PUB005 skew checks never break).
- Replacing Cloud Run with GKE or a custom queue cluster (use existing GCS + Firestore in `ailang-registry` + Cloud Run Jobs or Cloud Tasks).
- Rewriting Z3 verification caching (tracked in [m-verify-result-cache-proof-replay.md](m-verify-result-cache-proof-replay.md); once shipped, `verify` inside the worker benefits automatically).

---

## Architecture

### Part A — Single-Pass `check` + `InterfaceHashV2` (Milestone 1)

Today the validator runs:
1. `ailang check --package .` → typechecks every `.ail` file in the package, **discards** every `result.Interface`.
2. `ailang verify --package . --json --wall-cap 120s` → re-typechecks + runs Z3.
3. `ailang internal-dump-iface --batch ...` → re-typechecks all exported modules again to emit `InterfaceJSON`.

**Design:**
- Add `--emit-ifaces-out <file.json>` (internal/hidden flag) to `ailang check --package .`.
- Inside `check.CheckPackageFiles` (`internal/check/package.go`), when `EmitIfaces` is enabled and a file's declared module is in `manifest.Exports.Modules`, normalize `result.Interface.Module = declaredPath` (exact same normalization as `BuildCanonicalJSONRelaxed` lines 109–111) and serialize `result.Interface.ToNormalizedJSON()` into `map[string]json.RawMessage`.
- Both `ailang publish` (local `measurePackageQuality`) and `registry-validator` read the v2 interfaces directly from the `check --package` output instead of running a separate `InterfaceHashV2` pass.
- **Invariant test (PUB005 gate):** add a test asserting that `InterfaceHashV2` computed from `check --package --emit-ifaces-out` is **byte-identical** to `BuildModuleIface` on multi-module, flat-layout, `module_prefix`, and intra-package-import fixtures.

### Part B — Asynchronous Publish Protocol (Milestone 2)

#### 1. Job State Store (Firestore — already enabled in `ailang-registry`)

`ailang-registry-validator` already connects to Firestore (`FIRESTORE_DATABASE=ailang-registry`) for scoped API keys. Add a second collection `ailang_publish_jobs` (TTL policy: 7 days):

```json
{
  "job_id": "pub_01J...",
  "package": "sunholo/ailang_parse",
  "version": "0.73.0",
  "owner": "sunholo-ci",
  "status": "running",          // queued | running | succeeded | failed
  "phase": "verifying",         // queued | checking | verifying | hashing | uploading | done
  "tarball_gcs": "staging/pub_01J.../package.tar.gz",
  "claimed_v2_hash": "sha256:ifacev2:...",
  "publisher_version": "v1.1.0",
  "attested_json": "...",
  "allow_dotted_tool_names": false,
  "timings_ms": {
    "check": 42100,
    "verify": 88300
  },
  "http_status": 0,             // terminal HTTP status (200, 400, 409, 422, 500)
  "error": "",                  // terminal error message (same format as sync /publish)
  "metadata_gcs": "",           // set on 200
  "created_at": "2026-12-15T12:00:00Z",
  "updated_at": "2026-12-15T12:02:10Z"
}
```

#### 2. Staging + Worker Execution (Cloud Run Jobs or Cloud Tasks)

Cloud Run Services throttle CPU to near-zero when no HTTP request is open unless `--no-cpu-throttling` is set, and a container instance can still be scaled down. Two clean GCP-native options using existing `ailang-registry` infrastructure:

| Option | Mechanism | Max Wall Time | Pros / Cons |
|---|---|---|---|
| **Recommended: Cloud Run Job (`ailang-registry-worker`)** | `POST /publish?async=1` validates auth/tarball/immutability (<1 s), writes tarball to `gs://ailang-registry/staging/<job_id>/package.tar.gz`, creates Firestore job doc, triggers Cloud Run Job execution passing `JOB_ID=<job_id>`. | Up to **60 min** (configure **15 min**), dedicated 4 vCPU / 2–4 GiB RAM per job. | Zero risk of HTTP timeout or shared-instance OOM; uses the **exact same Docker image** (`Dockerfile.registry-validator`, entrypoint `registry-validator --worker --job-id=...`); pays only while a publish runs. |
| Alternative: Cloud Tasks → Cloud Run Service | `POST /publish?async=1` enqueues a Cloud Task to `/internal/process-job` with 30-min dispatch deadline. | Up to **30 min** (Cloud Run service max 60 min). | Lower cold-start (~2 s vs ~8 s for Cloud Run Job), but shares container memory with API traffic unless deployed as a separate service. |

**Recommendation:** Use **Cloud Run Job (`ailang-registry-worker`)** backed by the same `validator` image (4 vCPU, 2 GiB RAM, 15 min timeout). A ~5–8 s job startup is negligible compared to 1–4 min validation, and it completely isolates heavy package compiles from `/api/packages` read traffic.

#### 3. HTTP Contract (Backward-Compatible)

- **Submit:** `POST /publish` with header `Prefer: respond-async` (or `?async=1`):
  - Performs Steps 0–5.5 synchronously (<1 s): API key auth, tarball size/extraction check, manifest parse, GCS immutability check (`409 Conflict`), namespace auth (`403 Forbidden`), tool name check (`400 Bad Request`).
  - Uploads tarball to `staging/<job_id>/package.tar.gz`, creates `ailang_publish_jobs/<job_id>`, triggers worker.
  - Returns **`202 Accepted`**:
    ```json
    {
      "job_id": "pub_01J...",
      "status": "queued",
      "poll_url": "/publish/jobs/pub_01J...",
      "poll_interval_ms": 2000
    }
    ```
  - Without `Prefer: respond-async`, `POST /publish` retains the existing synchronous path (for `v1.0.x` clients).
- **Poll:** `GET /publish/jobs/<job_id>` (requires the same `X-API-Key` that submitted the job, or superuser):
  - Returns `200 OK` with current `status`, `phase`, `timings_ms`, and when terminal (`succeeded` or `failed`), `http_status`, `error`, and `metadata` (on success).
- **Idempotency / Concurrency:**
  - Before writing `packages/<vendor>/<name>/<version>/metadata.json`, the worker uses a GCS `DoesNotExist` precondition (`storage.Conditions{DoesNotExist: true}`) on `metadata.json` so two concurrent jobs for the same version can never overwrite each other — the loser fails cleanly with `http_status: 409`.
  - Staging tarballs are deleted in a `defer` (plus a 24-hour GCS lifecycle rule on `staging/`).

#### 4. CLI Client (`ailang publish`) — Milestone 3

- `uploadTarball` sends `Prefer: respond-async`.
- If the server returns `200 OK` (older validator): done immediately (backward compatible).
- If the server returns `202 Accepted`:
  - Polls `GET <validatorURL><poll_url>` every `poll_interval_ms` (default 2 s, capped at 5 s) up to `--timeout` (default `15m` in async mode).
  - Prints phase transitions as they happen:
    ```
    Uploading to https://registry.ailang.sunholo.com...
      Job pub_01J... queued
      → checking... (42.1s)
      → verifying contracts... (88.3s)
      → uploading to registry... (0.5s)
    ✓ Published sunholo/ailang_parse@0.73.0
    ```
  - Transient network errors during polling are retried with backoff without re-uploading the tarball.
  - On terminal `failed`, maps `http_status` + `error` through the exact same switch statement as synchronous `uploadTarball` (`409`, `400`, `403`, `422`, `5xx`).

---

## Rollout & Milestones

| Milestone | Scope | Effort | Ships In |
|---|---|---|---|
| **M0 (Done)** | Batch `InterfaceHashV2` into 1 subprocess (`internal-dump-iface --batch`), per-step timing logs, `ctx.Err()` guard, `--timeout` / `AILANG_PUBLISH_TIMEOUT` (default `10m`) | 0.5 day | `v1.0.2` |
| **M1** | Single-pass `check --package --emit-ifaces-out` + PUB005 byte-identity tests; wire into `registry-validator` and `measurePackageQuality` | 1 day | `v1.1.0` |
| **M2** | Server async publish: Firestore `ailang_publish_jobs`, GCS `staging/`, `registry-validator --worker` mode, Cloud Run Job `ailang-registry-worker` in Terraform, `Prefer: respond-async` + `GET /publish/jobs/<id>`, GCS `DoesNotExist` precondition | 1 day | `v1.1.0` |
| **M3** | CLI async polling in `cmd/ailang/pkg_publish.go` with phase progress output, poll retry on transient errors, backward-compatible `200`/`202` handling | 0.5 day | `v1.1.0` |

---

## Verification Plan

1. **Hash identity (M1):** Unit test comparing `InterfaceHashV2` from `check --package --emit-ifaces-out` vs `BuildModuleIface` across flat, `module_prefix`, and intra-package-import packages — must be byte-identical.
2. **Race / immutability (M2):** Two concurrent worker runs for the same `vendor/name@version` — exactly one succeeds (`200`), the other fails with `409 Conflict`, and `metadata.json` is never overwritten.
3. **Auth scoping (M2):** `GET /publish/jobs/<id>` rejects missing key (`401`) and keys from another owner/scope (`403`).
4. **Client compatibility (M3):**
   - New CLI against old validator (`200 OK` sync response) succeeds.
   - Old CLI against new validator (no `Prefer: respond-async`) gets sync response and succeeds.
   - New CLI against new validator (`202 Accepted` → `running` → `succeeded` / `failed`) renders phase transitions and surfaces terminal errors accurately.
5. **Scale benchmark:** Publish a synthetic 150-module package (and `sunholo/ailang_parse`) through the async path and verify total end-to-end time, peak worker RSS, and zero HTTP timeouts.

---

## Open Questions

1. **Worker compute sizing:** Start `ailang-registry-worker` at 4 vCPU / 2 GiB RAM (vs 2 vCPU / 1 GiB for the serving container)? With `instanceRSSCap`, `bounded.go` automatically scales `checkRSSCap` to 1.875 GiB with no code changes.
2. **Z3 proof replay synergy:** Once [m-verify-result-cache-proof-replay.md](m-verify-result-cache-proof-replay.md) lands, should the worker mount/read a shared GCS-backed Z3 proof cache across publishes of the same package, or rely on per-job verify? (Out of scope for M1–M3, easy follow-up.)

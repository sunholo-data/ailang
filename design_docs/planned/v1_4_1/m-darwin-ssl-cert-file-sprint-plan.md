# Sprint Plan: M-DARWIN-SSL-CERT-FILE

## Summary

Implement unified macOS (`darwin`) `SSL_CERT_FILE` and `SSL_CERT_DIR` trust-root support across all outbound TLS surfaces in `ailang` (`-tags ailang_lang`) and `ailang-ops` — default HTTP (`http.DefaultTransport`), GCP/gRPC clients (Firestore, Pub/Sub, Secret Manager, Cloud Run, Cloud Trace), OTLP HTTP, custom HTTP/WebSocket transports (`effects.Net`, `streamws`, `managed_agents`, `ollama`), and close the `ValidateExtraEnv` security drift for TLS CA env vars.

**Design Doc:** `design_docs/planned/v1_4_1/m-darwin-ssl-cert-file.md`
**Duration:** 1–2 days (~7–8 hours)
**Dependencies:** None (targets post-v1.4.0 `origin/dev` layout)
**Risk Level:** Low–Medium (well-isolated leaf package + explicit per-surface wiring; all 5 design decisions frozen)

## Rulings & Human-Decision Gates

All 5 Design Freeze decisions in `design_docs/planned/v1_4_1/m-darwin-ssl-cert-file.md` were approved by the user on 2026-12-22:

- **D1 (Ruled):** Append `SSL_CERT_FILE`/`SSL_CERT_DIR` onto `x509.SystemCertPool()` on `darwin` (preserving macOS Keychain trust for direct/`NO_PROXY` hosts).
- **D2 (Ruled):** Runtime activation gated to `darwin` (`//go:build darwin` / `//go:build !darwin`); `LoadRootCAsFromEnv` stays OS-independent so all unit tests run on both Linux and macOS CI.
- **D3 (Ruled):** Lazy fail-loud — offline commands (`ailang check`, `ailang fmt`, `ailang --version`) and plain `http://` remain unaffected with zero stderr on a stale/invalid `SSL_CERT_FILE`; outbound HTTPS/WSS/gRPC fails loudly naming `SSL_CERT_FILE`/`SSL_CERT_DIR` and the path.
- **D4 (Ruled):** Two-package split — stdlib-only `internal/tlstrust` (registered in `SHARED_PKGS` in `scripts/check_boundaries.sh`) + `internal/platform/gcptls` for `google.golang.org/api/option` / gRPC transport credentials.
- **D5 (Ruled):** Add `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, and `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` to `extraEnvDeniedExact` in `internal/ops/executor/extraenv.go`.

**Human-Decision Gates:** None — no decisions remain OPEN.

## Current Status Analysis

### Recent Velocity
- Post-v1.4.0 `origin/dev` (`1a74db34f`) recently shipped `M-PLATFORM-SPLIT` M3a/M3b/M4 (two-binary split + 30 ops packages consolidated under `internal/ops/`) and multiple multi-package sprints at ~400–800 LOC/day.
- Total estimated sprint size: ~790 LOC (impl + tests) across 3 cohesive milestones — comfortably fits 1–2 days.

### File Size Check (800-line CI Gate)
All 19 modified files are well below the 800-line ceiling (largest: `cmd/registry-validator/main.go` at 693 lines, receiving +3 lines). No companion file splits required.

## Registry Reuse Audit

| Milestone | Search / Inspection | Decision | Reason |
|-----------|---------------------|----------|--------|
| M1 (`M1_TLSTRUST_CORE`) | Pure Go host TLS/x509 runtime bootstrap (`internal/tlstrust`, `cmd/ailang/main.go`); no `.ail` code or package-level capability | `none` | Go runtime stdlib plumbing (`crypto/x509`, `net/http`) cannot be an AILANG package |
| M2 (`M2_GCP_GRPC_OTLP`) | Pure Go GCP SDK / gRPC / OTLP client options (`internal/platform/gcptls`, `internal/ops/*`, `internal/platform/otel`) | `none` | Go SDK transport wiring; no `.ail` code |
| M3 (`M3_CUSTOM_TRANSPORTS_AND_EXTRAENV`) | Pure Go custom transports (`effects`, `streamws`, `managed_agents`, `ollama`) and `ValidateExtraEnv` security deny-list | `none` | Host Go transport & executor env boundary; no `.ail` code |

*(No `.ail` source files are created or modified in this sprint, so the AILANG Syntax Gate does not apply.)*

## Proposed Milestones

### Milestone 1: `M1_TLSTRUST_CORE` — Stdlib-only `internal/tlstrust` Leaf & Default HTTP Bootstrap ✅
**Goal:** Provide OS-gated darwin `SSL_CERT_FILE`/`SSL_CERT_DIR` loading appended to `x509.SystemCertPool()`, lazy fail-loud default HTTP transport installation, and boundary-gate registration covering both `ailang` and `ailang-ops`.
**Estimated:** ~170 LOC implementation + ~220 LOC tests = ~390 LOC
**Duration:** ~2.5 hours

**Tasks:**
1. Create `internal/tlstrust/root.go` with `LoadRootCAsFromEnv`, `TLSConfig(base *tls.Config)`, `InstallDefaultTransport()`, and `httpsFailTransport` (passes `http://` through, fails `https://` with the load error).
2. Create `internal/tlstrust/root_darwin.go` (`//go:build darwin`, cached `sync.Once` over `os.Getenv` + test reset helper) and `internal/tlstrust/root_other.go` (`//go:build !darwin`, returns `nil, nil`).
3. Register `tlstrust` in `SHARED_PKGS` in `scripts/check_boundaries.sh`.
4. Call `tlstrust.InstallDefaultTransport()` at the top of `cmd/ailang/main.go` and `cmd/registry-validator/main.go`.
5. Write `internal/tlstrust/root_test.go` covering: unset env, single/multi-cert `SSL_CERT_FILE`, colon-separated `SSL_CERT_DIR` (subdirs skipped), missing file, malformed PEM, nonexistent dir, empty dir, `TLSConfig` preserving explicit caller `RootCAs`, loopback `httptest.NewTLSServer` verification, and `httpsFailTransport` (`https://` error vs `http://` pass-through).

**Acceptance Criteria:**
- [x] `internal/tlstrust` imports Go stdlib packages only (zero third-party imports).
- [x] `go test ./internal/tlstrust/... -count=1 -race` passes on macOS and Linux.
- [x] `bash scripts/check_boundaries.sh` exits 0 with `tlstrust` in `SHARED_PKGS`.
- [x] `go build -tags ailang_lang ./cmd/ailang` and `go build ./cmd/ailang` both compile cleanly.
- [x] Offline `ailang --version` and `ailang check` exit 0 with empty stderr when `SSL_CERT_FILE=/nonexistent/cert.pem`.

**Risks:**
- Replacing `http.DefaultTransport` with a non-`*http.Transport` on valid configs would break `idlereader.go` cloning → Mitigation: valid configs install a cloned `*http.Transport`; only the invalid-`SSL_CERT_FILE` error case installs `httpsFailTransport`.

---

### Milestone 2: `M2_GCP_GRPC_OTLP` — GCP/gRPC Adapter (`internal/platform/gcptls`) & OTLP Wiring ✅
**Goal:** Ensure Firestore (`ailang messages`), Pub/Sub, Secret Manager, Cloud Run, Cloud Trace, and OTLP HTTP all honor `SSL_CERT_FILE`/`SSL_CERT_DIR` on `darwin` while keeping `FIRESTORE_EMULATOR_HOST` / `PUBSUB_EMULATOR_HOST` unaffected.
**Estimated:** ~145 LOC implementation + ~90 LOC tests = ~235 LOC
**Duration:** ~2.5 hours

**Tasks:**
1. Create `internal/platform/gcptls/gcptls.go` exposing `ClientOptions() ([]option.ClientOption, error)` returning `option.WithGRPCDialOption(grpc.WithTransportCredentials(credentials.NewTLS(cfg)))` when `tlstrust.TLSConfig(nil)` is non-nil.
2. Write `internal/platform/gcptls/gcptls_test.go` with a loopback TLS gRPC server signed by an ephemeral CA verifying handshake succeeds when `SSL_CERT_FILE` is loaded and fails without it.
3. Wire `gcptls.ClientOptions()` into:
   - `internal/ops/storage/firestore/client.go` (skipping when `FIRESTORE_EMULATOR_HOST != ""`)
   - `internal/ops/pubsub/client.go` (skipping when `PUBSUB_EMULATOR_HOST != ""`)
   - `internal/ops/notify/secret_gcp.go`
   - `internal/ops/cli/coordinator_cloud_sshkey.go`, `coordinator_cloud_rotatingcred.go`, `coordinator_config_roll.go`, `trace.go`
   - `internal/ops/coordinator/instances_http.go`, `instances_sweep.go`
   - `internal/ops/dispatch/cloudrun/dispatcher.go`
   - `cmd/registry-validator/auth.go`
4. Wire `gcptls.ClientOptions()` into `cloudTraceClientOptions()` and `tlstrust.TLSConfig(nil)` into `otlptracehttp.WithTLSClientConfig` in `internal/platform/otel/sdk.go`.

**Acceptance Criteria:**
- [x] `go test ./internal/platform/gcptls/... ./internal/platform/otel/... ./internal/ops/storage/firestore/... ./internal/ops/pubsub/... ./internal/ops/notify/... -count=1` passes.
- [x] Loopback gRPC TLS test verifies custom CA handshake via `gcptls.ClientOptions()`.
- [x] `FIRESTORE_EMULATOR_HOST` and `PUBSUB_EMULATOR_HOST` code paths do not attach TLS credentials.
- [x] `go build -tags ailang_lang ./cmd/ailang` still builds cleanly without gRPC/GCP linkage bloat.

**Risks:**
- Passing `WithTransportCredentials` under `FIRESTORE_EMULATOR_HOST` could interfere if Firestore SDK changes option ordering → Mitigation: explicitly skip `gcptls.ClientOptions()` when `FIRESTORE_EMULATOR_HOST` / `PUBSUB_EMULATOR_HOST` is non-empty.

---

### Milestone 3: `M3_CUSTOM_TRANSPORTS_AND_EXTRAENV` — Custom HTTP/WS Transports, `ValidateExtraEnv` Hardening & Gates ✅
**Goal:** Wire `tlstrust.TLSConfig` into all 4 remaining TLS-speaking custom transports, close the `ValidateExtraEnv` drift for all 6 CA-override env vars, add changelog fragment, and run all focused validation gates.
**Estimated:** ~80 LOC implementation + ~110 LOC tests = ~190 LOC
**Duration:** ~2.5 hours

**Tasks:**
1. Wire `tlstrust.TLSConfig(rt.pol.tlsClientConfig)` into `internal/effects/net_proxy.go` (`directRoundTrip` / `proxyRoundTrip` — error on invalid `SSL_CERT_FILE` for `https://`, preserve explicit caller `tlsClientConfig` unchanged).
2. Wire `tlstrust.TLSConfig(cfg.TLSClientConfig)` into `internal/platform/streamws/streamws.go` (`Open` — error on invalid `SSL_CERT_FILE` for `wss://`).
3. Wire `tlstrust.TLSConfig(nil)` into `internal/ops/executor/managed_agents/client.go` (`defaultHTTPClient`, preserving `Proxy: http.ProxyFromEnvironment`) and `internal/ai/ollama/idlereader.go` (fallback `&http.Transport{}`).
4. Add `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, and `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` to `extraEnvDeniedExact` in `internal/ops/executor/extraenv.go` with unit tests in `internal/ops/executor/extraenv_test.go`.
5. Add loopback HTTPS/WSS tests with injected CA for `net_proxy` and `streamws`.
6. Write changelog fragment `changelogs/unreleased/2026-12-22-darwin-ssl-cert-file.md` (opening with `### `) and run all focused gates + manual macOS local-proxy verification.

**Acceptance Criteria:**
- [x] `go test ./internal/effects/... ./internal/platform/streamws/... ./internal/ops/executor/... ./internal/ai/ollama/... ./internal/testutil/gatelint/... -count=1` passes.
- [x] `TestProxyAudit_Repo` passes with zero new exemptions.
- [x] `ValidateExtraEnv` rejects all 6 TLS CA env vars (including case-insensitive variants).
- [x] `make test-core`, `make check-boundaries`, `make check-file-sizes`, and `make check-changelog` all pass.
- [x] Both `ailang` (`-tags ailang_lang`) and `ailang-ops` build cleanly and pass end-to-end macOS loopback/proxy smoke checks (valid CA succeeds, broken CA fails loudly on HTTPS/gRPC while `ailang check` stays exit 0 with empty stderr).

**Risks:**
- `internal/effects/net_proxy.go` tests assert exact error behavior for `SetTLSClientConfig` → Mitigation: `tlstrust.TLSConfig(base)` returns `base` untouched whenever `base != nil && base.RootCAs != nil`.

---

## Validation Strategy

Focused executor gates (per `sprint-planner` guidelines — never full `make test`):
- `go test -race -count=1 ./internal/tlstrust/... ./internal/platform/gcptls/... ./internal/platform/otel/... ./internal/platform/streamws/... ./internal/effects/... ./internal/ai/ollama/... ./internal/ops/executor/... ./internal/ops/storage/firestore/... ./internal/ops/pubsub/... ./internal/ops/notify/... ./internal/testutil/gatelint/...`
- `make test-core`
- `make check-boundaries`
- `make check-file-sizes`
- `make check-changelog`
- `go build -tags ailang_lang ./cmd/ailang && go build ./cmd/ailang`

## Success Metrics
- All 3 milestones complete with unit + loopback TLS integration tests passing (`-race`).
- Zero regressions in `proxyaudit`, `check-boundaries`, `check-file-sizes`, `check-changelog`, and `test-core`.
- Changelog fragment created under `changelogs/unreleased/2026-12-22-darwin-ssl-cert-file.md`.

## Open Questions
None — all 5 high-impact decisions (D1–D5) are ruled and frozen.

# M-DARWIN-SSL-CERT-FILE: Honor `SSL_CERT_FILE` / `SSL_CERT_DIR` Across All Outbound TLS on macOS

**Status**: Planned
**Target**: v1.4.1
**Priority**: P1 (High — blocks `ailang messages`, `ailang publish`, `ailang lock`, and `Net`/`Stream` effects inside Antigravity and other macOS MITM-proxy harnesses)
**Estimated**: 1–2 days (6–10 hours)
**Dependencies**: None (builds on post-v1.4.0 two-binary layout `ailang` + `ailang-ops` and `M-NET-EFFECT-PROXY-BOUNDARY`)

---

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language semantics or evaluation determinism change; host TLS trust resolution is strictly at the network I/O boundary. |
| A2: Replayability | 0 | Recorded traces and replay semantics are unaffected. |
| A3: Effect Legibility | 0 | No hidden effects introduced; TLS trust configuration only applies when a declared network/platform operation already executes. |
| A4: Explicit Authority | +1 | Closes an existing security drift in `internal/ops/executor/extraenv.go` so `Task.ExtraEnv` cannot set `SSL_CERT_FILE`, `SSL_CERT_DIR`, or related CA-override vars — matching `envpolicy.go`'s documented invariant that TLS trust roots are strictly operator-controlled. |
| A5: Bounded Verification | +1 | All PEM parsing, multi-cert loading, error reporting, and loopback MITM TLS verification are locally testable without external network access on both Linux and macOS CI. |
| A6: Safe Concurrency | 0 | Cert pool construction is immutable after load (`*x509.CertPool` + cloned `*tls.Config` per consumer); no shared mutable transport state across goroutines. |
| A7: Machines First | +1 | Unblocks autonomous AI agent sessions (Antigravity `agy`, corporate/sandboxed harnesses) on macOS that route outbound traffic through an ephemeral local MITM `HTTPS_PROXY` + `SSL_CERT_FILE`. |
| A8: Minimal Syntax | 0 | No AILANG syntax changes. |
| A9: Cost Visibility | 0 | Zero runtime overhead when `SSL_CERT_FILE`/`SSL_CERT_DIR` are unset. |
| A10: Composability | +1 | One stdlib-only leaf (`internal/tlstrust`) + one thin GCP/gRPC adapter (`internal/platform/gcptls`) composes cleanly across both `ailang` (`-tags ailang_lang`) and `ailang-ops` without violating layer boundaries or pulling gRPC into the language core. |
| A11: Structured Failure | +1 | Fails loudly with an explicit error naming `SSL_CERT_FILE`/`SSL_CERT_DIR` and the unreadable/malformed path when a TLS call is attempted — never silently ignores a broken CA override, while leaving offline commands (`ailang check`, `ailang fmt`, `ailang --version`) unaffected. |
| A12: System Boundary | +1 | Makes the host TLS trust boundary explicit and uniform across every outbound transport (default HTTP, custom `http.Transport`, WebSocket, OTLP HTTP, and GCP gRPC). |

**Net Score: +6** → **Decision: ✅ Move forward**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced
- [x] A3 (Effects): No hidden side effects; offline language commands do zero I/O and emit zero stderr
- [x] A4 (Authority): No ambient access granted; closes `Task.ExtraEnv` CA-override gap
- [x] A7 (Machines First): Directly unblocks machine/agent harnesses on macOS

---

## Problem Statement

On macOS (`darwin`), Go's `crypto/x509` ignores `SSL_CERT_FILE` and `SSL_CERT_DIR` and verifies certificates exclusively through the macOS System Keychain (`SecTrustEvaluateWithError`, verified in Go 1.26.12 `crypto/x509/root_darwin.go` and `crypto/x509/cert_pool.go:108-115`).

Agent harnesses such as Antigravity (`agy`) and local security/egress proxies inject a per-session local MITM `HTTPS_PROXY` alongside an ephemeral CA certificate via `SSL_CERT_FILE` (plus `CURL_CA_BUNDLE`, `GIT_SSL_CAINFO`, `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH`, etc.). Tools like `git`, `curl`, Python, and Node honor those environment variables, so they work out of the box. `ailang` and `ailang-ops` fail on **every** outbound TLS connection:

**Current State (measured failures in macOS MITM-proxy sessions):**
- `ailang messages list/send` (`AILANG_STORAGE_MESSAGING=gcp`) → fails first on OAuth2 token exchange (`x509: "oauth2.googleapis.com" certificate is not trusted`), and even if `http.DefaultTransport` were patched, would fail immediately after on Firestore gRPC (`firestore.googleapis.com:443`) because `cloud.google.com/go/auth/internal/transport/cba.go:149` constructs `credentials.NewTLS(&tls.Config{...})` with `RootCAs: nil` and `grpc-go` ignores both `http.DefaultTransport` and `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH`.
- `ailang publish` → fails (`x509: "ailang-registry-validator-..." certificate is not trusted`).
- `ailang lock` (uncached registry package) → fails (`x509: "storage.googleapis.com" certificate is not trusted`).
- AILANG programs using `Net` / `Stream` effects (`internal/effects/net_proxy.go`, `internal/platform/streamws/streamws.go`), managed-agent SSE streams (`internal/ops/executor/managed_agents/client.go`), and OTLP/Cloud Trace telemetry (`internal/platform/otel/sdk.go`) construct their own transports with `TLSClientConfig: nil` and would also fail behind a local MITM proxy on macOS.
- **Hidden security drift discovered during audit**: `internal/ops/executor/envpolicy.go:60-62` documents that `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, and `CURL_CA_BUNDLE` cannot be set by a task (`ValidateExtraEnv`), but `internal/ops/executor/extraenv.go:25-65` omits all of them from `extraEnvDeniedExact`. Once `ailang` honors `SSL_CERT_FILE` on macOS, closing that drift is mandatory so semi-trusted task definitions (`agent_env`) cannot inject a rogue CA.

**Impact:**
- Any developer or agent running inside Antigravity (or any macOS proxy/sandbox with an ephemeral CA) cannot use `ailang messages`, `ailang publish`, `ailang lock`, GCP-backed ops commands, or HTTPS `Net`/`Stream` effects.
- Affects both binaries introduced in v1.4.0 (`ailang` `-tags ailang_lang` and `ailang-ops`).

---

## Goals

**Primary Goal:** Make every outbound HTTPS, WSS, and gRPC/GCP TLS client in `ailang` and `ailang-ops` on macOS honor operator-provided `SSL_CERT_FILE` / `SSL_CERT_DIR` (in addition to macOS Keychain roots) with fail-loud diagnostics, zero impact on offline commands, and closed `Task.ExtraEnv` trust boundaries.

**Success Metrics:**
- 100% of first-party outbound TLS surfaces covered across 3 categories: default HTTP (`http.DefaultTransport`), custom HTTP/WS/OTLP transports (5 sites), and GCP gRPC clients (all Firestore, Pub/Sub, Secret Manager, Cloud Run, Cloud Trace constructors).
- End-to-end loopback tests with a self-signed CA + `SSL_CERT_FILE` pass for HTTP (`DefaultTransport`), `effects.Net` proxy/direct, `streamws` WSS, and gRPC TLS.
- `ailang --version` / `ailang check` / `ailang fmt` execute with zero stderr output even when `SSL_CERT_FILE` points to a nonexistent path; HTTPS/gRPC requests with that invalid path fail loudly with an actionable error naming `SSL_CERT_FILE`.
- `ValidateExtraEnv` rejects all 6 TLS CA-override env vars (`SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH`).
- All CI gates (`make check-boundaries`, `TestProxyAudit_Repo`, `-tags ailang_lang` build, full build) pass.

---

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| **D1: Append `SSL_CERT_FILE`/`SSL_CERT_DIR` onto `x509.SystemCertPool()` on `darwin` (do not replace Keychain roots)** | On macOS, `x509.SystemCertPool()` sets `systemPool: true`; appending PEM certs makes Go verify against *both* Keychain and the proxy CA, so `NO_PROXY` / direct hosts keep working alongside proxied hosts. Replacing roots would break any direct connection when `SSL_CERT_FILE` contains only the proxy CA. | human | design | high |
| **D2: Gate runtime activation to `runtime.GOOS == "darwin"` (while keeping parser/loader testable on all OSes)** | Go on Linux/BSD already reads `SSL_CERT_FILE`/`SSL_CERT_DIR` natively in `crypto/x509/root_unix.go`. Gating the runtime hook to `darwin` avoids double-loading or altering Linux trust behavior while running 100% of parsing/error unit tests on Linux CI via an injectable env helper. | human | design | med |
| **D3: Lazy fail-loud on invalid `SSL_CERT_FILE`/`SSL_CERT_DIR` (at TLS request / GCP client init time, not process startup)** | Failing in `main()` before command dispatch would break offline commands (`ailang check`, `ailang fmt`, `ailang --version`) whenever a shell has a stale temp `SSL_CERT_FILE` path, and violates `cmd/ailang/main.go`'s silent-language-command invariant. Failing loudly at HTTPS/WSS/gRPC dial/client time preserves offline commands while never silently falling back to Keychain. | human | design | high |
| **D4: Cover gRPC/GCP clients explicitly via `internal/platform/gcptls` + stdlib-only `internal/tlstrust` leaf** | `ailang messages` (`AILANG_STORAGE_MESSAGING=gcp`) uses Firestore over gRPC after OAuth2 HTTP; patching only `http.DefaultTransport` leaves `ailang messages` broken. Splitting the stdlib-only core (`internal/tlstrust`) from the gRPC adapter (`internal/platform/gcptls`) keeps `internal/effects` and `-tags ailang_lang` free of gRPC/GCP deps and satisfies `scripts/check_boundaries.sh`. | human | design | high |
| **D5: Close `ValidateExtraEnv` drift for TLS CA env vars in the same sprint** | `envpolicy.go:61` already claims tasks cannot set `SSL_CERT_FILE` etc., but `extraenv.go` did not deny them. Shipping macOS `SSL_CERT_FILE` support without denying them in `Task.ExtraEnv` would let semi-trusted task specs override TLS trust. | human | design | med |
| **D6: Env-var scope = `SSL_CERT_FILE` + `SSL_CERT_DIR` only (matching Go Unix stdlib)** | Antigravity and standard macOS proxies set `SSL_CERT_FILE` alongside `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` / `CURL_CA_BUNDLE`. Matching Go's Unix env-var pair avoids introducing non-standard precedence rules or expanding the env-var audit surface. | human | design | low |

### Design Freeze

Before implementation begins, these must be resolved (approved by user 2026-12-22):

- [x] **D1**: Confirm append-to-`SystemCertPool()` semantics on `darwin` (Keychain + `SSL_CERT_FILE`/`SSL_CERT_DIR`).
- [x] **D2**: Confirm `darwin`-only runtime activation (Linux uses native Go `crypto/x509`; Windows out of scope for v1.4.1).
- [x] **D3**: Confirm lazy fail-loud behavior (offline commands unaffected; outbound HTTPS/WSS/gRPC fails loudly naming `SSL_CERT_FILE`/`SSL_CERT_DIR` if missing/unreadable/empty PEM).
- [x] **D4**: Confirm two-package split (`internal/tlstrust` stdlib-only leaf registered in `SHARED_PKGS` + `internal/platform/gcptls` for GCP/gRPC `option.ClientOption`).
- [x] **D5**: Confirm closing `ValidateExtraEnv` for the 6 CA-override env vars in the same sprint.

---

## Verification Log

Every codebase, stdlib, and negative-existence premise this design relies on was verified directly against `origin/dev` (`1a74db34f`, post-v1.4.0) and Go 1.26.12:

| ID | Claim | Verification Method | Result |
|----|-------|---------------------|--------|
| V1 | Go 1.26.12 on `darwin` ignores `SSL_CERT_FILE`/`SSL_CERT_DIR`; `SystemCertPool()` returns `&CertPool{systemPool: true}` and `AppendCertsFromPEM` preserves `systemPool: true` so both Keychain and appended certs are checked. | Read `crypto/x509/root_darwin.go:134-136`, `crypto/x509/cert_pool.go:31-35,108-115`, `grep SSL_CERT_FILE` in `GOROOT/src/crypto/x509/`. | Confirmed (`root_unix.go` only; `root_darwin.go` returns `systemPool: true`). |
| V2 | No existing `x509.SystemCertPool` / `AppendCertsFromPEM` / `SetFallbackRoots` helper exists in the repo. | `grep -rn 'x509\.SystemCertPool\|AppendCertsFromPEM\|SetFallbackRoots' cmd/ internal/ serveapi/ --include='*.go'` | Confirmed (`NONE`). |
| V3 | No prior design doc rules on darwin `SSL_CERT_FILE` / TLS trust roots. | `ailang docs search` + `find design_docs` + triage report `remotes/origin/coordinator/task-00c47241:design_docs/planned/ailang-core-triage/darwin-ssl-cert-file-rootcas.md`. | Confirmed (nearest implemented docs are `m-net-effect-proxy-boundary` and `m-executor-env-hardening`). |
| V4 | Firestore gRPC does NOT use `http.DefaultTransport` and passes `RootCAs: nil` to `grpc/credentials.NewTLS`. | Read `cloud.google.com/go/auth@v0.24.4/internal/transport/cba.go:149` and `grpctransport/grpctransport.go:318-320,396`. | Confirmed (`opts.GRPCDialOpts` is appended last at line 396, overriding default `TransportCredentials`; `FIRESTORE_EMULATOR_HOST` sets `WithGRPCConn`, bypassing `GRPCDialOpts`). |
| V5 | `cloud.google.com/go/storage` and OAuth2 (`cloud.google.com/go/auth/httptransport`) inherit `http.DefaultTransport`. | Read `cloud.google.com/go/storage@v1.71.1/http_client.go:249,290` and `cloud.google.com/go/auth@v0.24.4/httptransport/httptransport.go:194-200`. | Confirmed (both use `http.DefaultTransport`, and `httptransport` handles non-`*http.Transport` `DefaultTransport` safely). |
| V6 | `otlptracehttp` does NOT use `http.DefaultTransport` — it uses package-private `var ourTransport = &http.Transport{...}` unless `WithTLSClientConfig` is passed. | Read `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp@v1.47.0/client.go:50,97`. | Confirmed. |
| V7 | Complete census of custom `&http.Transport` and `websocket.Dialer` in production code (excluding `testdata/`). | `grep -rn '&http\.Transport\|websocket\.Dialer\|tls\.Dial' cmd/ internal/ serveapi/ --include='*.go'` (non-test). | Confirmed: exactly 5 production files — `internal/effects/net_proxy.go` (2 literals), `internal/platform/streamws/streamws.go` (1), `internal/ops/executor/managed_agents/client.go` (1), `internal/ai/ollama/idlereader.go` (1 fallback literal), `internal/ops/executor/codex/daemon_transport.go` (1 UDS-only `ws://localhost/`, no TLS). |
| V8 | Complete census of GCP gRPC client constructors in production code. | `grep -rn 'NewClient(\|NewClientWithDatabase(\|NewServicesClient(\|NewInstancesClient(\|NewJobsClient(\|cloudtrace\.New(' cmd/ internal/ serveapi/ --include='*.go'` (non-test). | Confirmed: Firestore (`internal/ops/storage/firestore/client.go:41`, `cmd/registry-validator/auth.go:227`), Pub/Sub (`internal/ops/pubsub/client.go:44`, single wrapper for all 11 callers), Secret Manager (`internal/ops/notify/secret_gcp.go:41`, `internal/ops/cli/coordinator_cloud_{sshkey,rotatingcred}.go`), Cloud Run (`internal/ops/cli/coordinator_config_roll.go:98`, `internal/ops/coordinator/instances_{http,sweep}.go`, `internal/ops/dispatch/cloudrun/dispatcher.go:72`), Cloud Trace (`internal/ops/cli/trace.go:138,277`, `internal/platform/otel/sdk.go:260`). |
| V9 | Both `ailang` (`-tags ailang_lang`) and `ailang-ops` (full) share `cmd/ailang/main.go`. | Inspected commit `4fa7da4be` and `cmd/ailang/main.go` + `cmd/ailang/ops_absent.go`. | Confirmed (single `main()` bootstrap covers both binaries). |
| V10 | `internal/ops/executor/extraenv.go` currently does NOT deny `SSL_CERT_FILE` / `SSL_CERT_DIR` despite comment in `envpolicy.go:60-62`. | Read `internal/ops/executor/envpolicy.go:60-63` and `internal/ops/executor/extraenv.go:25-65`. | Confirmed (security drift to fix in this sprint). |
| V11 | `scripts/check_boundaries.sh` Rule 3 requires every top-level `internal/` directory to appear in a layer array (`SHARED_PKGS`), and forbids CORE (`internal/effects`) from importing DASHBOARD or HOST. | Read `scripts/check_boundaries.sh:50-100`. | Confirmed (`internal/tlstrust` goes in `SHARED_PKGS`; `internal/platform/gcptls` is already under `platform` in `SHARED_PKGS`). |

---

## Conflict Surface

Required because this design touches `internal/effects/net_proxy.go` (and `internal/platform/streamws/streamws.go`):

1. **Positions extended**:
   - `internal/effects/net_proxy.go`: `directTransport` (line 138) and `proxyTransport` (line 160), where `TLSClientConfig` is currently assigned `rt.pol.tlsClientConfig` directly (which is `nil` in production and non-nil in tests via `SetTLSClientConfig`).
   - `internal/platform/streamws/streamws.go`: `Open` (line 39), where `websocket.Dialer.TLSClientConfig` is currently assigned `cfg.TLSClientConfig` directly.
2. **Existing constructs in those positions**:
   - `EffContext.Net` and `StreamContext` tests call `SetTLSClientConfig(customCfg)` to trust an in-process `httptest.NewTLSServer` certificate (and test TLS rejection when `TLSClientConfig` does not trust a cert).
   - `internal/testutil/gatelint/proxyaudit.go` statically audits every production `&http.Transport{}` literal for a non-nil `Proxy` field (with an explicit exemption for `internal/effects/net_proxy.go:directTransport`).
   - `directRoundTrip` / `proxyRoundTrip` enforce SSRF / IP-pinning / `refuseProxy` / redirect-hop policies before dialing.
3. **Disambiguation**:
   - `tlstrust.TLSConfig(base)` is a strict no-op when `base != nil && base.RootCAs != nil` (explicit caller/test `RootCAs` ALWAYS wins and is never mutated or broadened).
   - When `base == nil` (production) and `SSL_CERT_FILE`/`SSL_CERT_DIR` are unset, `tlstrust.TLSConfig(nil)` returns `(nil, nil)` — byte-for-byte identical to current behavior.
   - `directTransport` and `proxyTransport` keep their exact `Proxy` and `DialContext` fields untouched, so `TestProxyAudit_Repo` and all SSRF/pinning invariants remain intact.
4. **Existing tests that MUST continue to pass unchanged**:
   - `internal/effects/net_proxy_test.go`: `TestNetProxyBoundary`, `TestNetProxyNoProxy`, `TestNetProxyDirectPin`, `TestNetProxyRedirectControls`
   - `internal/effects/stream_proxy_boundary_test.go`: `TestStreamSSEProxyBoundary`, `TestStreamNDJSONProxyBoundary`, `TestStreamSSEProxyBoundaryRoutes`
   - `internal/effects/net_authorize_test.go`: `TestDestinationPolicy_RefuseProxy_NoFallback`
   - `internal/ops/executor/managed_agents/client_proxy_test.go`: `TestDefaultHTTPClientProxyBoundary`
   - `internal/testutil/gatelint/proxyaudit_test.go`: `TestProxyAudit_Repo`
5. **Intentional behavior changes**:
   - On `darwin` with `SSL_CERT_FILE`/`SSL_CERT_DIR` set to a valid PEM cert, HTTPS/WSS requests in `Net`/`Stream` effects now trust that CA in addition to macOS Keychain.
   - On `darwin` with `SSL_CERT_FILE`/`SSL_CERT_DIR` set to an unreadable or invalid file, HTTPS/WSS requests fail loudly with a `tlstrust` configuration error instead of failing with a misleading `x509: unknown authority` or silently ignoring the env var.
   - `Task.ExtraEnv` containing `SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, or `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` is now rejected by `ValidateExtraEnv` (closing the documented-vs-enforced drift in `envpolicy.go:61`).

---

## Solution Design

### Overview

Introduce a minimal, stdlib-only leaf package `internal/tlstrust` that loads additional root CAs from `SSL_CERT_FILE` / `SSL_CERT_DIR` on `darwin` and appends them to a copy of `x509.SystemCertPool()`, preserving macOS Keychain verification. Install it on `http.DefaultTransport` once at startup in `cmd/ailang/main.go` (covering both `ailang` and `ailang-ops`), wire it into the 4 TLS-speaking custom transports + `otlptracehttp`, and expose a thin `internal/platform/gcptls` adapter that supplies `option.ClientOption` for all GCP gRPC clients (Firestore, Pub/Sub, Secret Manager, Cloud Run, Cloud Trace). Finally, close the `ValidateExtraEnv` deny-list gap in `internal/ops/executor/extraenv.go`.

### Architecture

**Components:**

1. **`internal/tlstrust`** (stdlib-only leaf package; added to `SHARED_PKGS` in `scripts/check_boundaries.sh`):
   - `root.go`:
     - `LoadRootCAsFromEnv(getenv func(string) string) (*x509.CertPool, error)` — OS-independent implementation used directly by unit tests on Linux & macOS:
       - Reads `SSL_CERT_FILE` and `SSL_CERT_DIR` via `getenv`. If both are empty/whitespace, returns `(nil, nil)`.
       - Calls `pool, err := x509.SystemCertPool()`. On `darwin`, this returns a pool with `systemPool: true` (Keychain + appended PEMs). If `SystemCertPool()` returns nil/err (e.g. stripped container), falls back to `x509.NewCertPool()` only if an env cert was supplied.
       - If `SSL_CERT_FILE != ""`: reads file (`os.ReadFile`), appends with `pool.AppendCertsFromPEM(data)`. Fails loudly if read fails or `AppendCertsFromPEM` returns `false` (no valid PEM certs found).
       - If `SSL_CERT_DIR != ""`: splits on `os.PathListSeparator` (`:`), reads each directory (`os.ReadDir`), parses regular files (ignoring subdirectories), appends valid PEM certs. Fails loudly if any listed directory cannot be read, or if `SSL_CERT_DIR` is set alone and yields zero valid certificates.
     - `TLSConfig(base *tls.Config) (*tls.Config, error)`:
       - If `base != nil && base.RootCAs != nil`, returns `(base, nil)` unchanged.
       - Calls platform `RootCAs()` (cached via `sync.Once` on startup env, with an internal test reset hook).
       - If `err != nil`, returns `(nil, err)`.
       - If `pool == nil`, returns `(base, nil)`.
       - Otherwise clones `base` (or creates `&tls.Config{}`) with `RootCAs: pool` and returns it.
     - `InstallDefaultTransport()` — called once at process startup in `cmd/ailang/main.go` (and `cmd/registry-validator/main.go`):
       - Calls platform `RootCAs()`.
       - If `(nil, nil)`: no-op (`http.DefaultTransport` untouched).
       - If `(pool, nil)`: clones `http.DefaultTransport.(*http.Transport)`, sets `TLSClientConfig.RootCAs = pool` (preserving any existing `TLSClientConfig` fields), and assigns it to `http.DefaultTransport`. Because it remains an `*http.Transport`, `idlereader.go` and `cloud.google.com/go/auth/httptransport` clone it seamlessly.
       - If `(nil, err)`: wraps `http.DefaultTransport` in an `httpsFailTransport{base, err}` that passes plain `http://` through untouched and returns `err` on any `https://` request (both direct and `HTTPS_PROXY` `CONNECT`). Offline commands and `http://localhost` remain completely unaffected, while any `https://` call fails loudly with the exact `SSL_CERT_FILE` error.
   - `root_darwin.go` (`//go:build darwin`): `RootCAs()` calls `LoadRootCAsFromEnv(os.Getenv)` (cached via `sync.Once`).
   - `root_other.go` (`//go:build !darwin`): `RootCAs()` returns `(nil, nil)`.

2. **`internal/platform/gcptls`** (subpackage under `internal/platform/`, already covered by `platform` in `SHARED_PKGS`):
   - `gcptls.go`:
     - `ClientOptions() ([]option.ClientOption, error)`:
       - Calls `cfg, err := tlstrust.TLSConfig(nil)`.
       - If `err != nil`: returns `(nil, err)`.
       - If `cfg == nil`: returns `(nil, nil)`.
       - Returns `[]option.ClientOption{option.WithGRPCDialOption(grpc.WithTransportCredentials(credentials.NewTLS(cfg)))}`, nil.
   - Wired into every GCP gRPC client constructor:
     - `internal/ops/storage/firestore/client.go` (`NewClientForProject`)
     - `internal/ops/pubsub/client.go` (`NewClient` — single wrapper for all 11 Pub/Sub callers)
     - `internal/ops/notify/secret_gcp.go` (`accessLatestSecretVersion`)
     - `internal/ops/cli/coordinator_cloud_sshkey.go` & `coordinator_cloud_rotatingcred.go` (`secretmanager.NewClient`)
     - `internal/ops/cli/coordinator_config_roll.go`, `internal/ops/coordinator/instances_{http,sweep}.go`, `internal/ops/dispatch/cloudrun/dispatcher.go` (`run.New*Client`)
     - `internal/ops/cli/trace.go` (`trace.NewClient`)
     - `internal/platform/otel/sdk.go` (`cloudTraceClientOptions()` for Cloud Trace gRPC + `otlptracehttp.WithTLSClientConfig(cfg)` for OTLP HTTP)
     - `cmd/registry-validator/auth.go` (`firestore.NewClientWithDatabase`)

3. **Custom first-party HTTP / WebSocket transports**:
   - `internal/ops/executor/managed_agents/client.go` (`defaultHTTPClient`): resolve `tlstrust.TLSConfig(nil)` onto `Transport.TLSClientConfig` (or clone `http.DefaultTransport` and set `ResponseHeaderTimeout: 60s`, `IdleConnTimeout: 90s` — wait: cloning `http.DefaultTransport` when it's an `*http.Transport` AND falling back to `&http.Transport{Proxy: http.ProxyFromEnvironment, ...}` with `tlstrust.TLSConfig` keeps `proxyaudit` green and inherits both `RootCAs` and the fail-loud error wrapper!).
   - `internal/ai/ollama/idlereader.go` (`streamBaseTransport`): normal path already clones `http.DefaultTransport`; apply `tlstrust.TLSConfig(nil)` to the fallback `&http.Transport{}` (and if `http.DefaultTransport` was wrapped by `httpsFailTransport`, propagate `err` on `https://` Ollama hosts).
   - `internal/effects/net_proxy.go` (`directTransport` / `proxyTransport`): resolve `tlsCfg, err := tlstrust.TLSConfig(rt.pol.tlsClientConfig)` in `directRoundTrip`/`proxyRoundTrip` before building the transport; return `err` on invalid `SSL_CERT_FILE` when `req.URL.Scheme == "https"`, and pass `tlsCfg` to `Transport.TLSClientConfig`.
   - `internal/platform/streamws/streamws.go` (`Open`): resolve `tlsCfg, err := tlstrust.TLSConfig(cfg.TLSClientConfig)` when dialing `wss://`; return `err` on invalid `SSL_CERT_FILE`, and pass `tlsCfg` to `websocket.Dialer.TLSClientConfig`.

4. **Security hardening (`internal/ops/executor/extraenv.go`)**:
   - Add `"SSL_CERT_FILE"`, `"SSL_CERT_DIR"`, `"NODE_EXTRA_CA_CERTS"`, `"REQUESTS_CA_BUNDLE"`, `"CURL_CA_BUNDLE"`, `"GRPC_DEFAULT_SSL_ROOTS_FILE_PATH"` to `extraEnvDeniedExact` with rule `"TLS trust root override (operator-only)"`.

### Implementation Plan

**Phase 1: Core `internal/tlstrust` leaf + boundary registration** (~2 hours)
- [ ] Create `internal/tlstrust/{root.go,root_darwin.go,root_other.go,root_test.go}`
- [ ] Register `tlstrust` in `SHARED_PKGS` in `scripts/check_boundaries.sh`
- [ ] Call `tlstrust.InstallDefaultTransport()` at top of `cmd/ailang/main.go` (and `cmd/registry-validator/main.go`)
- [ ] Unit tests: valid single/multi-cert `SSL_CERT_FILE`, `SSL_CERT_DIR` (colon-separated, mixed files), missing file, malformed PEM, empty dir, `TLSConfig` preserving caller `RootCAs`, loopback HTTPS server + `InstallDefaultTransport()` (valid & fail-loud error cases, plus plain `http://` pass-through)

**Phase 2: GCP / gRPC adapter (`internal/platform/gcptls`) + OTLP** (~2 hours)
- [ ] Create `internal/platform/gcptls/{gcptls.go,gcptls_test.go}` with a real loopback TLS gRPC server test proving `credentials.NewTLS` verifies against an injected CA from `SSL_CERT_FILE`
- [ ] Wire `gcptls.ClientOptions()` into `internal/ops/storage/firestore/client.go`, `internal/ops/pubsub/client.go`, `internal/ops/notify/secret_gcp.go`, `internal/ops/cli/{coordinator_cloud_sshkey,coordinator_cloud_rotatingcred,coordinator_config_roll,trace}.go`, `internal/ops/coordinator/instances_{http,sweep}.go`, `internal/ops/dispatch/cloudrun/dispatcher.go`, `cmd/registry-validator/auth.go`
- [ ] Wire `gcptls.ClientOptions()` + `tlstrust.TLSConfig(nil)` into `internal/platform/otel/sdk.go` (both Cloud Trace gRPC and `otlptracehttp`)

**Phase 3: Custom HTTP/WS transports + `ValidateExtraEnv` hardening** (~2 hours)
- [ ] Wire `tlstrust.TLSConfig` into `internal/effects/net_proxy.go`, `internal/platform/streamws/streamws.go`, `internal/ops/executor/managed_agents/client.go`, `internal/ai/ollama/idlereader.go`
- [ ] Add loopback HTTPS/WSS tests with injected CA for `net_proxy` and `streamws`
- [ ] Add the 6 TLS trust env vars to `extraEnvDeniedExact` in `internal/ops/executor/extraenv.go` + unit tests in `internal/ops/executor/extraenv_test.go`

**Phase 4: Verification & Gates** (~1 hour)
- [ ] Run `make check-boundaries`, `go test ./internal/tlstrust/... ./internal/platform/gcptls/... ./internal/effects/... ./internal/platform/streamws/... ./internal/ops/executor/... ./internal/testutil/gatelint/...`
- [ ] Verify both builds compile cleanly: `go build -tags ailang_lang ./cmd/ailang` and `go build ./cmd/ailang`
- [ ] Manual macOS verification against a local MITM HTTPS proxy (e.g. `HTTPS_PROXY` + ephemeral `SSL_CERT_FILE`) running `ailang messages list --unread`, `ailang --version`, and `ailang check` with both valid and broken `SSL_CERT_FILE`

### Files to Modify/Create

**New files:**
- `internal/tlstrust/root.go` (~130 LOC) — `LoadRootCAsFromEnv`, `TLSConfig`, `InstallDefaultTransport`, `httpsFailTransport`
- `internal/tlstrust/root_darwin.go` (~25 LOC) — `//go:build darwin` cached `RootCAs()`
- `internal/tlstrust/root_other.go` (~12 LOC) — `//go:build !darwin` no-op `RootCAs()`
- `internal/tlstrust/root_test.go` (~220 LOC) — PEM/dir/error/loopback HTTPS tests (runs on all OSes)
- `internal/platform/gcptls/gcptls.go` (~35 LOC) — `ClientOptions() ([]option.ClientOption, error)`
- `internal/platform/gcptls/gcptls_test.go` (~90 LOC) — loopback gRPC TLS handshake test with custom CA

**Modified files:**
- `scripts/check_boundaries.sh` (+1 LOC) — add `tlstrust` to `SHARED_PKGS`
- `cmd/ailang/main.go` (+3 LOC) — call `tlstrust.InstallDefaultTransport()` at startup
- `cmd/registry-validator/main.go` & `cmd/registry-validator/auth.go` (+10 LOC) — startup install + `gcptls.ClientOptions()`
- `internal/ops/storage/firestore/client.go` (+8 LOC) — pass `gcptls.ClientOptions()` to `firestore.NewClient`
- `internal/ops/pubsub/client.go` (+8 LOC) — pass `gcptls.ClientOptions()` to `pubsub.NewClient`
- `internal/ops/notify/secret_gcp.go` (+8 LOC) — pass `gcptls.ClientOptions()` to `secretmanager.NewClient`
- `internal/ops/cli/{coordinator_cloud_sshkey,coordinator_cloud_rotatingcred,coordinator_config_roll,trace}.go` (+32 LOC total) — pass `gcptls.ClientOptions()`
- `internal/ops/coordinator/instances_{http,sweep}.go` & `internal/ops/dispatch/cloudrun/dispatcher.go` (+24 LOC total) — pass `gcptls.ClientOptions()`
- `internal/platform/otel/sdk.go` (+20 LOC) — pass `gcptls.ClientOptions()` to `cloudTraceClientOptions()` and `otlptracehttp.WithTLSClientConfig`
- `internal/effects/net_proxy.go` (+15 LOC) — apply `tlstrust.TLSConfig(rt.pol.tlsClientConfig)`
- `internal/platform/streamws/streamws.go` (+10 LOC) — apply `tlstrust.TLSConfig(cfg.TLSClientConfig)`
- `internal/ops/executor/managed_agents/client.go` (+12 LOC) — apply `tlstrust.TLSConfig(nil)` on transport
- `internal/ai/ollama/idlereader.go` (+8 LOC) — apply `tlstrust.TLSConfig(nil)` on fallback transport
- `internal/ops/executor/extraenv.go` & `extraenv_test.go` (+35 LOC) — deny the 6 TLS CA env vars in `ValidateExtraEnv`

---

## Examples

### Example 1: `ailang messages` behind an Antigravity local HTTPS proxy on macOS

**Before:**
```bash
HTTPS_PROXY=http://127.0.0.1:57302 \
SSL_CERT_FILE=/var/folders/.../proxy_cert_2270017995.pem \
AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac \
  ailang messages list --unread
# Error: oauth2: Post "https://oauth2.googleapis.com/token": tls: failed to verify certificate: x509: "oauth2.googleapis.com" certificate is not trusted
```

**After:**
```bash
HTTPS_PROXY=http://127.0.0.1:57302 \
SSL_CERT_FILE=/var/folders/.../proxy_cert_2270017995.pem \
AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac \
  ailang messages list --unread
# store: gcp (Firestore, project ailang-multivac, via AILANG_STORAGE_MESSAGING)
# (both OAuth2 HTTPS and Firestore gRPC trust SystemCertPool + proxy_cert_*.pem)
```

### Example 2: Stale/broken `SSL_CERT_FILE` behavior (fail-loud vs offline safety)

```bash
# Offline compiler command: unaffected, zero stderr
SSL_CERT_FILE=/nonexistent/cert.pem ailang check examples/runnable/hello.ail
# (exit 0)

# Outbound HTTPS / GCP command: fails loudly with the real cause
SSL_CERT_FILE=/nonexistent/cert.pem ailang messages list --unread
# Error: ... SSL_CERT_FILE "/nonexistent/cert.pem": open /nonexistent/cert.pem: no such file or directory
```

---

## Success Criteria

- [ ] `internal/tlstrust` appends `SSL_CERT_FILE` / `SSL_CERT_DIR` onto `x509.SystemCertPool()` on `darwin`, preserving macOS Keychain trust.
- [ ] `ailang messages list/send` (OAuth2 HTTP + Firestore gRPC), `ailang publish`, and `ailang lock` succeed behind a macOS MITM HTTPS proxy with an ephemeral `SSL_CERT_FILE`.
- [ ] Custom HTTP/WS/OTLP transports (`net_proxy`, `streamws`, `managed_agents`, `ollama`, `otel`) honor `SSL_CERT_FILE` on `darwin` while preserving explicit caller/test `RootCAs`.
- [ ] Offline commands (`ailang --version`, `ailang check`, `ailang fmt`) succeed silently even when `SSL_CERT_FILE` is invalid; outbound TLS commands fail loudly naming `SSL_CERT_FILE`.
- [ ] `ValidateExtraEnv` rejects all 6 CA-override env vars (`SSL_CERT_FILE`, `SSL_CERT_DIR`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH`).
- [ ] `make check-boundaries`, `TestProxyAudit_Repo`, `-tags ailang_lang` build, full build, and all unit/integration tests pass.
- [ ] `docs/docs/reference/env-vars.md` (if applicable) notes darwin `SSL_CERT_FILE`/`SSL_CERT_DIR` support.

---

## Testing Strategy

**Unit tests (run on both Linux and macOS CI):**
- `internal/tlstrust/root_test.go`: tests `LoadRootCAsFromEnv` directly (OS-independent) for:
  - Both env vars unset → `(nil, nil)`
  - Valid single-cert and multi-cert PEM bundle in `SSL_CERT_FILE` → verifies cert signed by that CA
  - Valid `SSL_CERT_DIR` with colon-separated directories, subdirectories ignored, valid `.pem`/`.crt` files loaded
  - Nonexistent `SSL_CERT_FILE` → error naming `SSL_CERT_FILE` and path
  - Malformed / non-PEM `SSL_CERT_FILE` → error naming `SSL_CERT_FILE` and path
  - Nonexistent `SSL_CERT_DIR` → error naming `SSL_CERT_DIR`
  - `TLSConfig(existing)` with non-nil `existing.RootCAs` → returns `existing` untouched
  - `httpsFailTransport` rejects `https://` with load error and forwards `http://` to base
- `internal/ops/executor/extraenv_test.go`: asserts `ValidateExtraEnv` rejects all 6 TLS CA env vars (case-insensitive).

**Integration tests (loopback TLS, zero external network):**
- Loopback `httptest.NewTLSServer` (custom CA) verified via `tlstrust`-configured `http.Transport` and `effects.Net` / `streamws`.
- Loopback `grpc.NewServer(grpc.Creds(credentials.NewServerTLSFromCert(...)))` verified via `gcptls.ClientOptions()` with the custom CA loaded from a temp `SSL_CERT_FILE`.

**Manual testing (macOS):**
- Spin up a local MITM HTTPS proxy (or test inside an Antigravity session with `HTTPS_PROXY` + `SSL_CERT_FILE`) and run `ailang messages list --unread`, `ailang lock`, and `ailang check` with valid and invalid `SSL_CERT_FILE`.

---

## Deferred Decisions

The following are intentionally left open for the implementer:

- Exact error message wording for malformed/missing `SSL_CERT_FILE` / `SSL_CERT_DIR` (must name the env var and path) — agent may choose.
- Whether `internal/tlstrust` exports a `ResetForTest()` helper (or keeps it in `export_test.go`) — agent may choose.
- Exact file extensions / filtering inside `SSL_CERT_DIR` (reading all regular files vs. `.pem`/`.crt` filter; Go's `root_unix.go` reads all non-directory entries in `SSL_CERT_DIR` and ignores non-PEM files as long as at least one valid cert loads) — agent may follow Go's `root_unix.go` behavior.
- Adding a gatelint check for custom `http.Transport{TLSClientConfig: nil}` — human at review (tracked in Future Work).

---

## Non-Goals

**Not attempted in this feature:**
- **Windows `SSL_CERT_FILE` support** — Go on Windows uses the Windows cert store (`CryptoAPI`); no user report or macOS-proxy equivalent exists yet. Can be enabled later by broadening the build tag if needed.
- **`GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` / `CURL_CA_BUNDLE` / `NODE_EXTRA_CA_CERTS` as runtime inputs** — `SSL_CERT_FILE` and `SSL_CERT_DIR` are the universal OpenSSL/Go Unix standard set by Antigravity and every local proxy alongside tool-specific aliases.
- **Hot-reloading `SSL_CERT_FILE` mid-process** — CLI invocations are short-lived and long-lived daemons inherit their env at launch; startup caching via `sync.Once` matches Go's own `crypto/x509.systemRootsPool()`.
- **Disabling TLS verification (`InsecureSkipVerify`)** — never permitted.

---

## Timeline

**Day 1** (~6 hours):
- Phase 1 (`internal/tlstrust` + `cmd/ailang/main.go` + `scripts/check_boundaries.sh`)
- Phase 2 (`internal/platform/gcptls` + all GCP gRPC constructors + `internal/platform/otel`)
- Phase 3 (4 custom transports + `internal/ops/executor/extraenv.go`)

**Day 2** (~1–2 hours):
- Phase 4 (full test suite, `make check-boundaries`, `TestProxyAudit_Repo`, both binary builds, manual macOS proxy smoke test)

**Total: ~7–8 hours across 1–2 days**

---

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| `http.DefaultTransport` replacement breaks callers asserting `(*http.Transport)` | High | In the valid case, install a cloned `*http.Transport` (preserving concrete type). Only the invalid-`SSL_CERT_FILE` error case installs the `httpsFailTransport` wrapper, and both `idlereader.go` and `cloud.google.com/go/auth/httptransport` handle non-`*http.Transport` safely (verified in V5). |
| Calling `option.WithGRPCDialOption(grpc.WithTransportCredentials(...))` breaks `FIRESTORE_EMULATOR_HOST` | High | Verified in `cloud.google.com/go/firestore@v1.29.2/client.go:109-125`: emulator mode uses `option.WithGRPCConn(conn)`, which short-circuits `grpctransport.Dial` before `GRPCDialOpts`. Still skip `gcptls.ClientOptions()` when `FIRESTORE_EMULATOR_HOST` (or `PUBSUB_EMULATOR_HOST`) is set for belt-and-suspenders clarity. |
| Mutating a shared `*tls.Config` causes a data race across concurrent dials | Med | `tlstrust.TLSConfig` always clones `base` (or allocates a fresh `&tls.Config{RootCAs: pool}`) per call; the underlying `*x509.CertPool` is read-only after construction. |
| Semi-trusted benchmark/task `ExtraEnv` injects a malicious `SSL_CERT_FILE` | High | Close the existing `ValidateExtraEnv` omission in `internal/ops/executor/extraenv.go` in Phase 3 (D5), with unit tests covering all 6 CA-override env vars. |
| `ailang_lang` binary bloats with gRPC/GCP dependencies | High | Keep `internal/tlstrust` 100% stdlib-only and isolate `google.golang.org/grpc` + `google.golang.org/api/option` in `internal/platform/gcptls`. Verify `go build -tags ailang_lang ./cmd/ailang` and `make check-boundaries`. |

---

## Related Documents

**Implemented (directly inform this design):**
- [design_docs/implemented/v0_57_5/m-net-effect-proxy-boundary.md](../../implemented/v0_57_5/m-net-effect-proxy-boundary.md) — Egress proxy boundary (`HTTP(S)_PROXY` / `NO_PROXY`) and `proxyaudit` CI gate
- [design_docs/implemented/v0_50_0/m-executor-env-hardening.md](../../implemented/v0_50_0/m-executor-env-hardening.md) — `EnvPolicy` and `ValidateExtraEnv` operator-only environment boundaries

**Triage origin:**
- `remotes/origin/coordinator/task-00c47241:design_docs/planned/ailang-core-triage/darwin-ssl-cert-file-rootcas.md` — Initial triage report (recommended `design-doc`; this doc extends it with the Firestore/GCP gRPC transport surface, `otlptracehttp`, and the `ValidateExtraEnv` drift fix)

---

## References

- [Design Axioms](/docs/references/axioms)
- Go stdlib `crypto/x509/root_darwin.go`, `crypto/x509/root_unix.go`, `crypto/x509/cert_pool.go`
- `cloud.google.com/go/auth/internal/transport/cba.go` & `grpctransport/grpctransport.go`
- `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/client.go`

---

## Future Work

- Optional `gatelint` AST check flagging new production `&http.Transport{}` or `firestore.NewClient` / `pubsub.NewClient` sites that omit `tlstrust` / `gcptls`.
- Broadening `internal/tlstrust` build tag to Windows if a Windows local-proxy harness hits the same Go `CryptoAPI` behavior.

---

**Document created**: 2026-12-22
**Last updated**: 2026-12-22

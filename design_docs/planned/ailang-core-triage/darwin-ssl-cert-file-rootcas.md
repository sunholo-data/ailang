# Honor SSL_CERT_FILE for outbound HTTPS on darwin

- **Date**: 2026-06-18 (agent run; report environment: macOS harness with proxy CA in SSL_CERT_FILE)
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `SSL_CERT_FILE`, `RootCAs`, `SystemCertPool`, `certificate|trust` across design_docs/ (implemented + planned) — none found ruling on TLS trust bootstrap; no prior triage row for ssl/cert/tls/proxy. The nearest related doc is the egress-proxy boundary work (`m-net-effect-proxy-boundary`, referenced in `internal/ops/executor/managed_agents/client.go` comments), which governs Proxy but says nothing about root CAs.
- **Estimate**: ~20–30 lines in 1 new init/helper file for the core (mutate `http.DefaultTransport.TLSClientConfig.RootCAs` from `SSL_CERT_FILE` on darwin), but full coverage also touches every custom `&http.Transport{...}` constructor — see below, hence design-doc.

## Reason

The report is correct about the mechanism: on darwin, Go's `crypto/x509` root loading prefers the macOS Keychain (Security framework) and does not fold `SSL_CERT_FILE` into `SystemCertPool` the way the unix path does, so any harness that injects a proxy CA bundle via `SSL_CERT_FILE` gets `x509: certificate is not trusted` from ailang's HTTPS calls.

What the report under-counts is the blast radius of the one-line-style fix it proposes. Mutating only `http.DefaultTransport` covers a large share of call sites — everything built on `http.DefaultClient`/`DefaultTransport` (`internal/pkg/authority.go` `HTTPClient`, which is the registry publish/lock path; `cmd/ailang/messages_send.go` client with nil Transport; `internal/ops/notify/*`; `internal/ops/coordinator/shadow_merged.go`; dashboard tools in `cmd/ailang/`) — but **not** the first-party transports constructed fresh with no `TLSClientConfig` (nil ⇒ system roots ⇒ still fails):

- `internal/ops/executor/managed_agents/client.go` (`defaultHTTPClient`)
- `internal/ai/ollama/idlereader.go` (`streamTransportBase`)
- `internal/effects/net_proxy.go` (`directTransport`/`proxyTransport` when `pol.tlsClientConfig` is nil, i.e. production)
- `internal/platform/streamws` (nil `TLSClientConfig`)

So the fix is really: a small shared helper (e.g. an `internal/x509util`-style bootstrap that loads `SSL_CERT_FILE`, appends to a copy of `SystemCertPool`) plus either (a) a darwin-guarded `init` that patches `http.DefaultTransport`, or (b) wiring the helper into each transport constructor. Both are defensible; (a) is less invasive but silently leaves the custom transports broken, (b) is explicit but touches 4–5 files. That is row 3 ("more than one acceptable way") and row 5 (full coverage > 1 file).

Two constraints the design doc must carry:

1. **Security posture.** TLS trust-root overrides are security-sensitive. Note that `internal/ops/executor/envpolicy.go` already classifies `SSL_CERT_FILE`/`SSL_CERT_DIR` as operator-controlled `inheritExact` vars that a task *cannot* set (`ValidateExtraEnv`), so the trust override can only come from the host operator — the doc should state this invariant explicitly and keep it.
2. **Gate compatibility.** `internal/testutil/gatelint` `proxyaudit` requires every first-party production `http.Transport` to honor `ProxyFromEnvironment`; the helper/patch must not spawn transports that trip the gate (patching `http.DefaultTransport` in place does not).

Open decision for the doc: gate the behavior to `runtime.GOOS == "darwin"` (Linux Go already honors `SSL_CERT_FILE` natively) vs. load-and-append unconditionally; and whether a malformed `SSL_CERT_FILE` should fail loudly (per the repo's no-silent-fallbacks principle) or be ignored.

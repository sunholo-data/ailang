# std/net follows redirects unconditionally: no opt-out, no final URL in the response

- **Date**: 2026-12-30
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `redirect`, `followRedirects`, `finalUrl`, `httpRequestWith` across design_docs/ docs/ std/; nearest hits checked in full
- **Reporter**: seen on v1.8.0 (macOS) building the `page_watcher` web watcher (ailang-demos)

## Reason

`std/net` follows redirects by construction and exposes no control or provenance: `httpRequestWith`/`httpRequestBytesWith` (`internal/effects/net.go`, `NetHTTPRequestWith` / `NetHTTPRequestBytesWith`) share `buildSecureRequest` + `executeAndBuildResponse`, whose `http.Client` is always configured with `CheckRedirect: pol.checkRedirect(u.Host)` (net.go ~:569); `executeAndBuildResponse` then builds the fixed `HttpResponse` record (`std/net.ail:22` — only `status`, `headers`, `body`, `bodyBytes`, `ok`), so the final URL after any hops and the `Location` of an unfollowed 3xx are unreachable from AILANG. The report's security observation matches our own tests: per-hop re-authorization in `destinationPolicy.checkRedirect` (`internal/effects/net_authorize.go`) refuses all 10 bypass attempts — so this is a capability gap, not a safety hole: a program cannot apply its own redirect rule ("same host only") without forking a separate process with different `--net-allow-domains`, cannot record provenance (`finalUrl`), and cannot distinguish a permanent move (301/308) from a temporary one.

**No existing coverage**: `design_docs/planned/v1_1_0/m-net-request-timeout-sse-response.md` is the nearest parent (same builtins, same record) but rules only on per-request timeouts and the SSE response head — and it deliberately kept the `HttpResponse` record shape byte-identical for that change, which cuts both ways here. `serve-api-net-ssrf-surface-1522.md` rules on redirect-hop *enforcement* (what the runtime refuses), not on program-visible redirect control. Searching `redirect` / `followRedirects` / `finalUrl` across design_docs/ found no doc that rules on this ask.

## Why design-doc (rubric rows 3 and 4, then 5/6)

- **Row 3 — more than one acceptable way, in both asks.** (a) `followRedirects: bool` vs `maxRedirects: int` (or both; `maxRedirects: 0` ≈ off) — the report names both; (b) `finalUrl` as a new `HttpResponse` field vs a separate accessor function — the report names both. Which option record to extend and whether the field is additive-under-width-polymorphism or needs a twin function is exactly the decision someone could disagree with.
- **Row 4 — public std surface.** New option keys on the two `*With` builtins and a changed `HttpResponse` shape; `std/net` is `"experimental"` in `std/STABILITY.toml`, but the v1_1_0 precedent shows this surface is change-controlled (`make verify-stdlib` / `freeze-stdlib`, `check-stable-surface`), so the design must state the compatibility ruling explicitly.
- **Rows 5/6** — spans `internal/effects/net.go` + `std/net.ail` + goldens/tests; well past 2 lines / 1 file.

Security-relevant design point the doc must settle: with redirects off, `CheckRedirect` returning `http.ErrUseLastResponse` (or a hop cap) still routes through the same per-hop authorization hook, so the existing SSRF guarantees (net_scope_public_test.go) must be re-proven unchanged; and the doc must define where `finalUrl` comes from (`resp.Request.URL` vs echoed `Location`) for both followed and unfollowed 3xx.

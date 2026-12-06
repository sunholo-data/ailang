# std/net: per-request HTTP timeout — one process-wide `--net-timeout` cannot serve both minute-long and short calls

- **Date**: 2026-12-06
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `timeout` across `design_docs/` (hits were verification artifacts and the unrelated `m-net-effect-proxy-boundary.md` transport timers); `net-timeout|httpRequest` across `design_docs/` (hits: `m-eval-long-horizon-ple.md` — the source context, mentions only the 9 s Exec cap; `m-ai-decide-system-one-audit.md` — AI-effect deadline, not Net); `ailang-core-backlog.md` (no row); prior triage rows (`ai-deadline-and-named-test-roundtrip.md` explicitly cites std/net's bounded timeout as the contrast case for the AI effect — related, not a duplicate). none found ruling on a per-request Net timeout.
- **Report**: PLE long-horizon pilot / sunholo/mcp_client (ailang-packages PR #222). A long-horizon process mixes calls with very different expected durations — model steps (minutes), World workspace-exec (≤9 s), long-lane collect (up to 30 min) — so a single global `--net-timeout` (default 30 s, `internal/runner/handlers.go` `--net-timeout`) is either too short for long calls or too long to catch a hung short call.

Verified facts: `std/net.ail:136` (`httpRequest`) and `std/net.ail:179` (`httpRequestBytes`) take exactly four arguments; only bound is `ctx.Net.Timeout`. The timeout reaches the wire as `http.Client{Timeout: ctx.Net.Timeout}` at three sites in `internal/effects/net.go` (`httpGet`, `httpRequest`, `httpRequestBytes` — and the SSE/NDJSON stream path in `stream_sse.go`/`stream_ndjson.go` builds its own client). `NetError.Transport(string)` (`std/net.ail:16`) already carries timeout failures, so the error surface needs no new variant.

## Why design-doc, not direct-fix

**Row 3 — there is more than one acceptable way to do it.** The suggested shape is one of several: a five-arg `httpRequestWith(method, url, headers, body, opts)` wrapper, an options record threaded into all four functions, or a `Net`-effect runtime option set via a new effect op. Each is a defensible choice a reviewer could disagree with.

**Row 4 — public surface.** A new stdlib function means a new builtin (`_net_httpRequestOpts`-class name), a spec/registration entry, golden-type and consistency test updates (`internal/builtins/validator_test.go` already pins `_net_httpRequest`), and stdlib signature docs.

**Rows 5/6 — scope.** Well beyond 2 lines / 1 file: `std/net.ail` (wrapper + docs), `internal/builtins/net.go` (arg decoding for the opts record), `internal/effects/net.go` (per-request timeout at three client-construction sites), plus clamping policy.

## Open questions the design doc should rule on

1. **Clamp direction.** Per-request timeout must be `min(opts.timeoutMs, ctx.Net.Timeout)` so the capability ceiling still holds (capability limits weaken, never strengthen, inside a run). Report agrees; doc must pin it and its interaction with `requestContext` (`internal/effects/net_authorize.go`).
2. **Surface shape.** New `*With(...opts)` functions vs options record on existing names — the migration note at `std/net.ail:20` (v0.25.0 Err-type change) is precedent for how stdlib surface changes are documented.
3. **Coverage.** Does the option extend to `httpRequestBytes`, `httpGet`, and the SSE/NDJSON stream paths (which have their own stream timers per `m-net-effect-proxy-boundary.md`), or `httpRequest` only? Partial coverage recreates the same asymmetry the report complains about.
4. **Exactness.** Milliseconds-vs-duration semantics of `timeoutMs` and whether `Transport("context deadline exceeded")` is the guaranteed rendered error.

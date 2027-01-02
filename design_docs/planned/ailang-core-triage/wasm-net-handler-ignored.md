# WASM `Net` effect handler never called — net builtins bypass `effects.Registry`

- **Date**: 2027-01-02
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `SetEffectHandler`, `NetHTTPRequest`, `effect handler` across `design_docs/`; `docs/docs/guides/wasm-integration.md`; `design_docs/planned/ailang-core-backlog.md`; `design_docs/planned/v1_1_0/m-effect-handlers.md` (checked as nearest match — it is about Koka-style user-definable `handle ... with` in AILANG code, not the JS host-handler bridge; not coverage)
- **Estimate**: n/a (design-doc)

## Verified cause

Reproduction confirmed in code. `internal/builtins/net.go` registers all four request builtins with their Go implementations directly — `_net_httpRequest` → `Impl: effects.NetHTTPRequest` (net.go:37), `_net_httpRequestBytes` → `NetHTTPRequestBytes` (:108), `_net_httpRequestWith` → `NetHTTPRequestWith` (:179), `_net_httpRequestBytesWith` → `NetHTTPRequestBytesWith` (:243). The wasm bridge (`cmd/wasm/effects.go:91` `registerJSEffectHandler`) installs JS callbacks via `effects.RegisterOp` into `effects.Registry`, which is only reached through `effects.Call` (`internal/effects/ops.go`). The IO/FS/Stream builtins route through `effects.Call` (e.g. `internal/builtins/io.go:29`), which is why the report's `IO` control worked. Net never consults the registry, so a registered handler is silently dead code while the capability grant from `ailangSetEffectHandler` still succeeds.

## Why design-doc, not direct-fix

There is more than one acceptable remedy, and the report itself flags the decision (skill row 3/4 — this is a public-surface contract change spanning several files):

1. **Op-name contract.** `std/net.ail` implements `httpGet`/`httpPost` as wrappers over `httpRequest`, so the operation actually invoked is `httpRequest` (and `httpRequestWith`/`httpRequestBytesWith` for the other entry points). Either the JS handler contract honours the documented names (`web/README.md:221` lists `httpGet`, `httpPost`) via an alias map, or the README is corrected to name the real ops — two defensible answers, and pages written against the current README break one way or the other.
2. **Docs currently contradict each other.** `web/README.md:221` presents `Net` handlers as usable, while `docs/docs/guides/wasm-integration.md:111` already documents the opposite — "Net | Handlers are ignored, so `std/net` cannot be routed through `fetch`". Whichever way the fix goes, one of those documents is wrong today; the design doc must pick the intended contract and fix both.
3. **Double-gating risk needs a ruling, though the mechanism mostly exists.** `internal/builtins/invoke.go` (`InvokeEffect`) is the single capability/budget charge point and opens a budget charge scope, inside which a nested `effects.Call` checks capability only — so routing net through `effects.Call` should not double-charge budgets. But trace recording (`effects.Call` step 5) and the exact capability-error text a user sees on refusal ("no grant" path must keep failing) should be pinned in the doc, since `EnforcedEffects` puts `spec.Effect` first precisely so the capability error names the right effect.
4. **Companion fix:** `ailangSetEffectHandler` (`cmd/wasm/effects.go:521`) returns `success: true` for any effect/op name, including unknown ones. Whether to validate against the registry's known ops (and what the unknown set *is*, given the op-name decision in 1) follows from the same ruling.

The change spans `internal/builtins/net.go`, `cmd/wasm/effects.go`, `web/README.md`, `docs/docs/guides/wasm-integration.md`, plus wasm-side tests (handler-registered path returns the handler's answer with no network reach; no-handler-no-grant still refused).

## Related

- `design_docs/planned/v1_1_0/m-effect-handlers.md` — future in-language handlers; note its open question "does discharging `IO` bypass the capability check" is adjacent: whatever ruling is made here for JS host handlers should be recorded so the two handler models don't diverge.
- Existing JS-host-handler design precedent: `design_docs/implemented/v0_8_1/m-wasm-stream-bridge.md` (Stream handlers registered the same way and reached via `effects.Call` — net should match Stream's pattern).

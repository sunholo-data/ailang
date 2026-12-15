# Registry publish: hard-coded 5-min client timeout vs 4.5-min synchronous server pipeline (ailang_parse 0.72.0 fails to publish)

- **Date**: 2026-12-15
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `grep -ril publish design_docs/`, `timeout|async` in `ailang-core-backlog.md`, `publish.*timeout|publish.*async` across `design_docs/`, `upload timeout|5 min` in `ailang-core-triage/` — none found; nearest neighbours are `pkg-quality-smoke-output-and-staging.md` (pkg quality surfacing, not the upload path) and `verify-total-run-budget.md` (Z3 budgets, client-side). No existing doc rules on the publish request lifecycle.
- **Estimate**: n/a (design-doc)

## Why

The client timeout is hard-coded at `cmd/ailang/pkg_publish.go:234` — `pkg.HTTPClient("uploading to the registry", 5*time.Minute)` — with no flag or env override, while the server's `handlePublish` (`cmd/registry-validator/main.go`) does all of this synchronously inside one POST before answering:

1. **`runAilangCheck`** (`validate.go`): dep resolution + `ailang check --package .`, wall-capped at **200 s** (`checkWallCap`, `bounded.go` — explicitly tuned to stay under the 300 s Cloud Run request timeout).
2. **`runAilangVerify`**: `ailang verify --package .` (Z3), wall-capped at **120 s** (`verifyWallCap`).
3. **`InterfaceHashV2`** (`internal/pkg/hasher_v2.go`): loops the exported modules **sequentially**, spawning one `internal-dump-iface` subprocess per module (`BuildModuleIface`, `internal/pkg/iface_subprocess.go:82`), each re-loading the manifest and re-resolving the package from scratch. `PerModule` is 10 s; the declared `Overall: 60s` limit is a dead field — `lim.Overall` has zero references outside tests, so nothing bounds the step except 99 × PerModule. For ailang_parse@0.72.0 (99 exports) even ~2–3 s per subprocess is 3–5 minutes. **This is the dominant, growth-sensitive term**: +6 modules ≈ +12–18 s, which is exactly what tipped 0.72.0 over the edge after 0.71.0 landed at 4 m27 s.

The sum of the caps (200 + 120 + 990 s) is far above both the 300 s Cloud Run request timeout and the client's 300 s timeout, so **raising or exposing the client timeout alone cannot fix this** — the server would then hit Cloud Run's request deadline instead and the publisher would get a bare connection drop. Any fix must pick between (a) an async accept-then-poll publish protocol (status URL or poll `/pkg info`), (b) a configurable client timeout *plus* server-side headroom, and (c) shrinking the server pipeline — parallelising the per-module iface subprocesses (the loop in `hasher_v2.go` is trivially parallel and each iteration is independent) and/or making the v2 hash incremental/cached. These remedies are not independent: async also changes retry semantics and the immutability check ordering, and parallelising the iface step interacts with the RSS budget machinery in `bounded.go` (the caps exist because one heavy package OOM-killed the whole Cloud Run container, #1811). Three interacting acceptable remedies across client + server is row 3/4 territory, and it changes the public CLI surface — design-doc.

## The report's three questions

1. **Timeout knob / async**: confirmed — `5*time.Minute` literal at `cmd/ailang/pkg_publish.go:234`. But see above: the client knob alone is insufficient; the server pipeline must also fit inside Cloud Run's 300 s request timeout or the request lifecycle must become async. Both halves belong in one design.
2. **What 4+ minutes buys**: the sequential per-module `internal-dump-iface` subprocess loop in `InterfaceHashV2` (dominant, scales with export count), plus `ailang check --package` (up to 200 s) and `ailang verify --package` (up to 120 s). No step is parallelised; the v2 hash re-extracts every module even though the publisher just computed the same hash client-side (the server recomputes to detect skew — PUB005 — but a matching `X-Interface-Hash-V2` header from the same binary version could plausibly short-circuit the expensive recompute; that is a design decision, not a fix).
3. **Retry safety**: yes, by construction. Visibility requires `metadata.json` in GCS (`handlePublish` Step 11), and the immutability check (Step 4) probes that exact path with `Attrs` *before* doing any work — so a client-timed-out, half-processed request leaves no visible version (matches the observed `not found`). Two documented edges: (a) if the server finishes shortly after the client gives up, a retry gets HTTP 409 "already published (immutable)" — correct, the version is real and fully validated; (b) `updateIndex` is the last write, with 5 generation-conflict retries, and a failure there logs "package uploaded but index stale" — the version is readable by direct path but not in `index.json` until the next cache rebuild. Neither is a half-package.

## Unblock for the blocked release

Tag v0.72.0 is already pushed; until the design lands, the pragmatic unblock is a one-off publish via a local build with a longer client timeout (edit the literal, or a dev-only env override), which is safe because the server pipeline is idempotent-at-the-end (question 3).

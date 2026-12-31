# serve-api `--routes-only` still serves the auto `POST /api/<module>/<func>` alias for `@route` handlers, 500s and leaks the handler's argument shape

- **Date**: 2026-12-31
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `routes-only` in design_docs/, `RoutesOnly` in internal/, `noexpose`, `handleFunctionCall`, `loadedExportMember`, `isExposed`; also `m-serveapi-operator-surface.md` (the doc that introduced `--routes-only`)
- **Estimate**: omitted (design-doc)

Reproduced against this tree (`ailang serve-api --routes-only --no-introspection`, module with a
`@raw @route("POST", "/hook")` handler): `POST /hook` → 200, `POST /api/demo/webhook/handle` with
`{}` → **HTTP 500** with `"argument 1: record has no field: headers"` — the raw-request record is
built only on the route-table path, so the alias binds the parsed JSON body straight against the
handler's internal parameter shape and echoes it in the error. `@noexpose` alongside `@route` does
not remove the alias either — confirmed live, and by design (`filtering_test.go:34` records that
`@route` overrides `@noexpose`).

The mechanism is a gate-sharing bug, not a routing one. `loadedExportMember`
(`internal/apiserver/authorized_surface.go`) correctly treats a `RoutePath != ""` export as
"declared" under `--routes-only`, but `handleFunctionCall` (`internal/apiserver/handler.go`) uses
that same single gate (`isExposed`) for the `/api/` catch-all, then dispatches through
`callFunction` without `Raw: true` — that opt is only set on the route-table path (`handler.go:87`).
The engine error surfaces verbatim as the 500 body (`internal/apiserver/routes_dispatch.go:166`).

Rubric rows 3/4: there is more than one acceptable remedy, and this changes a public surface. The
reporter asks for a 404 **under `--routes-only`**, but the same alias exists without the flag
(`--mcp-connect-only` already narrows the catch-all this way — `connectOnlyHidden` is the precedent
to follow or consciously diverge from), and removing it in all modes would break callers that use
the alias today (the same breaking-change reasoning that produced D3 in
`design_docs/implemented/v0_46_0/m-serveapi-operator-surface.md`, which must be read first — its
"only the @route ones" acceptance line is the intent this bug violates, but it never ruled on the
alias). Second decision: where to scrub argument/field shapes from error replies — redact at the
500 write in `routes_dispatch.go`, change the engine error strings in `internal/eval`, or both —
since the same leak reaches every non-`@raw` handler's runtime failure, not just this path. The
narrow fix is ~3–5 lines in one file, but a design doc is needed to pin (a) alias-404 scope
(routes-only only vs everywhere), (b) whether `@noexpose`+`@route` should now hide the alias too,
and (c) the error-hygiene rule for HTTP error bodies. Cross-reference: `serve-api-static-security-headers.md`
and `serve-api-net-ssrf-surface-1522.md` are sibling serve-api hardening rows, not duplicates.

TRIAGE_FILE: design_docs/planned/ailang-core-triage/serve-api-routes-only-auto-alias-500-leak.md
RECOMMEND: design-doc

### Added — `serve-api` routes can require a verified caller and declare who may call them (2027-01-01)

- **`_auth` on `@route`:** the server checks the Bearer token with the service's `@mcp_token_verifier` and passes the
  caller to the function. No token or a rejected one is 401, a failing verifier is 503, and an `_auth` sent by the client is
  400. The function does not run in any of those cases. Without
  `--routes-only`, the automatic `/api/{module}/{function}` address has the same check.
- **`@access("public")` and `@access("handler")`:** say that anyone may call an export, or that it checks the request itself.
  `/api/_meta/modules` reports each export's class as `access`.
- **`--require-access`:** on any address, refuse to start while an export served over HTTP does not say who may call it.
  That includes loopback, because a service behind a reverse proxy listens there. It cannot be combined with `--watch`.

### Changed — `serve-api` warns about open endpoints and unlimited file or network access (2027-01-01)

On an address other than loopback, startup now names the exports that do not say who may call them. It also warns when `FS`
is granted without `AILANG_FS_SANDBOX`, and when `Net` is granted without `--net-allow-domains`. Nothing is refused
without `--require-access`.

With `--watch`, an edit that changes `_auth` or `@access` on a function now needs a restart. Until then every call
to that module is refused (503 over HTTP), because a reload does not recompute who may call it.

### Added — `embed.Engine.CheckCompiled` (2027-01-01)

A Go host that calls `InvalidateModule` can check, and refuse, source that the engine compiles on demand.

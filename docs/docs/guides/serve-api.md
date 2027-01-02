---
tier: experimental
reviewed: 2026-11-26
reviewBy: 2027-02-26
---

# Serve API Guide

Expose AILANG module exports as REST API endpoints, MCP tools, A2A agents, WebSocket bridges, or a React-backed web app via `ailang serve-api` and `ailang init web-app` (built on [Go Interop](./go-interop.md)).

```mermaid
flowchart LR
    Req["HTTP / MCP / A2A / WS Request"] --> Auth["Origin & Auth Gate\n(CORS allowlist, API key, OAuth Bearer)"]
    Auth --> Bind["Typed Arg Binder\n(@route, named JSON, @raw, @optional)"]
    Bind --> Caps["Effect Capabilities\n(--caps IO,FS,Net,AI,Stream)"]
    Caps --> Fn["AILANG Export (bytecode VM by default)"]
    Fn --> Out["Response Envelope\n(JSON, @nowrap, _body/_headers, Result status)"]
```

## Quick Start

| Command | Purpose |
|---|---|
| `ailang serve-api --port 8080 ./api/` | Serve exported functions from all `.ail` modules under `./api/` |
| `ailang serve-api --frontend ./ui ./api/` | Serve API and proxy non-`/api/` routes to Vite dev server |
| `ailang init web-app myproject` | Scaffold AILANG API + React/Vite/TypeScript full-stack project |

```bash
# Scaffold and run full-stack project
ailang init web-app myproject
cd myproject && (cd ui && npm install) && make dev
```

<details>
<summary>How <code>basePath</code> and module registration work</summary>

`serve-api` registers a module as a route only if its file lives under **basePath**. Starting from the directory of the path argument, `basePath` expands outward when a `module` header requires it (`./api/` with `module api/handlers` resolves to the parent directory), and never shrinks inward. Hosted packages (`module sunholo/<pkg>/<mod>`) must be served from a root that resolves their declared path (`cd` into the package root and run `ailang serve-api .`). Standard library modules (`std/*`) are never exposed as routes.

</details>

## Endpoints & Request/Response Format

Start the [web API demo](https://github.com/sunholo-data/ailang/tree/dev/examples/web_api_demo) from the repository root:

```bash
ailang serve-api --port 8080 examples/web_api_demo/api/
```

In another terminal, try both ways to call `add`. Each response has `"result":7`. The first `/api` is the server prefix. The module name `api/math` supplies the next two path segments.

```bash
curl 'http://localhost:8080/api/api/math/add?args=3&args=4'
curl -H 'Content-Type: application/json' -d '{"args":[3,4]}' http://localhost:8080/api/api/math/add
```

| Endpoint | Purpose |
|---|---|
| `GET /api/{module-path}/{func}` | Pass positional arguments as repeated `args` query parameters |
| `POST /api/{module-path}/{func}` | Call an export with a request body |
| `GET /api/_meta/modules` | List registered modules |
| `GET /api/_meta/modules/{module-path}` | Inspect exports, e.g. `/api/_meta/modules/api/math` |
| `GET /api/_meta/openapi.json` | OpenAPI 3.1 spec |
| `GET /api/_meta/docs` | Swagger UI |
| `GET /api/_meta/redoc` | ReDoc |
| `GET /api/_health` | Health check (`status`: `ok` \| `degraded`) |
| `GET /.well-known/agent-card.json` & `POST /a2a/` | A2A Agent Card & JSON-RPC (`--a2a`) |

### Calling Functions & Typed Parameter Binding

| Call style | Example body | Notes |
|---|---|---|
| **Named JSON** (recommended) | `{"path": "a.docx", "output_format": "blocks"}` | Matches exact or `snake_case` → `camelCase`; missing params zero-pad on `@route` |
| **Positional** | `{"args": [3, 4]}` | Takes precedence if `"args"` array is present |
| **Single / nullary** | `"Bob"` or empty body | Direct value for 1-arg functions; empty for 0-arg |
| **Multipart form** | `-F "file=@doc.pdf" -F n=21` | `bytes` for file parts; declared-type JSON parsing for fields |

<details>
<summary>Default envelope, typed-argument errors, and zero-value padding table</summary>

By default calls return `{"result": ..., "module": "...", "func": "...", "elapsed_ms": N}` (or `{"error": "...", "error_detail": {"code": ...}}` with router codes `ROUTE_NOT_FOUND`, `MODULE_NOT_LOADED`, `FUNCTION_NOT_FOUND`, `METHOD_NOT_ALLOWED`). Use `@nowrap` to omit the envelope (`X-Elapsed-Ms` stays in headers).

| Parameter Type | `@route` Zero Value | OpenAPI / MCP Schema |
|---|---|---|
| `string` | `""` | `{"type": "string"}` |
| `int` | `0` | `{"type": "integer"}` |
| `float` | `0.0` | `{"type": "number"}` |
| `bool` | `false` | `{"type": "boolean"}` |
| `[T]` / `array` | `[]` | `{"type": "array", ...}` |
| `record` / `Json` | `{}` | `{"type": "object"}` |

Fractional/out-of-range ints, non-finite floats, and mismatched record/list fields fail pre-dispatch (`HTTP 400` / MCP `isError` / JSON-RPC `-32602`). `--no-introspection` returns 404 on `/api/_meta/*` and `/api/_health` (paths remain reserved).

</details>

## Custom Routes, Headers & Binary Responses

| Annotation | Effect |
|---|---|
| `@route("METHOD", "/path")` | Custom path (`GET`, `POST`, `PUT`, `DELETE`, `PATCH`, `HEAD`, `OPTIONS`, `WS`) |
| `@raw` | Pass `{body, headers, method, path, query}` record instead of parsed args. Served only at its `@route` path |
| `@nowrap` | Return raw JSON without envelope; auto-unwraps JSON object/array strings; strips `_headers` field into HTTP headers |
| `@noexpose` | Hide from HTTP/OpenAPI/A2A/MCP (re-exposed if `@route` is present) |
| `@nomcp` | Hide from MCP `tools/list` & `tools/call` only (survives `@route`) |
| `_auth` parameter | The verified caller, `{subject, client_id, scopes}`; see [Who may call a route](#who-may-call-a-route) |
| `@access("public")` / `@access("handler")` | Anyone may call it / the function checks the request itself |
| `@verify(depth: N)` | Enable runtime contract checks (`requires`/`ensures`) |

```ailang
module docparse/api

import std/bytes (fromString, length as bytesLength)
import std/json (Json, encode, jo, kv, js, getString)

@nowrap
@route("GET", "/api/v1/health")
export pure func health() -> string = encode(jo([kv("status", js("healthy"))]))

@raw
@route("POST", "/webhooks/stripe")
export func handle(req: {body: string, headers: Json, method: string, path: string, query: Json}) -> string ! {IO} =
  match getString(req.headers, "Stripe-Signature") {
    Some(sig) => "verified (${sig}): ${req.body}",
    None => "missing Stripe-Signature"
  }

@route("POST", "/api/v1/upload")
export func processFile(file: bytes) -> {size: int} ! {IO} = {size: bytesLength(file)}

@route("GET", "/download")
export pure func download() -> {_body: bytes, _status: int, _headers: Json} =
  {_body: fromString("hello"), _status: 200,
   _headers: jo([kv("Content-Type", js("text/plain")),
                 kv("Content-Disposition", js("attachment; filename=hello.txt"))])}
```

Declare `_headers: Json` on non-`@raw` `@route` or MCP functions to read HTTP headers without advertising them in schemas. Return `Result[T, E]` to map `Ok(v)` → `200` (unwrapped) and `Err("msg")` → `400`, or `Err({_status: 404, message: "..."})` for custom HTTP status codes (and MCP `isError: true`).

## Who May Call a Route

Take the user from `_auth`, never from an ID parameter: a caller can put any ID in a request.

```ailang
module shop/api

import std/option (Option, Some, None)

type Caller = {subject: string, client_id: string, scopes: [string]}

-- Look the token up in your store, or check its signature. None rejects it.
@mcp_token_verifier
export pure func verifyToken(token: string) -> Option[Caller] =
  if token == "demo" then Some({subject: "alice", client_id: "web", scopes: []}) else None

@route("GET", "/me/orders")
export pure func myOrders(_auth: Caller) -> string = "orders for ${_auth.subject}"

@access("public")
@route("GET", "/status")
export pure func status() -> string = "up"
```

On a route that takes `_auth`, `serve-api` reads `Authorization: Bearer` and calls the one `@mcp_token_verifier`, which must return `Option[{subject: string, client_id: string, scopes: [string]}]`:

| Request | Response |
|---|---|
| No token, or the verifier returns `None` | `401`; the function does not run |
| The verifier fails, or takes more than 5 s | `503`; the function does not run |
| The client sends its own `_auth` (body, form or query) | `400` |
| Valid token | The function runs with the verified caller in `_auth` |

Without `--routes-only`, the automatic `/api/{module-path}/{func}` address has the same check. `_auth` does not work with `@raw`, `WS` routes or A2A. `_auth` says who is calling, not what they may see: your code still decides whether `alice` may read order 7.

On an address other than loopback, `serve-api` warns at startup about each export that does not say who may call it. `--require-access` refuses to start instead, on any address: a service behind a reverse proxy listens on loopback and is still public. It cannot be combined with `--watch`. An export says so in one of these ways, and `/api/_meta/modules` reports it as `access`:

| `access` | Declared by |
|---|---|
| `verified` | An `_auth` parameter |
| `public` | `@access("public")`, or `@mcp_auth("noauth")` on a `/mcp/connect/` tool |
| `handler` | `@access("handler")`, e.g. a webhook that checks a signature |
| `shared_key` | `--api-key-header` and `--api-key-env`. The key covers the service and names no user. It does not cover tools on `/mcp/connect/`, or routes under `/api/_` and `/.well-known/` |
| `undeclared` | Nothing. An `@mcp_ui_resource` page counts, because MCP serves it to anyone: add `@access("public")` |

It also warns when `FS` is granted without `AILANG_FS_SANDBOX`, and when `Net` is granted without `--net-allow-domains`.

With `--watch`, an edit that changes `_auth` or `@access` on a function needs a restart; until then every call to that module is refused (`503` over HTTP).

### One Address per Route

Without `--routes-only`, an exported function also answers at `/api/{module}/{function}`, even when it has a `@route`. With `--routes-only`, only the declared `@route` paths answer, and everything else is a 404.

When a function fails while running, the reply is a 500. On loopback it carries the engine's error text. On any other address it says only that the function failed, and the details are in the server log. A2A replies follow the same rule, but the log records only that the call failed, because it never holds what a caller sent. An `Err(...)` that your function returns is always sent as you wrote it.

## Capabilities & Security

By default `serve-api` runs only pure functions. Grant capabilities explicitly with `--caps`; `--caps` gates execution, not endpoint/tool discovery.

| Flag / Setting | Behavior |
|---|---|
| `--caps IO,Clock` | Grant IO and Clock server-wide. For all capability names, run `ailang serve-api --help` |
| `--ai MODEL` / `--ai-stub` | Model for `AI` effect (`models.yml` or prefix) or stub handler |
| `--net-allow-domains L` / `--stream-allow-domains L` | Hosts Net / Stream may reach (`host`, `host:PORT`, `*.example.com`; comma-separated). Default: any public host. Same flags and setup as `ailang run`; serve-api's http/localhost/metadata defaults stay on, but with an allowlist set those destinations must be listed too |
| `--net-timeout D` / `--net-max-bytes N` | Per-request Net timeout (default `30s`) and response-body cap (default 5 MB), as in `ailang run` |
| `! {Net[scope=public]}` | Blocks loopback, link-local (`169.254.169.254`), and private IPs at connect time (redirect hops are always checked) |
| `--api-key-header H --api-key-env VAR` | Require header or `Authorization: Bearer`; bypasses `/api/_health`, `/api/_meta/*`, MCP, A2A |
| `--require-access` | Refuse to start while an export served over HTTP does not say who may call it ([details](#who-may-call-a-route)) |
| `--bind ADDR` | Defaults to `127.0.0.1` (`0.0.0.0` when `PORT` env is set); binds before printing startup banner |
| `--cors` / `--cors-origin ORIGIN` | Default off; `--cors-origin` enforces allowlist and returns **403** pre-dispatch on unlisted non-GET/HEAD `Origin`s |
| `--static DIR` / `--static-cache` | Serves static assets with `X-Frame-Options: DENY`, `CSP: frame-ancestors 'none'`, `nosniff`, `no-referrer` (override via `--static-header`) |
| `AILANG_SERVE_API_ALLOW_DROPS=1` | Escape hatch for dropped `@route` modules (fatal by default; marks `/api/_health` `degraded`) |

## MCP (Model Context Protocol) & Directory Connectors

Serve exported functions as MCP tools via stdio (`--mcp`) or HTTP (`--mcp-http` → `/mcp/`).

Local imports can add tools by default. To expose only a wrapper's tools, run
`ailang serve-api --mcp --mcp-entry-only --no-feedback-tool wrapper.ail`.
The wrapper can still call its dependencies. A directory argument selects all
discovered modules under it. The entry filter applies to MCP tools only.
HTTP routes, MCP resources and the built-in feedback tool have separate controls.

```bash
# Stdio (IDE) or HTTP with directory-ready identity
ailang serve-api --mcp --routes-only --no-feedback-tool ./api/
ailang serve-api --mcp-http --server-info "name=parse,title=AILANG Parse,version=1.0.0" ./api/
```

| Feature / Annotation | Behavior |
|---|---|
| `@mcp_name("name")` | Override auto tool name (`^[a-zA-Z0-9_-]{1,64}$`) |
| `@mcp_title("Title")` | Display title required by Anthropic/OpenAI directories |
| `@mcp_hints("readOnly", ...)` | Explicit booleans from `readOnly`, `destructive`, `idempotent`, `openWorld` (absent = `false`; empty `! {}` infers read-only) |
| `@optional("p1", ...)` | Drops params from `required`; binds zero value when absent/null (required params otherwise error pre-call) |
| `@mcp_auth("oauth2")` | Gates `/mcp/connect/` behind Bearer token (`401` + `WWW-Authenticate` + `_meta["mcp/www_authenticate"]`); requires `--oauth-issuer` + `@mcp_token_verifier` |
| `@mcp_token_verifier` | `(token: string) -> bool` or `-> Option[{subject: string, client_id: string, scopes: [string]}]`; 5 s / 32 in-flight fail-closed (`503`) |
| `@mcp_secret("p")` / `@mcp_agent_only` | Hide param or whole tool from `/mcp/connect/` while keeping `/mcp/` intact |
| `--mcp-connect-only` | Disables `/mcp/`, gates every `/mcp/connect/` tool unless `@mcp_auth("noauth")`, restricts HTTP to `@nomcp` |
| `_auth` parameter | `{subject, client_id, scopes}` bound from verified identity; exposes the tool **only** on `/mcp/connect/`, and over HTTP if it also has [`@route`](#who-may-call-a-route) (use with `--mcp-subject-rpm N`) |
| `@mcp_file("file")` | Binds ChatGPT host files (`OpenAIFile` 4-string record) via `_meta["openai/fileParams"]` |
| `@mcp_ui_resource` / `@mcp_ui` / `@mcp_app_only` | Serves `ui://` MCP Apps HTML widgets (`mimeType: "text/html;profile=mcp-app"`, CSP `connectDomains`) |

```ailang sketch
-- Key from the argument, else Authorization: Bearer, else X-API-Key
@optional("apiKey")
export func whoami(apiKey: string, _headers: Json) -> string { ... }
```

```ailang
import std/clock (now)

@mcp_title("Current time")
@mcp_hints("readOnly", "openWorld")
export func currentTime() -> int ! {Clock} = now()
```

See [MCP Connectors](./mcp-connectors.md) for end-to-end OAuth (`sunholo/mcp_oauth`), `sunholo/mcp_files`, `ailang mcp check --target both`, and directory submission.

## A2A (Agent-to-Agent Protocol)

Enable A2A with `--a2a` (`GET /.well-known/agent-card.json`, `POST /a2a/`). Add `--a2a-message <export>` for text-driven agents (`string -> string`), which exposes `message/send`, `message/stream` (SSE with 15 s heartbeats), and `tasks/get` (and inherits `--mcp-connect-only` Bearer auth).

```bash
ailang serve-api --a2a --a2a-message reply --server-info "name=echo,title=Echo agent" \
  examples/runnable/serve_api_a2a_message.ail
```

## WebSocket Routes & Bridge

`@route("WS", "/path")` upgrades to WebSocket and runs the handler once per connection (`--caps Stream`, `--ws-max-sessions`, `--ws-queue-frames`, `--stream-max-message`, `--stream-credential host=source`).

```ailang
import std/stream (connect, disconnect, StreamConn)
import std/stream/bridge (bridge, BridgeFrame, Verdict, Forward, Drop, UpBin, UpstreamClosed)
import std/result (Ok, Err)

pure func muteAudio(n: int, f: BridgeFrame) -> (int, Verdict) =
  match f { UpBin(_) => (n + 1, Drop), _ => (n, Forward) }

@route("WS", "/live")
export func live(client: StreamConn) -> unit ! {Stream} {
  match connect("wss://upstream.example/ws", { headers: [] }) {
    Ok(up) => match bridge(client, up, 0, muteAudio) {
      (_, UpstreamClosed(_, _)) => disconnect(client),
      _ => ()
    },
    Err(_) => disconnect(client)
  }
}
```

```ailang sketch
@route("WS", "/live")
export func live(client: StreamConn, req: {path: string, headers: [{name: string, value: string}]}) -> unit ! {Stream} = ...
```

Use `--ws-pass-header Name` to forward safe non-credential headers into `req.headers`, and `--ws-decision-log` for payload-free per-frame JSON logs. Full example: [`examples/serveapi_ws_bridge.ail`](https://github.com/sunholo-data/ailang/blob/dev/examples/serveapi_ws_bridge.ail).

## Embedding, Concurrency & Structured Logging

Each HTTP request runs on a [bytecode VM](/docs/guides/bytecode-vm) of its own by default. Requests share the compiled program and its top-level values, which are computed once. The deprecated `--evaluator` flag runs requests on the evaluator instead.

Arguments must match the types that the function declares. A whole number is accepted for a `float`, and extra record fields are ignored. A missing field or a value of another type is an error that names the argument.

For hot reload during development, pass `--watch` (200 ms debounce). It reloads the changed module and the modules that import it. Errors keep the previous working module live, and a request that is running finishes on the version it began with.

- **Structured stderr logs**: `Debug.log` lines containing a bare JSON object print verbatim for Cloud Logging `jsonPayload` (`--log-level` filters by `severity`); `Debug.check` failures emit `severity: "ERROR"`.
- **Testing concurrency**: `./tools/test-concurrency.sh examples/web_api_demo/api/` (redirect server output to a file with `> /tmp/server.log 2>&1 &` rather than `2>&1 | tee`).
- **Go embedding (`serveapi` / `serveapi/protocol`)**: Mount session-scoped MCP and A2A handlers onto an existing Go `http.ServeMux` via `serveapi.New(serveapi.Config{...}).Mount(mux)`, or return `protocol.JSONRPCError` from `Invoker.Invoke` for typed JSON-RPC errors.

## CLI Reference

Put all flags before the first file or directory. Run `ailang serve-api --help` for the options in your installed version.

```bash
ailang serve-api --routes-only --verify-contracts ./api/
```

This serves only `@route` exports over HTTP and checks `requires` and `ensures` at runtime. For MCP, `--no-feedback-tool` removes the built-in `submit_feedback` tool.

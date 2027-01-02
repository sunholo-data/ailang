### Fixed — `serve-api` takes request headers and `@raw` requests only from the HTTP request (2027-01-02)

- **`@raw` functions** are served only at their `@route` path, as documented. They are no longer MCP tools or A2A skills. One
  without `@route` is not served, and startup says so.
- **`_headers` over A2A** is now bound from the HTTP request, as it is for routes and MCP tools. A value sent by the client is
  ignored.
- **`--a2a-message`** refuses a handler that is `@raw` or whose parameter is `_headers`.
- Handlers no longer see `X-Ailang-Mcp-*` headers sent by a client. `serve-api` uses those names itself.

Upgrade a service that uses `--a2a` or `--mcp-http` with `@raw` functions, or `--a2a` with functions that read `_headers`, or
any service with a `@raw` function that has no `@route`.

An MCP tool that shared its name with a `@raw` function in another module loses its module prefix (`b_submit` becomes
`submit`). Use `@mcp_name` to fix a tool's name.

### Fixed — `serve-api` refuses an MCP request it cannot read in exactly one way (2027-01-01)

- **Requests:** on `/mcp/connect/`, when the service has tools that need a sign-in, a body with a repeated JSON-RPC field, a
  field spelled in another letter case, or a field of the wrong type is now a 400. So is a batch of more than 1,000 messages.
  Other well-formed requests, batches included, are unaffected.
- **Tools behind `@mcp_auth("oauth2")` or `--mcp-connect-only`** now also check, when they run, that the sign-in check
  admitted the request. Upgrade any service that uses either.
- **Go embedders:** the `serveapi/protocol/mcphttp` handler has both changes. `protocol.ToolCalls` now returns an error and
  `protocol.ToolCallNames` is removed.

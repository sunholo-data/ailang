### Fixed — `serve-api --routes-only` serves each function at its `@route` path alone (2027-01-01)

- **Automatic addresses:** with `--routes-only`, a `@route` function also answered at `/api/{module}/{function}`. That address
  is now a 404, the same as any unknown route.
- **`@raw` functions** no longer have an automatic address in any mode. It could not build the request record they take.
- **Not-found replies** list only functions the caller can reach, so a `@noexpose` name no longer appears there.

### Changed — `serve-api` does not send engine error text from a public address (2027-01-01)

On an address other than loopback, a function that fails while running now answers HTTP and A2A calls with a general message.
The engine's text, which can name argument types, record fields and source positions, goes to the server log for
HTTP calls. The A2A log still records only that a call failed, never its content. Error codes such as `RT001` are still returned, and so is any `Err(...)` the function returns. Loopback servers and MCP tools are unchanged.

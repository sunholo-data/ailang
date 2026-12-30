### Fixed — `serve-api` warns when imports add MCP tools (2026-12-30)

Startup now names imported modules that contribute tools outside the requested
files or directories. Existing tools stay available. Use `@nomcp` to hide an
export from MCP while keeping its HTTP route. [#2924](https://github.com/sunholo-data/ailang/issues/2924)

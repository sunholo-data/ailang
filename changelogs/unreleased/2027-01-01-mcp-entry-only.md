### Fixed

- `ailang serve-api --mcp-entry-only` lets wrapper modules use imports without registering their dependencies as MCP tools. Works with `--mcp` and `--mcp-http` and preserves existing defaults (#2924).

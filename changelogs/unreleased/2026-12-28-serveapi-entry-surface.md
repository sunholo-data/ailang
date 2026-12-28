### Breaking — `serve-api` exposes entry modules only by default (restore legacy closure with `--include-imports`) (2026-12-28)

`ailang serve-api` now projects only **entry modules** (files named on the command line or living under named directories) onto its auto-generated surfaces — MCP `tools/list`, MCP `ailang://meta/modules`, HTTP `/api/{module}/{func}`, OpenAPI `/api/_meta/openapi.json`, A2A `/.well-known/agent.json`, and `/api/_meta/modules`. Previously, single-file mode (`ailang serve-api --mcp wrapper.ail`) exposed every local library module reached via `import`, leaking internal secret-taking helpers as callable tools and HTTP endpoints.

- Imported local dependency modules still load and remain callable internally by entry modules.
- Explicit `@route(...)` and `@mcp_token_verifier` declarations inside dependencies remain active.
- Opt individual dependency exports into MCP with the new `@mcp` parameterless annotation (`@mcp` + `@nomcp` on the same export is a startup error), promote whole dependency modules to MCP with repeatable `--mcp-include <module>` (fails loudly if unmatched), or restore the full pre-v1.8 import-closure projection across all surfaces with `--include-imports` (logs a startup `WARN`).
- Startup logs now tag registered modules as `[entry]` or `[dependency]` and summarize unexposed dependency modules with opt-in hints.

Design doc: [`design_docs/planned/v1_6_0/m-serveapi-entry-surface.md`](../../design_docs/planned/v1_6_0/m-serveapi-entry-surface.md).

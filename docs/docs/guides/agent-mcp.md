---
title: Hosted Docs MCP
description: Query versioned AILANG docs, stdlib signatures, examples, prompts, and benchmarks via mcp.ailang.sunholo.com.
reviewed: 2026-12-30
reviewBy: 2027-03-30
---

# Hosted Docs MCP — Live AILANG Knowledge for Coding Agents

`mcp.ailang.sunholo.com` is a public, anonymous [Model Context Protocol](https://modelcontextprotocol.io/) server exposing **22 typed tools** (21 read-only query tools + `submit_feedback`) so coding agents can query AILANG docs, stdlib signatures, examples, prompts, design docs, and benchmarks as structured JSON instead of scraping markdown.

> **Hosted knowledge vs. local execution.** AILANG uses two distinct MCP surfaces:
> - **Hosted Docs MCP (`mcp.ailang.sunholo.com`)** — read-only versioned reference data (plus `submit_feedback`). Public, no install, **cannot execute your code**.
> - **Local Execution MCP ([`ailang_bootstrap`](https://github.com/sunholo-data/ailang_bootstrap) / World)** — wraps a local `ailang` binary for `ailang_check` and `ailang_run`. See [Getting Started → MCP Servers](/docs/guides/getting-started#-mcp-servers) and [For AI Agents](/docs/start-here/for-ai-agents#agent-task-routing-table).

## Connecting

Use the one-click deeplinks on [the landing page](/) (Claude Desktop, Cursor, Cline) or add the `streamable-http` endpoint to your MCP config (e.g. `~/Library/Application Support/Claude/claude_desktop_config.json` on macOS or `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "ailang-docs": {
      "url": "https://mcp.ailang.sunholo.com/mcp/",
      "transport": "streamable-http"
    }
  }
}
```

## Tool Catalog

All tools return JSON. Version-scoped tools accept an optional `for_version` (`""` or `"latest"` resolves to the server's release) and wrap responses in `{served_for, data}` so clients can detect cross-version drift. Unknown versions return an explicit `unknown_version` error (`isError: true`) rather than downgrading silently.

### Onboarding & setup (unscoped)

| Tool | Purpose |
|---|---|
| `onboarding_guide` | Step-by-step workflow and common AILANG syntax pitfalls (`role`: `"agent"`, `"developer"`, or `""` for both) |
| `install_guide` | Harness-aware install commands and MCP config (`claude-code`, `gemini-cli`, `codex-cli`, `manual`, `build-from-source`) |

### Language reference (version-scoped)

| Tool | Purpose |
|---|---|
| `ailang_versions` | List all AILANG versions the server can answer for |
| `prompt_get` | Fetch the canonical teaching prompt (`kind`: `""` for full, `"agent"`, or `"devtools"`) |
| `stdlib_modules` | All stdlib modules with one-line summaries and export counts |
| `stdlib_module` | Full exports, type signatures, and docstrings for one module |
| `stdlib_search` | Find stdlib functions by name, signature, or keyword (top 20) |
| `effects_catalog` | Declared effects with capability mappings and introduction versions |
| `limitations_list` | Known design limitations, optionally filtered by `category` |

### Examples, docs & navigation (version-scoped)

| Tool | Purpose |
|---|---|
| `examples_list` | Release manifest examples filtered by comma-separated `features` tags and `status` (default `working`; max 50 + `total`) |
| `example_get` | Full `.ail` source of one example at the release tag (e.g. `runnable/hello.ail`) |
| `example_for_concept` | Up to 5 best-fit examples for a concept query |
| `docs_nav` | Site navigation tree as JSON |
| `docs_search` | Case-insensitive search across docs titles and bodies (top 10 with headings and excerpts) |

### Design, roadmap, changelog & benchmarks (unscoped)

| Tool | Purpose |
|---|---|
| `changelog_for_version` | Added, changed, fixed, and breaking entries for a release |
| `design_docs_list` | Design docs (`slug`, `title`, `state`, `version`) filtered by `state` (`planned`, `implemented`, `rejected`) and `version` (max 200) |
| `design_doc` | Markdown for one design doc by `slug`, read live from `dev` (clipped at 30,000 chars) |
| `roadmap` | Generated site roadmap markdown, read live from `dev` |
| `benchmarks_list` | Benchmark suites and runs (optional `since_version`) |
| `benchmarks_for_model` | Pass/fail breakdown and cost for a model |
| `benchmarks_compare` | Side-by-side pass rate, runs, cost, and failure categories for `model_a` vs `model_b` |

### Public feedback (write tool)

| Tool | Purpose |
|---|---|
| `submit_feedback` | Queue an anonymous `bug`, `feature`, `docs`, or `limitation` report into `public-feedback` |

`submit_feedback` is rate-limited per client IP (rightmost `X-Forwarded-For` on Cloud Run): **5 requests/min, burst 3** by default (`AILANG_RATELIMIT_RPM`, `AILANG_RATELIMIT_BURST`; `0` disables). Exceeding the cap returns `{"error": "rate_limited", ...}` with `isError: true` and no Firestore write. Read tools are unthrottled.

## Versioning, Caps & Source

- **Snapshot + live hybrid**: Each Cloud Run image bakes a versioned JSON snapshot (`tools/build-snapshot/`) for prompts, stdlib, docs search, changelogs, and benchmarks. `examples_list`/`example_get` fetch `examples/` at the release tag, while `design_doc`/`roadmap` fetch `dev` from `raw.githubusercontent.com/sunholo-data/ailang` over validated `[A-Za-z0-9._/-]` paths (no `..`). Offline CLI commands (`ailang docs`, `ailang prompt`) never invoke live-fetch tools.
- **Runtime flags**: Runs `ailang serve-api --mcp-http --routes-only --caps FS,Env,Net`. `--routes-only` exposes only `@mcp_name`/`@route` exports plus the Go-side `submit_feedback` built-in (disable with `--no-feedback-tool` when self-hosting).
- **Source**: All 21 read tools are written in AILANG under [`mcp_tools/`](https://github.com/sunholo-data/ailang/tree/dev/mcp_tools) on top of [`internal/apiserver/mcp.go`](https://github.com/sunholo-data/ailang/blob/dev/internal/apiserver/mcp.go).

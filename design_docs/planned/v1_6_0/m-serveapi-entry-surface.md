# M-SERVEAPI-ENTRY-SURFACE: serve-api exposes what the operator named

**Status**: Planned
**Target**: v1.6.0
**Priority**: P1 (security-relevant default of the operator-surface doctrine; a user hit it in production and shipped a 56-annotation workaround)
**Estimated**: 3 days
**Dependencies**: None (builds on M-SERVEAPI-UNIFY's single-write-site `registerModule`, v0.10.12; extends M-SERVEAPI-OPERATOR-SURFACE's "the surface is the operator's choice", v0.46.0)

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No evaluation change. Surface membership becomes a pure function of the command line + module graph (it was deterministic, only wrong) |
| A2: Replayability | 0 | No trace-format change |
| A3: Effect Legibility | 0 | No effect-row change |
| A4: Explicit Authority | +1 | Nothing is callable that the operator did not name or the author did not annotate. A tool that takes a client secret is no longer offered to a model merely because a wrapper imported its module |
| A5: Bounded Verification | 0 | — |
| A6: Safe Concurrency | 0 | Registration is still single-threaded boot time |
| A7: Machines First | +1 | `tools/list`, OpenAPI, A2A card and introspection advertise exactly what is callable. A model no longer sees ~34 phantom tools, including secret-taking ones, next to the 22 real ones |
| A8: Minimal Syntax | 0 | One parameterless annotation `@mcp`, the exact mirror of the existing `@nomcp`; two CLI flags |
| A9: Cost Visibility | 0 | — |
| A10: Composability | +1 | Classification is computed once at the existing single write site (`registerModule`) and every projection consumer reads the same `ModuleInfo` field — no parallel maps, no per-surface re-derivation |
| A11: Structured Failure | +1 | `@mcp`+`@nomcp` on one export, an unknown `--mcp-include` target, and suppressed-import surface are all loud: registration error or a startup line naming each module and export count — never a silent drop |
| A12: System Boundary | +1 | The serve-api boundary becomes explicit: entry modules (named on the command line) vs dependency modules (reached by import resolution). The escape hatch is a flag, not an accident |

**Net Score: +5** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): No implicit nondeterminism introduced
- [x] A3 (Effects): No hidden side effects
- [x] A4 (Authority): No ambient access granted — the change *removes* accidental authority
- [x] A7 (Machines First): The change removes misleading machine-read surface

## Problem Statement

### The report (user, v1.5.0-dirty, macOS)

> `ailang serve-api --mcp mcp.ail` lists the exports of every module mcp.ail imports, not just its own. We wrote mcp.ail as a wrapper so that tools read the client secret from Env and a model never handles it. In fact tools/list also offered the library underneath: getStats(cfg: {clientId, clientSecret, issuer}), buildBasicAuth(clientId, clientSecret), signHook(secret, ...) and about 30 more. Nothing warned us; a test that counted tools found it.

The workaround: `@nomcp` on every export of every imported module — 56 tools down to 22. It works, but is forget-per-export, and an app cannot annotate a dependency it does not own.

### Reproduced and measured (2026-12-23, installed v1.4.1 binary; source path confirmed identical on v1.5.0-dirty — see Verification Log V1, V4)

Fixture: `mcp.ail` (module `mcp`, imports `lib`) + `lib.ail` (module `lib`, three exports, one taking `clientSecret`).

```
$ ailang serve-api --mcp mcp.ail        # tools/list:
buildBasicAuth(clientId, clientSecret)   <- lib export, secret as a client param
getStats(cfg: {clientId, clientSecret, issuer})
hello(...)                               <- intended
signHook(secret, payload)                <- lib export
toolListStats(...)                       <- intended
```

The same is true on **every** auto-generated surface, not just MCP:

```
$ curl -s -X POST .../api/lib/buildBasicAuth -d '{"args":["u","p"]}'
{"result":"basic","module":"lib","func":"buildBasicAuth","elapsed_ms":0}

$ curl -s .../api/_meta/openapi.json   → paths:
['/api/lib/buildBasicAuth', '/api/lib/getStats', '/api/lib/signHook',
 '/api/mcp/hello', '/api/mcp/toolListStats', ...]
```

`POST /api/lib/getStats` is a live HTTP endpoint; the OpenAPI spec advertises it; the A2A card and `/api/_meta/modules` enumerate it; the MCP `resources/list` module inventory (`metaModulesView`, `mcp_meta_resource.go:55`) exposes it too. The MCP complaint is the loudest instance of a **surface-class bug**: serve-api projects *every under-basePath module the loader discovered*, not what the operator named.

### Root cause (read from the code, not inferred)

- `LoadModules` → `loadFile(path)` compiles the one named file; `pipeline.RunWithContext` returns `result.Modules` = **the file plus every transitively imported local module**; `loadFile` calls `registerModule` for *each* (`server.go:399-405`).
- `registerModule` (`module_entry.go:32`) has exactly one filter: under-basePath. A same-project import (the wrapper's library, under the cwd-derived basePath) passes it and lands in `s.modules` indistinguishable from the named file. There is no field anywhere recording "the operator named this file" (V5).
- Every surface then enumerates `s.modules` with no class distinction: MCP tools (`mcp.go:123`), HTTP dispatch (`handler.go:71-78`), OpenAPI (`openapi.go:165`), A2A card (`a2a.go:43-45`), introspection (`meta.go:48`), MCP resources (`mcp_meta_resource.go:55`).
- Stdlib is exempt (M-SERVEAPI-OPERATOR-SURFACE D4, `isStdlibModule`) and `pkg/` deps land outside basePath and are dropped (V15, V17) — so the leak class is precisely: **local same-project modules reached only via import**.

### Impact

- **Security**: tools/endpoints that take secrets as client-supplied parameters are offered to models and HTTP callers — the exact thing the documented wrapper pattern (`docs/docs/guides/mcp-connectors.md`) exists to prevent. Nothing warns; discovery is by accident (a tool-count test).
- **Surface honesty**: the operator's mental model "serve this file" silently means "serve this file's entire import closure". The project's own doctrine (M-SERVEAPI-OPERATOR-SURFACE: "what serve-api exposes is the operator's choice"; "what is listed is what is callable") is violated by construction in single-file mode.
- **Tool quality**: 34 phantom tools next to 22 real ones cost every connected client context and invite tool confusion.

## Goals

**Primary Goal:** serve-api's every auto-generated surface (MCP tools both mounts + stdio, MCP resources, HTTP endpoints, OpenAPI, A2A, introspection) projects exactly the modules the operator named on the command line — imported modules become opt-in.

**Success Metrics (each is a DONE WHEN, verified with a fresh binary on the fixture above):**
- `ailang serve-api --mcp mcp.ail` → `tools/list` returns **exactly** `[hello, toolListStats]`; no `@nomcp` anywhere.
- Same fixture, HTTP mode: `/api/lib/*` → 404; `openapi.json` and `/api/_meta/modules` list no `lib` paths; the startup banner prints one line naming `lib` as an unexposed dependency.
- `@mcp` on `lib.signHook` alone → `tools/list` = `[hello, toolListStats, signHook]`; HTTP still 404s `/api/lib/*`.
- `--mcp-include lib` → `lib`'s exports are tools again.
- `--include-imports` → legacy behavior restored: all five tools + `/api/lib/*` endpoints, plus a WARN line naming `lib` and each other dependency module actually served.
- A `@route`-bearing dependency module's custom path still answers (explicit route beats classification).
- `@mcp` and `@nomcp` on the same export → serve-api refuses to start, error naming module and function.
- `--mcp-include nosuchmodule` → serve-api refuses to start (no silent ignore).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1. Entry rule: a module is an **entry module** iff its file was named on the command line or lives under a named directory; everything else that registers is a **dependency module**. Computed once in `registerModule` (the sole write site) into `ModuleInfo.Entry` | Defines the served surface for every mode. Directory mode is unaffected when basePath == the named dir (everything under it is entry); only the rare outward-moved basePath (module headers) reclassifies outer-ring siblings | agent (recorded for Mark) | design | med |
| D2. Default flip: entry-only projection on **all** auto-generated surfaces, with `@route` and `@mcp_token_verifier` explicitly exempt (an explicit route/verifier is a deliberate author act, like `@route` overriding `@noexpose`) | Fixes the report on MCP *and* the identical HTTP/OpenAPI/A2A/introspection leak. Partial fix would leave the secret-taking endpoints reachable over HTTP | agent (breaking default; recorded for Mark) | design | med |
| D3. New parameterless export annotation `@mcp`: expose this one export as an MCP tool even from a dependency module. `@mcp`+`@nomcp` on the same export = hard registration error | The per-export instrument the wrapper pattern needs: lib internal, but `signHook` is a real tool. Mirror image of `@nomcp`, composes with the existing `@mcp_*` family | agent | design | low |
| D4. `--mcp-include <module>` (repeatable): promote a whole dependency module to the MCP tool surface. Matched against RelPath, then CanonicalID, then DeclaredPath; unmatched = startup error | "I don't own the dep" and "I want all 5 exports of my own lib" without annotating each. MCP-only: opt into HTTP by naming the file | agent | design | low |
| D5. `--include-imports`: escape hatch restoring the pre-v1.6 projection on every surface, printing a WARN naming each dependency module then served (the reporter's fallback ask embedded as the compat mode) | Existing single-file deployments may rely on imported modules' endpoints; they get one flag and a loud warning, not a silent 404 | agent | design | low |
| D6. Default-mode startup line: banner lists dependency modules with export counts and the two opt-ins (`@mcp`, `--include-imports`) | "No silent fallbacks" cuts both ways: removing surface must be visible at boot | agent | design | low |
| D7. Docs: `@nomcp` and `@mcp` beside `@noexpose` in `serve-api --help`; devtools prompt v0.8.2 and syntax prompt v0.16.22 gain the annotation table + entry-surface semantics (`ailang prompt` today never mentions serve-api annotations at all) | The reporter found `@nomcp` only in `--mcp-connect-only` help text; `ailang prompt` (rev v0.16.21) has zero serve-api/MCP content (V8). Prompt bumps touch `prompts/` + embedded `cmd/ailang/prompts/` copies + `versions.json` — prompt-manager lane | agent (prompt file versions deferred to prompt-manager) | design | low |

### Design Freeze

- [x] D1 entry rule (named files ∪ under named dirs; outward-basePath ring = dependency)
- [x] D2 all-surface default flip; `@route`/`@mcp_token_verifier` exempt
- [x] D3 `@mcp` annotation semantics incl. the `@mcp`+`@nomcp` hard error
- [x] D4 `--mcp-include` match order + fail-loud on unknown target
- [x] D5 `--include-imports` + its WARN
- [x] D6 banner line in default mode

## Solution Design

### Overview

Three pieces, in dependency order:

1. **Classification** — `ModuleInfo.Entry bool`, computed at the single registration write site from the operator's path arguments. No new maps, no re-derivation by consumers (M-SERVEAPI-UNIFY invariant).
2. **Projection** — each surface's existing enumeration gains one `entry` conjunct (composed with `loadedExportMember`, `isNoMCP`, `@route` overrides), plus the three opt-ins: `@mcp` (per export, MCP), `--mcp-include` (per module, MCP), `--include-imports` (global, every surface).
3. **Diagnostics + docs** — banner lines in both modes, help text, guide docs, prompt bumps.

### Architecture

**Classification (D1).** `Server` gains two fields set at the top of `LoadModules(paths)`, before any load:

- `namedFiles map[string]bool` — symlink-resolved absolute paths of the `.ail` file arguments;
- `namedDirs []string` — symlink-resolved absolute paths of the directory arguments.

`registerModule` already computes the symlink-resolved `absFile` — the module's identity (`module_entry.go:47-55`, `physicalPath := absFile`). After the under-basePath filter (which it explicitly documents as "the ONLY filter" — no longer), it sets:

```go
info.Entry = s.namedFiles[physicalPath] || underAny(physicalPath, s.namedDirs)
```

Directory mode: every module found by the `LoadProject` walk of a named dir is under that dir → entry (the docparse shape, `cold_start_test.go:192`, is unaffected). Outward-moved basePath (module headers, M-SERVEAPI-OPERATOR-SURFACE D5): modules under basePath but outside every named dir — siblings and imports alike — classify as dependencies. Single-file mode: the named file is entry; its whole local import closure is dependencies. `pkg/` and stdlib behavior is unchanged (they never reach this code). Hot reload (`--watch`) reuses `loadFile` → `registerModule` with the same two fields, so classification is stable across reloads.

`ModuleInfo.Entry` is `json:"-"`: introspection lists entry modules only (D2), so the field never appears in public JSON.

**Projection (D2).** One helper beside the existing gateway (`authorized_surface.go`):

```go
// surfaceMember: is this export of this module on the auto-generated surface?
// routesOnly folds in as today; includeImports (D5) treats every module as entry.
func (s *Server) surfaceMember(mod *ModuleInfo, export ExportInfo) bool {
    if s.includeImports || mod.Entry {
        return loadedExportMember(s.routesOnly, export)   // today's rule, unchanged
    }
    // Dependency module: only explicit author declarations survive.
    return export.RoutePath != ""                          // @route: deliberate exposure
}
```

MCP additionally allows the two MCP-specific opt-ins before the existing filters (`isNoMCP`, agent-only, identity, validation):

```go
inMCP := mod.Entry || export.IsMCP || s.mcpInclude[mod.Path]   // D2 + D3 + D4
```

`@mcp_token_verifier` lookup (`resolveTokenVerifier`, `mcp_auth.go:190`) and `ValidateMCPIdentity` (`mcp_identity.go:232`) keep scanning all modules — the verifier is server machinery, never a tool, and must keep working when it lives in a dependency.

Per-surface changes (each is an enumeration site that already exists):

| Surface | Site | Rule after this change |
|---|---|---|
| MCP tools (`/mcp/`, `/mcp/connect/`, stdio) | `mcp.go:123` `registerTools` | entry ∪ `@mcp` ∪ `--mcp-include`, then today's filters |
| MCP `resources/list` module inventory | `mcp_meta_resource.go:55` `metaModulesView` | entry modules only |
| HTTP auto endpoints + dispatch | `handler.go:71` `findModuleByRelPath` | entry modules' auto endpoints; `@route`d dep exports keep their custom paths (served via the existing custom-routes path) |
| OpenAPI | `openapi.go:165` | follows HTTP enumeration (as today) |
| A2A card skills | `a2a.go:43` | entry modules only |
| Introspection `/api/_meta/modules` | `meta.go:48` | entry modules only (what's listed is what's callable — M-SERVEAPI-OPERATOR-SURFACE D2) |

**`@mcp` annotation (D3).** Parser: one new case in the parameterless attribute switch (`parser_decl.go`, beside `case "noexpose"` / `case "nomcp"`, lines 58-64) and in the two help/error strings that enumerate supported attributes (lines 139-140). Extraction: `extractMCPOptInAnnotations` beside `extractNoMCPAnnotations` (`routes.go:349`), setting new `ExportInfo.IsMCP bool json:"-"`. Semantics:

- On a dependency export: this export is an MCP tool (all the existing `@mcp_name`/`@mcp_hints`/`@mcp_auth`/gating machinery applies unchanged). No effect on HTTP/OpenAPI/A2A — MCP is the opt-in surface, mirroring `@nomcp`'s MCP-only filtering.
- On an entry export: no-op (already exposed). Legal, so annotation sets can be copied between modules.
- `@mcp` + `@nomcp` on the same export: hard registration error (naming module and function), the same posture as an invalid `@mcp_name`. A contradictory annotation set is an author bug; guessing would violate "no silent fallbacks".
- `@mcp` does not beat `@noexpose` (nothing beats `@noexpose` today, `@route` aside) and does not beat `@nomcp` (see error above).

**`--mcp-include <module>` (D4).** `Config.MCPInclude []string`; resolved in `NewMCPServer`/`registerTools` against, in order: RelPath projection (`info.Path`), CanonicalID, DeclaredPath — all three already computed once in `ModuleInfo`. No match against any registered module → startup error listing the module's actual paths (no silent ignore). Matches apply to both the agent (`/mcp/`) and listed (`/mcp/connect/`) surfaces' tool sets, then flow through every existing listed-surface filter (`@mcp_agent_only`, `@mcp_secret`, gating).

**`--include-imports` (D5).** `Config.IncludeImports bool` → `s.includeImports`; `surfaceMember` short-circuits to today's behavior. When set, `registerTools`/banner print a WARN naming each dependency module whose exports are actually exposed and on which surfaces — the reporter's fallback ask (option 2) as the compat mode's diagnostic.

**Banner (D6).** In default mode, when dependency modules with exports exist, one line after the per-module registration log:

```
  Entry surface: mcp (2 exports)
  Loaded as dependencies (not exposed): lib (3 exports — use @mcp on an export, --mcp-include lib, or --include-imports)
```

`registerModule`'s existing `"  Registered: %s (%d exports)"` line gains the class: `... [entry]` / `... [dependency]`.

### Conflict Surface (required: touches `internal/parser/` and `internal/apiserver/`)

1. **Positions extended:** the parameterless attribute position on exported function declarations — currently occupied by `@noexpose`, `@nomcp`, `@raw`, `@nowrap` (parameterized: `@verify`, `@route`, `@mcp_name`, `@mcp_title`, `@mcp_hints`, `@mcp_auth`, `@mcp_secret`, `@mcp_file`, `@mcp_ui_resource`, `@mcp_ui`, `@mcp_app_only`, `@mcp_token_verifier`, `@mcp_agent_only`, `@optional`, `@allow_empty_ok`, `@deprecated`, `@experimental`).
2. **Other constructs in those positions:** the whole list above. Bare `@mcp` shares only a prefix with the `@mcp_*` family, but annotations are matched as whole identifiers in the existing switch — `mcp` never collides with `mcp_name` (exact string case; `route_attr_test.go` covers the dispatch).
3. **Disambiguation:** exact-match switch case `"mcp"`; no lookahead, no grammar change, no NEWLINE/tokenization interaction (lexer skips newlines; annotations are not newline-sensitive).
4. **Programs that MUST still work (fixtures, all verified to exist):**
   - The repro fixture pair (`mcp.ail` + `lib.ail`, with and without `@nomcp`) — both forms compile today (`ailang check` clean);
   - `examples/runnable/serve_api_mcp_oauth.ail` — uses the full `@mcp_*` family, no bare `@mcp`;
   - `mcp_tools/` (dir mode; loaded by `docs_tools_smoke_test.go:114`) — 10 modules, all under the named dir → all entry, unchanged;
   - `internal/apiserver/cold_start_test.go:192` docparse-shape dir-mode import chain (`lib/a`…`lib/d`) — dir mode, all entry;
   - `internal/apiserver/mcp_connect_only_test.go` / `mcp_gate_test.go` single-file fixtures — single module, entry.
5. **Deliberate changes (intentional incompatibilities):**
   - Dependency modules' exports disappear from all auto-generated surfaces by default — the point of the design; escape hatch D5, banner D6, breaking-change changelog entry.
   - `@mcp`+`@nomcp` on one export becomes a startup error (previously: `@nomcp` alone was legal, `@mcp` was an "unknown attribute" parse error).
   - `tools/list` shrinks for any deployment that today serves its import closure — this is the reported bug, but any downstream test asserting the old count must be updated deliberately.

### Implementation Plan

**Phase 1: Classification + MCP default (~1 day)**
- [ ] `Server.namedFiles`/`namedDirs`; set in `LoadModules` before dispatch (dir + file + multi-arg)
- [ ] `ModuleInfo.Entry`; computed in `registerModule` after the under-basePath filter
- [ ] `registerTools`: entry ∪ `IsMCP` ∪ `mcpInclude` filter; `--mcp-include` resolution + fail-loud
- [ ] Parser `case "mcp"` + `ExportInfo.IsMCP` + `extractMCPOptInAnnotations` + the `@mcp`+`@nomcp` registration error
- [ ] `metaModulesView` (MCP resources) entry filter
- [ ] Unit tests: single-file fixture (entry + dep + `@mcp` dep + `@nomcp` dep), `--mcp-include` hit/miss, `@mcp`+`@nomcp` error

**Phase 2: Other surfaces + flags + banner (~1 day)**
- [ ] `surfaceMember` helper; wire into `findModuleByRelPath` consumers (HTTP auto endpoints), `openapi.go`, `a2a.go`, `meta.go`
- [ ] `@route`/verifier exemptions verified by test (dep module with `@route` still serves)
- [ ] `--include-imports` + WARN; default-mode dependency banner lines; `[entry]`/`[dependency]` on the registration log
- [ ] Grep-sweep all `s.modules`/`GetModules()` consumers for missed enumerations (80 test files + the non-test consumers enumerated in V14)

**Phase 3: Docs, prompts, regression sweep (~1 day)**
- [ ] `serve-api --help`: `@nomcp` and `@mcp` beside `@noexpose` in the annotations section; the two new flags; entry semantics in the `<path...>` argument description
- [ ] `docs/docs/guides/serve-api.md` + `mcp-connectors.md`: entry-surface section; de-document the "@nomcp on every import" workaround as unnecessary (keep it documented for MCP-only filtering)
- [ ] Prompt bumps: devtools v0.8.2 (annotation table + entry semantics + the two flags) and syntax v0.16.22 (a short "Serving exports (serve-api)" section — `ailang prompt` currently has none); both trees (`prompts/`, `cmd/ailang/prompts/`) + `versions.json` (prompt-manager lane)
- [ ] `make test`, `make check-boundaries`, `make simplicity-audit`; changelog breaking-change note

### Files to Modify/Create

**New files:**
- `internal/apiserver/entry_surface_test.go` — classification, projection, opt-ins, error paths (~300 LOC)

**Modified files:**
- `internal/apiserver/server.go` — namedFiles/namedDirs storage, banner lines (~40 LOC)
- `internal/apiserver/module_entry.go` — `Entry` computation, `[entry]`/`[dependency]` log tag (~20 LOC)
- `internal/apiserver/authorized_surface.go` (or new `entry_surface.go`) — `surfaceMember` + includeImports (~50 LOC)
- `internal/apiserver/mcp.go` — registerTools filter, `--mcp-include` resolution (~30 LOC)
- `internal/apiserver/routes.go` — `extractMCPOptInAnnotations` (~15 LOC)
- `internal/apiserver/export_info.go` — `IsMCP`, `Entry` fields (~3 LOC)
- `internal/apiserver/handler.go`, `openapi.go`, `a2a.go`, `meta.go`, `mcp_meta_resource.go` — entry conjunct (~5 LOC each)
- `internal/parser/parser_decl.go` — `case "mcp"` + help strings (~8 LOC)
- `cmd/ailang/serve_api.go` — `--mcp-include`, `--include-imports`, help text (~50 LOC)
- `docs/docs/guides/serve-api.md`, `docs/docs/guides/mcp-connectors.md` (~60 LOC)
- `prompts/devtools/v0.8.2.md` (+ embedded copy, versions.json), `prompts/v0.16.22.md` (+ embedded copy, versions.json)

## Examples

### Example 1: The reported wrapper, fixed by default

**Before (v1.5.0):** `serve-api --mcp mcp.ail` offers 5 tools on the fixture (3 from `lib`, incl. `getStats(clientSecret)`); `/api/lib/*` live; nothing warns. The workaround: `@nomcp` on all 56 dependency exports, 22 tools, forget-per-export, impossible for deps you don't own.

**After:**
```
$ ailang serve-api --mcp mcp.ail
  Registered: mcp (2 exports) [entry]
  Registered: lib (3 exports) [dependency]
  Entry surface: mcp (2 exports)
  Loaded as dependencies (not exposed): lib (3 exports — use @mcp on an export,
  --mcp-include lib, or --include-imports)
  ...
$ → tools/list: [hello, toolListStats]           # no annotations needed
```

### Example 2: One real tool inside the library

```ailang
module lib

@nomcp
export func getStats(cfg: {clientId: string, clientSecret: string, issuer: string}) -> string = "stats"

@mcp
export func signHook(secret: string, payload: string) -> string = "sig"
```
→ `tools/list` gains exactly `signHook`; `getStats` stays importable by `mcp.ail`, never a tool or endpoint.

### Example 3: Compatibility

```
$ ailang serve-api --mcp --include-imports mcp.ail    # legacy projection
  WARN: --include-imports: serving 1 dependency module: lib (3 exports on MCP+HTTP+OpenAPI+A2A)
```

## Success Criteria

- [ ] Fixture DONE-WHENs from Goals, each an acceptance test in `entry_surface_test.go` (tools-list contents, 404s, banner text, WARN text)
- [ ] `@mcp`+`@nomcp` and unknown `--mcp-include` refuse startup with errors naming module/function (acceptance tests)
- [ ] Dir-mode regression: `docs_tools_smoke_test.go`, `cold_start_test.go`, `mcp_connect_only_test.go`, `a2a_*`, `embedded_mcp_test.go` pass unmodified except where they assert import-closure surface (each such edit deliberate, listed in the sprint report)
- [ ] `make test`, `make check-boundaries`, `make simplicity-audit` pass (new flag names checked against the command/env-var route count)
- [ ] `serve-api --help` documents `@nomcp`, `@mcp`, `--mcp-include`, `--include-imports` beside `@noexpose`
- [ ] Devtools + syntax prompts bumped; `ailang prompt | grep -i nomcp` is non-empty
- [ ] Changelog breaking-change entry

## Testing Strategy

**Unit tests:**
- `registerModule` classification: named file / under named dir / outward-basePath ring / multi-arg / repeat call idempotency keeps `Entry`
- `surfaceMember` truth table: entry×routesOnly×noexpose×route; dep×route (served); dep×@mcp (MCP only); includeImports
- `@mcp`+`@nomcp` error; `--mcp-include` match order (RelPath/CanonicalID/DeclaredPath) and unknown-target error

**Integration tests:**
- Fixture server (entry + dep + `@mcp` dep): MCP `tools/list` via the existing embedded-MCP harness (`serveapi/embedded_mcp_test.go` infra), HTTP 404s on `/api/lib/*`, OpenAPI paths, A2A card skills, `/api/_meta/modules`
- `--include-imports` restores the v1.5.0 tool set and endpoint set byte-for-byte on the fixture
- `@route`d dep module: custom path answers; `@mcp_token_verifier` in a dep still gates

**Manual testing:**
- The reporter's exact command shape: `serve-api --mcp <wrapper.ail>` where the wrapper imports a secret-taking library; confirm `tools/list` contains only the wrapper's tools; confirm the 56→22→0-annotation outcome

## Deferred Decisions

- Exact banner/warn wording — agent may choose (must name modules, export counts, and the opt-ins)
- Whether `/api/_meta/modules` should additionally show dependency modules behind a marker (default: no — "what's listed is what's callable") — agent may decide during implementation; record the choice
- Prompt version numbers (v0.8.2 / v0.16.22 are placeholders) — prompt-manager may choose the next free revs
- Whether `--mcp-include` should also accept a bare filename (`lib.ail`) — agent may add as a convenience if it costs one `filepath.Base` comparison, never as a second semantic

## Non-Goals

- **No change to import semantics** — dependency modules load, dispatch, and stay callable internally (`engine.Call`); only the operator-facing projection changes
- **No per-export HTTP opt-in annotation** (an `@expose`) — to serve a dependency over HTTP, name the file on the command line or use `--include-imports`; adding a third annotation to the HTTP surface is not justified by this report
- **No change to `@noexpose`/`@route` precedence** — the existing rules are kept and composed, not redefined
- **No stdlib/pkg handling changes** — already excluded (V15, V17)
- **No MCP `listChanged`/dynamic surface** — tools remain fixed at boot

## Timeline

**Day 1:** Phase 1 (classification + MCP default + `@mcp` parser)
**Day 2:** Phase 2 (all surfaces + flags + banner)
**Day 3:** Phase 3 (docs, prompts, regression sweep)

**Total: ~3 days** (2× the naive estimate for the 80-file test-package sweep)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Single-file deployments relying on imported modules' HTTP endpoints break on upgrade | High | `--include-imports` one-flag restore; banner names suppressed modules at boot; breaking-change changelog entry with the flag in the title |
| Dir-mode outward-basePath edge: outer-ring siblings lose endpoints | Med | Same mitigations; the ring only exists when module headers moved basePath outward (M-SERVEAPI-OPERATOR-SURFACE D5), and those modules are almost always imports (the docparse shape is dir-mode, unaffected — V16) |
| A consumer enumerates `s.modules` in a missed corner (80 test files; consumers verified by grep in V14, but new ones appear) | Med | Phase-2 grep sweep is a checklist item; `surfaceMember` is the only intended gateway, documented in `.claude/rules/api-server.md` terms |
| `@mcp` chosen name conflicts with a future MCP-wide annotation family | Low | It is the deliberate mirror of `@nomcp`; any future `@mcp_*` parameterized annotations compose the way `@mcp_name` does today |

## Verification Log

| # | Claim | Evidence |
|---|-------|----------|
| V1 | `serve-api --mcp mcp.ail` lists imported modules' exports as tools | Reproduced 2026-12-23 on installed binary (AILANG v1.4.1, 9f6afb7): fixture `/tmp/mcpfixture/{mcp.ail,lib.ail}`, stdio `initialize`+`tools/list` → `buildBasicAuth`, `getStats`, `hello`, `signHook`, `toolListStats` (lib's three exports present; `std/env`'s absent). Note: v1.5.0-dirty could not be built in this session (no Go toolchain present); V4 covers the source path |
| V2 | The same leak exists on HTTP + OpenAPI | Same fixture, HTTP mode: `POST /api/lib/buildBasicAuth` → `{"result":"basic","module":"lib",...}`; `/api/_meta/openapi.json` paths include `/api/lib/{buildBasicAuth,getStats,signHook}` |
| V3 | The `@nomcp` workaround works as reported | `@nomcp` on all three lib exports → `tools/list` = `[hello, toolListStats]` (5→2 on the fixture; reporter measured 56→22) |
| V4 | v1.5.0-dirty source has the same behavior path | `internal/apiserver/mcp.go:123` `registerTools` iterates `GetModules()` (all registered modules), filters only arity/`loadedExportMember`/`IsNoMCP`/`IsAgentOnly`/identity — no module-class check exists in the loop |
| V5 | No entry/named-file concept exists today (negative) | `grep -rn -i "entry" internal/apiserver/*.go` (non-test): only `feedback_tool.go:102` (a comment about TCP), `handler.go:116` (stale hint text mentioning `--entry`/`--load`, which are `ailang run` flags, not serve-api's), and walk-loop comments. `ModuleInfo` (`server.go:116`) has no class/entry field; `registerModule` (`module_entry.go:32`) receives only the `LoadedModule` |
| V6 | The pipeline returns the whole import closure to `loadFile` | `server.go:371-405`: `loadFile` iterates `result.Modules` and calls `registerModule(loaded)` for each — the named file and its imports are indistinguishable at that point |
| V7 | Bare `@mcp` annotation is unallocated | `internal/parser/parser_decl.go:58-64`: parameterless cases are exactly `noexpose`, `nomcp` (+ `raw`/`nowrap` family); the unknown-attribute error (lines 139-140) enumerates the full supported list — no bare `mcp` |
| V8 | `ailang prompt` never mentions serve-api annotations | `grep -n -i "nomcp\|noexpose\|serve-api\|mcp" prompts/v0.16.21.md` → 0 hits (current rev served by `ailang prompt`); section list (`grep '^#'`) has no serve-api/MCP section |
| V9 | The devtools prompt does document `@nomcp` | `prompts/devtools/v0.8.1.md:631-641` — annotation table + MCP filtering paragraph |
| V10 | `serve-api --help` mentions `@nomcp` only in `--mcp-connect-only` text | `cmd/ailang/serve_api.go`: `@nomcp` at line 46 (flag description) and 282 (help row) only; `@noexpose` at 319-320 with no `@nomcp` beside it |
| V11 | MCP `resources/list` also leaks dependency modules | `internal/apiserver/mcp_meta_resource.go:55-56`: `metaModulesView` builds from every `s.modules` entry |
| V12 | A2A card enumerates all modules | `internal/apiserver/a2a.go:43-45` |
| V13 | OpenAPI enumerates all modules by RelPath | `internal/apiserver/openapi.go:165` (comment: "s.modules is keyed by PhysicalPath; OpenAPI URLs use RelPath") |
| V14 | Full consumer map (for the Phase-2 sweep) | `grep -rn "s.modules\b\|GetModules()" internal/apiserver/*.go` (non-test): `handler.go:71`, `openapi.go`, `a2a.go:43`, `a2a_message.go:58`, `meta.go:48,97`, `mcp.go:123`, `mcp_meta_resource.go:55`, `mcp_ui.go:149`, `mcp_ui_serve.go:38`, `mcp_auth.go:190`, `mcp_identity.go:232`, `server.go:694,720`, `authorized_surface.go:50`, `module_entry.go:227` |
| V15 | Stdlib is exempt (explains why only the own-library exports leaked) | `module_entry.go` `isStdlibModule` + M-SERVEAPI-OPERATOR-SURFACE D4; confirmed in V1: `std/env` exports absent from `tools/list` |
| V16 | Regression fixtures exist and are dir-mode or single-module | `ls`: `examples/runnable/serve_api_mcp_oauth.ail` exists (uses `@mcp_*`, no bare `@mcp`); `mcp_tools/` exists (10 modules; `docs_tools_smoke_test.go:114` loads it as a directory); `cold_start_test.go:192-290` builds the dir-mode import chain; `mcp_connect_only_test.go:58,170` single-file fixtures |
| V17 | `pkg/` deps never register, so the reporter's "about 30 more" were their own library's exports | `module_entry.go:58-66` under-basePath filter ("the ONLY filter") + `recordDrop`; `LoadProject` skips nested `pkg/` (`load_project.go` walk) |
| V18 | The entry filter composes with an existing single gateway | `authorized_surface.go:5-16` `loadedExportMember(routesOnly, export)` — the gateway M-SERVEAPI-OPERATOR-SURFACE D2 established; MCP calls it at `mcp.go` (routesOnly/noexpose/WS) |
| V19 | Hot reload keeps classification stable | Watcher reload path is `loadFile` (`server.go:371` comment: "single-file form of LoadModules and for the watcher's reloadFile path"); classification inputs (namedFiles/namedDirs) are boot-time constants |
| V20 | Verifier/identity machinery must stay unfiltered | `mcp_auth.go:190` `resolveTokenVerifier(s.GetModules())`; `mcp_identity.go:232` `ValidateMCPIdentity` — both scan all modules today; the `@mcp_token_verifier` in a dependency must keep working |

## Related Documents

- [M-SERVEAPI-OPERATOR-SURFACE](../../implemented/v0_46_0/m-serveapi-operator-surface.md) (implemented v0.46.0) — the doctrine this extends: "what serve-api exposes is the operator's choice"; its D2 (introspection through the gateway) and D4 (stdlib never local) are the direct precedents for D2 here
- [M-SERVEAPI-UNIFY](../../implemented/v0_10_12/m-serveapi-unify.md) (implemented v0.10.12) — the `registerModule` single-write-site invariant D1 builds on
- [M-SERVEAPI-SURFACE-DROPS](../../implemented/v0_20_0/m-serveapi-surface-drops.md) (implemented v0.20.0) — the mirror problem (modules dropped *below* the surface); fail-loud posture reused for `--mcp-include` misses
- [M-SERVEAPI-DIRECTORY-READY](../v0_51_0/m-serveapi-directory-ready.md) (planned) — the listed `/mcp/connect/` surface whose filters the entry rule composes with
- [M-SERVEAPI-RAW-HANDLER-MCP](../../implemented/v0_30_0/m-serveapi-raw-handler-mcp.md) (implemented v0.30.0) — introduced `@nomcp`
- [M-PROTOCOL-SUPPORT](../../implemented/v0_9_0/m-protocol-support.md) (implemented v0.9.0) — OpenAPI/MCP/A2A surfaces
- [docs/docs/guides/serve-api.md](../../../docs/docs/guides/serve-api.md), [docs/docs/guides/mcp-connectors.md](../../../docs/docs/guides/mcp-connectors.md) — the wrapper pattern the reporter followed; updated in Phase 3
- [ailang-core-triage: serveapi-protocol-mcp-dispatch](../ailang-core-triage/serveapi-protocol-mcp-dispatch.md) (planned) — MCP dispatch mechanics; no overlap with surface projection

*The create-script's auto-search results (codegen dictionaries, CSP session types, etc.) were keyword-similarity noise (SimHash on "serveapi entry surface"); the list above is the curated set.*

## References

- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- [docs/docs/guides/serve-api.md](../../../docs/docs/guides/serve-api.md) — annotation reference table
- [docs/docs/reference/stability.md](../../../docs/docs/reference/stability.md) — "Hosted MCP tool surface" tiering (`@experimental` on tools)
- Report source: user report via coordinator task (sf-1), 2026-12-23, v1.5.0-dirty macOS, measured 56→22 tools under the `@nomcp` workaround

## Future Work

- Deprecation cadence for `--include-imports` (remove in v2 if telemetry shows near-zero use)
- `@expose`-style HTTP opt-in annotation, if a genuine need appears (see Non-Goals)
- Applying the same entry/dependency classification to `ailang mcp` serve tooling if it ever enumerates project modules

---

**Document created**: 2026-12-23
**Last updated**: 2026-12-23

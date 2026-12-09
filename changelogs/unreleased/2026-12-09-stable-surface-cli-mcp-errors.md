### Added — the stable-surface gate covers CLI commands, hosted MCP tools and error codes

`make check-stable-surface` (CI) now compares three more parts of the 1.x promise with the last final release, alongside the stdlib (m-v1-release-gates §4.7):

- **CLI commands:** a Stable command may not disappear, lose a spelling (a group alias or a `pkg` verb) or lose its tier. Command tiers now live in code, `cmd/ailang/command_tiers.go`, and a test holds them equal to the tables in `stability.md`. Flags are not gated yet.
- **Hosted MCP tools:** a Stable tool may not disappear or leave one of the three deployments (docs, IAM executor, OAuth executor), lose or re-type a parameter, gain a required one, change its hints or lose its tier. An MCP tool is Experimental when its export carries `@experimental`; the three `benchmarks_*` tools now do, matching `stability.md`.
- **Error codes:** a registry code may not be removed or move to another category. `stability.md` now states this promise in a new "Error codes" section.

Each surface is a snapshot in `.surface-golden/` (schema `ailang.surface/v1`) written from the code by `make freeze-surface` and kept fresh by go tests that fail when it is stale. The rules are the AILANG module `tools/stable_surface/surfaces.ail`, with a test for each rule. Overrides name items as `cli:<command>`, `mcp:<tool>` or `error_codes:<code>`. v1.0.0 has no `.surface-golden/`, so its snapshots, generated from the unchanged v1.0.0 sources, are recorded in `stability/baseline-surface/v1.0.0/` and pinned to the tag's commit.

### Fixed — stability.md counts

The at-a-glance table said 29 Experimental CLI commands and 5 Experimental MCP tools; the tables list 28 and 4.

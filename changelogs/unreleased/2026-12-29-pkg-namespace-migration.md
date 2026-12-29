### Added — Package namespace deprecation metadata, `DEP001` warnings, and `ailang pkg migrate` (2026-12-29)

Implemented Phases 1–3 of [M-PKG-NAMESPACE-MIGRATION](../../design_docs/planned/v1_8_0/m-pkg-namespace-migration.md) to support safe multi-namespace package migrations without breaking existing lockfiles:

- **Manifest & registry deprecation metadata (`internal/pkg/manifest.go`, `internal/pkg/registry_types.go`, `cmd/registry-validator/`)**: extended `[stability]` with `level = "deprecated"`, `moved_to`, and `deprecation_note` (rejecting self-redirects, invalid `vendor/name` values, and deprecation fields on non-deprecated manifests); propagated `moved_to` and `deprecation_note` into `metadata.json` and `index.json` on publish and index rebuilds with backward-compatible `omitempty`.
- **Quality, search, info & `DEP001` (`internal/pkg/registry.go`, `internal/pkg/registry_deprecated.go`, `internal/pkg/quality.go`, `cmd/ailang/pkg_search.go`, `cmd/ailang/pkg_info.go`, `cmd/ailang/pkg_commands.go`)**:
  - `PUB023` (`ExportOverlap`) exempts packages whose `moved_to` points to the package being checked; `DEP002` warns (non-blocking) when a deprecated package's `moved_to` target is not yet published in `index.json`.
  - `ailang search` / `ailang pkg search` hides deprecated packages by default and adds `--include-deprecated` showing `[deprecated → <moved_to>]`.
  - `ailang pkg info` displays a deprecation banner with `moved_to`, `deprecation_note`, and the `ailang pkg migrate` command.
  - `ailang lock` emits non-fatal `WARNING DEP001` diagnostics for deprecated dependencies.
- **Automated consumer rewrite (`internal/pkg/migrate.go`, `cmd/ailang/pkg_migrate.go`, `cmd/ailang/commands_pkg.go`)**: added `ailang pkg migrate <old-vendor/name> [<new-vendor/name>] [--dry-run] [--no-lock] [--version VER]`, which resolves `moved_to` and latest version from the registry when omitted, rewrites `[dependencies]`/`[dependencies_dev]`/`[overrides]` in `ailang.toml` (preserving path/git dependencies and comments), rewrites `.ail` imports using the AILANG lexer without touching comments or strings, and re-runs lock + package check.

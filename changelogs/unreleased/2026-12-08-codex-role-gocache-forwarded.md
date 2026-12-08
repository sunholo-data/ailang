### Fixed — Codex mission roles use the configured Go caches (2026-12-08)

Codex role shells lost the Go cache paths under `inherit = "core"`, which could send Go builds to a directory the sandbox blocked. The role recipe now exports both cache paths and the shared Codex helper forwards them when exported.

This fixes recipe:codex-role-gocache-not-forwarded.

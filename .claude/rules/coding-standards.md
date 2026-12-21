<!-- always-on: policy that binds every edit in the repo (test removal, the
     never-delete-unused rule, file-size targets, the docs a change must carry).
     Scoping it to code paths would hide it from the doc and design-doc edits it
     also governs. Keep it short enough to earn the permanent slot. -->

# Coding Standards

## Testing Policy

ALWAYS remove out-of-date tests. No backward compatibility. When architecture changes, delete old tests and write new ones.

## Linting & "Unused" Code Warnings

**NEVER delete functions just because linter says "unused".**

The Import System Disaster (Sept 2025): Linter said functions were unused because calls were renamed/commented out. Functions were blindly deleted. Result: working import system completely broken.

**Rules:**
1. Understand WHY they're unused — check git history, search for commented-out references
2. If renaming calls, rename definitions too
3. Test between each change (`make test` after rename, after commenting, after deleting)
4. Special care for parser/module/import code — run `make test-imports` and `make verify-examples`

## Code Organization

File size targets: 200-500 (sweet spot), 500-800 (acceptable), over 800 (must split).
Use `codebase-organizer` skill for refactoring. `make check-file-sizes` enforces in CI.

## Documentation Updates

Every change requires:
1. **Changelog fragment** — `changelogs/unreleased/YYYY-MM-DD-<slug>.md` with `### Added|Fixed|Changed — …` sections (see `changelogs/unreleased/README.md`). Never root `CHANGELOG.md` (an index), and not the active `v*-current.md` directly: release-manager folds fragments in at release
2. **README.md** — Update status/capabilities if public-facing
3. **Design docs** — Before: `design_docs/planned/`, After: `design_docs/implemented/vX_Y/`
4. **Example files** — Every language feature needs `examples/feature_name.ail`
5. **Website examples** — An inline ```` ```ailang ```` block must pass `make check-doc-samples` or be tagged (see `.claude/rules/docs-review.md`); complete runnable programs prefer a raw-loader import from `examples/` (the gate checks those files too)

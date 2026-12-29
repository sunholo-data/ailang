# `[dev-dependencies]` in ailang.toml: test-only deps locked in the package, excluded for installers

- **Date**: 2026-12-29
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `dev-dep|dev_dep|dev dep` across `design_docs/`, `docs/`, `internal/`, `std/` (only hits: the v0.0.3 `initial_design.md:841` yaml sketch and the stability doc's "undocumented" note); `DevDeps|dependencies_dev` across all Go sources (one hit, see below); backlog rows for `dependencies`/`override`/`lock`.
- **Estimate**: n/a (design-doc)

The manifest already half-knows this surface: `PackageManifest.DevDeps` parses the
`[dependencies_dev]` table (`internal/pkg/manifest.go:22`, toml key `dependencies_dev`)
and **nothing else reads it** — not the resolver (`ResolveDependenciesWithOptions` iterates
`manifest.Dependencies` only, `internal/pkg/resolver.go:148`), not the lock
(`internal/pkg/lockfile.go:238`), not publish staging/rewrite (`internal/pkg/publish_stage.go:127`,
`internal/pkg/publish_rewrite.go:32`), not the loader layout (`internal/pkg/loader_layout.go:28`),
and no test touches it. So the field is a silent no-op today: an author who declares it gets
no resolution, no lock entry, and no error — which itself violates the repo's "no silent
fallbacks" rule. The only textual acknowledgement is `docs/docs/reference/stability.md:319`
(listing `[dependencies_dev]` as an Experimental package surface, "undocumented in package
guide"), plus the v0.0.3 `initial_design.md:841` sketch.

Implementing the report's request spans several files and at least three real decisions a
reviewer could disagree with: (1) does `ailang lock` record dev deps in `ailang.lock` — and if
not, how does `lock --check` avoid flagging drift for installers who never resolve them;
(2) visibility — are dev deps importable only inside the package dir / only from `ailang test`
and named-test contexts, or from any module while developing (the report's motivating case is
a test-helper package like `sunholo/subagents`, which currently must be a runtime dep of the
packages it tests, creating the cycle that blocks `subagents` from using the test runner on
itself); (3) publish semantics — strip the table at stage/rewrite (installers must not receive
it) while PUB-gate checks like PUB015/PUB027 still need to see it. It also interacts with
`resolve = "checkpoint"` / `[workspace-resolution]` and with the existing 2026-09-15 backlog
row "local dependency override" (`ailang-core-backlog.md:16`) — that row is about
replace-style resolution overriding, not a dependency class, so the two are siblings worth
ruling on together or explicitly separated in one doc. Row 3 (multiple acceptable designs)
plus row 4 (public manifest + lock format) ⇒ design-doc, not a mechanical edit.

The report's workaround (a separate tests project beside the packages holding path deps on
all of them) is real but acknowledged as unstable to every package change; the design doc
should weigh whether dev deps resolve from the lock (deterministic, re-lock per edit) or
directly from the manifest (fresh but non-reproducible) for exactly this use case.

**Not duplicate-of** `ailang-core-triage/local-dep-replace-override.md` — that doc covers
dev-vs-registry *version overriding* of the same dependency; this report asks for a separate
*dependency class* with install-time exclusion. Neither subsumes the other, though the same
design doc could rule on both.

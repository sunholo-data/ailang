### Fixed — agent instructions that contradicted the repository (2026-12-21)

Rules and skills now match the code: `post-release` no longer starts a full baseline by default
(per-release baselines stopped, `benchmarks/CURATION.md` §4), `prompt-manager` no longer recommends
the cuts that broke the v0.3.18 prompt, `sprint-planner` hands off with `ailang messages send`, and
changelog steps point at `changelogs/unreleased/`. Wrong paths, constructors, limits and dead links
are corrected, and the resolved entries leave `scripts/context_docs_links_baseline.txt`.

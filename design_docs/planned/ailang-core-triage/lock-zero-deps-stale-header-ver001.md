# `ailang lock` no-ops on zero-dep packages — stale lock header keeps VER001 firing

- **Date**: 2026-11-21
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/planned/v0_60_3/m-lock-skew-header-refresh.md
- **Searched**: `grep -ril "VER001" design_docs/ docs/ internal/ cmd/`; `grep -i lock design_docs/planned/`; triage rows `grep -il "lock" design_docs/planned/ailang-core-triage/*.md`
- **Estimate**: n/a (duplicate)

Reporter hit VER001 (toolchain-skew) advising `ailang lock`, but on a package with zero
dependencies the command prints `✓ Generated ailang.lock (0 packages)` while leaving the file
byte-identical (still stamped `v0.54.16`), so `--check` reports current and the warning never
clears except via `rm ailang.lock`.

This is exactly the mechanism already designed in `m-lock-skew-header-refresh.md`
(Planned, v0.60.3): `preserveLockGeneration` (`cmd/ailang/pkg_lock_preserve.go`) unconditionally
preserves `GeneratedAt`/`Generator`/`AILANGVersion` whenever `LockDrift` is empty, so the
metadata block survives every re-lock and VER001's stated remedy is unsatisfiable. The zero-deps
shape is not a new case — the doc's Solution Design names both `pkgLockCommand` call sites
explicitly, including "the empty-dependencies early path" (now `pkg_commands.go:525`; the
resolved path at :552). Re-verified at tree HEAD (v1.0.0 lineage): `preserveLockGeneration`
still preserves unconditionally, no skew gate exists.

The report adds one small data point the doc does not record: the bug reproduces on a
**zero-dependency** package with binary v1.0.0 (32083c8) vs lock v0.54.16 — i.e. it survived the
v0.60.x → v1.0.0 transition and is not specific to the multi-dep repro. Worth a one-line note in
the doc's Verification Log when the fix is scheduled, but no new design decision is needed: D1
(refresh header on decidable release-core skew), D2 (decidability gate mirrors `releaseCore`),
and D3 (no new CLI surface) all apply unchanged.

No action beyond routing to the existing planned doc.

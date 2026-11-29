# `ailang install` ignores the package's `ailang = ">=X"` floor — shims install and then every run fails with IMP010

- **Date**: 2026-11-29
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `AILANG` version constraint/floor across `internal/pkg/` and `cmd/ailang/` (`SatisfiesAILANGVersion`, `Manifest.AILANG`, `MetadataManifest`), `install` in `cmd/ailang/pkg_install.go` / `pkg_bin.go`, `AILANGVersion` in lockfile/bin paths; design_docs for existing coverage (`stdlib version mismatch`, `install`, `package`): none found ruling on this gap. Nearest neighbour is `design_docs/planned/ailang-core-triage/docs-stdlib-version-mismatch-warning.md`, which is a different mechanism (`ailang docs` reading a stale stdlib *root* via `stdlibroot.Resolve`, not the package install floor) — related thematically, not a duplicate. `ailang-check-package-context.md` (MOD010/check context) and `compile-cache-path-dep-invalidation.md` (cache keys) are unrelated.

<One paragraph> At HEAD the report's premise ("the check just isn't applied at install
time") is only half right: `cmd/ailang/pkg_install.go` (the "Check AILANG version
compatibility" block, `pkg.SatisfiesAILANGVersion(meta.Manifest.AILANG, Version)`) does
check — but **only against the registry metadata.json** (`PackageMetadata.Manifest`,
`internal/pkg/registry_types.go` `MetadataManifest.AILANG`). The floor that the repro shows
is real — the extracted tarball's own `ailang.toml`, `PackageManifest.Package.AILANG`
(`internal/pkg/manifest.go:205`) — is never consulted, and when the metadata record
carries no `manifest.ailang` the `if meta.Manifest.AILANG != ""` guard silently skips the
check entirely (no else-branch warning), which is exactly the observed "exit 0, no warning"
on v0.60.4 × sunholo/ailang_parse@0.59.0. Either v0.60.4 predated this metadata check or the
0.59.0 metadata.json lacks the field; the repo is a shallow clone so the dating can't be
confirmed locally — but the substantive gap stands either way, because the check keys on a
non-authoritative source that can be empty/stale. Two further holes in the same contract:
(1) `cmd/ailang/pkg_bin.go` `installLocalBinsWithGrant`/`installBinsWithGrant` (the
`install --path` developer loop) load the manifest and never compare
`manifest.Package.AILANG` against `Version` at all; (2) the [bin] shims pin the absolute
installing binary path (`installingAilangBinary`, pkg_bin.go) and the lock records
`AILANGVersion` (`internal/pkg/bin.go:130`), but nothing validates that floor when the shim
execs — so a package installed on a newer runtime and later run by an older binary fails
the same way (the report's "related, lower priority" item). The failure surfaces as IMP010
("symbol 'callMediaResult' not exported by 'std/ai'") because the stdlib is newer than the
binary, which cost ~38 h of a broken scheduled eparse sync before being diagnosed by hand —
the runtime error names a missing stdlib symbol, not the version mismatch.

## Why design-doc, not direct-fix

- **Row 3 — multiple acceptable remedies:** which source is authoritative (tarball manifest
  vs registry metadata vs both with metadata as a fallback warning), refuse vs warn (the
  report itself hedges "refuses (or at minimum warns loudly)"), and whether the shim
  run-time floor check is in the same change. Someone could reasonably choose differently,
  and the reporter has already shown they would accept more than one shape.
- **Rows 5/6:** spans `cmd/ailang/pkg_install.go` + `cmd/ailang/pkg_bin.go` at minimum, plus
  possibly the shim exec / runner path for the load-time floor — far beyond 2 lines / 1 file.
- **Row 4:** it changes a public surface contract (install now refuses by default), which
  the rubric routes to design-doc on its own.

## What the design doc should decide

1. Source of truth for the floor: the tarball's own `ailang.toml` (available post-extract in
   the repro) should at minimum *warn* when it disagrees with registry metadata; the
   metadata-only guard that skips silently should never skip silently (symmetry with the
   "No silent fallbacks" principle in CLAUDE.md).
2. Refuse vs warn at install, and the exact message shape the report asks for: name the
   package's requirement, the running version, and the fix ("upgrade ailang to >=0.61.0"),
   matching the existing error at `pkg_install.go` (the `requires AILANG %s (you have %s)`
   wording) as the template.
3. Whether the `install --path` loop gets the same check (it has the manifest in hand
   already — likely a trivial add once the policy is decided).
4. The shim run-time floor: where a shim/lock-driven check compares the pinned
   `AILANGVersion` against the exec'ing binary and emits the same
   "version mismatch, not a stdlib bug" message — decide whether this is the same doc or a
   follow-up (it is the report's lower-priority item and shares the message contract, so
   folding it into one doc is probably right).

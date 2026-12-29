# `ailang lock` accepts a non-semantic `[package].version` ("one") on v1.8.0

- **Date**: 2026-12-29
- **Class**: already-covered
- **Recommend**: drop
- **Searched**: `rg` unavailable (no binary in container); used `grep -rn "not a version" design_docs/ changelogs/ CHANGELOG.md` (only an unrelated v0.32 line), `grep -rln "version" design_docs/planned/ailang-core-triage/*.md`, `grep -rn VersionMustBeAVersion changelogs/` (no changelog entry found), `ls design_docs/planned/ailang-core-triage/`. No design doc rules on manifest version validation.
- **Estimate**: n/a (drop — the fix already exists in the tree, unreleased)

**Why drop, not duplicate-of:** the coverage is in code, not a design doc. The report reproduces
on the reporter's v1.8.0 binary (confirmed here against `/usr/local/bin/ailang` v1.8.0: `ailang
lock` prints `✓ Generated ailang.lock (0 packages)` and exits 0 for `version = "one"`), but the
current dev tree (`origin/dev`, grafted HEAD cc0ebdd, 2026-12-29 — post-v1.8.0) already implements
the exact requested behaviour:

- `PackageManifest.Validate` (`internal/pkg/manifest.go:344-350`) rejects a `[package].version`
  whose core (pre-`+` build-metadata part) fails `ParseSemver` or whose first character is not a
  digit (the digit test exists because `ParseSemver` happily accepts the compiler's own `dev` and
  `unknown` placeholders). The error names the field exactly as the missing-edition error does:
  `[package].version "one" is not a version (use major.minor.patch, e.g. "0.1.0")`.
- `ailang lock` goes through `pkg.LoadManifest(cwd)` (`cmd/ailang/pkg_commands.go`, `pkgLockCommand`)
  → `LoadManifestFile` → `Validate`, and `ailang lock --check` goes through `LoadManifest`
  (`internal/pkg/lockcheck.go`, `pkgLockCheck`), so both lock paths refuse the manifest at read
  time — nothing reaches lock generation.
- `TestLoadManifest_VersionMustBeAVersion` (`internal/pkg/manifest_test.go:733-748`) pins it:
  `"one"`, `"1"`, `"1.x.0"`, `"latest"`, `"dev"` must fail and be named in the error;
  `"1.2.3-rc1"`, `"1.2.3+build.5"`, `"1.2.3-rc.1+b"` must pass.

So the ask is done and awaiting release. Two residual notes for the next reviewer of this row,
neither a reason to keep it open:

1. **No changelog entry.** None of the `changelogs/unreleased/2026-12-29-*.md` files nor
   `CHANGELOG.md` mentions the version validation. When this ships in the release after v1.8.0
   the release-manager lane should get one line under Fixed, since the report shows an author
   was silently blocked (`t/h3` could be locked but never depended on).
2. **Version-skew confusion, not a bug.** The reporter's attached binary metadata says the ops
   binary is `v1.6.3-11-gbc82a21` while the report says "Seen on v1.8.0", and the dev tree is
   already past both. The report is correct for the binary it was seen on; it is stale against
   `origin/dev`. If it is filed as a GitHub issue, close it pointing at the release that carries
   `Validate`'s version check rather than merging anything.

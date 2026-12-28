### Added — hiding and removing published versions (2026-12-28)

The registry's maintainer can hide a version (`ailang pkg unpublish vendor/name@x.y.z --hide`): it is
no longer offered, and projects that lock it keep working with a warning. `--restore` offers it
again. Each change adds a date, a category and a neutral note to a public record that is never
edited. `pkg info`, `pkg versions`, `install`, `lock` and the package pages show it. New page: how to
report a package (`docs/docs/guides/report-a-package.md`).

### Changed — `ailang unpublish` removes the files and keeps the record (2026-12-28)

Removing a version now deletes every stored copy of its files, keeps a private copy for 12 months,
leaves the public record in place, and never frees the version number. It needs the maintainer's key;
a scoped key can no longer unpublish. The server refuses to remove until `REGISTRY_PRIVATE_BUCKET` is
set.

### Fixed — "latest" is the highest version, and a failed read no longer shortens the index (2026-12-28)

Rebuilding the registry index took the last version listed as the latest (0.9.0 over 0.10.0), and
wrote a shorter index if listing or reading failed. Publishing a fix for an older version line also
made it the latest. All index changes now share one rule.
Design: `design_docs/planned/v1_8_0/m-registry-licence-provenance.md`.

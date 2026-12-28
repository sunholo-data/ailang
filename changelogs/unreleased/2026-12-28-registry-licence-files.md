### Fixed — published packages carry their licence and notice files (2026-12-28)

`ailang publish` left `LICENSE` and notice files out of the package without saying so. It now packs
`LICENSE`, `LICENSE.txt`, `LICENSE.md`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and the `LICENSES/` folder
from the package root, and they arrive on the installing machine with the same bytes. A package
without these files packs to the same bytes as before, and content hashes do not change.

### Added — packages declare their licence and sources (2026-12-28)

`ailang.toml` has an `[attribution]` table: what a package is based on, with version, link, licence
and relation for each source, and how AI was used. `ailang pkg quality`, `pkg info` and `pkg docs`
show it, and the registry keeps it with the licence and a hash of each licence file for every
version. Everything is shown as declared by the author.

Seven new checks, all warnings: `PUB033` (licence missing or not an SPDX expression), `PUB034` (no
licence text), `PUB035` (`[attribution]` missing or incomplete), `PUB036` (no notice for ported or
close code), `PUB037` (licences that conflict or need review), `PUB038` (text names an unlisted
source), `PUB039` (wording a reader cannot check). None blocks a publish. `pkg quality --strict`
fails on `PUB033` to `PUB037`, except where `PUB037` asks for a review. Older `ailang` versions read
manifests with the new table. Guide: `docs/docs/guides/package-publishing.md`.
Design: `design_docs/planned/v1_8_0/m-registry-licence-provenance.md`.

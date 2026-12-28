### Fixed — published packages carry their licence and notice files (2026-12-28)

`ailang publish` left `LICENSE` and notice files out of the package without saying so. It now packs
`LICENSE`, `LICENSE.txt`, `LICENSE.md`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and the `LICENSES/` folder
from the package root, and they arrive on the installing machine with the same bytes. A package
without these files packs to the same bytes as before, and content hashes do not change.
Design: `design_docs/planned/v1_8_0/m-registry-licence-provenance.md`.

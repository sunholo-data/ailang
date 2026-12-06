### Fixed — Repeated nightly failures keep mission idle fingerprints stable (2026-12-06)

Nightly rig reports on new commits could repeatedly wake a product mission even when the failing targets stayed the same. The idle check now uses the latest report's failing target set per report kind and falls back to report identity when the list is missing or invalid. [Stapledon nightly issue #392](https://github.com/sunholo-data/stapledons-godot/issues/392)

This fixes ticket idle-fingerprint:own-record-merge-rewakes-nightly.

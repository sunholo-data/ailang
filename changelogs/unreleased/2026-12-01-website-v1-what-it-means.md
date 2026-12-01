### Changed — website: what 1.0 means, on the homepage and its own page

The homepage hero badge links to the 1.0 page and names the release candidate in soak (it switches to
"AILANG v1.x is out" once `STABLE_RELEASE` is a 1.x version), and a new "What 1.0 means" section sits
under the hero: the stability promise, soundness fixes, and the downstream check. `docs/why-1-0` is
retitled "What 1.0 Means" and gains the release status, what is and is not promised, the soundness
clause, how the release was checked, the two static effect gaps that ship in 1.0.0, and the 1.0.x
plan. The upgrade guide no longer says nothing broke after `v0.64.0`: a new section lists each
release-candidate soundness error (`MOD017`, `MOD018`, `TC_UNBOUND_TYPE_001`,
`TC_AMBIGUOUS_TYPE_001`, `TC_CONTRACT_002`, `TC_CALLBACK_ROW_001`, `TC_TEST_001`, checked `let`
annotations, callback contract effects) with its fix, and the `--caps` relaxation.

### Fixed — pinning a version with the installer

`VERSION=v0.64.1 curl -fsSL …/install.sh | bash`, as the getting-started page and the installer's own
header showed it, set `VERSION` for `curl` only, so the pin was ignored and the latest release was
installed. The documented form is now `curl -fsSL …/install.sh | VERSION=v0.64.1 bash`.

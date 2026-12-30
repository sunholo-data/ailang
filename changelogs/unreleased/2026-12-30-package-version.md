### Fixed

`ailang lock` now rejects incomplete or malformed `[package].version` values such as `1.2` and `1.2.3+` when reading the manifest. Valid prerelease and build identifiers remain supported (#3071).

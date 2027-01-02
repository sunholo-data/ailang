### Fixed

- AILANG now checks the full `[package].version` when reading `ailang.toml`. Commands such as `ailang lock` reject incomplete versions like `1.2`, leading zeroes like `01.2.3`, and malformed suffixes like `1.2.3-rc..1`. Valid prerelease and build identifiers such as `1.2.3-rc.1+build.007` are preserved. [#3071](https://github.com/sunholo-data/ailang/issues/3071)

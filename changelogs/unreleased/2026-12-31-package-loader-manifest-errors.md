### Fixed

- Package imports now report the path and cause of an invalid `ailang.toml` instead of suggesting the manifest or lock file is missing. Relative imports also reject broken dependency manifests even when a sibling file exists at the default path. Related to [#3072](https://github.com/sunholo-data/ailang/issues/3072).

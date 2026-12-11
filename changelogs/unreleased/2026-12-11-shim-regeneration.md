### Fixed — Package shim regeneration instructions

Generated Windows and POSIX shims now explain that the registry reinstall command requires a published package. For local packages, rerun `ailang install --path` with the source directory and any custom `--bin-dir`. [#2602](https://github.com/sunholo-data/ailang/issues/2602)

### Fixed

- `ailang add --git` and `ailang pkg notify-upgrade` now report the cause of an invalid `ailang.toml` instead of calling it missing. Upgrade notifications also stop if a declared path dependency's manifest cannot be loaded ([#3072](https://github.com/sunholo-data/ailang/issues/3072)).

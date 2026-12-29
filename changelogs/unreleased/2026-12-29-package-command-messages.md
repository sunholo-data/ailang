### Fixed — package commands and `?` errors say what is wrong and where

- `ailang pkg --help` no longer offers `add --registry`, which never existed. `pkg add vendor/name` without a version now names the commands that work.
- An `ailang.toml` that exists but is invalid is reported with its own problem, not as "no ailang.toml found … Run 'ailang init package' first" (`add`, `lock`, `tree`, `publish`).
- `[package].version` must be a version: `version = "one"` was accepted by `ailang lock`.
- VER002 no longer advises "raising" the `ailang` floor to a lower one when an imported name was removed; it gives the replacement only.
- Structured errors print their file, line and column, so `?` inside an unannotated lambda (`TC_TRY_RETURN_TYPE`) can be found.
- The standard library functions documented as "since v1.8.0" (`std/fs` metadata and streaming, byte readers, extra crypto, time zones, in-memory compression, `decodeStrict`, `randomBytes`) shipped in v1.7.0, and now say so.

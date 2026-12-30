### Fixed

- Missing type class instances no longer suggest importing the nonexistent `std/prelude` module. When a built-in instance is missing, the type checker explains how to restore it by unsetting `AILANG_NO_PRELUDE`.

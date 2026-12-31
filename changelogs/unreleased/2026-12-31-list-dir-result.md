### Added

- `std/fs.listDirResult` returns sorted entry names in `Ok` or a read error in `Err`, so callers can recover when a directory disappears or is unreadable (#3099).

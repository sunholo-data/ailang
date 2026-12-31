### Fixed

- `std/terminal.readEvent` now reports one `InputFailure` for an APC, DCS, or OSC reply containing invalid UTF-8 and preserves the next key.

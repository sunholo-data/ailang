### Fixed

- When Ctrl-X or Ctrl-Z cancels an unfinished terminal control sequence, `std/terminal.readEvent` now reports one `InputFailure` and delivers subsequent keys normally.

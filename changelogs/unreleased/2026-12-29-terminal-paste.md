### Fixed — multiline terminal paste (2026-12-29)

Native terminal sessions now deliver bracketed paste as one Key(Text(...)) event. Embedded newlines stay in the text, and the next key remains available. Invalid UTF-8, incomplete input at EOF and pastes larger than 256 KiB return InputFailure.

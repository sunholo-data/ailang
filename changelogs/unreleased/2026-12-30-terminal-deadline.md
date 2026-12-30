### Fixed — terminal input after an expired escape sequence

When several reads arrived before the decoder reported an incomplete escape sequence, it could discard digits typed after the deadline. Those digits now arrive as text after the error.

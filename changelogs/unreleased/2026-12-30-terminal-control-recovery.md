### Fixed

- Native terminal input now reports a partial Alt character once when another key interrupts it, the input times out or the stream ends. A delayed read also preserves Enter, Ctrl+C and Unicode text after a malformed control sequence.

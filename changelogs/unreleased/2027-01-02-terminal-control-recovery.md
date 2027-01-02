### Fixed — Terminal input after an oversized escape sequence

An unfinished CSI or SS3 sequence could swallow keys long after `readEvent` reported
the input error. The decoder now stops discarding the sequence at the original
30 ms escape deadline, so later keystrokes reach the program.
See [terminal input recovery](design_docs/implemented/v0_54_0/m-terminal-ui-native-input.md#input-decoding-and-resize).

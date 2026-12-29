### Fixed — terminal replies leaked into typed input (2026-12-29)

`std/terminal.readEvent` now consumes APC, DCS and OSC replies through BEL or ESC followed by a backslash. Each unsupported reply produces one `InputFailure` and preserves the next key, even across reads. [#2983](https://github.com/sunholo-data/ailang/issues/2983)

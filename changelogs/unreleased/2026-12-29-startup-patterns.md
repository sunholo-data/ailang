### Changed — every command starts about 3 ms sooner (2026-12-29)

`ailang` compiled about 60 regular expressions at each start, also for a program that uses none of them. Each one is now
compiled when it is first used. A program that prints one word needs 17.8 ms of processor time instead of 21.4 (medians of 377
runs on a busy M4 Max; Python: 21.3).

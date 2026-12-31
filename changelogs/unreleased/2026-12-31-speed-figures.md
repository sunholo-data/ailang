### Added — The website shows how fast AILANG is, from one measured data file (2026-12-31)

The home page races small programs against Python and shows each release. The speed page lists all 23 larger programs, including those where Python is faster. `make speed-figures` measures the released binaries and writes every number; `make check-speed-figures` fails in CI when the page and the data differ, or when the figures lag behind a release for more than 45 days.

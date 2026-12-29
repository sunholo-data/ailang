### Fixed — reading a string by index with `substring` is no longer quadratic (2026-12-29)

`substring(s, i, i + 1)` read the whole string on every call, in the evaluator, the builtins and the
VM. One pass over 80,000 characters took 1.7 s for ASCII and 8.4 s with one `±` in ten characters
(v1.8.0). It now takes 0.03 s and 0.28 s, start-up included. Reported from a file check that needed
14 to 71 s for texts of 60 to 280 kB, where the sandbox allows about nine.

All three engines now use `strutil.RuneSlice`. It remembers, for the last four strings of 256 bytes
to 64 MiB, whether the text is ASCII and where every 64th character starts. Results are the same as
before, negative and inverted ranges and invalid UTF-8 included. A slice of valid non-ASCII text now
shares memory with its string, as ASCII slices already did. Scans of invalid UTF-8, and scans that
switch between more than four long strings, are still slow.

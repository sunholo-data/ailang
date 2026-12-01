### Fixed — `verify` names the calls it cannot check instead of dropping them

A function with no `ensures` whose calls to a callee with a `requires` could not
be checked (an effectful caller, or one outside the decidable fragment, such as a
record mixed with bitwise operators, which the scalar-only 64-bit mode does not
encode) used to print nothing. `verify` now prints `◌ CALLS NOT CHECKED <fn>` with
the callees and the reason, a stderr `Note:` line, and a `requires_unchecked`
caveat in `--json`; `check --verify` lists them under
`uncontracted_requires_unchecked`, separate from `uncontracted_requires_violations`.
A call the solver leaves undecided is reported the same way. Advisory: the exit
status is unchanged, `--strict` included. In `examples/chess`, `pieceAt` passing
an unconstrained square to `bit` (which requires 0..63) was the silent case.

### Fixed — countdown induction works in the 64-bit (bitwise) mode

The countdown proof's decrease guard and `n >= 0` floor were emitted as `Int`
comparisons, which are ill-sorted when a bitwise body puts the goal in the
64-bit mode, so the proof silently backed out and every bitwise countdown stayed
`inconclusive (bounded)`. Both are now signed bit-vector comparisons there.
`examples/chess/board.ail`'s `popcount` is rewritten as a countdown over at most
64 bit positions (`popcountWithin`, proved `countdown on n`), so
`ailang verify --strict examples/chess/board.ail` passes.

### Fixed — `bench/vm_chess_perft/check_replays.sh` runs on macOS bash 3.2

An empty `flags` array under `set -u` aborted the script on bash 3.2.

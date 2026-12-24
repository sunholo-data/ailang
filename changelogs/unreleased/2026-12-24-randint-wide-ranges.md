### Fixed — `randInt` crashed on very wide ranges (2026-12-24)

`randInt(0, 9223372036854775807)` stopped the program with a Go panic, on both engines and in every
Rand mode. So did any other range of more than 9223372036854775807 numbers, such as the smallest to
the largest int. All of them work now, and every number in the range is equally likely.

A seed still gives the same numbers as before for every range that worked.

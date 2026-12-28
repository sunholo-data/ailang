# Independent programs, round 3 (2026-12-28)

Eight everyday programs, each with a Python version that prints the same. The author, an agent, had the language guide, the
standard library docs and one line per task. It was told not to look at the repository and not to tune for speed. The tasks
were fixed before any result was seen. Nothing in the compiler was changed before the
measurement in the table.

All answers are right with `AILANG_COMPILE` off, `on` and `always`. **Two of eight gain 1.4x or more, none gains 2x, and none
of the rest changes by more than 5%.** CPU milliseconds, least of seven runs taken in turn, on a busy laptop, so only the ratios
within a row mean much. The ratio is the median of the seven pairs.

| Program | VM | Compiled | Python | VM / compiled | What keeps the main work on the VM |
|---|---|---|---|---|---|
| smoothing | 1,853 | 999 | 1,455 | 1.76 | `judge` returns an `Option` |
| epidemic | 3,103 | 2,161 | 1,871 | 1.44 | a `Map` holds the exposure |
| timetable | 1,309 | 1,193 | 898 | 1.04 | `sortBy` |
| ledger | 2,678 | 2,703 | 1,621 | 1.02 | records with strings, `Option` |
| warehouse | 3,140 | 3,150 | 1,532 | 1.01 | product records hold a name (string) |
| spellcheck | 2,294 | 2,154 | 1,164 | 0.99 | strings |
| delivery | 3,144 | 3,195 | 4,205 | 0.98 | `findImprovement` returns an `Option` |
| sudoku | 1,680 | 1,743 | 869 | 0.97 | `contains`, and a type with a list in a constructor |

The last column is the refusal that `ailang disasm` prints for a central function. It names the first reason only: removing it
may show another.

Run one from the repository root: `ailang run --entry main --caps IO benchmarks/numeric/independent3/delivery.ail`.

**Later the same day** compiled code learned `Option`, chosen because of these programs, so what follows is not evidence of how
new programs fare. `delivery` went from 0.98x to 16x (1,745 to 92 ms), and `smoothing` stayed at 1.7x.
Then it learned to carry strings: `spellcheck` 5.2x (1,426 to 268 ms) and `warehouse` 2.6x (1,350 to 511 ms).
`sortBy` and `contains` followed. `timetable` and `sudoku` did not gain: their main work also needs maps, and lists in constructors.

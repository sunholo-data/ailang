### Changed — Faster decimals, lists and maps on the bytecode VM

Measured with `bench/lang_compare`, CPU time before and after:

- Decimal arithmetic: a Mandelbrot run takes 0.81 s instead of 1.72 s, level with Python.
- Matching `h :: t` allocates nothing: 12 queens takes 2.76 s instead of 5.64 s.
- `M.insert` is 1.5× faster and uses 42% less memory over 600,000 inserts. `M.fromList` is 2.5× faster.
- A value on the VM takes 32 bytes instead of 40.
- Results and error causes are the same. A VM error can name one of the new instructions `LIST_LEN`, `LIST_GET` and `LIST_TAIL`.

### Fixed — Teaching prompt and `std/set` overstated the cost of maps, sets and `::`

- `M.insert`, `S.insert` and `S.remove` are O(log n), and `x :: xs` is O(1) amortized. The prompt called all of them O(n) and advised against using them once per loop step.

### Fixed — `ailang disasm` printed wrong builtin numbers

- `BUILTIN_CALL` mixed the argument count into the number. It now prints the real number and the builtin's name.

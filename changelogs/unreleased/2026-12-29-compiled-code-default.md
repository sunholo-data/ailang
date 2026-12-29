### Changed — `ailang run` compiles busy number functions to machine code by default (2026-12-29)

`AILANG_COMPILE` is now `on` unless you set it. The VM notices the functions in which a program spends its time, and compiles those that only calculate while the program runs. Results and errors are the same. Programs that calculate a lot gain the most: 19 of our 23 number benchmarks got faster and one, `sudoku`, 3 to 4% slower. Of 8 everyday programs by an author who did not know the compiler, 2 gained 1.4x or more when first tried. Short programs, and those that wait for files or the network, take as long as before. `AILANG_COMPILE=off` turns it off. `ailang test`, `serve-api`, the REPL and the browser build do not compile.

- On a system that cannot run compiled code, a program stays on the VM.
- If the compiler itself fails, the program goes on without compiled code and says so on stderr.
- The compiled code is now also tested on arm64 in CI.

### Fixed — a wrong `AILANG_COMPILE` value is an error (2026-12-29)

With a value such as `AILANG_COMPILE=yes`, or `on` where the system cannot run compiled code, the whole program ran on the slow evaluator without a message. Both now stop with an error that says why.

### Fixed — compiled code: the recursion limit through callbacks, and `partition` (2026-12-29)

Two faults of `AILANG_COMPILE=on`, found before it became the default:

- A recursion through a callback of `map`, `filter`, `any`, `all`, `flatMap` or another list function reached the recursion limit only after two or three times as many levels as on the VM. The limit is now the same.
- `partition` asked its function twice for each element. A function that called `partition` again through it took twice as long with every level.

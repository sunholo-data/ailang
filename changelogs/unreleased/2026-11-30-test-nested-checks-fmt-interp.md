### Fixed — `ailang test`: a false check inside a nested block fails the test (#614, 2026-11-30) (soundness)

#604 made every top-level bare expression of a named `test` body a check, but a nested block still
threw away every expression except its last. So
`test "t" { if true then { add_one(1) == 99; add_one(1) == 2 } else false }` printed
`All tests passed!` and exited 0. The same held at any depth: a match-arm block, a `let` value block,
or a lambda body inside the test.

The rule now holds at every depth: in a named test body, every expression of a nested block except
its last is a check. A false one stops the test with
``RT010: unreachable code reached: test check failed: `(add_one(1) == 99)` (at file.ail:9:5)``. The
check halts the test instead of returning a value, because a nested block's value flows into its
parent at whatever type the parent needs. It fails the same way on the evaluator, on `--bytecode`, and
in batched and per-body runs.

**Rejects previously accepted programs.** As at the top level, a NON-bool value discarded inside a
nested block of a test body is now a type error: `TC_TEST_001` from `ailang check` (`if condition …
cannot unify … int vs bool`), and the test fails under `ailang test`. Migration: bind a value you mean
to keep with `let`, or delete it if it is dead code. Measured over this repo's 66 files with named
tests (210 tests): no existing test changed verdict.

### Fixed — `ailang fmt` keeps every string interpolation, including nested ones (#2144, 2026-11-30)

`ailang fmt` refused programs that check and run, failing with `round-trip verification failed
(formatter defect); AST changed`. It refused:

- a string that is entirely one hole (`"${x}"`, `"${r == "x"}"`, `"${"x"}"`);
- nested interpolation (`"c: ${show("a${r}")}"`);
- a `match` or a block inside a hole;
- a `--` inside a nested string.

Because `fmt --write` is atomic, one such file blocked a whole batch.

The `show` that wraps each hole is marked as the builtin, and `"${…}"` is its only source spelling. A
hand-written `show(…)` parses without the mark. Whenever re-sugaring gave up, the formatter printed
the call form, so the program changed. Every interpolation hole is now printed as an interpolation.
Holes are printed in place, so a `match` keeps its usual multi-line layout inside `${…}`. Whether the
lexer can read a hole back is decided by the lexer's own hole scanner. The only shape it cannot read
is a `}` spelled as an escape inside a string two holes deep. That shape is a formatter error, never
a silent respelling. Swept over the 728 `.ail` files in `examples/`, `std/` and `tests/`: all 684
formattable files are idempotent and check exactly as before.

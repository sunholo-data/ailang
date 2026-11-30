### Fixed — `ailang test`: a false check inside a nested block fails the test (#614, 2026-11-30) (soundness)

#604 made every top-level bare expression of a named `test` body a check, but a nested block still
threw away every expression except its last. So
`test "t" { if true then { add_one(1) == 99; add_one(1) == 2 } else false }` printed
`All tests passed!` and exited 0. The same held at any depth: a match-arm block, a `let` value block,
or a lambda body inside the test.

The rule now holds at every depth: in a named test body, every expression of a nested block except
its last is a check. A false one stops the test with
``test check failed: `(add_one(1) == 99)` (at ctl.ail:9:16)``, naming the check and the position of
its `==`. The check halts the test instead of returning a value, because a nested block's value flows
into its parent at whatever type the parent needs. It fails the same way on the evaluator and on
`--bytecode` (where it counts as a body that ran on the VM, not a fallback, and is not a
`--strict-bytecode` failure), in batched and per-body runs. A user's own `unreachable("…")` is never
mistaken for one: only the exact messages the test body's own checks produce are. A check inside a
lambda's body runs each time the lambda is called. The one exception is a function literal that
declares an effect a pure test body cannot perform (`! {IO}`): the test can never call it, so its
checks could never run, and `ailang test` reports the body's purity error instead. A ghost effect
(`! {Debug}`) does not exempt a function literal, because a pure body can call it.

**Rejects previously accepted programs.**

- As at the top level, a NON-bool value discarded inside a nested block of a test body is now a type
  error: `TC_TEST_001` from `ailang check` (`if condition … cannot unify … () vs bool`), and the test
  fails under `ailang test`. Migration: bind a value you mean to keep with `let`, or delete it if it is
  dead code.
- A test body with nested checks may not bind the name `unreachable` anywhere (a `let`, a lambda
  parameter, a pattern variable or record pun). `ailang check` (`TC_TEST_001`) and `ailang test` both
  refuse it. The failing check calls `unreachable`, and the test harness re-parses the body, where a
  binding of that name could capture the call and let a false check pass. Migration: rename the
  binding.
- A discarded Debug call in a nested block of a test (`log("probe")` followed by more code) is a
  discarded non-bool value like any other. Migration: `let u = log("probe")`, as at the top level.

Measured over this repo's 66 files with named tests (210 tests) and the 248 downstream files with
named tests (3156 tests): no existing test changed verdict.

### Fixed — `ailang test`: a local `show` no longer captures string interpolation (2026-11-30) (soundness)

The test harness prints a named test body back to source and re-parses it. It printed an
interpolation's hole as a plain `show(x)` call, so in `test "t" { let show = \x. "1"; "${2}" == "1" }`
the local `show` replaced the builtin and the test passed. The harness now prints interpolations as
interpolations, which re-parse to the builtin. The lexer cannot read back a brace or quote spelled
as an escape inside a string two holes deep. Such a hole is printed in the call form instead, which
is safe when the body binds neither `show` nor `concat_String`. When the body binds one of them,
the test fails with one clear harness error that names the hole and the binding.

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
lexer can read a hole back is decided by the lexer's own hole scanner. What it cannot read is a brace
or quote spelled as an escape (`\x7d`, `\x7b`, `\x22`) inside a string two holes deep. Such a hole is
a formatter error, never a silent respelling. Swept over the 728 `.ail` files in `examples/`, `std/`
and `tests/`: all 684 formattable files are idempotent and check exactly as before.

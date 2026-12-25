### Changed — The engine parity gate compares refusals, budgets, recursion limits and traces (2026-12-25)

`make vm-parity` compared output, exit code and error text with almost every capability granted. It now also runs each
program with exactly what it needs, and then with one thing less at a time (M-VM-SINGLE-ENGINE, Phase 0):

- without each capability it uses, with a budget one too small for each effect, and with a recursion limit one too low.
  Both engines must refuse with the same text and exit code, after the same trace events
- with a standard trace, and with hidden values (`AILANG_TRACE_VALUES=off`), after times and ids are normalised
- against saved results in `tests/vm_corpus/results.json`: output, errors, a hash of the trace, budgets and depth.
  `make vm-parity-update` rewrites them

Deep traces are compared as soon as the VM records them. Nine programs in `tests/vm_corpus/effects/` cover nested
budgets, `@min`, budgets in callbacks, several effects at once, recursion depth and labelled values.

### Fixed — The VM no longer counts `println` without an import as a recursion level (2026-12-25)

The compiler wraps `println` from the prelude, and a built-in used as a value, in a small function. The VM counted that
function towards `--max-recursion-depth`; the evaluator did not. A program at the exact limit failed with `RT_REC_003` on
the VM only.

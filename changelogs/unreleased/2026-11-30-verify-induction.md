### Added — `ailang verify` proves recursive contracts by induction (D-T1)

Decision D-T1 (`design_docs/planned/v0_64_0/m-verify-coverage-tail.md` T6) was ruled on 2026-11-30:
option (a) structural list induction plus the integer countdown shape, both on by default. A
`decreases` clause (option b) is deferred. Two shapes are now proved for every input, where before
they stopped at `inconclusive (bounded: depth 2)`:

- **structural on xs**: every self-call passes, as one argument, the tail `rest` of a
  `x :: rest` / `[x, ...rest]` pattern on that same parameter.
- **countdown on n**: every self-call passes `n - k` (`k` a literal `>= 1`) and the function's
  `requires` implies `n >= 0`, which is proved in the same query.

Each self-call is encoded as an uninterpreted value constrained by the function's own
`requires => ensures` (the induction hypothesis), guarded by the measure decreasing, and the
self-call's `requires` is checked through the existing call obligations. `internal/smt/induction.go`
lists the soundness conditions. Mutual recursion, recursion through a helper or under a lambda, and
any non-decreasing call keep bounded unrolling. Induction runs after the bounded result and changes a
verdict only on an inductive `unsat` with every obligation discharged. A counterexample is never
retried, and a row the bounded run already verified keeps its bounded verdict if the inductive proof
would add a caveat it lacked (the hypothesis can invent a spurious `int_overflow` model). Rows print
`✓ VERIFIED (inductive: structural on xs)`; `verify --json` and `verify --package --json` results gain
`induction`. `VerifyOptions.Induction` (`off`, `structural`, `structural+countdown`) selects the mode
for library callers and the gap map.

Gap map, 2026-11-30 (8 corpora, 808 contracted results): 8 rows become verified (`decodeBlocksPaged`,
`pptxTakeFitting`, world `countAllowed` ×2, `emlUnique`, `extractSignatureParts`,
`pdfAiPagesCountLines`, `sumTo`); no other verdict changes; still 16 counterexamples. Fixtures with
false contracts and near misses are in `internal/smt/testdata/recursion/induction.ail`.

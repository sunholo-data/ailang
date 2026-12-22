### Fixed — SMT-LIB encoder sort-qualifies polymorphic `mk_TupleN` constructors (#2875, 2026-12-22)

- `encodeTuple` (`internal/smt/tuple_sorts.go`) now emits sort-qualified `((as mk_TupleN (TupleN T0 ...)) ...)` constructors via `constructorSymbol` (matching `Option` and `Result`) instead of bare `(mk_TupleN ...)`, eliminating Z3 4.16+ `ambiguous constant reference` (`verifier_error=1`) failures when multiple distinct `TupleN` instantiations exist in the same verification closure.
- `ReplaceSelfCalls` (`internal/smt/unroll.go`) preserves `CoreNode` IDs when rewriting recursive self-calls so unrolled tuple and constructor expressions retain their checked node types.
- `isTupleValue` (`internal/smt/model_format.go`) accepts sort-qualified `(as mk_TupleN (TupleN ...))` terms in Z3 counterexample models for both display formatting and witness replay while rejecting mismatched tuple sorts.

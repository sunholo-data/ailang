### Fixed — `==` and `!=` in a match guard work on types that derive `Eq`

`match s { SA(n) if g == High => n, _ => 0 }` stopped with `eq_Int: expected IntValue` when `g` was a type with
constructors or a record. The type checker filled in the comparison to use in a match arm's body but not in its guard, so
the guard used the one for int. Regression program: `tests/vm_corpus/programs/guard_equality.ail`.

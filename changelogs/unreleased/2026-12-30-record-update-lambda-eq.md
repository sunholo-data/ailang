### Fixed

- Record updates inside lambdas passed to `map` and `filterMap` now preserve the named record type, so lists of records with `deriving (Eq)` can be compared even across modules (#3066).

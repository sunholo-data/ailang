### Fixed — `ailang verify`: a name used in two modules no longer stops a proof (#3017)

- When two loaded modules define a function with the same name (`std/option.map` and `std/list.map`,
  or two packages' `parse`), contracts that reach it are now checked against the function the call
  names. Before, they were skipped with "the verifier resolves callees by bare name". In the
  published packages this skipped 449 contracts; it now skips none.
- Most of those contracts then meet another limit, usually a generic function's signature, and are
  still skipped for that reason. 44 more are proved.
- A colliding helper appears in messages and in `verify --json` with its module, for example
  `std/option.map`. Names in the module being checked are unchanged.

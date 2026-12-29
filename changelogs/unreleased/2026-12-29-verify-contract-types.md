### Fixed — `ailang verify`: three causes of Z3 errors on correct programs

- A helper's `requires` and `ensures` are read with the types of the module that declares them,
  not the caller's. `requires { xs != [] }` over `[string]` ended every caller in
  `Sorts (Seq String) and (Seq Int) are incompatible`, including callers that break it.
- A function that reads a module constant is skipped, with the constant named, instead of ending in
  `unknown constant`. A helper that reads one is used through its contract.
- `isNone`, `isSome` and a guarded `None` arm work when a query uses `Option` at two element types.

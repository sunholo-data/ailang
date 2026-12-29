### Fixed — `ailang verify`: a false proof when a helper's parameter is named like a function without arguments

- **Soundness.** When a helper's contract uses its own parameter inside a lambda, such as
  `any(\x. x > nine, xs)`, and a function without arguments has the parameter's name (`nine()`), the
  contract was read with the function's value. `verify` could then report `VERIFIED` for a contract
  the function breaks. Present in v1.8.1 and earlier. `verify --exercise` did report it, as
  `CONTRADICTED`. If you have such a helper, verify its callers again.
- A helper's parameter inside a lambda in its contract now has its value there. Such callers used to
  end in a Z3 error, `unknown constant`.
- A local name that nothing binds is refused by name instead of being passed to Z3.

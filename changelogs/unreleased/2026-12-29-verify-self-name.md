### Fixed — `ailang verify`: two false proofs when unrelated things share a name

- **Soundness, same name as a library function.** A function that calls a natively encoded library function with its own name, for
  example your own `absInt` calling `std/math.absInt`, was treated as recursive, and the library
  call was replaced by the function itself. `verify` could then report `VERIFIED` for a contract
  the function breaks. Present in v1.8.0 and earlier. `verify --exercise` did report it, as
  `CONTRADICTED`. If you have such a function, verify it again.
- **Soundness, same name as a helper's constant.** When a helper's contract reads a constant of its
  own module, for example `limit`, and the calling function has a parameter or `let` with that
  name, the contract was read with the caller's value. `verify` could then report `VERIFIED` for a
  contract the function breaks. Present in v1.8.0 and earlier for helpers used through their
  contract, such as recursive ones.
- A pattern variable with the function's name is no longer taken for a recursive call, and a
  helper's parameter no longer replaces a library function of the same name in its contract.

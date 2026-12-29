### Fixed — `ailang verify`: two false proofs when unrelated things share a name

**v1.8.0 and earlier could report `VERIFIED` for a contract that the function breaks, in the two cases
below. If your code has either, verify those contracts again with this version.**

- **Soundness, same name as a library function.** A function that calls a library function with its
  own name, for example your own `absInt` calling `std/math.absInt`, was treated as recursive, and
  the library call was replaced by the function itself. `verify --exercise` did report the
  contradiction.
- **Soundness, same name as something in a helper's contract.** When a helper's contract uses a name
  of its own, for example a module constant `limit` or the `x` in `any(\x. x > n, xs)`, and the
  calling function has a parameter or `let` with that name, the contract was read with the
  caller's value. This concerns helpers used through their contract, such as recursive ones.
- A pattern variable with the function's name is no longer taken for a recursive call, and a
  helper's parameter no longer replaces a library function of the same name in its contract.

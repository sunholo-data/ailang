### Fixed — `ailang verify` no longer proves false contracts when names clash (2026-12-29)

Z3 keeps all names in one table, and `ailang verify` wrote AILANG names into it unchanged. A name that also belonged to Z3, to the verifier or to another module could change what a contract meant, so a false contract could be reported as `VERIFIED`. This affects v1.8.0, v1.8.1 and probably earlier versions. No published package is known to have such a proof.

- Functions, record fields, `forall` variables and the verifier's own helper variables now each have their own mark in the Z3 script. A function named `div` or `abs` no longer replaces Z3's operator.
- Every generated script is checked before it reaches Z3. If a name has no mark, is declared twice or is hidden by a variable, the result is an error and never a proof.
- Z3 runs with strict typing, so it no longer converts between `int` and `float` inside expressions.
- **Newly skipped, each with its reason:** a type name that two loaded modules define differently, a type named like one of Z3's own, a constructor that starts with a lower-case letter, two needed types that share a constructor name, and a call of a function held in a local variable.
- A contract that needs a type the verifier cannot declare is now reported as skipped. It used to be a raw Z3 error.
- A new test generates programs whose names clash on purpose and compares each verdict with the bytecode VM. It runs in CI with a fixed seed and nightly with a new one.

Across 120 published packages one proof is lost: `ruleSource` in `sunholo/crew_core`, where two modules define `Strain` differently.

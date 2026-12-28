### Fixed — compiled code got `0 < (a & b)` wrong

With `AILANG_COMPILE=on`, a branch that compared zero with a bitwise and, with the zero on the left (`0 < (a & b)`, and also
`<=`, `>` and `>=`), could take the wrong side. `(a & b) > 0` and `==` were right. The cause is a bug in wazero 1.12.0
([issue 2620](https://github.com/wazero/wazero/issues/2620)); AILANG now generates code that does not meet it. No release had
the bug: compiled code is new, and off by default.

A new test, `TestKernelRandomIntegers`, makes random functions of integer operations and branches. It finds this bug in under
a second. The random programs we had never compared zero with a bitwise and.

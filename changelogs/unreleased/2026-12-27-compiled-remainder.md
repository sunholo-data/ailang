### Fixed — `AILANG_COMPILE=on` could give a wrong int for `%` on arm64

When a function kept many values at once, compiled code could return a wrong number for `%`, from the second call on. The cause
is in wazero 1.12.0, which can lose the quotient of a remainder. Compiled code now computes a remainder from a division, which
is not affected. The setting is off by default.

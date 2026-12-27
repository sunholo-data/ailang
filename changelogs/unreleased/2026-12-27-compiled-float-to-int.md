### Fixed — `AILANG_COMPILE=on` could give a wrong int next to `floatToInt` on arm64

With `floatToInt` in one branch and `%` in the other, compiled code could return a wrong number from the second call on. The cause
is in wazero 1.12.0's compiler; compiled code no longer uses the instruction that triggers it. The setting is off by default.

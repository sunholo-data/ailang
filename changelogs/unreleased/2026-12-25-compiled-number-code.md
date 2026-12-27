### Added — functions over numbers can run as machine code (`AILANG_COMPILE=on`, off by default)

`ailang run` can compile busy functions to machine code while a program runs. It covers functions over ints, floats, bools,
types with constructors, records and tuples of those, and lists and arrays of those. On five test programs (`benchmarks/numeric`) three ran 10 to
11 times faster and one 3 times; other programs do not change. Of four programs by an
author who had not seen the compiler, two are now 3 and 15 times faster, one 1.8 times, and one (rows in a list) no faster until lists in lists, below. Results and errors are the same as without it, which
`make vm-parity` and random programs check. It is experimental: set `AILANG_COMPILE=on` to try it. `ailang disasm` says why a
function is not compiled. Compiled code runs in [wazero](https://github.com/tetratelabs/wazero), a new dependency.
Design: `design_docs/planned/v1_6_0/m-wasm-numeric-kernels.md`.

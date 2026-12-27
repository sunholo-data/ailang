### Added — `AILANG_COMPILE=on` compiles code that builds lists, and lists in lists

Functions that use `[]`, `::`, `++`, lists of lists, or several lists in one record, tuple or loop now run as machine code. So do
`headOr`, `lastOr`, `nthOr`, `take`, `drop`, `reverse`, `filter`, `any`, `all` and `flatMap`, and types like `type Row = [float]`.
The chess example runs 4.1 times faster than on the VM (1.3 times before). Six programs that were not written for this run 4 to
14 times faster than on the VM. Results and errors are the same. It is off by default.
Design: `design_docs/planned/v1_7_0/m-kernel-list-memory.md`.

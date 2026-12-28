### Added — constructors that hold lists and arrays in compiled code

With `AILANG_COMPILE=on`, functions that use `Result[Array[float], string]`, `Option[[int]]` or a type of your own with lists in its
constructors can now run as machine code. The constructors of a type may also have fields of different types. Results and errors
are the VM's. Solving linear systems with the package `linalg` takes about half the time it did, a Kaplan-Meier analysis with
`survival` about a third less. Recursive types, such as trees, still run on the VM.

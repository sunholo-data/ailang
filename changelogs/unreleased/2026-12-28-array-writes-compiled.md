### Added — `std/array` `make`, `set` and `updateMany` in compiled code

With `AILANG_COMPILE=on`, functions that make or change arrays can now run as machine code. Results and errors are the VM's. A
least-squares fit with the package `glm` takes about a third of the time it did, because the list of changes no longer goes back to
the VM at each step. `accumulate`, `append` and `empty` still run on the VM.

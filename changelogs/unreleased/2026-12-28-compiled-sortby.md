### Added — `sortBy` and `contains` in compiled code

With `AILANG_COMPILE=on`, functions that call `std/list.sortBy` or `std/list.contains` can now run as machine code. Results and
errors are the VM's, also for a comparison function that is not a consistent ordering. A program that mostly sorts runs about 3.4
times as fast as on the VM. Sorting inside a function that uses maps, or a type with a list in a constructor, still runs on the VM.

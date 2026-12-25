// Package kernel compiles functions over numbers to machine code
// (M-WASM-NUMERIC-KERNELS). Statement IR goes in, one WebAssembly module comes
// out, and wazero compiles that for the CPU. There is no cgo.
//
// A function is eligible when it handles only ints, floats, bools, records and
// tuples of those, and lists and arrays of those. Everything else stays on the
// VM. Compiling changes how long a program takes and nothing else:
//
//   - An eligible function has no effects. So when compiled code meets an error,
//     or a limit the VM does not have, the VM runs that call again and its result
//     or error is the program's. Compiled code never words an error itself.
//   - Every loop turn and call counts, and every pollEvery-th goes back to Go, so
//     that the garbage collector can run and a cancelled context stops the run.
//   - The module imports poll and pure maths, nothing else.
package kernel

// Package kernel compiles functions over numbers to machine code
// (M-WASM-NUMERIC-KERNELS, M-KERNEL-LIST-MEMORY). Statement IR goes in, one WebAssembly module comes
// out, and wazero compiles that for the CPU. There is no cgo.
//
// A function is eligible when it handles only ints, floats, bools, records and
// tuples of those, and lists and arrays of any of these, lists included.
// Everything else stays on the VM. Compiling changes how long a program takes and nothing else:
//
//   - An eligible function has no effects. So when compiled code meets an error,
//     or a limit the VM does not have, the VM runs that call again and its result
//     or error is the program's. Compiled code never words an error itself.
//   - Every loop turn and call counts, and every pollEvery-th goes back to Go, so
//     that the garbage collector can run and a cancelled context stops the run.
//   - Memory is freed by copying what is still in use, see memory.go. There is no
//     reference from compiled code to a Go value or back.
//   - The module imports poll, floatToInt's out-of-range fallback, string
//     helpers, and the three remaining unported special functions (lgamma, erf,
//     erfc; all everyday std/math functions run in-module as lazy helpers —
//     see math.go), nothing else.
package kernel

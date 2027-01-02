package vm

// stopped reports whether the host stopped the run (VM.Stop). The VM asks at every
// call. Bytecode only jumps forward, so a program that runs on and on makes calls.
func (vm *VM) stopped() bool { return vm.Stop != nil && vm.Stop.Load() }

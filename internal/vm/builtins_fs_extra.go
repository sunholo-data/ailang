package vm

// Core-4 (v1.8.0) std/fs builtins are all effectful (! {FS}), so the VM
// dispatches them through OpEffectCall -> vm.callEffectBuiltin using
// bytecode.EffectBuiltinNames — NOT through BuiltinTable or HOFBuiltinTable.
//
// vm.callEffectBuiltin (internal/vm/effects.go) already handles:
//   - FS capability, budget, and trace gating via builtins.InvokeEffect
//   - Closure callback routing via vm.routeCallbacks()
//   - Opaque state preservation for type variable `a` and FoldStep[a]
//     (Continue/Stop) on _fs_foldLinesStep and _fs_foldChunksStep
//
// Therefore @core-integrator only needs to append Core4FSEffectBuiltinNames
// to bytecode.EffectBuiltinNames (append-only; no internal/vm/builtins.go
// table changes are required).

// Core4FSEffectBuiltinNames lists the IR names to append to
// bytecode.EffectBuiltinNames for Core-4 std/fs metadata, temp files, globs,
// and bounded streaming folds.
var Core4FSEffectBuiltinNames = []string{
	"__fs_stat",
	"__fs_copyFile",
	"__fs_glob",
	"__fs_tempDir",
	"__fs_createTemp",
	"__fs_foldLinesStep",
	"__fs_foldChunksStep",
}

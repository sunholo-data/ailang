package pipeline

import (
	"github.com/sunholo-data/ailang/internal/link"
	"github.com/sunholo-data/ailang/internal/types"
)

// RegisterBuiltinGlobalTypes gives a type checker the type of every
// `$builtin.<name>` reference, from the one builtin source of truth
// (builtins.AllSpecs, through link.RegisterBuiltinModule).
//
// The elaborator turns every builtin name into a VarGlobal under `$builtin`
// once AddBuiltinsToGlobalEnv has run, and the desugars emit such references
// on their own (string interpolation's `show`, the `concat_String` fold, `::`).
// Every checker that sees elaborated code needs these types; the single-file
// pipeline, the REPL and the wasm module registry all call this, so a builtin
// added to the spec registry is typed on every path (#2409: the REPL had no
// copy of this step and rejected `"${show(1)}"` and `1 :: []`).
func RegisterBuiltinGlobalTypes(tc *types.CoreTypeChecker) {
	modLinker := link.NewModuleLinker(nil)
	link.RegisterBuiltinModule(modLinker)
	builtinIface := modLinker.GetIface("$builtin")
	if builtinIface == nil {
		// RegisterBuiltinModule always registers $builtin; reaching here is a
		// linker bug, and every builtin reference would fail to type later.
		panic("pipeline: link.RegisterBuiltinModule registered no $builtin interface")
	}
	for _, item := range builtinIface.Exports {
		tc.SetGlobalType(item.Ref.Module+"."+item.Ref.Name, item.Type)
	}
}

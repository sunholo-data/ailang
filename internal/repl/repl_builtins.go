package repl

import (
	"github.com/sunholo-data/ailang/internal/elaborate"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/types"
)

// The REPL prompt (native and wasm) resolves builtins exactly as the file
// pipeline does (#2409): every name in the builtin spec registry
// (builtins.AllSpecs) elaborates to a `$builtin` VarGlobal, the checker types
// those from the same registry (pipeline.RegisterBuiltinGlobalTypes), and the
// evaluator resolves them through runtime.BuiltinRegistry, which is built from
// that registry too. Before, the prompt elaborated with no builtin globals and
// leaned on the hand-kept environment eval.registerBuiltins sets (println,
// show, toText, unreachable), so anything a desugar or an operator emits
// outside that list failed: `"${show(1)}"`, `1 :: [2]`. The class instances
// come from the checker's own set too (types.LoadBuiltinInstances, in the
// std/prelude import), not a hand-kept int/float subset (`"a" < "b"`).
// builtin_parity_test.go fails if any registry builtin stops resolving here.

// newElaborator returns an elaborator for one prompt input.
func (r *REPL) newElaborator() *elaborate.Elaborator {
	elaborator := elaborate.NewElaborator()
	elaborator.AddBuiltinsToGlobalEnv()
	// A name the session bound shadows a builtin of the same name, as a
	// local `let` does (see Elaborator.ShadowGlobal; a file's top-level func
	// does not, currently).
	for name := range r.sessionNames {
		elaborator.ShadowGlobal(name)
	}
	return elaborator
}

// newTypeChecker returns a checker for one prompt input, with the session's
// instances and the type of every builtin.
func (r *REPL) newTypeChecker() *types.CoreTypeChecker {
	typeChecker := types.NewCoreTypeCheckerWithInstances(r.instEnv)
	typeChecker.EnableTraceDefaulting(r.config.TraceDefaulting)
	pipeline.RegisterBuiltinGlobalTypes(typeChecker)
	return typeChecker
}

// bindSessionName records a name the session bound at the top level.
func (r *REPL) bindSessionName(name string) {
	if r.sessionNames == nil {
		r.sessionNames = make(map[string]bool)
	}
	r.sessionNames[name] = true
}

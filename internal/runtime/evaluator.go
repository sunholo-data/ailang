package runtime

import (
	"sync"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// settings is what a run configures, whichever engine runs it. The evaluator is
// made from it when something first needs one: a run on the bytecode VM does not
// (M-VM-SINGLE-ENGINE Phase 2).
type settings struct {
	mu         sync.Mutex // guards the evaluator while it is made or configured
	effContext interface{}
	maxDepth   int // 0: the engine's default
	dicts      *types.DictionaryRegistry
	binopShim  bool

	evaluator *eval.CoreEvaluator
	builtins  *BuiltinRegistry // of evaluator
}

// engine returns the evaluator and its built-ins, making them on first use.
func (rt *ModuleRuntime) engine() (*eval.CoreEvaluator, *BuiltinRegistry) {
	s := &rt.settings
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.evaluator == nil {
		e := eval.NewCoreEvaluator()
		if s.maxDepth > 0 {
			e.SetMaxRecursionDepth(s.maxDepth)
		}
		if s.dicts != nil {
			e.SetDictionaryRegistry(s.dicts)
		}
		e.SetExperimentalBinopShim(s.binopShim)
		if s.effContext != nil {
			e.SetEffContext(s.effContext)
		}
		s.evaluator, s.builtins = e, NewBuiltinRegistry(e)
	}
	return s.evaluator, s.builtins
}

// GetEvaluator returns the runtime's evaluator, and makes it if there is none
// yet. Configure a run on the runtime, not on the evaluator.
func (rt *ModuleRuntime) GetEvaluator() *eval.CoreEvaluator {
	e, _ := rt.engine()
	return e
}

// configure changes the settings, and the evaluator if it was made already.
func (rt *ModuleRuntime) configure(set func(*settings), apply func(*eval.CoreEvaluator)) {
	s := &rt.settings
	s.mu.Lock()
	defer s.mu.Unlock()
	set(s)
	if s.evaluator != nil {
		apply(s.evaluator)
	}
}

// SetEffContext sets the effect context (*effects.EffContext) of the run. The
// type is open for hosts that wrap it.
func (rt *ModuleRuntime) SetEffContext(ctx interface{}) {
	rt.configure(func(s *settings) { s.effContext = ctx }, func(e *eval.CoreEvaluator) { e.SetEffContext(ctx) })
}

// EffContext returns the effect context of the run, or nil.
func (rt *ModuleRuntime) EffContext() *effects.EffContext {
	rt.settings.mu.Lock()
	defer rt.settings.mu.Unlock()
	ctx, _ := rt.settings.effContext.(*effects.EffContext)
	return ctx
}

// SetMaxRecursionDepth sets the recursion limit of the run on either engine.
func (rt *ModuleRuntime) SetMaxRecursionDepth(n int) {
	rt.configure(func(s *settings) { s.maxDepth = n }, func(e *eval.CoreEvaluator) { e.SetMaxRecursionDepth(n) })
}

// SetDictionaryRegistry gives the evaluator the derived type class instances
// (M-DX19). Bytecode has none left.
func (rt *ModuleRuntime) SetDictionaryRegistry(reg *types.DictionaryRegistry) {
	rt.configure(func(s *settings) { s.dicts = reg }, func(e *eval.CoreEvaluator) { e.SetDictionaryRegistry(reg) })
}

// SetExperimentalBinopShim is eval.CoreEvaluator.SetExperimentalBinopShim.
func (rt *ModuleRuntime) SetExperimentalBinopShim(on bool) {
	rt.configure(func(s *settings) { s.binopShim = on }, func(e *eval.CoreEvaluator) { e.SetExperimentalBinopShim(on) })
}

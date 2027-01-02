// Package embed provides a high-level API for embedding AILANG in Go programs.
//
// This package simplifies using AILANG as a scripting/extension language within
// Go applications. It handles module compilation, caching, and provides convenient
// value conversion between Go and AILANG types.
//
// Basic usage:
//
//	engine := embed.New()
//	defer engine.Close()
//
//	// Load and call an AILANG function
//	result, err := engine.Call("my/module", "myFunction", 42, "hello")
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Extract Go value
//	value, err := embed.ToInt(result)
package embed

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

var errClosed = errors.New("engine is closed")

// Engine manages AILANG module compilation and execution.
// It caches compiled modules for efficient repeated calls.
type Engine struct {
	pkgAssets    enginePackageAssets
	mu           sync.RWMutex
	runtime      *runtime.ModuleRuntime
	basePath     string
	closed       atomic.Bool
	lifecycleMu  sync.Mutex
	ownedContext interface{ CloseWorkers() error }
	closeOnce    sync.Once
	closeErr     error
	compiled     map[string]compilation // by the path that a caller uses
	modules      map[string]*module     // the loaded modules (module.go)
	sources      map[string]string      // the source files of modules that were invalidated
	outdated     map[string]*module     // those that import a module that changed since
	evaluator    bool                   // see UseEvaluator
	check        func(pipeline.Result) error
}

// New creates a new AILANG embedding engine.
// basePath is the root directory for resolving module imports.
// The stdlib comes from the process stdlib root (internal/stdlibroot), which
// falls back to the copy built into the binary; basePath need not contain one.
func New(basePath string) *Engine {
	// Resolve basePath to absolute for consistent path handling
	absBasePath, err := filepath.Abs(basePath)
	if err != nil {
		absBasePath = basePath
	}

	return &Engine{
		basePath:  absBasePath,
		pkgAssets: newPackageAssets(absBasePath),
		runtime:   runtime.NewModuleRuntime(absBasePath),
		compiled:  make(map[string]compilation),
		modules:   make(map[string]*module),
		outdated:  make(map[string]*module),
		sources:   make(map[string]string),
	}
}

// Close releases resources held by the engine.
func (e *Engine) Close() error {
	e.closeOnce.Do(func() {
		e.lifecycleMu.Lock()
		e.closed.Store(true)
		owned := e.ownedContext
		e.lifecycleMu.Unlock()
		// Initializers hold the module cache lock. Shutdown only needs the
		// independent lifetime owner, and never waits for application code.
		if owned != nil {
			e.closeErr = owned.CloseWorkers()
		}
	})
	return e.closeErr
}

// CheckCompiled sets a check on every program the engine compiles itself: an
// error refuses the program, and the call that needed it fails. The engine
// compiles on demand after InvalidateModule, so a host that has rules about
// source must apply them here. Preload is not checked: the host compiled that.
// Set it before the first call. The check must not call the engine.
func (e *Engine) CheckCompiled(check func(pipeline.Result) error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.check = check
}

// Load compiles and loads a module, caching it for future calls.
// modulePath is the path relative to basePath (e.g., "internal/transforms/event_formatter").
func (e *Engine) Load(modulePath string) error {
	if e.pkgAssets.err != nil {
		return e.pkgAssets.err
	}
	_, err := e.module(modulePath)
	return err
}

// Call invokes an exported function from a module with the given arguments.
// Arguments are automatically converted from Go types to AILANG values.
// The module is loaded if not already cached.
func (e *Engine) Call(modulePath, funcName string, args ...interface{}) (eval.Value, error) {
	return e.call(nil, FromGo, modulePath, funcName, args)
}

// CallPrepared is Call with a hook on this call's own cloned effect context
// (see runtime.Program.Call). serve-api's WebSocket routes use it to give each
// connection a fresh StreamContext.
func (e *Engine) CallPrepared(prepare func(effCtx interface{}), modulePath, funcName string, args ...interface{}) (eval.Value, error) {
	return e.call(prepare, FromGo, modulePath, funcName, args)
}

// CallPreserveFloats is like Call but preserves Go float64 values as AILANG FloatValue,
// even for whole numbers like 100.0. Use this for direct Go calls where you need
// float arguments to stay as floats (not be converted to int for JSON compatibility).
func (e *Engine) CallPreserveFloats(modulePath, funcName string, args ...interface{}) (eval.Value, error) {
	return e.call(nil, FromGoPreserveFloats, modulePath, funcName, args)
}

func (e *Engine) call(prepare func(effCtx interface{}), convert func(interface{}) (eval.Value, error), modulePath, funcName string, args []interface{}) (eval.Value, error) {
	if e.pkgAssets.err != nil {
		return nil, e.pkgAssets.err
	}
	m, err := e.module(modulePath)
	if err != nil {
		if errors.Is(err, errClosed) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to load module %s: %w", modulePath, err)
	}
	if err := m.hasFunction(funcName); err != nil {
		return nil, err
	}
	ailangArgs := make([]eval.Value, len(args))
	for i, arg := range args {
		if ailangArgs[i], err = convert(arg); err != nil {
			return nil, fmt.Errorf("failed to convert argument %d: %w", i, err)
		}
	}
	// Call the function. exit() in the module must not panic the host (#691).
	return recoverProgramExit(func() (eval.Value, error) {
		return e.run(m, funcName, ailangArgs, prepare)
	})
}

// CallJSON is a convenience method that accepts JSON input and returns JSON output.
// Useful for language-agnostic integrations.
func (e *Engine) CallJSON(modulePath, funcName string, inputJSON []byte) ([]byte, error) {
	// Parse JSON input
	var input interface{}
	if len(inputJSON) > 0 {
		if err := json.Unmarshal(inputJSON, &input); err != nil {
			return nil, fmt.Errorf("invalid JSON input: %w", err)
		}
	}

	// Convert to AILANG value
	ailangInput, err := FromGo(input)
	if err != nil {
		return nil, fmt.Errorf("failed to convert input: %w", err)
	}

	// Call function
	result, err := e.Call(modulePath, funcName, ailangInput)
	if err != nil {
		return nil, err
	}

	// Convert result to Go
	goResult, err := ToGo(result)
	if err != nil {
		return nil, fmt.Errorf("failed to convert result: %w", err)
	}

	// Encode as JSON
	return json.Marshal(goResult)
}

// ListExports returns the names of all exported functions/values in a module.
func (e *Engine) ListExports(modulePath string) ([]string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.closed.Load() {
		return nil, errClosed
	}
	m := e.modules[key(modulePath)]
	if m == nil {
		return nil, fmt.Errorf("module %s not loaded", modulePath)
	}
	return m.exports(), nil
}

// HasExport checks if a loaded module exports a value with the given name.
func (e *Engine) HasExport(modulePath, name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	m := e.modules[key(modulePath)]
	return m != nil && !e.closed.Load() && m.iface.Exports[name] != nil
}

// SetEffContext configures the effect context for all subsequent calls.
// This enables effectful AILANG functions (IO, FS, Net, AI, etc.).
// The ctx parameter should be an *effects.EffContext; it uses interface{}
// to avoid an import cycle between embed and effects packages.
func (e *Engine) SetEffContext(ctx interface{}) {
	e.mu.Lock()
	e.lifecycleMu.Lock()
	if e.closed.Load() {
		e.lifecycleMu.Unlock()
		e.mu.Unlock()
		return
	}
	previous := e.ownedContext
	e.ownedContext = nil
	if cloner, ok := ctx.(interface{ Clone() interface{} }); ok {
		ctx = cloner.Clone()
		e.ownedContext, _ = ctx.(interface{ CloseWorkers() error })
	}
	if binder, ok := ctx.(interface{ BindWorkerScope() }); ok {
		binder.BindWorkerScope()
	}
	e.applyPackageAssets(ctx)
	e.runtime.SetEffContext(ctx)
	for _, m := range e.modules {
		if m.runtime != nil {
			m.runtime.SetEffContext(ctx)
		}
	}
	e.lifecycleMu.Unlock()
	e.mu.Unlock()
	if previous != nil {
		if err := previous.CloseWorkers(); err != nil {
			fmt.Fprintf(os.Stderr, "worker cleanup replacing engine context: %v\n", err)
		}
	}
}

// GetCallValue returns a function that calls an AILANG function value from Go
// code (e.g., for stream event handlers). Its signature is
// func(fn eval.Value, arg eval.Value) (eval.Value, error).
//
// Within a Call, the call's own effect context has its own (FnCaller).
//
// DECLARED RESIDUAL (#691): it is NOT wrapped by recoverProgramExit. A callback
// that reaches exit() still raises the *eval.EvalExitCode sentinel. That is
// harmless within a Call, where the panic unwinds into it and is recovered
// there; a host that invokes this handle OUTSIDE any Call is on its own.
func (e *Engine) GetCallValue() func(eval.Value, eval.Value) (eval.Value, error) {
	call := e.GetCallValueN()
	return func(fn, arg eval.Value) (eval.Value, error) { return call(fn, []eval.Value{arg}) }
}

// GetCallValueN is GetCallValue for functions of several arguments.
func (e *Engine) GetCallValueN() func(eval.Value, []eval.Value) (eval.Value, error) {
	return func(fn eval.Value, args []eval.Value) (eval.Value, error) {
		if _, ok := fn.(*eval.FunctionValue); ok {
			return e.runtime.GetEvaluator().CallValueN(fn, args)
		}
		return vm.CallHostValue(fn, args)
	}
}

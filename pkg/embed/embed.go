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
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/petermattis/goid"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/loader"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
)

var debugConcurrency = os.Getenv("DEBUG_CONCURRENCY") == "1"

func embedGoroutineID() int {
	return int(goid.Get())
}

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
	compiled     map[string]bool // tracks which modules have been compiled through pipeline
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
		compiled:  make(map[string]bool),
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

// InvalidateModule clears all caches for a module, forcing recompilation on next call.
// This is used by hot reload to pick up source file changes.
func (e *Engine) InvalidateModule(modulePath string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.compiled, modulePath)
	e.runtime.DeleteInstance(modulePath)
	e.runtime.GetLoader().DeleteCached(modulePath)
}

// Load compiles and loads a module, caching it for future calls.
// modulePath is the path relative to basePath (e.g., "internal/transforms/event_formatter").
func (e *Engine) Load(modulePath string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.closed.Load() {
		return fmt.Errorf("engine is closed")
	}

	if e.pkgAssets.err != nil {
		return e.pkgAssets.err
	}

	if e.runtime.HasInstance(modulePath) {
		return nil // Already loaded
	}

	// Compile module through pipeline first (applies OpLowering).
	// For local modules this resolves imports and applies transforms.
	// For package modules (pkg/...), compileModule will fail because the
	// file isn't at basePath/modulePath.ail — that's expected; serve-api
	// preloads them via PreloadModule so LoadAndEvaluate finds them in cache.
	if !e.compiled[modulePath] {
		if err := e.compileModule(modulePath); err != nil {
			// A module whose source is HERE failed the type checker: that is
			// the answer. Falling through to LoadAndEvaluate used to elaborate
			// it anyway, without the checks the pipeline runs (exhaustiveness,
			// IFC, typed holes), so a policy with a non-exhaustive match loaded
			// and ran (M-COUNTING-HOUSE-DISCIPLINE M1, TST-CHD-04).
			if e.localSourceExists(modulePath) {
				return err
			}
			// No local file: a package module preloaded by serve-api (or
			// similar). LoadAndEvaluate finds it in the loader cache, or fails
			// with a clear error.
		}
	}

	_, err := e.runtime.LoadAndEvaluate(modulePath)
	return err
}

// compileModule runs the module through the pipeline to apply all transforms
// including OpLowering, then preloads the result into the runtime.
func (e *Engine) compileModule(modulePath string) error {
	// Construct the file path (make absolute for pipeline)
	filePath := filepath.Join(e.basePath, modulePath+".ail")
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}

	// Run through pipeline with ModeCheck to get compiled modules
	cfg := pipeline.Config{
		Mode:         pipeline.ModeCheck,
		RelaxModules: true, // Allow module path to not match file path exactly
	}
	src := pipeline.Source{
		Filename: absPath,
	}

	result, err := pipeline.RunWithContext(context.Background(), cfg, src)
	if err != nil {
		return fmt.Errorf("compilation error: %w", err)
	}

	if len(result.Errors) > 0 {
		return fmt.Errorf("compilation errors: %v", result.Errors)
	}

	// Preload all compiled modules to the runtime
	if result.Modules != nil {
		for path, loaded := range result.Modules {
			e.runtime.PreloadModule(path, loaded)
			e.compiled[path] = true
		}
	}

	// Also preload with the requested modulePath since pipeline may use different paths
	// (e.g., absolute vs relative, or canonical vs declared path)
	if result.Interface != nil {
		// Get the module that was actually loaded (by declared module path)
		declaredPath := result.Interface.Module
		if loaded, ok := result.Modules[declaredPath]; ok {
			// Preload with the user's requested path for lookup
			e.runtime.PreloadModule(modulePath, loaded)
			e.compiled[modulePath] = true
		}
	}

	return nil
}

// Call invokes an exported function from a module with the given arguments.
// Arguments are automatically converted from Go types to AILANG values.
// The module is loaded if not already cached.
func (e *Engine) Call(modulePath, funcName string, args ...interface{}) (eval.Value, error) {
	return e.CallPrepared(nil, modulePath, funcName, args...)
}

// CallPrepared is Call with a hook on this call's own cloned effect context
// (see runtime.CallEntrypointPrepared). serve-api's WebSocket routes use it
// to give each connection a fresh StreamContext.
func (e *Engine) CallPrepared(prepare func(effCtx interface{}), modulePath, funcName string, args ...interface{}) (eval.Value, error) {
	if e.pkgAssets.err != nil {
		return nil, e.pkgAssets.err
	}
	// Fast path: check if module is already loaded (read lock only)
	e.mu.RLock()
	if e.closed.Load() {
		e.mu.RUnlock()
		return nil, fmt.Errorf("engine is closed")
	}
	inst := e.runtime.GetInstance(modulePath)
	alreadyCompiled := e.compiled[modulePath]
	e.mu.RUnlock()

	// Slow path: compile and load module (write lock)
	if inst == nil {
		e.mu.Lock()
		// Double-check after acquiring write lock
		if e.closed.Load() {
			e.mu.Unlock()
			return nil, fmt.Errorf("engine is closed")
		}
		inst = e.runtime.GetInstance(modulePath)
		if inst == nil {
			if !alreadyCompiled {
				// compileModule may fail for package dependencies whose
				// files aren't at basePath/modulePath.ail. Fall through
				// to LoadAndEvaluate which checks the loader cache where
				// serve-api preloads transitive package modules.
				_ = e.compileModule(modulePath)
			}

			var err error
			inst, err = e.runtime.LoadAndEvaluate(modulePath)
			if err != nil {
				e.mu.Unlock()
				return nil, fmt.Errorf("failed to load module %s: %w", modulePath, err)
			}
		}
		e.mu.Unlock()
	}

	// Get the function
	fnVal, err := inst.GetExport(funcName)
	if err != nil {
		return nil, fmt.Errorf("function %s not found in module %s: %w", funcName, modulePath, err)
	}

	if _, ok := fnVal.(*eval.FunctionValue); !ok {
		return nil, fmt.Errorf("%s is not a function (got %T)", funcName, fnVal)
	}

	// Convert arguments
	ailangArgs := make([]eval.Value, len(args))
	for i, arg := range args {
		converted, err := FromGo(arg)
		if err != nil {
			return nil, fmt.Errorf("failed to convert argument %d: %w", i, err)
		}
		ailangArgs[i] = converted
	}

	// Call the function. exit() in the module must not panic the host (#691).
	return recoverProgramExit(func() (eval.Value, error) {
		return runtime.CallEntrypointPrepared(e.runtime, inst, funcName, ailangArgs, prepare)
	})
}

// CallPreserveFloats is like Call but preserves Go float64 values as AILANG FloatValue,
// even for whole numbers like 100.0. Use this for direct Go calls where you need
// float arguments to stay as floats (not be converted to int for JSON compatibility).
func (e *Engine) CallPreserveFloats(modulePath, funcName string, args ...interface{}) (eval.Value, error) {
	if e.pkgAssets.err != nil {
		return nil, e.pkgAssets.err
	}
	gid := 0
	if debugConcurrency {
		gid = embedGoroutineID()
		log.Printf("[CONCURRENCY] CallPreserveFloats enter %s/%s (goroutine %d)", modulePath, funcName, gid)
	}

	// Fast path: check if module is already loaded (read lock only)
	if debugConcurrency {
		log.Printf("[CONCURRENCY] acquiring RLock %s/%s (goroutine %d)", modulePath, funcName, gid)
	}
	e.mu.RLock()
	if e.closed.Load() {
		e.mu.RUnlock()
		return nil, fmt.Errorf("engine is closed")
	}
	inst := e.runtime.GetInstance(modulePath)
	alreadyCompiled := e.compiled[modulePath]
	e.mu.RUnlock()
	if debugConcurrency {
		log.Printf("[CONCURRENCY] RLock released %s/%s inst=%v compiled=%v (goroutine %d)", modulePath, funcName, inst != nil, alreadyCompiled, gid)
	}

	// Slow path: compile and load module (write lock)
	if inst == nil {
		if debugConcurrency {
			log.Printf("[CONCURRENCY] SLOW PATH: acquiring write Lock %s/%s (goroutine %d)", modulePath, funcName, gid)
		}
		e.mu.Lock()
		// Double-check after acquiring write lock
		if e.closed.Load() {
			e.mu.Unlock()
			return nil, fmt.Errorf("engine is closed")
		}
		inst = e.runtime.GetInstance(modulePath)
		if inst == nil {
			if !alreadyCompiled {
				// compileModule may fail for package dependencies whose
				// files aren't at basePath/modulePath.ail. Fall through
				// to LoadAndEvaluate which checks the loader cache where
				// serve-api preloads transitive package modules.
				_ = e.compileModule(modulePath)
			}

			var err error
			inst, err = e.runtime.LoadAndEvaluate(modulePath)
			if err != nil {
				e.mu.Unlock()
				return nil, fmt.Errorf("failed to load module %s: %w", modulePath, err)
			}
		}
		e.mu.Unlock()
	}

	// Get the function
	fnVal, err := inst.GetExport(funcName)
	if err != nil {
		return nil, fmt.Errorf("function %s not found in module %s: %w", funcName, modulePath, err)
	}

	if _, ok := fnVal.(*eval.FunctionValue); !ok {
		return nil, fmt.Errorf("%s is not a function (got %T)", funcName, fnVal)
	}

	// Convert arguments, preserving float types
	ailangArgs := make([]eval.Value, len(args))
	for i, arg := range args {
		converted, err := FromGoPreserveFloats(arg)
		if err != nil {
			return nil, fmt.Errorf("failed to convert argument %d: %w", i, err)
		}
		ailangArgs[i] = converted
	}

	// Call the function. exit() in the module must not panic the host (#691).
	return recoverProgramExit(func() (eval.Value, error) {
		return runtime.CallEntrypoint(e.runtime, inst, funcName, ailangArgs)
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

// Eval compiles and evaluates AILANG code directly (not from a file).
// Useful for one-off expressions or REPL-like functionality.
func (e *Engine) Eval(code string) (eval.Value, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.closed.Load() {
		return nil, fmt.Errorf("engine is closed")
	}

	cfg := pipeline.Config{
		Mode:         pipeline.ModeEval,
		RelaxModules: true,
	}
	src := pipeline.Source{
		Code:     code,
		Filename: "<embedded>",
		IsREPL:   true,
	}

	result, err := pipeline.RunWithContext(context.Background(), cfg, src)
	if err != nil {
		return nil, fmt.Errorf("compilation error: %w", err)
	}

	if len(result.Errors) > 0 {
		return nil, fmt.Errorf("evaluation errors: %v", result.Errors)
	}

	return result.Value, nil
}

// ListExports returns the names of all exported functions/values in a module.
func (e *Engine) ListExports(modulePath string) ([]string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.closed.Load() {
		return nil, fmt.Errorf("engine is closed")
	}

	inst := e.runtime.GetInstance(modulePath)
	if inst == nil {
		return nil, fmt.Errorf("module %s not loaded", modulePath)
	}

	return inst.ListExports(), nil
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
	e.runtime.GetEvaluator().SetEffContext(ctx)
	e.lifecycleMu.Unlock()
	e.mu.Unlock()
	if previous != nil {
		if err := previous.CloseWorkers(); err != nil {
			fmt.Fprintf(os.Stderr, "worker cleanup replacing engine context: %v\n", err)
		}
	}
}

// GetCallValue returns the evaluator's CallValue function, which can be used
// to invoke AILANG function values from Go code (e.g., for stream event handlers).
// Returns a function with signature: func(fn eval.Value, arg eval.Value) (eval.Value, error)
//
// DECLARED RESIDUAL (#691): the returned handle is the evaluator's own, so it is
// NOT wrapped by recoverProgramExit. A callback that reaches exit() still raises
// the *eval.EvalExitCode sentinel. That is harmless for the in-evaluator use
// (effCtx.FnCaller), where the panic unwinds into the enclosing Call and is
// recovered there; a host that invokes this handle OUTSIDE any Call is on its own.
// Wrapping is deliberately not done here because it would change the callback
// identity these consumers pass into the effect context.
func (e *Engine) GetCallValue() func(eval.Value, eval.Value) (eval.Value, error) {
	return e.runtime.GetEvaluator().CallValue
}

// GetCallValueN returns the evaluator's CallValueN function for multi-arg callbacks.
// M-ITERATIVE-LIST: Used by iterative builtins (foldl, etc.) via serve-api.
func (e *Engine) GetCallValueN() func(eval.Value, []eval.Value) (eval.Value, error) {
	return e.runtime.GetEvaluator().CallValueN
}

// HasExport checks if a module exports a value with the given name.
// PreloadModule preloads a compiled module into the runtime's loader cache.
// This ensures transitive dependencies are available when functions execute.
func (e *Engine) PreloadModule(path string, loaded *loader.LoadedModule) {
	e.runtime.PreloadModule(path, loaded)
}

func (e *Engine) HasExport(modulePath, name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.closed.Load() {
		return false
	}

	inst := e.runtime.GetInstance(modulePath)
	if inst == nil {
		return false
	}

	return inst.HasExport(name)
}

// localSourceExists reports whether modulePath has a source file under the
// engine's base path, i.e. whether a compile failure is about a module this
// engine was asked to compile rather than one preloaded from elsewhere.
func (e *Engine) localSourceExists(modulePath string) bool {
	_, err := os.Stat(filepath.Join(e.basePath, filepath.FromSlash(modulePath)+".ail"))
	return err == nil
}

package repl

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/google/uuid"
	"github.com/peterh/liner"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"github.com/sunholo-data/ailang/internal/types"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Color functions for pretty output
var (
	green  = color.New(color.FgGreen).SprintFunc()
	red    = color.New(color.FgRed).SprintFunc()
	yellow = color.New(color.FgYellow).SprintFunc()
	cyan   = color.New(color.FgCyan).SprintFunc()
	bold   = color.New(color.Bold).SprintFunc()
	dim    = color.New(color.Faint).SprintFunc()
)

// replTracer is the OpenTelemetry tracer for REPL instrumentation.
var replTracer = telemetry.Tracer("ailang.repl")

// Config holds REPL configuration
type Config struct {
	TraceDefaulting  bool
	ShowCore         bool
	ShowTyped        bool
	DryLink          bool
	Verbose          bool
	StrictSyntaxMode bool
	ImportedModules  []string
}

// REPL represents the Read-Eval-Print Loop
type REPL struct {
	config *Config
	// env is the session environment the evaluator also uses. Each top-level
	// `let` makes a new child of it (repl_eval.go), so a closure keeps the
	// bindings it was made with. baseEnv is the evaluator's own environment
	// (the prelude builtins); :reset starts a fresh child of it.
	env        *eval.Environment
	baseEnv    *eval.Environment
	typeEnv    *types.TypeEnv
	instEnv    *types.InstanceEnv // Type-level instances and defaults
	dictReg    *types.DictionaryRegistry
	instances  map[string]core.DictValue
	history    []string
	lastResult interface{}
	version    string // Version info from build
	buildTime  string // Build time from build

	// Persistent evaluator (v0.3.3 fix - resolves builtins properly)
	evaluator       *eval.CoreEvaluator
	builtinRegistry *runtime.BuiltinRegistry
	effContext      *effects.EffContext

	// Module registry for WASM browser demos (v0.7.2+)
	registry *ModuleRegistry

	// sessionNames are the names the session bound at the top level (a
	// `let`, an imported export); they shadow builtins (repl_builtins.go).
	sessionNames map[string]bool

	// importedFrom tracks which module originally supplied each imported
	// top-level binding so a later whole-module :import does not silently
	// clobber an earlier module's names (issue #2535: std/option after std/list).
	importedFrom map[string]string
}

// New creates a new REPL instance
func New() *REPL {
	return NewWithVersion("", "")
}

// NewWithVersion creates a new REPL with version info
func NewWithVersion(version, buildTime string) *REPL {
	if version == "" {
		version = "dev"
	}
	if buildTime == "" {
		buildTime = "unknown"
	}

	// Create persistent evaluator with builtin resolver (v0.3.3 fix)
	// This mirrors what `ailang run` does and fixes the "no resolver" error
	evaluator := eval.NewCoreEvaluator()
	builtinRegistry := runtime.NewBuiltinRegistry(evaluator)
	builtinResolver := runtime.NewBuiltinOnlyResolver(builtinRegistry)
	evaluator.SetGlobalResolver(builtinResolver)

	// Create effect context (grant IO by default for REPL convenience)
	effContext := effects.NewEffContext([]string{}) // REPL has no CLI arguments
	effContext.Grant(effects.NewCapability("IO"))   // Allow println, readLine, etc. in REPL

	// OTEL: Wire Go context and span wrapper for effect tracing
	effContext.GoCtx = context.Background()
	// A session has no trace collector to say which values are labelled, and may
	// load labelled code at any time, so its spans never show values.
	effContext.SpanWrapper = effects.HideSpanValues(telemetry.NewEffectSpanWrapper(), "repl")

	evaluator.SetEffContext(effContext)

	// Enable experimental binop shim for REPL (handles float equality until OpLowering is complete)
	evaluator.SetExperimentalBinopShim(true)

	// Create type environment with builtins and inject prelude
	// REPL always gets prelude (print, etc.) for convenience
	typeEnv := types.NewTypeEnvWithBuiltins()
	typeEnv = pipeline.InjectPrelude(typeEnv)

	r := &REPL{
		config:          &Config{},
		env:             evaluator.Env(), // Share the evaluator's environment (for persistent let bindings)
		typeEnv:         typeEnv,         // Type env with builtins + prelude
		instEnv:         types.NewInstanceEnv(),
		dictReg:         types.NewDictionaryRegistry(),
		instances:       make(map[string]core.DictValue),
		history:         []string{},
		version:         version,
		buildTime:       buildTime,
		evaluator:       evaluator,
		builtinRegistry: builtinRegistry,
		effContext:      effContext,
	}

	// Register dictionaries with the persistent evaluator
	r.registerDictionariesForEvaluator(r.evaluator)

	// The session's bindings live in a child of the evaluator's environment,
	// so :reset can drop them and keep the builtins.
	r.baseEnv = evaluator.Env()
	r.env = r.baseEnv.NewChildEnvironment()
	evaluator.SetEnv(r.env)

	return r
}

// EnableTrace enables execution tracing
func (r *REPL) EnableTrace() {
	r.config.Verbose = true
}

// SetStrictSyntaxMode enables or disables strict syntax mode
func (r *REPL) SetStrictSyntaxMode(strict bool) {
	r.config.StrictSyntaxMode = strict
}

// SetRegistry sets the module registry for import resolution (used by WASM).
// It also wires the evaluator's global resolver to the registry so imported
// functions can resolve cross-module references and ADT constructor factories
// at runtime (issue #2535).
func (r *REPL) SetRegistry(reg *ModuleRegistry) {
	r.registry = reg
	if reg != nil {
		r.evaluator.SetGlobalResolver(NewRegistryResolver(reg, r.builtinRegistry))
	} else {
		r.evaluator.SetGlobalResolver(runtime.NewBuiltinOnlyResolver(r.builtinRegistry))
	}
}

// GetRegistry returns the module registry (nil if not set)
func (r *REPL) GetRegistry() *ModuleRegistry {
	return r.registry
}

// ensureRegistry initializes a module registry on demand for native REPL
// stdlib imports and wires the evaluator's global resolver to it so loaded
// module exports and ADT constructors resolve at runtime.
func (r *REPL) ensureRegistry() *ModuleRegistry {
	if r.registry == nil {
		r.registry = NewModuleRegistry()
		r.registry.SetEffContext(r.effContext)
		r.evaluator.SetGlobalResolver(NewRegistryResolver(r.registry, r.builtinRegistry))
	}
	return r.registry
}

// GetEffContext returns the effect context for external configuration (used by WASM)
func (r *REPL) GetEffContext() *effects.EffContext {
	return r.effContext
}

// GrantCapability grants a named capability to the effect context
func (r *REPL) GrantCapability(name string) {
	r.effContext.Grant(effects.NewCapability(name))
}

// SetAIHandler configures the AI effect handler and grants the AI capability
func (r *REPL) SetAIHandler(handler effects.AIHandler) {
	r.effContext.AI = effects.NewAIContext(handler)
	r.effContext.Grant(effects.NewCapability("AI"))
}

// SetDOMHandler configures the DOM effect handler and grants the DOM capability.
// Used by the WASM bridge (cmd/wasm/effects.go) to wire JS-backed DOM mutations.
// M-COG-RUNTIME, v0.21.x.
func (r *REPL) SetDOMHandler(handler effects.DOMHandler) {
	r.effContext.DOM = effects.NewDOMContext(handler)
	r.effContext.Grant(effects.NewCapability("DOM"))
}

// SetMsgHandler configures the Msg effect handler and grants the Msg capability.
// The self argument identifies this node for sender-stamped envelopes.
// M-COG-RUNTIME, v0.21.x.
func (r *REPL) SetMsgHandler(handler effects.MsgHandler, self effects.NodeID) {
	r.effContext.Msg = effects.NewMsgContext(handler, self)
	r.effContext.Grant(effects.NewCapability("Msg"))
}

// getPrompt returns the REPL prompt with active capabilities
func (r *REPL) getPrompt() string {
	if len(r.effContext.Caps) == 0 {
		return "λ> "
	}

	// Collect and sort capability names for consistent display
	caps := make([]string, 0, len(r.effContext.Caps))
	for name := range r.effContext.Caps {
		caps = append(caps, name)
	}
	sort.Strings(caps)

	// Format as λ[IO,FS]>
	return fmt.Sprintf("λ[%s]> ", strings.Join(caps, ","))
}

// StartWithContext begins the REPL session with OpenTelemetry context
func (r *REPL) StartWithContext(ctx context.Context, in io.Reader, out io.Writer) {
	r.effContext.GoCtx = ctx
	r.effContext.BindWorkerScope()
	stopCancellation := context.AfterFunc(ctx, func() {
		if err := r.effContext.CloseWorkers(); err != nil {
			fmt.Fprintf(os.Stderr, "worker cleanup: %v\n", err)
		}
	})
	defer func() {
		stopCancellation()
		if err := r.effContext.CloseWorkers(); err != nil {
			fmt.Fprintf(out, "worker cleanup: %v\n", err)
		}
	}()

	// Generate session ID for tracing
	sessionID := uuid.New().String()[:8]
	sessionStart := time.Now()
	inputCount := 0

	// Start session span
	ctx, sessionSpan := telemetry.StartSpan(ctx, replTracer, "repl.session",
		trace.WithAttributes(
			attribute.String("session.id", sessionID),
			attribute.String("version", r.version),
		),
	)
	defer func() {
		sessionSpan.SetAttributes(
			attribute.Int("session.input_count", inputCount),
			attribute.Int64("session.duration_ms", time.Since(sessionStart).Milliseconds()),
		)
		sessionSpan.SetStatus(codes.Ok, "session complete")
		sessionSpan.End()
	}()

	// Create liner instance for readline functionality
	line := liner.NewLiner()
	defer line.Close()

	// Set up history file
	historyFile := func() string {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".ailang_history")
		}
		return filepath.Join(os.TempDir(), ".ailang_history")
	}()
	if f, err := os.Open(historyFile); err == nil {
		_, _ = line.ReadHistory(f) // Ignore error as history is optional
		f.Close()
	}

	// Enable multiline mode
	line.SetMultiLineMode(true)

	// Print welcome message with dynamic version
	versionStr := r.version
	if versionStr == "" || versionStr == "dev" {
		versionStr = "dev"
	} else {
		// Add build time if available and not unknown
		if r.buildTime != "" && r.buildTime != "unknown" {
			// Parse and format build time nicely
			if t, err := time.Parse("2006-01-02_15:04:05", r.buildTime); err == nil {
				versionStr = fmt.Sprintf("%s - %s", versionStr, t.Format("2006-01-02"))
			}
		}
	}
	fmt.Fprintf(out, "%s %s\n", bold("AILANG"), bold(versionStr))
	fmt.Fprintln(out, dim("Type :help for help, :quit to exit"))
	fmt.Fprintln(out, dim("Use ↑/↓ arrows to navigate history"))
	fmt.Fprintln(out)

	// Initialize built-in instances
	r.initBuiltins()

	// Auto-import prelude for type class instances
	r.importModule("std/prelude", io.Discard)

	// Add command completion
	line.SetCompleter(func(line string) (c []string) {
		if strings.HasPrefix(line, ":") {
			commands := []string{":help", ":quit", ":type", ":import", ":dump-core",
				":dump-typed", ":dry-link", ":strict", ":trace-defaulting", ":instances",
				":history", ":clear", ":reset"}
			for _, cmd := range commands {
				if strings.HasPrefix(cmd, line) {
					c = append(c, cmd)
				}
			}
		}
		return
	})

	for {
		// Use liner to get input with history support
		// Note: liner doesn't support ANSI colors in the prompt
		prompt := r.getPrompt()
		input, err := line.Prompt(prompt)
		if err == io.EOF {
			fmt.Fprintln(out, green("\nGoodbye!"))
			break
		}
		if err != nil {
			fmt.Fprintf(out, "%s: %v\n", red("Error"), err)
			continue
		}

		input = strings.TrimSpace(input)

		if input == "" {
			continue
		}

		// Check if input needs continuation (ends with "in" or other indicators)
		needsContinuation := strings.HasSuffix(input, " in") || strings.HasSuffix(input, "\tin")

		// Multi-line input support
		if needsContinuation {
			// Continue reading lines until we get a complete expression
			var lines []string
			lines = append(lines, input)

			for {
				contInput, err := line.Prompt("... ")
				if err == io.EOF {
					fmt.Fprintln(out, red("\nIncomplete expression"))
					break
				}
				if err != nil {
					fmt.Fprintf(out, "%s: %v\n", red("Error"), err)
					break
				}

				lines = append(lines, contInput)

				// Check if we have a complete expression
				// For now, just check if the line is non-empty and doesn't end with certain keywords
				trimmed := strings.TrimSpace(contInput)
				if trimmed != "" && !strings.HasSuffix(trimmed, " in") && !strings.HasSuffix(trimmed, ",") {
					break
				}
			}

			input = strings.Join(lines, "\n")
		}

		// Add to liner history
		line.AppendHistory(input)

		// Add to our internal history
		r.history = append(r.history, input)

		// Increment input count for session metrics
		inputCount++

		// Truncate input for span attribute (max 200 chars)
		inputPreview := input
		if len(inputPreview) > 200 {
			inputPreview = inputPreview[:200] + "..."
		}

		// Handle commands
		if strings.HasPrefix(input, ":") {
			// Start span for command input
			_, inputSpan := telemetry.StartSpan(ctx, replTracer, "repl.input",
				trace.WithAttributes(
					attribute.String("input.type", "command"),
					attribute.String("input.text", inputPreview),
					attribute.Int("input.number", inputCount),
				),
			)

			// Check if it's a quit command
			if strings.HasPrefix(input, ":quit") || strings.HasPrefix(input, ":q") || strings.HasPrefix(input, ":exit") {
				inputSpan.SetStatus(codes.Ok, "quit command")
				inputSpan.End()
				fmt.Fprintln(out, green("Goodbye!"))
				break // Exit the loop
			}
			r.HandleCommand(input, out)
			inputSpan.SetStatus(codes.Ok, "command processed")
			inputSpan.End()
			continue
		}

		// Start span for expression input
		_, inputSpan := telemetry.StartSpan(ctx, replTracer, "repl.input",
			trace.WithAttributes(
				attribute.String("input.type", "expression"),
				attribute.String("input.text", inputPreview),
				attribute.Int("input.number", inputCount),
			),
		)

		// Process expression through full pipeline
		r.ProcessExpression(input, out)
		inputSpan.SetStatus(codes.Ok, "expression evaluated")
		inputSpan.End()
	}

	// Save history before exiting
	if f, err := os.Create(historyFile); err == nil {
		_, _ = line.WriteHistory(f) // Ignore error as history is optional
		f.Close()
	}
}

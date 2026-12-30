package repl

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/lexer"
	"github.com/sunholo-data/ailang/internal/parser"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/schema"
	"github.com/sunholo-data/ailang/internal/test"
	"github.com/sunholo-data/ailang/internal/types"
)

// HandleCommand processes REPL commands (exported for WASM)
func (r *REPL) HandleCommand(cmd string, out io.Writer) {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return
	}

	switch parts[0] {
	case ":help", ":h":
		r.printHelp(out)

	case ":quit", ":q", ":exit":
		if err := r.effContext.CloseWorkers(); err != nil {
			fmt.Fprintf(out, "worker cleanup: %v\n", err)
		}
		fmt.Fprintln(out, green("Goodbye!"))
		// Exit is handled by caller

	case ":type", ":t":
		if len(parts) < 2 {
			fmt.Fprintln(out, "Usage: :type <expression>")
			return
		}
		input := strings.Join(parts[1:], " ")
		r.showType(input, out)

	case ":import", ":i":
		rest := strings.TrimSpace(strings.TrimPrefix(cmd, parts[0]))
		if rest == "" {
			fmt.Fprintln(out, "Usage: :import <module> [(sym1, sym2, ...)]")
			return
		}
		module, symbols, hasSymbols := parseImportCommand(rest)
		if module == "" {
			fmt.Fprintln(out, "Usage: :import <module> [(sym1, sym2, ...)]")
			return
		}
		r.importModuleSymbols(module, symbols, hasSymbols, out)

	case ":dump-core":
		r.config.ShowCore = !r.config.ShowCore
		status := "disabled"
		if r.config.ShowCore {
			status = "enabled"
		}
		fmt.Fprintf(out, "Core AST dumping %s\n", yellow(status))

	case ":dump-typed":
		r.config.ShowTyped = !r.config.ShowTyped
		status := "disabled"
		if r.config.ShowTyped {
			status = "enabled"
		}
		fmt.Fprintf(out, "Typed AST dumping %s\n", yellow(status))

	case ":dry-link":
		r.config.DryLink = !r.config.DryLink
		status := "disabled"
		if r.config.DryLink {
			status = "enabled"
		}
		fmt.Fprintf(out, "Dry linking %s\n", yellow(status))

	case ":strict":
		r.config.StrictSyntaxMode = !r.config.StrictSyntaxMode
		status := "disabled"
		if r.config.StrictSyntaxMode {
			status = "enabled"
		}
		fmt.Fprintf(out, "Strict syntax mode %s\n", yellow(status))
		if r.config.StrictSyntaxMode {
			fmt.Fprintln(out, dim("  Syntactic sugar (::, ->, f()) will be rejected"))
		} else {
			fmt.Fprintln(out, dim("  Syntactic sugar (::, ->, f()) will be accepted"))
		}

	case ":trace-defaulting":
		if len(parts) < 2 {
			fmt.Fprintln(out, "Usage: :trace-defaulting on|off")
			return
		}
		r.config.TraceDefaulting = parts[1] == "on"
		fmt.Fprintf(out, "Defaulting trace %s\n", yellow(parts[1]))

	case ":instances":
		r.showInstances(out)

	case ":history":
		r.showHistory(out)

	case ":clear":
		fmt.Print("\033[H\033[2J")

	case ":reset":
		if err := r.effContext.ResetWorkerScope(); err != nil {
			fmt.Fprintf(out, "worker cleanup: %v\n", err)
			return
		}
		r.effContext.BindWorkerScope()
		r.registry.session.Reset()
		r.sessionNames = nil
		r.constructors = nil
		r.typeDecls = nil
		r.importedTypes = nil
		r.importedFrom = nil
		// Builtins and the prelude, as a new REPL starts with them (println
		// was undefined after a reset).
		r.typeEnv = pipeline.InjectPrelude(types.NewTypeEnvWithBuiltins())
		r.instEnv = types.NewInstanceEnv()
		// Re-import prelude after reset
		r.importModule("std/prelude", io.Discard)
		fmt.Fprintln(out, green("Environment reset (prelude auto-imported)"))

	case ":effects":
		if len(parts) < 2 {
			fmt.Fprintln(out, "Usage: :effects <expression>")
			return
		}
		input := strings.Join(parts[1:], " ")
		if err := EffectsCommand(input); err != nil {
			fmt.Fprintf(out, red("Error: %v\n"), err)
		}

	case ":compact":
		if len(parts) < 2 {
			fmt.Fprintln(out, "Usage: :compact on|off")
			return
		}
		enabled := parts[1] == "on"
		schema.SetCompactMode(enabled)
		fmt.Fprintf(out, "Compact JSON mode %s\n", yellow(parts[1]))

	case ":test":
		if len(parts) >= 2 && parts[1] == "--json" {
			r.runTestsJSON(out)
		} else {
			r.runTests(out)
		}

	case ":propose":
		filename, err := ParseProposeCommand(cmd)
		if err != nil {
			fmt.Fprintf(out, red("Error: %v\n"), err)
			return
		}
		if err := ProposePlanCommand(filename); err != nil {
			fmt.Fprintf(out, red("Error: %v\n"), err)
		}

	case ":scaffold":
		planFile, outputDir, overwrite, err := ParseScaffoldCommand(cmd)
		if err != nil {
			fmt.Fprintf(out, red("Error: %v\n"), err)
			return
		}
		if err := ScaffoldCommand(planFile, outputDir, overwrite); err != nil {
			fmt.Fprintf(out, red("Error: %v\n"), err)
		}

	default:
		fmt.Fprintf(out, "Unknown command: %s\n", cmd)
		fmt.Fprintln(out, "Type :help for help")
	}
}

// runTests runs tests in normal mode
func (r *REPL) runTests(out io.Writer) {
	fmt.Fprintln(out, yellow("Running tests..."))
	// TODO: Implement test discovery and execution
	fmt.Fprintln(out, "No tests found (test discovery not yet implemented)")
}

// runTestsJSON runs tests and outputs JSON report
func (r *REPL) runTestsJSON(out io.Writer) {
	// Create a new test runner with current time
	startTime := time.Now()
	report := test.NewReport()

	// TODO: Discover and run actual tests
	// For now, create empty report
	report.Finalize(startTime)

	jsonData, err := report.ToJSON()
	if err != nil {
		fmt.Fprintf(out, red("Error generating test report: %v\n"), err)
		return
	}

	fmt.Fprintln(out, string(jsonData))
}

// showType shows just the type of an expression without evaluating
func (r *REPL) showType(input string, out io.Writer) {
	// Parse
	l := lexer.New(input, "<repl>")
	p := parser.New(l)
	p.SetStrictSyntaxMode(r.config.StrictSyntaxMode)
	program := p.Parse()

	if len(p.Errors()) > 0 {
		r.printParserErrors(p.Errors(), out)
		return
	}

	// Track if syntactic sugar was used (for user feedback)
	sugarUsed := p.SugarUsed()

	// Elaborate
	elaborator := r.newElaborator()
	coreProg, err := elaborator.Elaborate(program)
	if err != nil {
		fmt.Fprintf(out, "%s: %v\n", red("Elaboration error"), err)
		return
	}

	if len(coreProg.Decls) == 0 {
		fmt.Fprintln(out, yellow("Invalid expression"))
		return
	}
	coreExpr := coreProg.Decls[0]

	// Type check with instance environment for defaulting
	typeChecker := r.newTypeChecker()

	typedNode, _, qualType, constraints, err := typeChecker.InferWithConstraints(coreExpr, r.typeEnv)
	if err != nil {
		fmt.Fprintf(out, "%s: %v\n", red("Type error"), err)
		return
	}

	// Note: We don't update r.typeEnv here since :type is read-only (updatedEnv ignored)

	// Get resolved constraints to trigger defaulting
	resolved := typeChecker.GetResolvedConstraints()

	// Get the final type after defaulting
	finalType := r.getFinalTypeAfterDefaulting(typedNode, qualType, resolved)

	// Pretty print the final type
	prettyType := r.prettyPrintFinalType(finalType, constraints)
	if sugarUsed {
		fmt.Fprintf(out, "%s :: %s %s\n", input, cyan(prettyType), dim("(desugared)"))
	} else {
		fmt.Fprintf(out, "%s :: %s\n", input, cyan(prettyType))
	}
}

// parseImportCommand parses "<module>" or "<module> (sym1, sym2, ...)".
func parseImportCommand(rest string) (module string, symbols []string, hasSymbols bool) {
	if idx := strings.IndexByte(rest, '('); idx >= 0 {
		module = strings.TrimSpace(rest[:idx])
		end := strings.LastIndexByte(rest, ')')
		if end > idx {
			hasSymbols = true
			for _, part := range strings.Split(rest[idx+1:end], ",") {
				sym := strings.TrimSpace(part)
				if sym != "" {
					symbols = append(symbols, sym)
				}
			}
		}
		return module, symbols, hasSymbols
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, false
	}
	return fields[0], nil, false
}

// importModule loads type class instances or exports from a module
func (r *REPL) importModule(module string, out io.Writer) {
	r.importModuleSymbols(module, nil, false, out)
}

func (r *REPL) importModuleSymbols(module string, symbols []string, hasSymbols bool, out io.Writer) {
	// Check registry first for already-loaded modules (WASM or previously imported stdlib)
	if regModule, ok := r.registry.GetModule(module); ok {
		r.importFromRegistrySymbols(regModule, symbols, hasSymbols, out)
		return
	}

	switch module {
	case "std/prelude":
		// Add standard prelude instances
		fmt.Fprintf(out, "Importing %s...\n", module)

		// The type-level instances (Eq/Ord/Num/Show... on every builtin type)
		// and the numeric defaults: the set every file is checked with
		// (types.NewCoreTypeChecker), not a second hand-kept list (#2409:
		// the prompt had Eq/Ord on int and float only, so `"a" < "b"` failed).
		r.instEnv = types.LoadBuiltinInstances()

		// Re-initialize runtime dictionaries to ensure they're loaded
		r.initBuiltins()

		// Show instances (already using normalized names)
		r.instances["Show[Int]"] = core.DictValue{
			TypeClass: "Show",
			Type:      "Int",
			Methods: map[string]interface{}{
				"show": func(a int64) string { return fmt.Sprintf("%d", a) },
			},
		}

		r.instances["Show[Float]"] = core.DictValue{
			TypeClass: "Show",
			Type:      "Float",
			Methods: map[string]interface{}{
				"show": func(a float64) string { return fmt.Sprintf("%g", a) },
			},
		}

		r.instances["Show[String]"] = core.DictValue{
			TypeClass: "Show",
			Type:      "String",
			Methods: map[string]interface{}{
				"show": func(s string) string { return fmt.Sprintf("%q", s) },
			},
		}

		r.instances["Show[Bool]"] = core.DictValue{
			TypeClass: "Show",
			Type:      "Bool",
			Methods: map[string]interface{}{
				"show": func(b bool) string {
					if b {
						return "true"
					}
					return "false"
				},
			},
		}

		r.config.ImportedModules = append(r.config.ImportedModules, module)
		fmt.Fprintf(out, "%s Imported %s\n", green("✓"), module)

	default:
		// Native REPL (and WASM if a std/* module wasn't preloaded): load from embedded stdlib.
		if strings.HasPrefix(module, "std/") {
			regModule, err := LoadEmbeddedStdlibModule(r.registry, module)
			if err != nil {
				fmt.Fprintf(out, "%s: %v\n", red("Error"), err)
				return
			}
			r.importFromRegistrySymbols(regModule, symbols, hasSymbols, out)
			return
		}
		// Non-stdlib module not in registry
		if r.embedded {
			fmt.Fprintf(out, "%s: module %s not loaded (use ailangLoadModule first)\n", red("Error"), module)
		} else {
			fmt.Fprintf(out, "%s: Unknown module %s\n", red("Error"), module)
		}
	}
}

func (r *REPL) importFromRegistrySymbols(regModule *RegisteredModule, symbols []string, hasSymbols bool, out io.Writer) {
	fmt.Fprintf(out, "Importing %s from registry...\n", regModule.Name)
	if regModule.Broken != nil {
		fmt.Fprintf(out, "%s: %v\n", red("Error"), regModule.Broken)
		return
	}

	if r.importedFrom == nil {
		r.importedFrom = make(map[string]string)
	}

	ctors := r.registry.promptConstructors(regModule)
	var names []string
	if hasSymbols {
		names = symbols
	} else {
		names = make([]string, 0, len(regModule.Exports))
		for name := range regModule.Exports {
			names = append(names, name)
		}
		for name := range ctors {
			if _, exists := regModule.Exports[name]; !exists {
				names = append(names, name)
			}
		}
		sort.Strings(names)
	}

	importedCount := 0
	var skipped []string
	for _, name := range names {
		// Whole-module import must not silently clobber names already imported
		// from a different module (e.g., std/option overwriting std/list's map/filter/flatMap).
		// Explicit selective imports (:import std/option (map)) override intentionally.
		if !hasSymbols {
			if prevMod, exists := r.importedFrom[name]; exists && prevMod != regModule.Name {
				skipped = append(skipped, fmt.Sprintf("%s (kept from %s)", name, prevMod))
				continue
			}
		}

		typeRef, isType := regModule.lookupTypeRef(name)
		if isType {
			if r.importedTypes == nil {
				r.importedTypes = make(map[string]types.TypeRef)
			}
			r.importedTypes[name] = typeRef
		}
		if ctor := ctors[name]; ctor != nil {
			r.bindConstructor(name, ctor)
			r.importedFrom[name] = regModule.Name
			importedCount++
			continue
		}
		if isType {
			importedCount++
			continue
		}
		export, ok := regModule.Exports[name]
		if !ok {
			fmt.Fprintf(out, "%s: symbol %s not exported by %s\n", red("Error"), name, regModule.Name)
			continue
		}
		ref := r.registry.resolveExportRef(regModule.Name, name)
		if err := r.registry.session.Import(name, ref.Module, ref.Name); err != nil {
			fmt.Fprintf(out, "%s: %v\n", red("Error"), err)
			continue
		}
		r.bindSessionName(name)
		r.importedFrom[name] = regModule.Name

		// Add type to type environment
		if r.typeEnv != nil && export.Scheme != nil {
			r.typeEnv.BindScheme(name, export.Scheme)
		}

		importedCount++
	}

	r.config.ImportedModules = append(r.config.ImportedModules, regModule.Name)
	fmt.Fprintf(out, "%s Imported %d export(s) from %s\n", green("✓"), importedCount, regModule.Name)
	if len(skipped) > 0 {
		fmt.Fprintf(out, "%s Kept existing binding(s): %s (use :import %s (<name>) to override)\n",
			yellow("note:"), strings.Join(skipped, ", "), regModule.Name)
	}
}

// showInstances displays available type class instances
func (r *REPL) showInstances(out io.Writer) {
	fmt.Fprintln(out, bold("Available instances:"))

	// Group by type class
	byClass := make(map[string][]string)
	for key := range r.instances {
		parts := strings.Split(key, "[")
		if len(parts) >= 1 {
			className := parts[0]
			byClass[className] = append(byClass[className], key)
		}
	}

	for className, instances := range byClass {
		fmt.Fprintf(out, "  %s:\n", yellow(className))
		for _, inst := range instances {
			dict := r.instances[inst]
			fmt.Fprintf(out, "    • %s", inst)
			if len(dict.Provides) > 0 {
				fmt.Fprintf(out, " %s", dim(fmt.Sprintf("(provides %s)", strings.Join(dict.Provides, ", "))))
			}
			fmt.Fprintln(out)
		}
	}
}

// showHistory displays command history
func (r *REPL) showHistory(out io.Writer) {
	for i, cmd := range r.history {
		fmt.Fprintf(out, "%3d  %s\n", i+1, cmd)
	}
}

// printHelp shows available commands
func (r *REPL) printHelp(out io.Writer) {
	fmt.Fprintln(out, bold("REPL Commands:"))
	fmt.Fprintln(out, "  :help, :h                Show this help")
	fmt.Fprintln(out, "  :quit, :q                Exit the REPL")
	fmt.Fprintln(out, "  :type <expr>             Show type of expression")
	fmt.Fprintln(out, "  :effects <expr>          Show type and effects without evaluating")
	fmt.Fprintln(out, "  :import <module>         Load module instances")
	fmt.Fprintln(out, "  :dump-core              Toggle Core AST display")
	fmt.Fprintln(out, "  :dump-typed             Toggle Typed AST display")
	fmt.Fprintln(out, "  :dry-link               Show required instances without evaluating")
	fmt.Fprintln(out, "  :strict                 Toggle strict syntax mode (reject sugar)")
	fmt.Fprintln(out, "  :trace-defaulting on|off Enable/disable defaulting trace")
	fmt.Fprintln(out, "  :instances              Show available type class instances")
	fmt.Fprintln(out, "  :test [--json]          Run tests (with optional JSON output)")
	fmt.Fprintln(out, "  :compact on|off         Enable/disable compact JSON mode")
	fmt.Fprintln(out, "  :propose <plan.json>    Validate an architecture plan")
	fmt.Fprintln(out, "  :scaffold --from-plan <plan.json> [--output <dir>] [--overwrite]")
	fmt.Fprintln(out, "                          Generate module stubs from plan")
	fmt.Fprintln(out, "  :history                Show command history")
	fmt.Fprintln(out, "  :clear                  Clear the screen")
	fmt.Fprintln(out, "  :reset                  Reset the environment")
	fmt.Fprintln(out)
	fmt.Fprintln(out, bold("Examples:"))
	fmt.Fprintln(out, "  let add = \\x y. x + y in add(1)(2)")
	fmt.Fprintln(out, "  :type \\x. x + x")
	fmt.Fprintln(out, "  :effects 1 + 2")
	fmt.Fprintln(out, "  :test --json")
	fmt.Fprintln(out, "  :import std/prelude")
}

// printParserErrors displays parser errors nicely
func (r *REPL) printParserErrors(errors []error, out io.Writer) {
	fmt.Fprintf(out, "%s:\n", red("Parser errors"))
	for _, err := range errors {
		fmt.Fprintf(out, "  • %v\n", err)
	}
}

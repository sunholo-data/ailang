package repl

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/vm"
)

// CallExport formats a function call expression string for use with the REPL.
// This returns the expression that can be evaluated via ProcessExpression.
// Arguments are converted to their AILANG string representation.
func (mr *ModuleRegistry) CallExport(moduleName, funcName string, args []eval.Value) (string, error) {
	// Verify the export exists
	_, err := mr.GetExport(moduleName, funcName)
	if err != nil {
		return "", err
	}

	// Build curried call expression: moduleName.funcName(arg1)(arg2)...
	// First we need to import the module, then call the function
	expr := funcName
	for _, arg := range args {
		argStr := formatArgument(arg)
		expr = fmt.Sprintf("%s(%s)", expr, argStr)
	}

	return expr, nil
}

// InvokeExport calls an exported function directly with the provided arguments.
// A function that returns a function may get the arguments of both.
//
// Returns the result value and any error that occurred during execution.
func (mr *ModuleRegistry) InvokeExport(moduleName, funcName string, args []eval.Value) (eval.Value, error) {
	result, args, err := mr.exportFor(moduleName, funcName, args)
	if err != nil {
		return nil, err
	}
	if vm.FuncOf(result) == nil {
		return nil, fmt.Errorf("export %s.%s is not a function (got %T)", moduleName, funcName, result)
	}
	if len(args) == 0 {
		if result, err = vm.CallHostValue(result, nil); err != nil {
			return nil, fmt.Errorf("error invoking %s.%s: %w", moduleName, funcName, err)
		}
		return result, nil
	}
	for remaining := args; len(remaining) > 0; {
		fn := vm.FuncOf(result)
		if fn == nil {
			return nil, fmt.Errorf("too many arguments: value is not a function (got %T) with %d args remaining", result, len(remaining))
		}
		applied := len(args) - len(remaining)
		arity := max(fn.Arity(), 1)
		if arity > len(remaining) {
			return nil, fmt.Errorf("error applying final arguments: function expects %d arguments, got %d", arity, len(remaining))
		}
		if result, err = vm.CallHostValue(result, remaining[:arity]); err != nil {
			return nil, fmt.Errorf("error applying argument(s) %d-%d: %w", applied+1, applied+arity, err)
		}
		remaining = remaining[arity:]
	}
	return result, nil
}

// exportFor returns the value of an export, and args as its type has them. A
// function whose numbers may be of either type, such as `func inc(x) = x + 1`, is
// compiled for int, with variants for the uses of float (#2378). It is the first
// form that takes args.
func (mr *ModuleRegistry) exportFor(moduleName, name string, args []eval.Value) (eval.Value, []eval.Value, error) {
	export, err := mr.GetExport(moduleName, name)
	if err != nil {
		return nil, nil, err
	}
	value, err := mr.ExportValue(moduleName, name)
	if err != nil {
		return nil, nil, err
	}
	ref := mr.resolveExportRef(moduleName, name)
	if export.Scheme != nil {
		if args, err = mr.session.CheckArgs(ref.Module, export.Scheme.Type, args); err != nil {
			return nil, nil, fmt.Errorf("error calling %s.%s: %w", moduleName, name, err)
		}
	}
	mod, _ := mr.GetModule(ref.Module)
	forms := []string{ref.Name}
	for v := range mod.Variants {
		if core.DisplayFuncName(v) == ref.Name {
			forms = append(forms, v)
		}
	}
	if len(forms) == 1 {
		return value, args, nil
	}
	floats := func(form string) int { return strings.Count(form[len(ref.Name):], "F") }
	sort.Slice(forms, func(i, j int) bool {
		if a, b := floats(forms[i]), floats(forms[j]); a != b {
			return a < b
		}
		return forms[i] < forms[j]
	})
	for _, form := range forms {
		other, err := mr.session.Binding(ref.Module, form)
		if err != nil {
			return nil, nil, err
		}
		if fn := vm.FuncOf(other); fn != nil && fn.Type != nil {
			if as, err := mr.session.CheckArgs(ref.Module, fn.Type, args); err == nil {
				return other, as, nil
			}
		}
	}
	return value, args, nil
}

package pipeline

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// isRecursive checks if an expression contains a self-reference to the given name
func isRecursive(expr core.CoreExpr, name string) bool {
	switch e := expr.(type) {
	case *core.Var:
		return e.Name == name
	case *core.Lambda:
		// Check if name is shadowed by a parameter
		for _, param := range e.Params {
			if param == name {
				return false // Name is shadowed, not recursive
			}
		}
		return isRecursive(e.Body, name)
	case *core.Let:
		// Check value
		if isRecursive(e.Value, name) {
			return true
		}
		// Check body (name might be shadowed)
		if e.Name == name {
			return false // Shadowed
		}
		return isRecursive(e.Body, name)
	case *core.LetRec:
		// Check all bindings
		for _, binding := range e.Bindings {
			if isRecursive(binding.Value, name) {
				return true
			}
		}
		return isRecursive(e.Body, name)
	case *core.App:
		if isRecursive(e.Func, name) {
			return true
		}
		for _, arg := range e.Args {
			if isRecursive(arg, name) {
				return true
			}
		}
		return false
	case *core.If:
		return isRecursive(e.Cond, name) ||
			isRecursive(e.Then, name) ||
			isRecursive(e.Else, name)
	case *core.Match:
		if isRecursive(e.Scrutinee, name) {
			return true
		}
		for _, arm := range e.Arms {
			// Check if name is bound in pattern (shadowing)
			boundVars := patternBoundVars(arm.Pattern)
			shadowed := false
			for _, v := range boundVars {
				if v == name {
					shadowed = true
					break
				}
			}
			if !shadowed && isRecursive(arm.Body, name) {
				return true
			}
		}
		return false
	case *core.BinOp:
		return isRecursive(e.Left, name) || isRecursive(e.Right, name)
	case *core.UnOp:
		return isRecursive(e.Operand, name)
	case *core.RecordAccess:
		return isRecursive(e.Record, name)
	case *core.RecordUpdate:
		if isRecursive(e.Base, name) {
			return true
		}
		for _, val := range e.Updates {
			if isRecursive(val, name) {
				return true
			}
		}
		return false
	case *core.Lit, *core.VarGlobal, *core.Intrinsic:
		return false
	default:
		// For unknown expression types, conservatively assume non-recursive
		return false
	}
}

// patternBoundVars extracts all variables bound by a pattern
func patternBoundVars(pat core.CorePattern) []string {
	switch p := pat.(type) {
	case *core.VarPattern:
		return []string{p.Name}
	case *core.ConstructorPattern:
		var vars []string
		for _, arg := range p.Args {
			vars = append(vars, patternBoundVars(arg)...)
		}
		return vars
	case *core.ListPattern:
		var vars []string
		for _, elem := range p.Elements {
			vars = append(vars, patternBoundVars(elem)...)
		}
		if p.Tail != nil {
			vars = append(vars, patternBoundVars(*p.Tail)...)
		}
		return vars
	case *core.RecordPattern:
		var vars []string
		for _, field := range p.Fields {
			vars = append(vars, patternBoundVars(field)...)
		}
		return vars
	case *core.TuplePattern:
		var vars []string
		for _, elem := range p.Elements {
			vars = append(vars, patternBoundVars(elem)...)
		}
		return vars
	case *core.LitPattern, *core.WildcardPattern:
		return nil
	default:
		return nil
	}
}

// isMutuallyRecursive checks if any binding in a LetRec group is mutually recursive
func isMutuallyRecursive(bindings []core.RecBinding) bool {
	// Build set of all binding names
	names := make(map[string]bool)
	for _, binding := range bindings {
		names[binding.Name] = true
	}

	// Check if any binding references another binding in the group
	for _, binding := range bindings {
		for otherName := range names {
			if otherName != binding.Name && isRecursive(binding.Value, otherName) {
				return true
			}
		}
	}

	return false
}

// envSaveEntry records the previous state of a key in env/bindings so
// specializeExpr can scope updates in O(1) instead of copying whole maps (#2595).
type envSaveEntry struct {
	name       string
	hadType    bool
	prevType   types.Type
	hadBinding bool
	prevBind   core.CoreExpr
}

func pushScopeEntry(env map[string]types.Type, bindings map[string]core.CoreExpr, name string, typ types.Type, hasType bool, bind core.CoreExpr, hasBind bool) envSaveEntry {
	prevType, hadType := env[name]
	prevBind, hadBind := bindings[name]
	if hasType {
		env[name] = typ
	} else {
		delete(env, name)
	}
	if hasBind {
		bindings[name] = bind
	} else {
		delete(bindings, name)
	}
	return envSaveEntry{
		name:       name,
		hadType:    hadType,
		prevType:   prevType,
		hadBinding: hadBind,
		prevBind:   prevBind,
	}
}

func restoreScopeEntry(env map[string]types.Type, bindings map[string]core.CoreExpr, saved envSaveEntry) {
	if saved.hadType {
		env[saved.name] = saved.prevType
	} else {
		delete(env, saved.name)
	}
	if saved.hadBinding {
		bindings[saved.name] = saved.prevBind
	} else {
		delete(bindings, saved.name)
	}
}

func shadowScope(env map[string]types.Type, bindings map[string]core.CoreExpr, names []string) []envSaveEntry {
	if len(names) == 0 {
		return nil
	}
	saved := make([]envSaveEntry, len(names))
	for i, n := range names {
		saved[i] = pushScopeEntry(env, bindings, n, nil, false, nil, false)
	}
	return saved
}

func restoreScope(env map[string]types.Type, bindings map[string]core.CoreExpr, saved []envSaveEntry) {
	for i := len(saved) - 1; i >= 0; i-- {
		restoreScopeEntry(env, bindings, saved[i])
	}
}

// shadowNames removes names from (already copied) env and bindings: a binder
// that introduces them (a lambda parameter, a pattern variable, a letrec
// member) hides any outer binding of the same name in its scope.
func shadowNames(env map[string]types.Type, bindings map[string]core.CoreExpr, names []string) {
	for _, n := range names {
		delete(env, n)
		delete(bindings, n)
	}
}

func recNames(bs []core.RecBinding) []string {
	names := make([]string, len(bs))
	for i, b := range bs {
		names[i] = b.Name
	}
	return names
}

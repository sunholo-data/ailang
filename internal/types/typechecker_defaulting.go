package types

import (
	"fmt"
)

// defaultAmbiguities applies spec-compliant numeric defaulting at generalization boundaries
// This is the ONLY place where defaulting should happen in the entire system
func (tc *CoreTypeChecker) defaultAmbiguities(
	monotype Type,
	constraints []ClassConstraint,
) (Substitution, Type, []ClassConstraint, error) {
	return tc.defaultAmbiguitiesKeeping(monotype, constraints, nil, nil)
}

// defaultAmbiguitiesKeeping is defaultAmbiguities that never defaults a
// variable of keep. A variable free in the environment of an inner `let` (an
// enclosing parameter's type, a rigid signature variable) is not ambiguous
// there: the enclosing binding decides it. Defaulting it at the inner `let`
// pinned it to int in CoreTI behind the enclosing scheme's back, so
// `label[a](x: a, y: a) -> string { let big = x * y; … }` exported `(a, a)`
// while its body was compiled at int (#2273 review).
//
// A variable is ambiguous when no free-variable walk of the type finds it. The
// walk is the shared one (collectFreeTypeVars, free_vars.go), which sees a
// variable under an open record (#2312, #2221 part 4): `\p. {p | x: p.x + 1}`
// used at a float field no longer has its field defaulted to int. That walk
// was waiting on #2290: an exported `addv(p, q) = {p | v: p.v + q.v}` is now
// `Num[b] => ({v: b, ...a}, {v: b, ...c}) -> ...`, and an importer's
// `addv({v: "s"}, …)` must meet that Num[b].
//
// A module declaration's integer literal at such a variable is generalised
// like any other: the declaration is compiled once per numeric instance of
// the variable (numeric_variants.go, #2378), so `func f(p) = {p | x: p.x + 1}`
// and `func f(p) = {x: p.x * 1}` both run at float. (#2364 kept the first
// defaulted to int, a check error at float, because the second then failed at
// run time.)
//
// force names variables defaulted although the type mentions them: at a module
// declaration, a numeric variable that occurs in no parameter type (a
// constant's, or a result-only literal's) has no argument to carry its type at
// a call, so it is not generic (#2378; declResultOnlyVars).
func (tc *CoreTypeChecker) defaultAmbiguitiesKeeping(
	monotype Type,
	constraints []ClassConstraint,
	keep map[string]bool,
	force map[string]bool,
) (Substitution, Type, []ClassConstraint, error) {

	if !tc.defaultingConfig.Enabled {
		return make(Substitution), monotype, constraints, nil
	}

	// Step 1: Compute ambiguous type variables A = ftv(C) \ ftv(τ)
	constraintVars := make(map[string]bool)
	for _, c := range constraints {
		collectConstraintVars(c.Type, constraintVars)
	}
	if len(constraintVars) == 0 {
		return make(Substitution), monotype, constraints, nil
	}

	monotypeVars := make(map[string]bool)
	collectFreeTypeVars(monotype, monotypeVars)

	ambiguousVars := make(map[string]bool)
	for v := range constraintVars {
		if keep[v] {
			continue
		}
		if !monotypeVars[v] || force[v] {
			ambiguousVars[v] = true
		}
	}

	if tc.debugMode && len(ambiguousVars) > 0 {
		fmt.Printf("[debug] Ambiguous vars: ")
		for v := range ambiguousVars {
			fmt.Printf("%s ", v)
		}
		fmt.Printf("\n[debug] Monotype vars: ")
		for v := range monotypeVars {
			fmt.Printf("%s ", v)
		}
		fmt.Println()
	}

	if len(ambiguousVars) == 0 {
		return make(Substitution), monotype, constraints, nil
	}

	// Step 2: For each ambiguous var α, collect class set Kα
	varClasses := make(map[string]map[string]bool)
	for _, c := range constraints {
		if varName := extractVarName(c.Type); varName != "" && ambiguousVars[varName] {
			if varClasses[varName] == nil {
				varClasses[varName] = make(map[string]bool)
			}
			varClasses[varName][c.Class] = true
		}
	}

	// Step 3: Apply module defaults with conflict detection
	sub := make(Substitution)
	// traces := []DefaultingTrace{} // Not used

	for varName, classes := range varClasses {
		defaultType, err := tc.pickDefault(classes)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("ambiguous type variable %s with classes %v: %w",
				varName, getClassNames(classes), err)
		}

		if defaultType != nil {
			sub[varName] = defaultType

			// Record trace for deterministic output
			trace := DefaultingTrace{
				TypeVar:   varName,
				ClassName: getFirstClassName(classes), // Representative class
				Default:   defaultType,
				Location:  "generalization boundary",
			}
			// traces = append(traces, trace) // Not used after this
			tc.defaultingConfig.Traces = append(tc.defaultingConfig.Traces, trace)

			if tc.debugMode {
				tc.logDefaulting(trace)
			}
		}
	}

	// Step 4: Apply substitution consistently everywhere
	if len(sub) > 0 {
		monotype = ApplySubstitution(sub, monotype)
		constraints = tc.applySubstitutionToConstraints(sub, constraints)

		// SAFETY CHECK: Ensure defaulting only affects Star-kinded types
		for varName, defaultType := range sub {
			if !isStarKinded(defaultType) {
				return nil, nil, nil, fmt.Errorf("INTERNAL ERROR: defaulting variable %s to non-Star type %s", varName, defaultType)
			}
		}
	}

	return sub, monotype, constraints, nil
}

// defaultAmbiguitiesTopLevel applies defaulting at top-level, including non-ambiguous numeric literals
func (tc *CoreTypeChecker) defaultAmbiguitiesTopLevel(
	monotype Type,
	constraints []ClassConstraint,
) (Substitution, Type, []ClassConstraint, error) {

	if !tc.defaultingConfig.Enabled {
		return make(Substitution), monotype, constraints, nil
	}

	// At top-level, we want to default ANY type variable with defaultable constraints
	// not just ambiguous ones (this gives the REPL experience users expect)

	// Collect all type variables in constraints that have defaultable classes
	defaultableVars := make(map[string]map[string]bool)
	for _, c := range constraints {
		if varName := extractVarName(c.Type); varName != "" {
			// Check if this class is defaultable
			if tc.isDefaultableClass(c.Class) {
				if defaultableVars[varName] == nil {
					defaultableVars[varName] = make(map[string]bool)
				}
				defaultableVars[varName][c.Class] = true
			}
		}
	}

	if len(defaultableVars) == 0 {
		return make(Substitution), monotype, constraints, nil
	}

	// Apply defaults to all defaultable variables
	sub := make(Substitution)
	// traces := []DefaultingTrace{} // Not used

	for varName, classes := range defaultableVars {
		defaultType, err := tc.pickDefault(classes)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("ambiguous type variable %s with classes %v: %w",
				varName, getClassNames(classes), err)
		}

		if defaultType != nil {
			sub[varName] = defaultType

			trace := DefaultingTrace{
				TypeVar:   varName,
				ClassName: getFirstClassName(classes),
				Default:   defaultType,
				Location:  "top-level",
			}
			// traces = append(traces, trace) // Not used after this
			tc.defaultingConfig.Traces = append(tc.defaultingConfig.Traces, trace)

			if tc.debugMode {
				tc.logDefaulting(trace)
			}
		}
	}

	// Apply substitution
	if len(sub) > 0 {
		monotype = ApplySubstitution(sub, monotype)
		constraints = tc.applySubstitutionToConstraints(sub, constraints)

		// Safety check
		for varName, defaultType := range sub {
			if !isStarKinded(defaultType) {
				return nil, nil, nil, fmt.Errorf("INTERNAL ERROR: defaulting variable %s to non-Star type %s", varName, defaultType)
			}
		}
	}

	return sub, monotype, constraints, nil
}

// isDefaultableClass checks if a class can be defaulted
func (tc *CoreTypeChecker) isDefaultableClass(className string) bool {
	switch className {
	case "Num", "Fractional":
		return true
	default:
		return false
	}
}

// pickDefault applies module-scoped defaulting rules
func (tc *CoreTypeChecker) pickDefault(classes map[string]bool) (Type, error) {
	// Define neutral classes that don't affect numeric defaulting
	// These classes don't choose a numeric representation
	neutral := map[string]bool{
		"Eq":   true,
		"Ord":  true,
		"Show": true,
	}

	// Filter out neutral classes to find primary numeric constraints
	var primary []string
	for class := range classes {
		if !neutral[class] {
			primary = append(primary, class)
		}
	}

	// Handle defaulting based on remaining primary constraints
	switch {
	case len(primary) == 0:
		// Only neutral constraints present (Eq, Ord, Show).
		//
		// DO NOT default these to Int at generalization boundaries — doing so
		// silently monomorphizes polymorphic comparison/equality lambdas.
		//
		// Example of what this used to break:
		//   let max = \x. \y. if x > y then x else y in max(3.14)(2.71)
		// Forcing α→Int inside the let would lower `>` to gt_Int, crashing at
		// runtime with a Float argument.
		//
		// Instead, return (nil, nil) to signal "no default available". The
		// caller (defaultAmbiguities) will skip this var, leaving the Ord/Eq
		// constraint unsolved so let-generalization can quantify α and the
		// call site can pick the right dictionary (gt_Int / gt_Float /
		// gt_String). At the top level, defaultAmbiguitiesTopLevel only
		// targets Num/Fractional (see isDefaultableClass), so Ord-only vars
		// naturally stay polymorphic there too.
		//
		// Regression: M-POLY-ORD / v0.11.4. Bug introduced in 85d47647
		// (v0.2.0 work), silently monomorphizing polymorphic comparison
		// lambdas across Float / String. See
		// design_docs/planned/v0_11_4/m-poly-ord-defaulting-regression.md.
		return nil, nil

	case len(primary) == 1 && primary[0] == "Num":
		// Pure Num constraint (possibly with neutral constraints like Eq, Ord)
		if def := tc.instanceEnv.DefaultFor("Num"); def != nil {
			return def, nil
		}
		return nil, fmt.Errorf("no default for Num; add type annotation")

	case len(primary) == 1 && primary[0] == "Fractional":
		// Pure Fractional constraint (possibly with neutral constraints)
		if def := tc.instanceEnv.DefaultFor("Fractional"); def != nil {
			return def, nil
		}
		return nil, fmt.Errorf("no default for Fractional; add type annotation")

	case len(primary) == 2 && classes["Fractional"] && classes["Num"]:
		// Fractional implies Num, so this is effectively just Fractional
		if def := tc.instanceEnv.DefaultFor("Fractional"); def != nil {
			return def, nil
		}
		return nil, fmt.Errorf("no default for Fractional; add type annotation")

	default:
		// Mixed non-neutral constraints → require annotation
		// This maintains spec compliance: only default within a single family
		return nil, fmt.Errorf("mixed constraints require type annotation")
	}
}

// hasConstraintVars reports whether any constraint contains a type variable,
// without allocating a set (#2361).
func hasConstraintVars(constraints []ClassConstraint) bool {
	for _, c := range constraints {
		if hasConstraintVar(c.Type) {
			return true
		}
	}
	return false
}

func hasConstraintVar(t Type) bool {
	switch typ := t.(type) {
	case *TVar, *TVar2, *RowVar, *TRecordOpen:
		return true
	case *TList:
		return hasConstraintVar(typ.Element)
	case *TArray:
		return hasConstraintVar(typ.Element)
	case *TMap:
		return hasConstraintVar(typ.Key) || hasConstraintVar(typ.Value)
	case *TTuple:
		for _, e := range typ.Elements {
			if hasConstraintVar(e) {
				return true
			}
		}
	case *TApp:
		if hasConstraintVar(typ.Constructor) {
			return true
		}
		for _, arg := range typ.Args {
			if hasConstraintVar(arg) {
				return true
			}
		}
	case *TFunc2:
		for _, p := range typ.Params {
			if hasConstraintVar(p) {
				return true
			}
		}
		if hasConstraintVar(typ.Return) {
			return true
		}
		return typ.EffectRow != nil && hasConstraintVar(typ.EffectRow)
	case *TRecord:
		for _, fieldType := range typ.Fields {
			if hasConstraintVar(fieldType) {
				return true
			}
		}
		return typ.Row != nil && hasConstraintVar(typ.Row)
	case *TRecord2:
		return typ.Row != nil && hasConstraintVar(typ.Row)
	case *Row:
		if typ.Tail != nil {
			return true
		}
		for _, fieldType := range typ.Labels {
			if hasConstraintVar(fieldType) {
				return true
			}
		}
	case *TLabelled:
		return hasConstraintVar(typ.Inner)
	}
	return false
}

// Helper functions for defaulting

func collectConstraintVars(t Type, vars map[string]bool) {
	switch typ := t.(type) {
	case *TVar:
		vars[typ.Name] = true
	case *TVar2:
		vars[typ.Name] = true
	case *TApp:
		collectConstraintVars(typ.Constructor, vars)
		for _, arg := range typ.Args {
			collectConstraintVars(arg, vars)
		}
	case *TFunc2:
		for _, p := range typ.Params {
			collectConstraintVars(p, vars)
		}
		collectConstraintVars(typ.Return, vars)
	case *TRecord:
		for _, fieldType := range typ.Fields {
			collectConstraintVars(fieldType, vars)
		}
	}
}

// collectFreeVars collects all free type variables from a type.
// Uses internal cycle detection via visited set.
//
// It skips open records, a closed record's row, TRecord2 and labelled types,
// unlike the shared walk (collectFreeTypeVars, free_vars.go). Defaulting uses
// the shared walk since #2312; the literal restriction and the rigid-signature
// check read this one for a literal constraint's own type.
//
// NOTE: Code outside the types package should use traverse.CollectFreeVars
// which provides the same cycle-safe behavior with a cleaner API.
// See: internal/types/traverse/wrappers.go
func collectFreeVars(t Type, vars map[string]bool) {
	visited := getTypeBoolMap()
	defer putTypeBoolMap(visited)
	collectFreeVarsWithVisited(t, vars, visited)
}

// collectFreeVarsWithVisited collects free type variables with cycle detection
func collectFreeVarsWithVisited(t Type, vars map[string]bool, visited map[Type]bool) {
	if t == nil {
		return
	}
	if visited[t] {
		return // Cycle detected - already visited this type
	}
	visited[t] = true

	switch typ := t.(type) {
	case *TVar:
		vars[typ.Name] = true
	case *TVar2:
		vars[typ.Name] = true
	case *TApp:
		collectFreeVarsWithVisited(typ.Constructor, vars, visited)
		for _, arg := range typ.Args {
			collectFreeVarsWithVisited(arg, vars, visited)
		}
	case *TFunc2:
		for _, p := range typ.Params {
			collectFreeVarsWithVisited(p, vars, visited)
		}
		collectFreeVarsWithVisited(typ.Return, vars, visited)
	case *TRecord:
		for _, fieldType := range typ.Fields {
			collectFreeVarsWithVisited(fieldType, vars, visited)
		}
	case *TList:
		collectFreeVarsWithVisited(typ.Element, vars, visited)
	case *TArray:
		collectFreeVarsWithVisited(typ.Element, vars, visited)
	case *TMap:
		collectFreeVarsWithVisited(typ.Key, vars, visited)
		collectFreeVarsWithVisited(typ.Value, vars, visited)
	case *TTuple:
		for _, elem := range typ.Elements {
			collectFreeVarsWithVisited(elem, vars, visited)
		}
	}
}

func extractVarName(t Type) string {
	switch typ := t.(type) {
	case *TVar:
		return typ.Name
	case *TVar2:
		return typ.Name
	default:
		return ""
	}
}

func getClassNames(classes map[string]bool) []string {
	names := make([]string, 0, len(classes))
	for name := range classes {
		names = append(names, name)
	}
	// Sort for deterministic output
	for i := 0; i < len(names)-1; i++ {
		for j := i + 1; j < len(names); j++ {
			if names[i] > names[j] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	return names
}

func getFirstClassName(classes map[string]bool) string {
	names := getClassNames(classes)
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// isStarKinded checks that a type has kind Star (not effect row or record row)
func isStarKinded(t Type) bool {
	switch t.(type) {
	case *TVar:
		return true // Assume Star for TVar (simplified)
	case *TVar2:
		return true // Assume Star for TVar2 (simplified)
	case *Row:
		return false // Rows are not Star-kinded
	case *RowVar:
		return false // Row variables are not Star-kinded
	default:
		return true // TCon, TInt, TFloat, etc. are Star-kinded
	}
}

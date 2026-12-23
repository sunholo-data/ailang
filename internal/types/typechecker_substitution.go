package types

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/typedast"
)

// ApplySubstEverywhere applies substitution coherently to all relevant data structures
func (tc *CoreTypeChecker) ApplySubstEverywhere(
	sub Substitution,
	monotype Type,
	constraints []ClassConstraint,
	typedNode typedast.TypedNode,
	envEntry interface{},
	bindingName string,
) (Type, []ClassConstraint, typedast.TypedNode, interface{}) {

	// Apply to monotype
	newMonotype := ApplySubstitution(sub, monotype)

	// Apply to constraints
	newConstraints := tc.applySubstitutionToConstraints(sub, constraints)

	// Apply to TypedAST
	newTypedNode := tc.applySubstitutionToTyped(sub, typedNode)

	// Apply to environment entry
	var newEnvEntry interface{}
	if scheme, ok := envEntry.(*Scheme); ok {
		// Apply substitution to the underlying type in the scheme
		newScheme := &Scheme{
			TypeVars:    scheme.TypeVars,
			RowVars:     scheme.RowVars,
			Constraints: scheme.Constraints,
			Type:        ApplySubstitution(sub, scheme.Type),
		}
		newEnvEntry = newScheme
	} else if typ, ok := envEntry.(Type); ok {
		newEnvEntry = ApplySubstitution(sub, typ)
	} else {
		newEnvEntry = envEntry
	}

	// Apply to resolved constraints
	tc.applySubstitutionToResolvedConstraints(sub)

	// M-PERF-DOCPARSE / #2903: Defer CoreTI substitution — accumulate in place in O(1)
	// and apply once via FinalizeSubstitutions(). Using ComposeSubstitutions here
	// cloned the entire accumulated map at every defaulted numeric literal (O(M^2)).
	if len(sub) > 0 {
		tc.accumulatePendingCoreTISub(sub)
	}

	return newMonotype, newConstraints, newTypedNode, newEnvEntry
}

// accumulatePendingCoreTISub folds sub (S2 ∘ S1) into tc.pendingCoreTISub in place.
// Numeric defaulting maps variables exclusively to ground *TCon defaults (int/float),
// so pendingCoreTINonGround is empty in practice and each fold runs in O(|sub|).
func (tc *CoreTypeChecker) accumulatePendingCoreTISub(sub Substitution) {
	if tc.pendingCoreTISub == nil {
		tc.pendingCoreTISub = make(Substitution, max(16, len(sub)))
	}
	if len(tc.pendingCoreTINonGround) > 0 {
		kept := tc.pendingCoreTINonGround[:0]
		for _, k := range tc.pendingCoreTINonGround {
			updated := ApplySubstitution(sub, tc.pendingCoreTISub[k])
			tc.pendingCoreTISub[k] = updated
			if !isGroundType(updated) {
				kept = append(kept, k)
			}
		}
		tc.pendingCoreTINonGround = kept
	}
	for k, v := range sub {
		if _, exists := tc.pendingCoreTISub[k]; !exists {
			tc.pendingCoreTISub[k] = v
			if !isGroundType(v) {
				tc.pendingCoreTINonGround = append(tc.pendingCoreTINonGround, k)
			}
		}
	}
}

// FinalizeSubstitutions applies all accumulated defaulting substitutions to CoreTI
// in a single pass. Must be called after type inference completes, before operator lowering.
// M-PERF-DOCPARSE: This replaces per-let-binding CoreTI traversals with one final pass.
func (tc *CoreTypeChecker) FinalizeSubstitutions() {
	if len(tc.pendingCoreTISub) > 0 {
		tc.applySubstitutionToCoreTI(tc.pendingCoreTISub)
		tc.finalizeGeneric(tc.pendingCoreTISub) // numeric_variants.go
		tc.pendingCoreTISub = nil
		tc.pendingCoreTINonGround = nil
	}
}

// applySubstitutionToCoreTI updates all types in CoreTI with the substitution
// M-FIX-FLOAT-OP: This ensures float types are preserved after defaulting
// M-TYPENAME-NESTED-PROPAGATION: Also propagates TypeName from type aliases
func (tc *CoreTypeChecker) applySubstitutionToCoreTI(sub Substitution) {
	tc.substituteApplicationRows(sub)
	// Not tc.substituteCtorPatternTypes: this path carries only the numeric
	// defaulting of let boundaries (α ↦ int/float), which never decides the
	// ADT head a constructor pattern takes its identity from. The full
	// per-declaration substitution reaches them (applyApplicationSubstitution).
	if tc.CoreTI == nil {
		return
	}
	// CoreTypeInfo is map[uint64]Type - iterate directly
	for nodeID, typ := range tc.CoreTI {
		newType := ApplySubstitution(sub, typ)
		tc.CoreTI.Set(nodeID, newType)
	}

	// M-TYPENAME-NESTED-PROPAGATION: Propagate TypeName from type aliases to all TRecords
	// This is needed because unification propagates TypeName to intermediate copies,
	// but those copies aren't stored in CoreTI. We need to match TRecords by their
	// field signatures and set TypeName from matching type aliases.
	tc.propagateTypeNameToCoreTI()
}

// propagateTypeNameToCoreTI sets TypeName on all TRecords in CoreTI that match a type alias.
// M-TYPENAME-NESTED-PROPAGATION: This ensures codegen sees the nominal type identity.
func (tc *CoreTypeChecker) propagateTypeNameToCoreTI() {
	if tc.CoreTI == nil || tc.aliasEnv == nil {
		if os.Getenv("DEBUG_TYPENAME") != "" {
			fmt.Fprintf(os.Stderr, "[DEBUG_TYPENAME] propagateTypeNameToCoreTI: skipping (CoreTI=%v, aliasEnv=%v)\n",
				tc.CoreTI != nil, tc.aliasEnv != nil)
		}
		return
	}

	if os.Getenv("DEBUG_TYPENAME") != "" {
		fmt.Fprintf(os.Stderr, "[DEBUG_TYPENAME] propagateTypeNameToCoreTI: aliasEnv has %d entries\n", len(tc.aliasEnv))
		for name, typ := range tc.aliasEnv {
			if rec, ok := typ.(*TRecord); ok {
				fmt.Fprintf(os.Stderr, "[DEBUG_TYPENAME]   %s = %s (TypeName=%q)\n", name, typ.String(), rec.TypeName)
			} else {
				fmt.Fprintf(os.Stderr, "[DEBUG_TYPENAME]   %s = %s\n", name, typ.String())
			}
		}
	}

	// Build a map of field signatures → (TypeModule, TypeName) from type aliases
	// Track ambiguous signatures (multiple types with same fields)
	fieldSigToAliases := make(map[string][]aliasPropID)
	for aliasKey, aliasType := range tc.aliasEnv {
		aliasMod, aliasName := SplitNominalKey(aliasKey)
		if rec, ok := aliasType.(*TRecord); ok {
			if aliasMod == "" && rec.TypeModule != "" {
				aliasMod = rec.TypeModule
			}
			sig := recordFieldSignature(rec)
			fieldSigToAliases[sig] = append(fieldSigToAliases[sig], aliasPropID{module: aliasMod, name: aliasName})
			if os.Getenv("DEBUG_TYPENAME") != "" {
				fmt.Fprintf(os.Stderr, "[DEBUG_TYPENAME]   signature %q → %s::%s\n", sig, aliasMod, aliasName)
			}
		}
	}

	// Build final map: only include UNIQUE signatures (no ambiguity)
	fieldSigToTypeName := make(map[string]aliasPropID)
	for sig, aliases := range fieldSigToAliases {
		if len(aliases) == 1 {
			// Unique signature - safe to auto-assign
			fieldSigToTypeName[sig] = aliases[0]
		} else if os.Getenv("DEBUG_TYPENAME") != "" {
			// Ambiguous signature - skip (codegen workaround will handle)
			fmt.Fprintf(os.Stderr, "[DEBUG_TYPENAME]   AMBIGUOUS signature %q: %v (skipping auto-assign)\n", sig, aliases)
		}
	}

	// Now iterate through CoreTI and set TypeName where it matches (unique signatures only)
	p := &typeNamePropagation{sigs: fieldSigToTypeName, names: map[string]bool{}, seen: map[Type]bool{}}
	for _, aliasType := range tc.aliasEnv {
		if rec, ok := aliasType.(*TRecord); ok {
			if _, unique := fieldSigToTypeName[recordFieldSignature(rec)]; unique {
				p.names[recordFieldNames(rec)] = true
			}
		}
	}
	for _, typ := range tc.CoreTI {
		p.walk(typ)
	}
}

// typeNamePropagation sets TypeName on the records in CoreTI that match a
// type alias signature. Each node is visited once across all of CoreTI (a type
// shared by many nodes, or by two positions of one type, was walked per path),
// and a record's signature — which renders every field type, so its cost is
// the size of the whole record — is computed only when its field names are
// some unique alias's names. Before both, a record nested n deep cost O(n^2)
// per CoreTI entry and a shared record DAG 2^n (#2308).
type typeNamePropagation struct {
	sigs  map[string]aliasPropID // field signature -> alias (module, name) (unique signatures only)
	names map[string]bool        // field-name sets of those aliases
	seen  map[Type]bool
}

type aliasPropID = struct {
	module string
	name   string
}

// walk sets TypeName on any TRecord in t that matches a known signature.
// Cycle-safe: a node is entered once.
func (p *typeNamePropagation) walk(t Type) {
	if t == nil || p.seen[t] {
		return
	}
	p.seen[t] = true
	switch typ := t.(type) {
	case *TRecord:
		// If this record doesn't have a TypeName, try to match by field signature
		if typ.TypeName == "" && p.names[recordFieldNames(typ)] {
			if id, ok := p.sigs[recordFieldSignature(typ)]; ok {
				typ.TypeName = id.name
				typ.TypeModule = id.module
			}
		} else if typ.TypeName != "" && typ.TypeModule == "" && p.names[recordFieldNames(typ)] {
			if id, ok := p.sigs[recordFieldSignature(typ)]; ok && id.name == typ.TypeName {
				typ.TypeModule = id.module
			}
		}
		// Recursively process field types
		for _, fieldType := range typ.Fields {
			p.walk(fieldType)
		}

	case *TList:
		p.walk(typ.Element)

	case *TArray:
		p.walk(typ.Element)

	case *TMap:
		p.walk(typ.Key)
		p.walk(typ.Value)

	case *TTuple:
		for _, elem := range typ.Elements {
			p.walk(elem)
		}

	case *TFunc2:
		for _, param := range typ.Params {
			p.walk(param)
		}
		p.walk(typ.Return)
	}
}

// recordFieldNames is a record's sorted field names: the part of its
// signature that can be compared without rendering a field type.
func recordFieldNames(rec *TRecord) string {
	names := make([]string, 0, len(rec.Fields))
	for name := range rec.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

// recordFieldSignature creates a canonical string representation of a TRecord's fields.
// Used for matching records against type aliases.
func recordFieldSignature(rec *TRecord) string {
	if rec == nil || len(rec.Fields) == 0 {
		return ""
	}
	// Sort field names for consistent signature
	names := make([]string, 0, len(rec.Fields))
	for name := range rec.Fields {
		names = append(names, name)
	}
	// Sort using simple bubble sort to avoid import
	for i := 0; i < len(names)-1; i++ {
		for j := 0; j < len(names)-i-1; j++ {
			if names[j] > names[j+1] {
				names[j], names[j+1] = names[j+1], names[j]
			}
		}
	}
	// Build signature
	sig := ""
	for _, name := range names {
		fieldType := rec.Fields[name]
		typeName := NormalizeTypeName(fieldType)
		sig += name + ":" + typeName + ";"
	}
	return sig
}

// applySubstitutionToResolvedConstraints updates the resolved constraints map
func (tc *CoreTypeChecker) applySubstitutionToResolvedConstraints(sub Substitution) {
	if len(sub) == 0 || len(tc.resolvedConstraints) == tc.groundResolvedCount {
		return
	}
	for nodeID, rc := range tc.resolvedConstraints {
		rc.Type = ApplySubstitution(sub, rc.Type)
		tc.resolvedConstraints[nodeID] = rc
	}
}

// applySubstitutionToConstraints applies a substitution to class constraints
func (tc *CoreTypeChecker) applySubstitutionToConstraints(sub Substitution, constraints []ClassConstraint) []ClassConstraint {
	result := make([]ClassConstraint, len(constraints))
	for i, c := range constraints {
		result[i] = ClassConstraint{
			Class:       c.Class,
			Type:        ApplySubstitution(sub, c.Type), // Use cycle-safe substitution
			Path:        c.Path,
			NodeID:      c.NodeID,
			IntLiteral:  c.IntLiteral,
			PolyNumeric: c.PolyNumeric,
		}
	}
	return result
}

// composeSubstitutions composes two substitutions: (S2 ∘ S1)(t) = S2(S1(t))
func composeSubstitutions(s1, s2 Substitution) Substitution {
	result := make(Substitution)

	// Apply s2 to the codomain of s1
	for v, t := range s1 {
		result[v] = ApplySubstitution(s2, t)
	}

	// Add bindings from s2 that aren't in s1
	for v, t := range s2 {
		if _, exists := result[v]; !exists {
			result[v] = t
		}
	}

	return result
}

// applySubstitutionToTyped applies substitution to typed nodes
func (tc *CoreTypeChecker) applySubstitutionToTyped(sub Substitution, node typedast.TypedNode) typedast.TypedNode {
	if len(sub) == 0 || node == nil {
		return node
	}
	// Share one visited map across the entire TypedNode tree so deep nested
	// types referenced by consecutive ANF bindings are substituted once (#2361).
	visited := getTypeTypeMap()
	defer putTypeTypeMap(visited)
	return tc.applySubstitutionToTypedVisited(sub, node, visited)
}

func (tc *CoreTypeChecker) applySubstitutionToTypedVisited(sub Substitution, node typedast.TypedNode, visited map[Type]Type) typedast.TypedNode {
	// Apply substitution to the type in the node
	if typ, ok := node.GetType().(Type); ok {
		substitutedType := safeSubstitute(typ, sub, visited)

		// We need to update the type in the node
		// Since TypedNode is an interface, we need to handle each concrete type
		switch n := node.(type) {
		case *typedast.TypedLit:
			n.Type = substitutedType
			return n
		case *typedast.TypedVar:
			n.Type = substitutedType
			return n
		case *typedast.TypedLambda:
			n.Type = substitutedType
			// Recursively apply to body
			n.Body = tc.applySubstitutionToTypedVisited(sub, n.Body, visited)
			return n
		case *typedast.TypedLet:
			n.Type = substitutedType
			// Recursively apply to value and body
			n.Value = tc.applySubstitutionToTypedVisited(sub, n.Value, visited)
			n.Body = tc.applySubstitutionToTypedVisited(sub, n.Body, visited)
			return n
		case *typedast.TypedBinOp:
			n.Type = substitutedType
			n.Left = tc.applySubstitutionToTypedVisited(sub, n.Left, visited)
			n.Right = tc.applySubstitutionToTypedVisited(sub, n.Right, visited)
			return n
		case *typedast.TypedApp:
			n.Type = substitutedType
			n.Func = tc.applySubstitutionToTypedVisited(sub, n.Func, visited)
			for i, arg := range n.Args {
				n.Args[i] = tc.applySubstitutionToTypedVisited(sub, arg, visited)
			}
			return n
		// Add more cases as needed
		default:
			// For other types, just return as is (temporary)
			return node
		}
	}
	return node
}

// applySubToEffectRow applies a substitution to an effect row and coerces the
// result back to a *Row. M-EFFECT-ROW-SHOW-INTERP (#386): used by inferApp to
// resolve argument/callee effect rows locally before combining them.
func applySubToEffectRow(sub Substitution, row *Row) *Row {
	if row == nil || len(sub) == 0 {
		return row
	}
	switch r := ApplySubstitution(sub, row).(type) {
	case *Row:
		return r
	case *RowVar:
		return &Row{Kind: r.Kind, Labels: map[string]Type{}, Tail: r}
	default:
		return row
	}
}

// partitionConstraints separates ground (concrete) from non-ground (polymorphic) constraints
func (tc *CoreTypeChecker) partitionConstraints(constraints []ClassConstraint) (ground, nonGround []ClassConstraint) {
	for _, c := range constraints {
		if constraintIsGround(c) {
			ground = append(ground, c)
		} else {
			nonGround = append(nonGround, c)
		}
	}
	return
}

// partitionAndReduce is partitionConstraints for a top-level boundary, where a
// non-ground constraint would otherwise leave unchecked: each non-ground Eq is
// decomposed (M-EQ-DERIVE-CONTAINERS R-D7), so a closure can never reach the
// runtime comparator behind a residual type variable, and every other class
// with a constructor at its head must be solved by an instance (#2247), so
// Num[Box[α]] is "no instance", not a silently dropped constraint.
//
// Aliases are expanded first (constraint_alias.go): Num[Id[a]] with
// `type Id[a] = int` is Num[int], and must be judged as such.
func (tc *CoreTypeChecker) partitionAndReduce(constraints []ClassConstraint) (ground, nonGround []ClassConstraint, err error) {
	ground, nonGround = tc.partitionConstraints(tc.expandConstraintAliases(constraints))
	nonGround, err = tc.instanceEnv.ReduceConstraints(nonGround)
	return ground, nonGround, err
}

// constraintIsGround decides whether a class constraint is resolved now or kept
// polymorphic (generalized / reduced).
//
// Eq looks through every structure (M-EQ-DERIVE-CONTAINERS): isGround stops at
// lists, tuples and functions, so Eq[[α]] used to be "resolved" and rejected
// while Eq[Option[α]] was generalized — `[] == []` failed, `None == None`
// passed, and generic `xs == ys` on [a] could never compile. A non-ground Eq is
// then decomposed by ReduceConstraints, which still rejects functions.
//
// Every other class keeps isGround: their instances all have primitive heads,
// so Num[int -> β] can never be satisfied, and resolving it now is what makes
// `42(1)` a type error rather than a runtime crash.
func constraintIsGround(c ClassConstraint) bool {
	if c.Class == "Eq" {
		return isGroundDeep(c.Type)
	}
	return isGround(c.Type)
}

// isGroundDeep is isGround that also looks inside lists, tuples, functions and
// open records. Cycle-safety: recursion follows the type's syntax tree, which
// substitution keeps finite (the occurs check rejects cyclic unifiers).
func isGroundDeep(t Type) bool {
	switch typ := t.(type) {
	case *TList:
		return isGroundDeep(typ.Element)
	case *TTuple:
		for _, e := range typ.Elements {
			if !isGroundDeep(e) {
				return false
			}
		}
		return true
	case *TFunc2:
		for _, p := range typ.Params {
			if !isGroundDeep(p) {
				return false
			}
		}
		return isGroundDeep(typ.Return)
	case *TRecordOpen:
		return false // an open row is never ground
	case *TApp:
		if !isGroundDeep(typ.Constructor) {
			return false
		}
		for _, arg := range typ.Args {
			if !isGroundDeep(arg) {
				return false
			}
		}
		return true
	case *TRecord:
		for _, fieldType := range typ.Fields {
			if !isGroundDeep(fieldType) {
				return false
			}
		}
		return typ.Row == nil || isGroundDeep(typ.Row)
	case *Row:
		for _, labelType := range typ.Labels {
			if !isGroundDeep(labelType) {
				return false
			}
		}
		return typ.Tail == nil
	}
	return isGround(t)
}

// isGround checks if a type is ground (contains no type variables)
func isGround(t Type) bool {
	switch typ := t.(type) {
	case *TVar:
		return false
	case *TVar2:
		return false
	case *TApp:
		// Check constructor
		if !isGround(typ.Constructor) {
			return false
		}
		// Check all args
		for _, arg := range typ.Args {
			if !isGround(arg) {
				return false
			}
		}
		return true
	case *TRecord:
		for _, fieldType := range typ.Fields {
			if !isGround(fieldType) {
				return false
			}
		}
		return true
	case *Row:
		// Check all label types
		for _, labelType := range typ.Labels {
			if !isGround(labelType) {
				return false
			}
		}
		// If there's a tail variable, it's not ground
		if typ.Tail != nil {
			return false
		}
		return true
	case *RowVar:
		// Row variables are not ground
		return false
	default:
		return true // TCon, TInt, TFloat, TString, TBool, TUnit
	}
}

// resolveGroundConstraints resolves ground class constraints using the instance environment
func (tc *CoreTypeChecker) resolveGroundConstraints(constraints []ClassConstraint, expr core.CoreExpr) error {
	for _, c := range constraints {
		// CRITICAL: Assert that constraint type is ground before resolution
		if !isGround(c.Type) {
			return fmt.Errorf("INTERNAL ERROR: attempting to resolve non-ground constraint %s[%s] - defaulting failed to make this ground", c.Class, c.Type)
		}

		// Look up instance in the environment
		inst, err := tc.instanceEnv.Lookup(c.Class, c.Type)
		if err != nil {
			// No instance found - return error with hint
			if missingErr, ok := err.(*MissingInstanceError); ok {
				if isLiteralNumericConstraint(c) {
					// If an operator constraint also fails on the same class and type (e.g.
					// `"a" + 1` emits both a literal Num[string] and an operator Num[string]),
					// prefer the operator's arithmetic diagnostic (#2302).
					for _, other := range constraints {
						if !isLiteralNumericConstraint(other) && other.Class == c.Class && SafeEquals(other.Type, c.Type) {
							if _, oerr := tc.instanceEnv.Lookup(other.Class, other.Type); oerr != nil {
								if mErr, ok := oerr.(*MissingInstanceError); ok {
									return fmt.Errorf("at %s: %v", constraintPath(other), mErr)
								}
							}
						}
					}
					if litErr := literalMismatchError(c, c.Type); litErr != nil {
						return litErr
					}
				}
				return fmt.Errorf("at %s: %v", constraintPath(c), missingErr)
			}
			if depthErr, ok := err.(*EqSynthDepthError); ok {
				return fmt.Errorf("at %s: %v", constraintPath(c), depthErr)
			}
			return err
		}

		// Instance found - record the resolved constraint if it has a NodeID
		if c.NodeID != 0 {
			// CRITICAL: Double-check that the type we're recording is ground
			if !isGround(c.Type) {
				return fmt.Errorf("INTERNAL ERROR: storing non-ground type %s in ResolvedConstraints for node %d", c.Type, c.NodeID)
			}

			// We need to determine the method based on the node
			// This will be done when we scan the Core AST
			// Create normalized type for dictionary lookup consistency
			normalizedType := &TCon{Name: NormalizeTypeName(c.Type)}
			// M-EQ-DERIVE-CONTAINERS: a synthesized Eq (list, Option, tuple,
			// derived record…) dispatches to the one structural dictionary.
			if inst.Structural {
				normalizedType = &TCon{Name: StructuralEqTypeName}
			}

			// M-FIX-FLOAT-OP: Upgrade class based on resolved type
			// If type resolved to Float but class is still Num, use Fractional instead
			// This handles pow(...) + pow(...) where type inference didn't know operands were Float
			resolvedClass := c.Class
			if normalizedType.Name == "Float" && c.Class == "Num" {
				resolvedClass = "Fractional"
			}

			if _, existed := tc.resolvedConstraints[c.NodeID]; !existed {
				tc.groundResolvedCount++
			}
			tc.resolvedConstraints[c.NodeID] = &ResolvedConstraint{
				NodeID:    c.NodeID,
				ClassName: resolvedClass,
				Type:      normalizedType, // Normalized type (float→Float, int→Int)
				Method:    "",             // Will be filled in during Core traversal
			}

			// M-DX11-PHASE2: Emit OnConstraintResolve event for debugging
			// Method is empty here but will be filled later during Core traversal
			tc.DebugSink.OnConstraintResolve(resolvedClass, normalizedType, "", c.NodeID)
		}
	}
	return nil
}

func constraintPath(c ClassConstraint) string {
	if len(c.Path) > 0 {
		return c.Path[0]
	}
	return "<unknown>"
}

// isLiteralNumericConstraint reports whether c originated directly from an
// integer or float literal (#2302).
func isLiteralNumericConstraint(c ClassConstraint) bool {
	if c.Class == "Num" {
		return c.IntLiteral || (len(c.Path) > 0 && strings.HasPrefix(c.Path[0], "literal at "))
	}
	if c.Class == "Fractional" {
		return len(c.Path) > 0 && strings.HasPrefix(c.Path[0], "literal at ")
	}
	return false
}

// literalMismatchError turns a missing Num/Fractional instance caused by a
// numeric literal into a type-mismatch diagnostic instead of blaming
// arithmetic operators (+, -, *, /) (#2302).
// Returns nil for numeric types (int, float), where MissingInstanceError still
// applies (e.g. missing prelude instance, or Fractional[int] diagnostics).
func literalMismatchError(c ClassConstraint, typ Type) error {
	ts := displayType(typ)
	if ts == "int" || ts == "float" {
		return nil
	}
	litKind := "numeric literal"
	switch c.Class {
	case "Num":
		litKind = "int literal"
	case "Fractional":
		litKind = "float literal"
	}
	if ts == "string" {
		return fmt.Errorf("at %s: type mismatch: expected %s, got %s (to convert a number to a string use show(n))", constraintPath(c), ts, litKind)
	}
	return fmt.Errorf("at %s: type mismatch: expected %s, got %s", constraintPath(c), ts, litKind)
}

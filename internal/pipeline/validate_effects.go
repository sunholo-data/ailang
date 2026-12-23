package pipeline

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

var debugEffects = os.Getenv("DEBUG_EFFECTS") == "1"

func debugLog(format string, args ...interface{}) {
	if debugEffects || os.Getenv("DEBUG_EFFECTS") == "1" {
		fmt.Fprintf(os.Stderr, "[DEBUG_EFFECTS] "+format+"\n", args...)
	}
}

// eraseGhostEffects removes ghost effects (e.g., Debug) from a required effect row.
// Ghost effects don't propagate to callers — they're transparent at the type level.
// The canonical list is ast.GhostEffectNames (internal/ast/effects_ghost.go),
// shared with the named-test lowering.
func eraseGhostEffects(row *types.Row) *types.Row {
	if row == nil {
		return nil
	}
	result := row
	for _, effect := range ast.GhostEffectNames() {
		result = EraseEffectFromRow(result, effect)
	}
	return result
}

// EraseEffectFromRow removes a named effect from an effect row.
// Returns nil if the row becomes empty (pure).
func EraseEffectFromRow(row *types.Row, effect string) *types.Row {
	if row == nil {
		return nil
	}
	if _, has := row.Labels[effect]; !has {
		return row
	}
	newLabels := make(map[string]types.Type, len(row.Labels)-1)
	for k, v := range row.Labels {
		if k != effect {
			newLabels[k] = v
		}
	}
	// Copy budgets without the erased effect
	var newBudgets map[string]*int
	if row.Budgets != nil {
		newBudgets = make(map[string]*int, len(row.Budgets))
		for k, v := range row.Budgets {
			if k != effect {
				newBudgets[k] = v
			}
		}
		if len(newBudgets) == 0 {
			newBudgets = nil
		}
	}
	var newMinBudgets map[string]*int
	if row.MinBudgets != nil {
		newMinBudgets = make(map[string]*int, len(row.MinBudgets))
		for k, v := range row.MinBudgets {
			if k != effect {
				newMinBudgets[k] = v
			}
		}
		if len(newMinBudgets) == 0 {
			newMinBudgets = nil
		}
	}
	if len(newLabels) == 0 && row.Tail == nil {
		return nil
	}
	return &types.Row{
		Kind:       row.Kind,
		Labels:     newLabels,
		Tail:       row.Tail,
		Budgets:    newBudgets,
		MinBudgets: newMinBudgets,
	}
}

// ValidateEffects validates that functions declare all effects they use
// Compares declared effects from Surface AST with required effects from Core AST
// Returns error if a function uses effects not declared in its signature
// Ghost effects (e.g., Debug) are filtered from required effects — callers
// never need to declare them.
// declaredLambdaLookup returns a lambda's original source-declared effect row by
// NodeID (before inference overwrote the CoreTI row), or (nil,false).
type declaredLambdaLookup func(nodeID uint64) (*types.Row, bool)

func ValidateEffects(surfaceAST *ast.File, coreProg *core.Program, coreTypeInfo types.CoreTypeInfo, lambdaLookup ...declaredLambdaLookup) error {
	return validateEffects(surfaceAST, coreProg, coreTypeInfo, nil, nil, nil, lambdaLookup...)
}

// extrasLookup is the checker's ContractExtras (#2525): what referencing a
// function value costs beyond its parameters' written contracts. nil only in
// unit tests that build CoreTypeInfo by hand.
func ValidateEffectsWithCalls(surfaceAST *ast.File, coreProg *core.Program, coreTypeInfo types.CoreTypeInfo, maskLookup latentMaskLookup, lambdaLookup declaredLambdaLookup, valueLookup effectValueLookup, extrasLookup contractExtrasLookup) error {
	if maskLookup == nil {
		return fmt.Errorf("internal invariant: missing LatentParamMask lookup")
	}
	return validateEffects(surfaceAST, coreProg, coreTypeInfo, maskLookup, valueLookup, extrasLookup, lambdaLookup)
}

func validateEffects(surfaceAST *ast.File, coreProg *core.Program, coreTypeInfo types.CoreTypeInfo, maskLookup latentMaskLookup, valueLookup effectValueLookup, extrasLookup contractExtrasLookup, lambdaLookup ...declaredLambdaLookup) error {
	// Early return for empty programs
	if len(coreProg.Decls) == 0 {
		return nil
	}

	// Build map of function names to their declared effects from Surface AST
	declaredEffects := make(map[string]*types.Row)
	if surfaceAST != nil {
		for _, funcDecl := range surfaceAST.Funcs {
			row, err := types.ElaborateEffectRowWithBudgets(funcDecl.Effects)
			if err != nil {
				return fmt.Errorf("elaborate effects for function %q: %w", funcDecl.Name, err)
			}
			if funcDecl.IsPure && row != nil && (len(row.Labels) > 0 || row.Tail != nil) {
				return fmt.Errorf("Effect checking failed for function '%s'\n  The pure keyword contradicts the declared effect row %s.\n  Suggested fix: remove pure to keep the effect row, or remove the effects and use ! {} with a pure body.",
					funcDecl.Name, types.FormatEffectRow(row))
			}
			declaredEffects[funcDecl.Name] = row
		}
	}

	collector := &effectCollector{typeInfo: coreTypeInfo, declared: declaredEffects, shadowed: make(map[string]int), maskLookup: maskLookup,
		valueLookup: valueLookup, contractExtras: extrasLookup, invariant: new(error)}
	if len(lambdaLookup) > 0 {
		collector.lambdaLookup = lambdaLookup[0]
	}
	// Walk all top-level declarations
	// Note: Top-level declarations are often wrapped in Let/LetRec nodes
	for _, decl := range coreProg.Decls {
		if err := validateDecl(decl, declaredEffects, coreTypeInfo, collector); err != nil {
			return err
		}
	}

	// M-EFFECT-ROW-SHOW-INTERP (#386): validate INLINE lambda effect annotations.
	// A lambda with an explicit CLOSED effect annotation (e.g. a combinator
	// argument `func(x) -> int ! {} { println(show(x)); x*2 }`) is never reached
	// by validateDecl (it is not a top-level binding), so its declared-vs-actual
	// effects were never checked and an effectful body annotated `! {}` was
	// wrongly accepted. Walk every lambda and reject any whose closed declared
	// effect row omits an effect its body actually requires. Requires the
	// checker's declared-lambda-effect lookup (inference overwrites the CoreTI
	// row); when unavailable (legacy callers) this pass is skipped.
	if len(lambdaLookup) > 0 && lambdaLookup[0] != nil {
		for _, decl := range coreProg.Decls {
			if err := validateLambdaAnnotations(decl, declaredEffects, coreTypeInfo, lambdaLookup[0], collector); err != nil {
				return err
			}
		}
	}

	return *collector.invariant
}

// validateLambdaAnnotations recursively finds inline lambdas with an explicit
// effect annotation and rejects any whose body requires an effect the
// annotation does not declare. M-EFFECT-ROW-SHOW-INTERP (#386); open rows #2325.
func validateLambdaAnnotations(expr core.CoreExpr, declaredEffects map[string]*types.Row, typeInfo types.CoreTypeInfo, lookup declaredLambdaLookup, collector *effectCollector) error {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *core.Lambda:
		// A lambda's declared effect row is the SOURCE-declared row captured by
		// the type checker (inference overwrites the CoreTI row with resolved
		// effects). A CLOSED annotation bounds everything the body requires.
		//
		// #2325: an OPEN annotation (`! {e}`, `! {IO, e}`) still bounds the
		// body's labels, as a top-level `! {e}` declaration's does — a literal
		// declaring `! {e}` that prints is rejected for IO, and a body row
		// variable other than the declared one is unresolved, as at top level.
		restore := collector.shadow(e.Params...)
		defer restore()
		if declared, ok := lookup(e.ID()); ok && declared != nil {
			required := eraseGhostEffects(collector.collect(e.Body))
			if !types.SubsumeEffectRows(required, declared) {
				return formatLambdaEffectError(e.Span().String(), required, declared)
			}
		}
		return validateLambdaAnnotations(e.Body, declaredEffects, typeInfo, lookup, collector)
	case *core.App:
		if err := validateLambdaAnnotations(e.Func, declaredEffects, typeInfo, lookup, collector); err != nil {
			return err
		}
		for _, a := range e.Args {
			if err := validateLambdaAnnotations(a, declaredEffects, typeInfo, lookup, collector); err != nil {
				return err
			}
		}
	case *core.Let:
		if err := validateLambdaAnnotations(e.Value, declaredEffects, typeInfo, lookup, collector); err != nil {
			return err
		}
		restore := collector.shadow(e.Name)
		defer restore()
		return validateLambdaAnnotations(e.Body, declaredEffects, typeInfo, lookup, collector)
	case *core.LetRec:
		restore := collector.shadow(recBindingNames(e.Bindings)...)
		defer restore()
		for _, b := range e.Bindings {
			if err := validateLambdaAnnotations(b.Value, declaredEffects, typeInfo, lookup, collector); err != nil {
				return err
			}
		}
		return validateLambdaAnnotations(e.Body, declaredEffects, typeInfo, lookup, collector)
	case *core.If:
		if err := validateLambdaAnnotations(e.Cond, declaredEffects, typeInfo, lookup, collector); err != nil {
			return err
		}
		if err := validateLambdaAnnotations(e.Then, declaredEffects, typeInfo, lookup, collector); err != nil {
			return err
		}
		return validateLambdaAnnotations(e.Else, declaredEffects, typeInfo, lookup, collector)
	case *core.Match:
		if err := validateLambdaAnnotations(e.Scrutinee, declaredEffects, typeInfo, lookup, collector); err != nil {
			return err
		}
		for _, arm := range e.Arms {
			restore := collector.shadow(patternBindingNames(arm.Pattern)...)
			err := validateLambdaAnnotations(arm.Guard, declaredEffects, typeInfo, lookup, collector)
			if err == nil {
				err = validateLambdaAnnotations(arm.Body, declaredEffects, typeInfo, lookup, collector)
			}
			restore()
			if err != nil {
				return err
			}
		}
	default:
		// #2238 review: a lambda is an atomic value, so ANF leaves it directly
		// inside a record, list, tuple, update or operator — walk every child,
		// or an annotated literal there (`{ f: func(…) -> int ! {} { println(…) } }`)
		// is never checked against its annotation.
		for _, child := range lambdaWalkChildren(expr) {
			if err := validateLambdaAnnotations(child, declaredEffects, typeInfo, lookup, collector); err != nil {
				return err
			}
		}
	}
	return nil
}

// lambdaWalkChildren returns the sub-expressions of the Core nodes that bind
// no names (binders are handled by validateLambdaAnnotations itself). Map
// fields are visited in sorted order so the first error is deterministic.
func lambdaWalkChildren(expr core.CoreExpr) []core.CoreExpr {
	sortedValues := func(m map[string]core.CoreExpr) []core.CoreExpr {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make([]core.CoreExpr, 0, len(keys))
		for _, k := range keys {
			out = append(out, m[k])
		}
		return out
	}
	switch e := expr.(type) {
	case *core.Record:
		return sortedValues(e.Fields)
	case *core.RecordUpdate:
		return append([]core.CoreExpr{e.Base}, sortedValues(e.Updates)...)
	case *core.RecordAccess:
		return []core.CoreExpr{e.Record}
	case *core.List:
		return e.Elements
	case *core.Array:
		return e.Elements
	case *core.Tuple:
		return e.Elements
	case *core.Intrinsic:
		return e.Args
	case *core.BinOp:
		return []core.CoreExpr{e.Left, e.Right}
	case *core.UnOp:
		return []core.CoreExpr{e.Operand}
	case *core.DictAbs:
		return []core.CoreExpr{e.Body}
	case *core.DictApp:
		return append([]core.CoreExpr{e.Dict}, e.Args...)
	}
	return nil
}

// validateDecl validates a single declaration, handling Let/LetRec specially
func validateDecl(decl core.CoreExpr, declaredEffects map[string]*types.Row, typeInfo types.CoreTypeInfo, collector *effectCollector) error {
	// If this is a LetRec, validate each binding as a separate function
	if letRec, ok := decl.(*core.LetRec); ok {
		for _, binding := range letRec.Bindings {
			debugLog("=== Validating LetRec binding: %s ===", binding.Name)

			// Get declared effects from Surface AST
			declared := declaredEffects[binding.Name]
			debugLog("  Declared effects: %s", formatRow(declared))

			// Collect required effects from Core AST
			_, isFunc := declaredEffects[binding.Name]
			required := collector.collectDeclared(binding.Value, isFunc)
			if *collector.invariant != nil {
				return functionError(binding.Name, *collector.invariant)
			}
			debugLog("  Required effects: %s", formatRow(required))

			// Ghost effects (Debug) don't need to be declared by callers
			required = eraseGhostEffects(required)
			debugLog("  Required effects (after ghost erasure): %s", formatRow(required))

			if !types.SubsumeEffectRows(required, declared) {
				return formatEffectError(binding.Name, required, declared)
			}
		}
		return nil
	}

	// If this is a Let, validate the binding and recurse on body
	if let, ok := decl.(*core.Let); ok {
		debugLog("=== Validating Let binding: %s ===", let.Name)

		// Get declared effects from Surface AST
		declared := declaredEffects[let.Name]
		debugLog("  Declared effects: %s", formatRow(declared))

		// Collect required effects from Core AST
		_, isFunc := declaredEffects[let.Name]
		required := collector.collectDeclared(let.Value, isFunc)
		if *collector.invariant != nil {
			return functionError(let.Name, *collector.invariant)
		}
		debugLog("  Required effects: %s", formatRow(required))

		// Ghost effects (Debug) don't need to be declared by callers
		required = eraseGhostEffects(required)
		debugLog("  Required effects (after ghost erasure): %s", formatRow(required))

		if !types.SubsumeEffectRows(required, declared) {
			return formatEffectError(let.Name, required, declared)
		}

		// Also validate the body
		return validateDecl(let.Body, declaredEffects, typeInfo, collector)
	}

	// Bare expressions (e.g. REPL input with no top-level Let/LetRec wrapper):
	// there is no declared signature to compare against, but still collect so
	// nested invariants (e.g. TC_CALLBACK_ROW_001) are enforced.
	_ = collector.collect(decl)
	if *collector.invariant != nil {
		return *collector.invariant
	}
	return nil
}

func formatRow(r *types.Row) string {
	if r == nil {
		return "[]"
	}
	labels := make([]string, 0, len(r.Labels))
	for k := range r.Labels {
		labels = append(labels, k)
	}
	return fmt.Sprintf("[%s]", strings.Join(labels, ", "))
}

// extractEffectFromType extracts the effect row from a type
// Handles TFunc2 (function types with effects)
// Normalizes empty effect rows to nil (pure functions)
func extractEffectFromType(t types.Type) *types.Row {
	switch typ := t.(type) {
	case *types.TFunc2:
		// Function type with effects
		row := typ.EffectRow
		// Normalize: empty effect row = nil (pure)
		if row != nil && len(row.Labels) == 0 && row.Tail == nil {
			return nil
		}
		return row
	case *types.TApp:
		// Type application - might be a partially applied function
		// Check if the constructor is a function
		if fn, ok := typ.Constructor.(*types.TFunc2); ok {
			row := fn.EffectRow
			// Normalize: empty effect row = nil (pure)
			if row != nil && len(row.Labels) == 0 && row.Tail == nil {
				return nil
			}
			return row
		}
		// Also check arguments recursively
		for _, arg := range typ.Args {
			if row := extractEffectFromType(arg); row != nil {
				return row
			}
		}
	}

	return nil // Pure (no effects)
}

// collectRequiredEffects recursively walks the expression to collect all required effects
// Returns the union of all effects used in the expression
// declaredEffects maps function names to their declared effect signatures from Surface AST
func (collector *effectCollector) collect(expr core.CoreExpr) *types.Row {
	typeInfo := collector.typeInfo
	if expr == nil {
		return nil
	}

	switch e := expr.(type) {
	case *core.Var:
		// Referring to a value invokes nothing, but a function whose parameter
		// contracts were instantiated wider is charged the difference (#2525).
		// ANF names every non-atomic callee and argument (`mk()(…)`, `p.run`,
		// a literal), so a reference is always a Var or VarGlobal here.
		debugLog("    Var(%s)", e.Name)
		return collector.extras(e)

	case *core.VarGlobal:
		// Referring to a function value does not invoke its latent effects
		// (beyond its parameter contracts' extras, as for Var).
		return collector.extras(e)

	case *core.Lit:
		// Literals are pure
		return nil

	case *core.Lambda:
		// #2322 (D3 / D-TRIAGE-84): building or returning a closure does not
		// perform its body's effects; they travel in the closure's effect row
		// and are charged where it is invoked (or at a supplier-pays hand-off).
		// Still walk the body so any nested invariant (e.g. TC_CALLBACK_ROW_001)
		// is recorded and any reference-level ContractExtras inside the body
		// (not carried in the lambda's EffectRow, e.g. review_p14_z03) are
		// still charged to the enclosing scope.
		debugLog("    Lambda -> checking body (latent, not charged to enclosing scope)")
		var bodyExtras *types.Row
		child := *collector
		restore := child.shadow(e.Params...)
		child.capturedExtras = &bodyExtras
		_ = child.collect(e.Body)
		restore()
		if bodyExtras != nil && collector.capturedExtras != nil {
			*collector.capturedExtras = collector.union(*collector.capturedExtras, bodyExtras)
		}
		return collector.union(collector.extras(e), bodyExtras)

	case *core.App:
		// Function application: the key case for effect checking!
		debugLog("    App (function application)")

		// Get the type of the function being called
		// FIX: First check if this is a call to a known function with declared effects
		// Use declared effects instead of CoreTypeInfo to avoid contamination
		var calleeEffects *types.Row
		usedDeclared := false
		if funcVar, ok := e.Func.(*core.Var); ok {
			// This is a call to a locally-bound function - use declared effects if available
			if declaredEff, found := collector.lookupDeclared(funcVar.Name); found {
				calleeEffects = cloneEffectRow(declaredEff)
				usedDeclared = true
				debugLog("      Callee declared effects (from signature): %s", formatRow(calleeEffects))
			}
		}

		// Fall back to CoreTypeInfo only if NOT found in declared effects
		if !usedDeclared {
			if t, ok := collector.effectType(e.Func); ok {
				calleeEffects = extractEffectFromType(t)
				debugLog("      Callee type effects (from CoreTypeInfo): %s", formatRow(calleeEffects))
			}
		}

		// Also recursively check function and arguments for effects
		funcEffects := collector.collect(e.Func)
		debugLog("      Func expr effects: %s", formatRow(funcEffects))

		publication := collector.applicationEffects(e)
		debugLog("      Published App %d call row: %v", e.ID(), publication.CallRow)
		mask := publication.LatentParamMask
		if collector.maskLookup != nil && (!usedDeclared || calleeEffects != nil && calleeEffects.Tail != nil) {
			calleeEffects = cloneEffectRow(publication.CallRow)
			if publication.ImplicitOwnedTail && calleeEffects != nil {
				calleeEffects.Tail = nil
			}
		}
		var argEffects *types.Row
		for i, arg := range e.Args {

			argEff := collector.collect(arg)
			if i < len(mask) && mask[i] {
				var latent *types.Row
				if collector.maskLookup == nil {
					latent = collector.latentEffects(arg)
				} else if i >= len(publication.CallbackRows) {
					if *collector.invariant == nil { // one row per argument is published: a compiler bug
						*collector.invariant = fmt.Errorf("internal invariant: missing callback row for typed application %d at %s (argument %d)", e.ID(), e.Span(), i)
					}
				} else if publication.CallbackRows[i] == nil {
					if *collector.invariant == nil { // #2314: an irreducible nested row; fail closed
						*collector.invariant = undeterminedCallbackRow(e, i)
					}
				} else {
					latent = cloneEffectRow(publication.CallbackRows[i])
					if i < len(publication.ImplicitCallbacks) && publication.ImplicitCallbacks[i] && latent != nil {
						latent.Tail = nil
					}
				}
				argEff = collector.union(argEff, latent)
			}
			debugLog("      Arg[%d] effects: %s", i, formatRow(argEff))
			argEffects = collector.union(argEffects, argEff)
		}
		debugLog("      Combined arg effects: %s", formatRow(argEffects))

		// Union all effects
		result := collector.union(calleeEffects, funcEffects)
		result = collector.union(result, argEffects)
		debugLog("      App total effects: %s", formatRow(result))
		return result

	case *core.Let:
		// Let binding: collect effects from BOTH the RHS value and the body.
		//
		// M-EFFECT-ROW-SHOW-INTERP (#386): block expressions and nested pure calls
		// desugar via ANF into inner lets, e.g. `{ println(show(x)); x*2 }` becomes
		// `let _block_0 = (let $tmp1 = show(x) in println($tmp1)) in x*2`. The IO
		// effect lives in the BODY (`println($tmp1)`) of an inner let, not its
		// value. Previously this case collected only e.Value, so `println`'s IO was
		// silently dropped and the function was wrongly accepted as pure — the
		// exact #386 soundness hole for `println(show(x))`.
		//
		// The M-PERF1 O(m²) concern was about validateDecl walking a chain of
		// TOP-LEVEL decl-lets (it recurses the body itself and passes only e.Value
		// here). That path is unaffected: the value of a top-level function binding
		// is a Lambda, whose body traversal here does not re-enter the outer decl
		// chain. Inner block/ANF lets — which validateDecl never recurses into —
		// require their body to be walked here for soundness.
		debugLog("    Let(%s) -> checking value and body", e.Name)
		valueEffects := collector.collect(e.Value)
		restore := collector.shadow(e.Name)
		bodyEffects := collector.collect(e.Body)
		restore()
		effects := collector.union(valueEffects, bodyEffects)
		debugLog("    Let(%s) effects (value ∪ body): %s", e.Name, formatRow(effects))
		return effects

	case *core.LetRec:
		// LetRec: collect from binding values AND the body (see *core.Let above for
		// the #386 rationale on why the body must be traversed).
		debugLog("    LetRec with %d bindings", len(e.Bindings))
		var effects *types.Row
		restore := collector.shadow(recBindingNames(e.Bindings)...)
		defer restore()
		for _, binding := range e.Bindings {
			debugLog("      LetRec binding: %s", binding.Name)
			bindingEffects := collector.collect(binding.Value)
			debugLog("      LetRec binding %s effects: %s", binding.Name, formatRow(bindingEffects))
			effects = collector.union(effects, bindingEffects)
		}
		effects = collector.union(effects, collector.collect(e.Body))
		debugLog("    LetRec total effects: %s", formatRow(effects))
		return effects

	case *core.If:
		// If: union of condition, then, and else effects
		condEffects := collector.collect(e.Cond)
		thenEffects := collector.collect(e.Then)
		elseEffects := collector.collect(e.Else)

		result := collector.union(condEffects, thenEffects)
		result = collector.union(result, elseEffects)
		return result

	case *core.Match:
		// Match: union of scrutinee and all arms
		scrutEffects := collector.collect(e.Scrutinee)
		result := scrutEffects

		for _, arm := range e.Arms {
			bound := patternBindingNames(arm.Pattern)
			restore := collector.shadow(bound...)
			// A guard runs when its arm is tried: its effects are the
			// match's, like the body's (#2297; it was never collected, so a
			// pure function's `n if noisy(n) > 0 => …` passed).
			armEffects := collector.union(collector.collect(arm.Guard), collector.collect(arm.Body))
			restore()
			result = collector.union(result, armEffects)
		}
		return result

	case *core.BinOp:
		// Binary operators: union of left and right
		leftEffects := collector.collect(e.Left)
		rightEffects := collector.collect(e.Right)
		return collector.union(leftEffects, rightEffects)

	case *core.UnOp:
		// Unary operators: effects from operand
		return collector.collect(e.Operand)

	case *core.Record:
		// Records: union of all field effects
		var effects *types.Row
		for _, fieldVal := range e.Fields {
			fieldEffects := collector.collect(fieldVal)
			effects = collector.union(effects, fieldEffects)
		}
		return effects

	case *core.RecordAccess:
		// Record access: effects from record expression
		return collector.collect(e.Record)

	case *core.RecordUpdate:
		// Record update: union of base and updated fields
		baseEffects := collector.collect(e.Base)
		var updateEffects *types.Row
		for _, updateVal := range e.Updates {
			fieldEffects := collector.collect(updateVal)
			updateEffects = collector.union(updateEffects, fieldEffects)
		}
		return collector.union(baseEffects, updateEffects)

	case *core.List:
		// Lists: union of all element effects
		var effects *types.Row
		for _, elem := range e.Elements {
			elemEffects := collector.collect(elem)
			effects = collector.union(effects, elemEffects)
		}
		return effects

	case *core.Tuple:
		// Tuples: union of all element effects
		var effects *types.Row
		for _, elem := range e.Elements {
			elemEffects := collector.collect(elem)
			effects = collector.union(effects, elemEffects)
		}
		return effects

	case *core.Array:
		// Arrays: union of all element effects, as for a list.
		var effects *types.Row
		for _, elem := range e.Elements {
			effects = collector.union(effects, collector.collect(elem))
		}
		return effects

	case *core.Forall:
		// A bounded quantifier (contracts only, #2297): its bounds and its
		// body, with the bound variable shadowing a module function.
		effects := collector.union(collector.collect(e.Lo), collector.collect(e.Hi))
		restore := collector.shadow(e.Var)
		bodyEffects := collector.collect(e.Body)
		restore()
		return collector.union(effects, bodyEffects)

	case *core.Intrinsic:
		// Intrinsics might have effects (check their type)
		if t, ok := typeInfo.Get(e.ID()); ok {
			return extractEffectFromType(t)
		}
		return nil

	case *core.DictAbs:
		// Dictionary abstraction: check body effects
		return collector.collect(e.Body)

	case *core.DictApp:
		// Dictionary application: check dict and all argument effects
		dictEffects := collector.collect(e.Dict)
		var argEffects *types.Row
		for _, arg := range e.Args {
			argEff := collector.collect(arg)
			argEffects = collector.union(argEffects, argEff)
		}
		return collector.union(dictEffects, argEffects)

	default:
		// Unknown expression type - be conservative and assume no effects
		return nil
	}
}

// formatEffectError creates a helpful error message for effect violations
func formatEffectError(funcName string, required *types.Row, declared *types.Row) error {
	diff := types.DiffEffectRows(required, declared)
	if len(diff.Missing) == 0 && len(diff.ParamMismatches) == 0 && diff.UnresolvedTail == "" {
		return fmt.Errorf("internal invariant: effect failure for function %s has an empty difference", funcName)
	}

	// Build helpful error message
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("Effect checking failed for function '%s'\n", funcName))
	msg.WriteString("  Function uses effects not declared in signature\n")
	msg.WriteString("\n")
	writeEffectDiff(&msg, diff)
	msg.WriteString("\n")

	// Show current and suggested signatures
	msg.WriteString(fmt.Sprintf("  Current signature: func %s(...) -> T", funcName))
	if declared != nil && (len(declared.Labels) > 0 || declared.Tail != nil) {
		msg.WriteString(fmt.Sprintf(" %s", types.FormatEffectRow(declared)))
	}
	msg.WriteString("\n")

	// A union can retain the wrong declared mode or render a conflict set,
	// neither of which is a valid fix. Only suggest the label-union case.
	if len(diff.ParamMismatches) == 0 && diff.UnresolvedTail == "" {
		suggestedEffects := types.UnionEffectRows(declared, required)
		msg.WriteString(fmt.Sprintf("  Suggested fix:     func %s(...) -> T %s\n", funcName, types.FormatEffectRow(suggestedEffects)))
	}

	return fmt.Errorf("%s", msg.String())
}

func formatLambdaEffectError(span string, required, declared *types.Row) error {
	var msg strings.Builder
	annot := types.FormatEffectRow(declared)
	if annot == "" { // the closed empty row renders as nothing; the literal wrote `! {}`
		annot = "! {}"
	}
	fmt.Fprintf(&msg, "effect checking failed: lambda at %s uses effects not declared in its %s annotation\n",
		span, annot)
	writeEffectDiff(&msg, types.DiffEffectRows(required, declared))
	return fmt.Errorf("%s", msg.String())
}

func writeEffectDiff(msg *strings.Builder, diff types.EffectRowDiff) {
	if diff.UnresolvedTail != "" {
		if strings.HasPrefix(diff.UnresolvedTail, "ε_annot") {
			msg.WriteString("  Unresolved effect tail from a callback annotation; propagate the callback's effect row in the function signature\n")
		} else {
			fmt.Fprintf(msg, "  Unresolved effect tail: %s; propagate the shared row in the function signature\n", diff.UnresolvedTail)
		}
	}
	if len(diff.Missing) > 0 {
		fmt.Fprintf(msg, "  Missing effects: %s\n", strings.Join(diff.Missing, ", "))
	}
	for _, mismatch := range diff.ParamMismatches {
		fmt.Fprintf(msg, "  Effect %s mismatch: %s requires %s; declaration provides %s\n",
			mismatch.Key, mismatch.Effect,
			formatEffectParamValue(mismatch.Effect, mismatch.Key, mismatch.RequiredValue),
			formatEffectParamValue(mismatch.Effect, mismatch.Key, mismatch.DeclaredValue))
	}
}

// formatEffectParamValue renders key=value, or "unscoped <Effect>" when the
// side carries no parameter (e.g. a bare Declassify callee under a scoped caller).
func formatEffectParamValue(effect, key, value string) string {
	if value == "" {
		return "unscoped " + effect
	}
	return key + "=" + value
}

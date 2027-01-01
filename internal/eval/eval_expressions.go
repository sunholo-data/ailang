package eval

import (
	"fmt"
	"log"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// evalSegmentLevels is how many nested evalCore levels run on one goroutine
// before evaluation continues on a fresh one (#1317).
//
// Go caps a goroutine stack at 512 MB by default, and at 1 GB whatever
// debug.SetMaxStack says (stacks grow by doubling under a 2 GB runtime
// ceiling). The evaluator recurses in Go once per nested expression, so on one
// goroutine `--max-recursion-depth 2000000` was a promise the runtime could not
// keep: plain recursion died at 200k-400k calls, list-pattern matching at ~84k,
// with `fatal error: stack overflow` instead of RT_REC_003. Continuing on a new
// goroutine gives each segment its own stack, so depth is bounded by
// --max-recursion-depth and memory, not by one stack.
//
// Measured 2026-09-26 (darwin-arm64, binary search under a 64 MB stack): 439-751
// bytes per level across plain recursion, let chains, list-pattern and nested
// ADT matches, and recursion re-entering through a map callback. 2^17 levels is
// under 100 MB at the worst of those, a 5x margin under the 512 MB default.
var evalSegmentLevels = 1 << 17 // var only so tests can force hops at small depths

// evalCore evaluates a Core expression. Every Go-level recursion of the
// evaluator passes through here, so evalDepth tracks Go stack use in a way the
// AILANG call counter (recursionDepth) cannot.
func (e *CoreEvaluator) evalCore(expr core.CoreExpr) (Value, error) {
	return e.evalCoreT(expr, false)
}

// evalCoreT is evalCore with tail position made explicit (M-EVAL-TAIL-CALLS,
// #1486). tail is true only for the tail expression of a function body, and
// is passed down solely through the forms whose result IS the enclosing
// expression's result: If branches, Let/LetRec bodies, Match arm bodies and
// DictAbs bodies. Every other sub-expression is evaluated with tail=false. It
// is an argument rather than evaluator state so it can never leak into a
// builtin callback that re-enters the evaluator mid-expression.
func (e *CoreEvaluator) evalCoreT(expr core.CoreExpr, tail bool) (Value, error) {
	e.evalDepth++
	var v Value
	var err error
	if e.evalDepth-e.segmentBase >= evalSegmentLevels {
		v, err = e.evalCoreOnFreshStack(expr, tail)
	} else {
		v, err = e.evalCoreDispatch(expr, tail)
	}
	e.evalDepth--
	if err != nil {
		attachDivZeroPos(err, expr)
	}
	return v, err
}

// evalCoreOnFreshStack continues evaluation on a new goroutine and blocks until
// it returns. Exactly one goroutine runs the evaluator at any moment, and the
// channel handoff orders every write on either side, so the evaluator stays
// single-threaded. A panic in the continuation is re-raised here, so recover()
// sites above this frame behave as before.
func (e *CoreEvaluator) evalCoreOnFreshStack(expr core.CoreExpr, tail bool) (Value, error) {
	type outcome struct {
		v         Value
		err       error
		panicked  bool
		panicWith interface{}
	}
	savedBase := e.segmentBase
	e.segmentBase = e.evalDepth
	done := make(chan outcome, 1)
	go func() {
		var out outcome
		defer func() {
			if p := recover(); p != nil {
				out.panicked, out.panicWith = true, p
			}
			done <- out
		}()
		if e.stackHopHook != nil {
			defer e.stackHopHook()()
		}
		out.v, out.err = e.evalCoreDispatch(expr, tail)
	}()
	out := <-done
	e.segmentBase = savedBase
	if out.panicked {
		panic(out.panicWith)
	}
	return out.v, out.err
}

func (e *CoreEvaluator) evalCoreDispatch(expr core.CoreExpr, tail bool) (Value, error) {
	if expr == nil {
		return &UnitValue{}, nil
	}

	switch n := expr.(type) {
	case *core.Var:
		return e.evalCoreVar(n)

	case *core.VarGlobal:
		return e.evalCoreVarGlobal(n)

	case *core.Lit:
		return e.evalCoreLit(n)

	case *core.Lambda:
		return e.evalCoreLambda(n)

	case *core.Let:
		return e.evalCoreLet(n, tail)

	case *core.LetRec:
		return e.evalCoreLetRec(n, tail)

	case *core.App:
		return e.evalCoreApp(n, tail)

	case *core.If:
		return e.evalCoreIf(n, tail)

	case *core.BinOp:
		return e.evalCoreBinOp(n)

	case *core.UnOp:
		return e.evalCoreUnOp(n)

	case *core.Record:
		return e.evalCoreRecord(n)

	case *core.RecordAccess:
		return e.evalCoreRecordAccess(n)

	case *core.RecordUpdate:
		return e.evalCoreRecordUpdate(n)

	case *core.List:
		return e.evalCoreList(n)

	case *core.Array:
		return e.evalCoreArray(n)

	case *core.Tuple:
		return e.evalCoreTuple(n)

	case *core.Match:
		return e.evalCoreMatch(n, tail)

	case *core.DictRef:
		return e.evalDictRef(n)

	case *core.DictAbs:
		return e.evalDictAbs(n, tail)

	case *core.DictApp:
		return e.evalDictApp(n)

	case *core.Intrinsic:
		return e.evalIntrinsic(n)

	case *core.Forall:
		return e.evalCoreForall(n)

	default:
		return nil, fmt.Errorf("core evaluation not implemented for %T", expr)
	}
}

// evalCoreVar evaluates a variable
func (e *CoreEvaluator) evalCoreVar(v *core.Var) (Value, error) {
	val, ok := e.env.Get(v.Name)
	if !ok {
		return nil, fmt.Errorf("undefined variable: %s", v.Name)
	}
	// Force IndirectValue if needed (for LetRec recursion)
	if iv, ok := val.(*IndirectValue); ok {
		forced, err := iv.Force()
		if err != nil {
			return nil, err
		}
		return forced, nil
	}
	return val, nil
}

// evalCoreVarGlobal evaluates a global variable reference
func (e *CoreEvaluator) evalCoreVarGlobal(v *core.VarGlobal) (Value, error) {
	if e.resolver == nil {
		return nil, fmt.Errorf("no resolver available to resolve global reference: %s.%s", v.Ref.Module, v.Ref.Name)
	}

	// Resolve the value through the resolver
	val, err := e.resolver.ResolveValue(v.Ref)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve global %s.%s: %w", v.Ref.Module, v.Ref.Name, err)
	}

	// DEBUG: trace global resolution (set DEBUG_EVAL_APP=1)
	if debugEvalApp {
		log.Printf("[DEBUG_EVAL_APP] VarGlobal %s.%s → %T", v.Ref.Module, v.Ref.Name, val)
	}

	return val, nil
}

// evalCoreLit evaluates a literal
func (e *CoreEvaluator) evalCoreLit(lit *core.Lit) (Value, error) {
	switch lit.Kind {
	case core.IntLit:
		// Handle various numeric types from parser
		switch v := lit.Value.(type) {
		case int:
			return &IntValue{Value: v}, nil
		case int64:
			return &IntValue{Value: int(v)}, nil
		case float64:
			return &IntValue{Value: int(v)}, nil
		default:
			return nil, fmt.Errorf("invalid int literal: %v (type %T)", lit.Value, lit.Value)
		}

	case core.FloatLit:
		if f, ok := lit.Value.(float64); ok {
			return &FloatValue{Value: f}, nil
		}
		return nil, fmt.Errorf("invalid float literal: %v", lit.Value)

	case core.StringLit:
		if s, ok := lit.Value.(string); ok {
			return &StringValue{Value: s}, nil
		}
		return nil, fmt.Errorf("invalid string literal: %v", lit.Value)

	case core.BoolLit:
		if b, ok := lit.Value.(bool); ok {
			return &BoolValue{Value: b}, nil
		}
		return nil, fmt.Errorf("invalid bool literal: %v", lit.Value)

	case core.UnitLit:
		return &UnitValue{}, nil

	default:
		return nil, fmt.Errorf("unknown literal kind: %v", lit.Kind)
	}
}

// evalCoreLambda evaluates a lambda (creates closure)
func (e *CoreEvaluator) evalCoreLambda(lam *core.Lambda) (Value, error) {
	// Capture environment by reference (needed for recursion).
	fn, err := e.buildClosure(lam, e.env)
	return fn, err
}

// buildClosure constructs a FunctionValue for a lambda over the given environment
// and attaches its effect budgets from type info. Used both by evalCoreLambda and
// by the LetRec path (eval_patterns.go) — sharing this ensures RECURSIVE functions
// carry their @limit/@min annotations too. Without the budget extraction here,
// recursive functions built via LetRec never pushed budget frames and escaped
// enforcement entirely (M-BUDGET-SCOPING-BUG).
func (e *CoreEvaluator) buildClosure(lam *core.Lambda, env *Environment) (*FunctionValue, error) {
	fn := &FunctionValue{
		Params:   lam.Params,
		Body:     lam.Body,
		Env:      env,
		Resolver: e.resolver, // M-DX-XPKG-RESOLVE: capture defining module's resolver
		module:   e.module,
		Typed:    false,
	}

	// M-CAPABILITY-BUDGETS: Extract effect budgets from type info if available.
	// Cache extracted metadata per non-zero lambda NodeID to avoid re-allocating
	// budget maps on repeated closure creation inside loops.
	if e.module != nil {
		key := literalKey{e.module, lam.NodeID}
		if lam.NodeID != 0 {
			if meta, cached := e.closureMetaCache[key]; cached {
				fn.EffectBudgets = meta.budgets
				fn.EffectMinBudgets = meta.minBudgets
				fn.EffectRandMode = meta.randMode
				fn.EffectClockMode = meta.clockMode
				fn.EffectFSMode = meta.fsMode
				fn.EffectNetMode = meta.netMode
				fn.EffectNetScope = meta.netScope
				return fn, nil
			}
		}
		if t, ok := e.module.info[lam.NodeID]; ok {
			meta := closureMeta{
				budgets:    extractEffectBudgets(t),
				minBudgets: extractEffectMinBudgets(t), // M-DX25 M4
				randMode:   extractRandMode(t),         // M-EFFECT-REPLAY-CONTRACTS
				clockMode:  extractClockMode(t),        // M-EFFECT-CLOCK-NET-FS-MODES
				fsMode:     extractFSMode(t),           // M-EFFECT-CLOCK-NET-FS-MODES
				netMode:    extractNetMode(t),          // M-EFFECT-CLOCK-NET-FS-MODES
				netScope:   extractNetScope(t),         // M-NET-SCOPE-PUBLIC
			}
			if lam.NodeID != 0 {
				if e.closureMetaCache == nil {
					e.closureMetaCache = make(map[literalKey]closureMeta)
				}
				e.closureMetaCache[key] = meta
			}
			fn.EffectBudgets = meta.budgets
			fn.EffectMinBudgets = meta.minBudgets
			fn.EffectRandMode = meta.randMode
			fn.EffectClockMode = meta.clockMode
			fn.EffectFSMode = meta.fsMode
			fn.EffectNetMode = meta.netMode
			fn.EffectNetScope = meta.netScope
		}
	}

	return fn, nil
}

// extractRandMode reads the declared Rand mode (os/seeded/crypto) from a
// function type's effect row, for mode-aware Rand dispatch
// (M-EFFECT-REPLAY-CONTRACTS). Returns "" when the function has no Rand effect
// or resolves to the default os mode — in both cases the evaluator pushes
// nothing, so bare/os-mode functions leave the mode stack untouched and draw
// from the unchanged global source. Only an explicit non-os mode (seeded/crypto)
// yields a non-empty result that the evaluator pushes at lambda entry.
func extractEffectMode(t types.Type, effectName, defaultMode string) string {
	fn, ok := t.(*types.TFunc2)
	if !ok || fn.EffectRow == nil {
		return ""
	}
	mode, ok := types.EffectModeFor(fn.EffectRow, effectName)
	if !ok || mode == defaultMode {
		return ""
	}
	return mode
}

func extractRandMode(t types.Type) string  { return extractEffectMode(t, "Rand", "os") }
func extractClockMode(t types.Type) string { return extractEffectMode(t, "Clock", "wall") }
func extractFSMode(t types.Type) string    { return extractEffectMode(t, "FS", "real") }
func extractNetMode(t types.Type) string   { return extractEffectMode(t, "Net", "live") }

// extractNetScope reads the declared Net scope from a function type's effect
// row (M-NET-SCOPE-PUBLIC, #1522). "" for bare Net or no Net; "public" for
// !{Net[scope=public]}, which the evaluator pushes at lambda entry so every
// Net call in the frame's dynamic extent runs under the public-only policy.
func extractNetScope(t types.Type) string {
	fn, ok := t.(*types.TFunc2)
	if !ok || fn.EffectRow == nil {
		return ""
	}
	if _, has := fn.EffectRow.Labels["Net"]; !has {
		return ""
	}
	return fn.EffectRow.Params["Net"]["scope"]
}

// extractEffectBudgets extracts budget max limits from a function type's effect row
func extractEffectBudgets(t types.Type) map[string]int {
	// Check if it's a function type with an effect row
	fn, ok := t.(*types.TFunc2)
	if !ok || fn.EffectRow == nil {
		return nil
	}

	// Extract budgets from the effect row
	if len(fn.EffectRow.Budgets) == 0 {
		return nil
	}

	budgets := make(map[string]int, len(fn.EffectRow.Budgets))
	for effect, limitPtr := range fn.EffectRow.Budgets {
		if limitPtr != nil {
			budgets[effect] = *limitPtr
		}
	}

	if len(budgets) == 0 {
		return nil
	}

	return budgets
}

// extractEffectMinBudgets extracts budget min limits from a function type's effect row
// M-DX25 M4: Minimum usage requirements ensure effects were actually exercised.
func extractEffectMinBudgets(t types.Type) map[string]int {
	// Check if it's a function type with an effect row
	fn, ok := t.(*types.TFunc2)
	if !ok || fn.EffectRow == nil {
		return nil
	}

	// Extract min budgets from the effect row
	if len(fn.EffectRow.MinBudgets) == 0 {
		return nil
	}

	minBudgets := make(map[string]int, len(fn.EffectRow.MinBudgets))
	for effect, minPtr := range fn.EffectRow.MinBudgets {
		if minPtr != nil {
			minBudgets[effect] = *minPtr
		}
	}

	if len(minBudgets) == 0 {
		return nil
	}

	return minBudgets
}

// evalCoreLet evaluates a let binding
func (e *CoreEvaluator) evalCoreLet(let *core.Let, tail bool) (Value, error) {
	// Evaluate the value
	val, err := e.evalCore(let.Value)
	if err != nil {
		return nil, err
	}

	// Create new environment with binding
	newEnv := e.env.Extend(let.Name, val)

	// Evaluate body in new environment
	oldEnv := e.env
	e.env = newEnv
	result, err := e.evalCoreT(let.Body, tail)
	e.env = oldEnv

	return result, err
}

// evalCoreLetRec evaluates recursive let bindings using indirection cells
// Implements function-first semantics (OCaml/Haskell style) for safe recursion
func (e *CoreEvaluator) evalCoreLetRec(letrec *core.LetRec, tail bool) (Value, error) {
	// Phase 1: Pre-allocate indirection cells and extend environment
	recEnv := e.env.NewChildEnvironment()
	var cellBuf [envInlineCap]*RefCell
	var cells []*RefCell
	if len(letrec.Bindings) <= len(cellBuf) {
		cells = cellBuf[:len(letrec.Bindings)]
	} else {
		cells = make([]*RefCell, len(letrec.Bindings))
	}

	for i, binding := range letrec.Bindings {
		cell := &RefCell{} // Uninitialized cell
		cells[i] = cell
		recEnv.Set(binding.Name, &IndirectValue{Cell: cell})
	}

	// Phase 2: Evaluate RHS under recursive environment
	oldEnv := e.env
	e.env = recEnv
	defer func() { e.env = oldEnv }()

	for i, binding := range letrec.Bindings {
		// Optimize for lambda RHS: build closure immediately (safe, body executes later)
		if lam, ok := isLambda(binding.Value); ok {
			fv, err := e.buildClosure(lam, recEnv)
			if err != nil {
				return nil, err
			}
			cells[i].Val = fv
			cells[i].Init = true
			continue
		}

		// Non-lambda RHS: strict evaluation
		// Mark visiting to detect immediate cycles
		cells[i].Visiting = true
		val, err := e.evalCore(binding.Value)
		cells[i].Visiting = false
		if err != nil {
			return nil, err
		}

		cells[i].Val = val
		cells[i].Init = true
	}

	// Phase 2.5: Propagate bindings to parent environment, for a top-level
	// declaration only (evalDecl marks it).
	// This ensures module-level LetRec bindings are available to subsequent declarations.
	// Without this, functions like 'get' that reference 'findInList' (defined in a separate
	// LetRec) would fail because findInList isn't in the environment when get is evaluated.
	// The closures still capture recEnv (with IndirectValue) for proper self-recursion,
	// but the parent env also gets the values for cross-declaration references.
	//
	// A local `letrec` must NOT do this: the parent environment is the one
	// closures made earlier in the same block captured, so writing into it
	// rebinds their free names to a letrec defined after them. With a
	// top-level `func isOdd`, a block `letrec isEven = ... isOdd(k - 1) ...;
	// letrec isOdd = ...` made isEven call the later local isOdd, where the
	// type checker and the bytecode VM both resolve the top-level one.
	if letrec == e.declLetRec {
		for i, binding := range letrec.Bindings {
			cell := cells[i]
			if cell.Init {
				oldEnv.Set(binding.Name, cell.Val)
			}
		}
	}

	// Phase 3: Evaluate body under recursive environment
	return e.evalCoreT(letrec.Body, tail)
}

// evalCoreRecord evaluates record construction
func (e *CoreEvaluator) evalCoreRecord(record *core.Record) (Value, error) {
	fields := make(map[string]Value)

	for name, fieldExpr := range record.Fields {
		val, err := e.evalCore(fieldExpr)
		if err != nil {
			return nil, err
		}
		fields[name] = val
	}

	return &RecordValue{Fields: fields}, nil
}

// evalCoreRecordAccess evaluates field access
func (e *CoreEvaluator) evalCoreRecordAccess(access *core.RecordAccess) (Value, error) {
	recordVal, err := e.evalCore(access.Record)
	if err != nil {
		return nil, err
	}

	record, ok := recordVal.(*RecordValue)
	if !ok {
		// M-STREAM-DX/M4: Auto-unwrap single-field TaggedValue (newtype pattern)
		// For `type Item = Item({name: string})`, Item({name: "x"}).name should work
		if tagged, isTagged := recordVal.(*TaggedValue); isTagged && len(tagged.Fields) == 1 {
			if innerRecord, isRecord := tagged.Fields[0].(*RecordValue); isRecord {
				record = innerRecord
			}
		}
		if record == nil {
			return nil, fmt.Errorf("cannot access field of non-record value: %T", recordVal)
		}
	}

	val, ok := record.Fields[access.Field]
	if !ok {
		return nil, fmt.Errorf("record has no field: %s", access.Field)
	}

	return val, nil
}

// evalCoreRecordUpdate evaluates record update: {base | field: value, ...}
func (e *CoreEvaluator) evalCoreRecordUpdate(update *core.RecordUpdate) (Value, error) {
	// Evaluate base record
	baseVal, err := e.evalCore(update.Base)
	if err != nil {
		return nil, err
	}

	baseRecord, ok := baseVal.(*RecordValue)
	if !ok {
		return nil, fmt.Errorf("cannot update non-record value: %T", baseVal)
	}

	// Create new record with all fields from base. Sized up front: the copy is
	// O(fields) regardless, but an unsized map rehashes while it grows
	// (M-V1-MEMORY-FOOTPRINT F17). MapValue.Insert already does this.
	newFields := make(map[string]Value, len(baseRecord.Fields)+len(update.Updates))
	for name, val := range baseRecord.Fields {
		newFields[name] = val
	}

	// Evaluate and update specified fields
	for name, fieldExpr := range update.Updates {
		val, err := e.evalCore(fieldExpr)
		if err != nil {
			return nil, err
		}
		newFields[name] = val
	}

	return &RecordValue{Fields: newFields}, nil
}

// evalCoreList evaluates list construction
func (e *CoreEvaluator) evalCoreList(list *core.List) (Value, error) {
	elements := make([]Value, 0, len(list.Elements))

	for _, elemExpr := range list.Elements {
		val, err := e.evalCore(elemExpr)
		if err != nil {
			return nil, err
		}
		elements = append(elements, val)
	}

	return &ListValue{Elements: elements}, nil
}

// evalCoreArray evaluates array construction
func (e *CoreEvaluator) evalCoreArray(arr *core.Array) (Value, error) {
	elements := make([]Value, 0, len(arr.Elements))

	for _, elemExpr := range arr.Elements {
		val, err := e.evalCore(elemExpr)
		if err != nil {
			return nil, err
		}
		elements = append(elements, val)
	}

	return NewArray(elements), nil
}

// evalCoreTuple evaluates tuple construction
func (e *CoreEvaluator) evalCoreTuple(tuple *core.Tuple) (Value, error) {
	elements := make([]Value, 0, len(tuple.Elements))

	for _, elemExpr := range tuple.Elements {
		val, err := e.evalCore(elemExpr)
		if err != nil {
			return nil, err
		}
		elements = append(elements, val)
	}

	return &TupleValue{Elements: elements}, nil
}

// evalCoreIf evaluates conditional
func (e *CoreEvaluator) evalCoreIf(ifExpr *core.If, tail bool) (Value, error) {
	// Evaluate condition
	condVal, err := e.evalCore(ifExpr.Cond)
	if err != nil {
		return nil, err
	}

	// Check condition is boolean
	boolVal, ok := condVal.(*BoolValue)
	if !ok {
		return nil, fmt.Errorf("if condition must be boolean, got %T", condVal)
	}

	// Evaluate appropriate branch
	if boolVal.Value {
		return e.evalCoreT(ifExpr.Then, tail)
	}
	return e.evalCoreT(ifExpr.Else, tail)
}

// maxForallIterations guards runtime evaluation of bounded forall quantifiers
// against non-terminating or OOM-inducing ranges (e.g. 0..1000000000).
const maxForallIterations = 100000

// evalCoreForall evaluates a bounded universal quantifier:
//
//	forall i: lo..hi => body
//
// Matches the SMT-LIB encoding in internal/smt/codegen_quantifier.go:
// half-open integer range [lo, hi), bounds evaluated in the outer lexical
// environment, short-circuiting false on the first counterexample.
// Vacuous ranges (lo >= hi) evaluate to true.
func (e *CoreEvaluator) evalCoreForall(fa *core.Forall) (Value, error) {
	loVal, err := e.evalCore(fa.Lo)
	if err != nil {
		return nil, err
	}
	loInt, ok := loVal.(*IntValue)
	if !ok {
		return nil, fmt.Errorf("forall lower bound must be int, got %T", loVal)
	}

	hiVal, err := e.evalCore(fa.Hi)
	if err != nil {
		return nil, err
	}
	hiInt, ok := hiVal.(*IntValue)
	if !ok {
		return nil, fmt.Errorf("forall upper bound must be int, got %T", hiVal)
	}

	lo, hi := loInt.Value, hiInt.Value
	if err := CheckForallRange(int64(lo), int64(hi)); err != nil {
		return nil, err
	}

	oldEnv := e.env
	defer func() { e.env = oldEnv }()

	for i := lo; i < hi; i++ {
		childEnv := oldEnv.Extend(fa.Var, &IntValue{Value: i})
		e.env = childEnv

		bodyVal, err := e.evalCore(fa.Body)
		if err != nil {
			return nil, err
		}
		boolVal, ok := bodyVal.(*BoolValue)
		if !ok {
			return nil, fmt.Errorf("forall body must evaluate to bool, got %T", bodyVal)
		}
		if !boolVal.Value {
			return &BoolValue{Value: false}, nil
		}
	}

	return &BoolValue{Value: true}, nil
}

// CheckForallRange refuses a bounded forall over too many values to try.
func CheckForallRange(lo, hi int64) error {
	// Unsigned, because hi - lo may not fit: math.MinInt..math.MaxInt.
	if span := uint64(hi) - uint64(lo); lo < hi && span > maxForallIterations {
		return fmt.Errorf("forall range %d..%d (%d iterations) exceeds runtime limit of %d", lo, hi, span, maxForallIterations)
	}
	return nil
}

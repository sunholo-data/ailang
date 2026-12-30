package smt

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// UnrollConfig holds parameters for bounded recursive function unrolling.
type UnrollConfig struct {
	FuncModule  string          // Normalized module of the recursive function ("" for checked module)
	OwnerModule string          // Checked module path (used to match VarGlobal self-references)
	FuncName    string          // Name of the recursive function
	Params      []FunctionParam // Function parameters
	Body        core.CoreExpr   // Original function body
	ReturnSort  string          // SMT-LIB return sort
	Depth       int             // Unrolling depth (1-10)
	// Frontier, when set, replaces the bare `(declare-fun f_0 …)` stub with
	// declarations that define f_0 in a shape the REAL function has for every
	// input — e.g. a map specialisation's frontier is (seq.map g xs) for an
	// unknown g, so it preserves length by construction. The shape must contain
	// the real function as an instance, or proofs become unsound. It is
	// quantifier-free on purpose: a quantified fact made Z3 time out on every
	// false contract instead of returning a model.
	Frontier func(level0 string, paramSorts []string, returnSort string) []string
	// Inductive: the bottom level's obligations follow from the levels above
	// (the contracted function's own recursion with no requires). Otherwise
	// obligations are checked only to Depth and reported as bounded.
	Inductive bool
}

// UnrollResult holds the generated SMT-LIB declarations for a bounded unrolling.
type UnrollResult struct {
	// Declarations contains the declare-fun (level 0) and define-fun (levels 1..N).
	Declarations []string
	// TopLevelName is the name of the deepest unrolling (funcName_N).
	TopLevelName string
}

// UnrollRecursiveFunction generates a chain of define-fun declarations for
// bounded recursive function verification (Dafny-style unrolling).
//
// For depth N, it produces N+1 declarations:
//   - Level 0: (declare-fun funcName_0 ...) — uninterpreted function
//   - Levels 1..N: (define-fun funcName_k ...) where self-calls are replaced
//     with funcName_(k-1)
//
// The top-level name funcName_N is used in verification conditions.
func UnrollRecursiveFunction(cfg UnrollConfig) (*UnrollResult, error) {
	if cfg.Depth < 1 || cfg.Depth > 10 {
		return nil, fmt.Errorf("unroll depth must be 1-10, got %d", cfg.Depth)
	}

	result := &UnrollResult{}

	levelPrefix := cfg.FuncName
	if cfg.FuncModule != "" {
		levelPrefix = funcSymbol(cfg.FuncModule, cfg.FuncName).String()
	}

	// Level 0: uninterpreted function (declare-fun)
	level0Name := fmt.Sprintf("%s_0", levelPrefix)
	var paramSorts []string
	for _, p := range cfg.Params {
		sort, err := MapType(p.Type)
		if err != nil {
			return nil, fmt.Errorf("cannot map parameter %q type: %w", p.Name, err)
		}
		paramSorts = append(paramSorts, sort)
	}
	if cfg.Frontier != nil {
		result.Declarations = append(result.Declarations, cfg.Frontier(functionSymbol(level0Name), paramSorts, cfg.ReturnSort)...)
	} else {
		declareFun := fmt.Sprintf("(declare-fun %s (%s) %s)",
			functionSymbol(level0Name), strings.Join(paramSorts, " "), cfg.ReturnSort)
		result.Declarations = append(result.Declarations, declareFun)
	}

	// Register each level name (funcName_0 .. funcName_(depth-1)) as a resolved
	// callee with its non-unit parameter sorts so recursive calls like
	// `helper_0(xs, [])` or ANF-hoisted `let $t = [] in helper_0(xs, $t)`
	// inherit the parameter's list sort instead of defaulting to (Seq Int).
	// Matches ReplaceSelfCalls dropping unit args on rewritten self-calls.
	levelParamSorts := make([]string, 0, len(paramSorts))
	for i, p := range cfg.Params {
		if !isUnitFunctionParam(p) {
			levelParamSorts = append(levelParamSorts, paramSorts[i])
		}
	}
	prevSorts := activeUserParamSorts
	localSorts := make(map[string][]string, len(prevSorts)+cfg.Depth)
	for k, v := range prevSorts {
		localSorts[k] = v
	}
	prevResolved := activeResolvedCallees
	localResolved := make(map[string]bool, len(prevResolved)+cfg.Depth)
	for k, v := range prevResolved {
		localResolved[k] = v
	}
	for k := 0; k < cfg.Depth; k++ {
		lvl := fmt.Sprintf("%s_%d", levelPrefix, k)
		localSorts[lvl] = levelParamSorts
		localResolved[lvl] = true
	}
	activeUserParamSorts = localSorts
	activeResolvedCallees = localResolved
	defer func() {
		activeUserParamSorts = prevSorts
		activeResolvedCallees = prevResolved
	}()

	// Levels 1..N: define-fun with self-calls replaced
	for k := 1; k <= cfg.Depth; k++ {
		levelName := fmt.Sprintf("%s_%d", levelPrefix, k)
		prevName := fmt.Sprintf("%s_%d", levelPrefix, k-1)

		// Rewrite body: replace self-calls with previous level
		rewrittenBody := replaceSelfCallsInModule(cfg.Body, cfg.FuncModule, cfg.FuncName, cfg.OwnerModule, prevName)

		// Encode the rewritten body. The declared return sort types any empty
		// list literal the body returns: a map/filter specialisation's base case
		// is `[]`, which defaults to (Seq Int) and is ill-sorted for any other
		// element type (#215).
		// Facts are captured per level only for its obligations ($ob_
		// define-funs, codegen_def_obligations.go); other facts would name the
		// level's parameters outside its define-fun and are dropped.
		var facts string
		var bounded map[string]bool
		defParams, bodyExpr, err := withArgRenames(cfg.Params, func() (string, error) {
			value, f, b, encErr := captureDefinition(func() (string, error) {
				return encodeExprWithSortHint(rewrittenBody, cfg.ReturnSort)
			})
			facts, bounded = f, b
			return value, encErr
		})
		if err != nil {
			return nil, fmt.Errorf("encoding unrolled body at depth %d: %w", k, err)
		}
		if k == 1 && !cfg.Inductive {
			// The stub level below has the same obligations, unchecked.
			for _, n := range reqOkNames(facts) {
				bounded[n] = true
			}
		}

		// Build define-fun (parameters bound under $a_ names: see argSymbol)
		defineFun := buildDefineFun(levelName, defParams, cfg.ReturnSort, bodyExpr)
		result.Declarations = append(result.Declarations, defineFun)
		obDecls, _ := definitionObligations(levelName, defParams, facts, bounded)
		result.Declarations = append(result.Declarations, obDecls...)
	}

	result.TopLevelName = fmt.Sprintf("%s_%d", levelPrefix, cfg.Depth)
	return result, nil
}

// ReplaceSelfCalls walks the Core AST and replaces references to funcName
// with replacement. Returns a new AST (does not mutate the original).
// Respects Lambda/Let/LetRec shadowing.
func ReplaceSelfCalls(expr core.CoreExpr, funcName, replacement string) core.CoreExpr {
	return replaceSelfCallsInModule(expr, "", funcName, "", replacement)
}

func replaceSelfCallsInModule(expr core.CoreExpr, module, funcName, owner, replacement string) core.CoreExpr {
	if expr == nil {
		return nil
	}
	r := func(e core.CoreExpr) core.CoreExpr {
		return replaceSelfCallsInModule(e, module, funcName, owner, replacement)
	}
	rSlice := func(es []core.CoreExpr) []core.CoreExpr {
		result := make([]core.CoreExpr, len(es))
		for i, e := range es {
			result[i] = r(e)
		}
		return result
	}
	switch e := expr.(type) {
	case *core.Var:
		if e.Name == funcName {
			n := *e
			n.Name = replacement
			return &n
		}
		return e
	case *core.VarGlobal:
		if refersToFuncInModule(e.Ref, module, funcName, owner) {
			n := *e
			n.Ref = core.GlobalRef{
				Module: e.Ref.Module,
				Name:   replacement,
			}
			return &n
		}
		return e
	case *core.Lit:
		return e
	case *core.Lambda:
		// If the lambda re-binds the name, it shadows — stop replacing
		for _, p := range e.Params {
			if p == funcName {
				return e
			}
		}
		newBody := r(e.Body)
		if newBody == e.Body {
			return e
		}
		n := *e
		n.Body = newBody
		return &n
	case *core.App:
		newFunc := r(e.Func)
		newArgs := rSlice(e.Args)
		if newFunc == e.Func && sliceUnchanged(newArgs, e.Args) {
			return e
		}
		if newFunc != e.Func {
			// A call of the function itself, now its level: the level's
			// parameters are the surface ones, which drop the unit of a
			// zero-arg function (`f()` is `f(_: ())`), so its argument goes
			// too, as encodeUserFunctionCall drops it.
			newArgs = dropUnitArgs(newArgs)
		}
		n := *e
		n.Func, n.Args = newFunc, newArgs
		return &n
	case *core.If:
		newCond := r(e.Cond)
		newThen := r(e.Then)
		newElse := r(e.Else)
		if newCond == e.Cond && newThen == e.Then && newElse == e.Else {
			return e
		}
		n := *e
		n.Cond, n.Then, n.Else = newCond, newThen, newElse
		return &n
	case *core.Let:
		newValue := r(e.Value)
		// If let re-binds the name, stop replacing in body
		if e.Name == funcName {
			if newValue == e.Value {
				return e
			}
			n := *e
			n.Value = newValue
			return &n
		}
		newBody := r(e.Body)
		if newValue == e.Value && newBody == e.Body {
			return e
		}
		n := *e
		n.Value, n.Body = newValue, newBody
		return &n
	case *core.LetRec:
		// Check if any binding shadows the function name
		shadowed := false
		for _, b := range e.Bindings {
			if b.Name == funcName {
				shadowed = true
				break
			}
		}
		if shadowed {
			return e
		}
		newBindings := make([]core.RecBinding, len(e.Bindings))
		changed := false
		for i, b := range e.Bindings {
			newVal := r(b.Value)
			newBindings[i] = core.RecBinding{Name: b.Name, Value: newVal}
			if newVal != b.Value {
				changed = true
			}
		}
		newBody := r(e.Body)
		if !changed && newBody == e.Body {
			return e
		}
		n := *e
		n.Bindings, n.Body = newBindings, newBody
		return &n
	case *core.Match:
		newScrutinee := r(e.Scrutinee)
		newArms := make([]core.MatchArm, len(e.Arms))
		changed := newScrutinee != e.Scrutinee
		for i, arm := range e.Arms {
			if slices.Contains(patternBinders(arm.Pattern), funcName) {
				newArms[i] = arm // the pattern variable shadows the function
				continue
			}
			newArmBody := r(arm.Body)
			var newGuard core.CoreExpr
			if arm.Guard != nil {
				newGuard = r(arm.Guard)
			}
			newArms[i] = core.MatchArm{
				Pattern: arm.Pattern,
				Guard:   newGuard,
				Body:    newArmBody,
			}
			if newArmBody != arm.Body || newGuard != arm.Guard {
				changed = true
			}
		}
		if !changed {
			return e
		}
		n := *e
		n.Scrutinee, n.Arms = newScrutinee, newArms
		return &n
	case *core.BinOp:
		newLeft := r(e.Left)
		newRight := r(e.Right)
		if newLeft == e.Left && newRight == e.Right {
			return e
		}
		n := *e
		n.Left, n.Right = newLeft, newRight
		return &n
	case *core.UnOp:
		newOperand := r(e.Operand)
		if newOperand == e.Operand {
			return e
		}
		n := *e
		n.Operand = newOperand
		return &n
	case *core.Intrinsic:
		newArgs := rSlice(e.Args)
		if sliceUnchanged(newArgs, e.Args) {
			return e
		}
		n := *e
		n.Args = newArgs
		return &n
	case *core.Record:
		newFields := make(map[string]core.CoreExpr, len(e.Fields))
		changed := false
		for k, v := range e.Fields {
			newV := r(v)
			newFields[k] = newV
			if newV != v {
				changed = true
			}
		}
		if !changed {
			return e
		}
		n := *e
		n.Fields = newFields
		return &n
	case *core.RecordAccess:
		newRecord := r(e.Record)
		if newRecord == e.Record {
			return e
		}
		n := *e
		n.Record = newRecord
		return &n
	case *core.RecordUpdate:
		newBase := r(e.Base)
		newUpdates := make(map[string]core.CoreExpr, len(e.Updates))
		changed := newBase != e.Base
		for k, v := range e.Updates {
			newV := r(v)
			newUpdates[k] = newV
			if newV != v {
				changed = true
			}
		}
		if !changed {
			return e
		}
		n := *e
		n.Base, n.Updates = newBase, newUpdates
		return &n
	case *core.List:
		newElems := rSlice(e.Elements)
		if sliceUnchanged(newElems, e.Elements) {
			return e
		}
		n := *e
		n.Elements = newElems
		return &n
	case *core.Tuple:
		newElems := rSlice(e.Elements)
		if sliceUnchanged(newElems, e.Elements) {
			return e
		}
		n := *e
		n.Elements = newElems
		return &n
	case *core.DictApp:
		newDict := r(e.Dict)
		newArgs := rSlice(e.Args)
		if newDict == e.Dict && sliceUnchanged(newArgs, e.Args) {
			return e
		}
		n := *e
		n.Dict, n.Args = newDict, newArgs
		return &n
	case *core.DictAbs:
		newBody := r(e.Body)
		if newBody == e.Body {
			return e
		}
		n := *e
		n.Body = newBody
		return &n
	case *core.Forall:
		newLo := r(e.Lo)
		newHi := r(e.Hi)
		// If the forall variable shadows funcName, don't replace in body
		if e.Var == funcName {
			if newLo == e.Lo && newHi == e.Hi {
				return e
			}
			n := *e
			n.Lo, n.Hi = newLo, newHi
			return &n
		}
		newBody := r(e.Body)
		if newLo == e.Lo && newHi == e.Hi && newBody == e.Body {
			return e
		}
		n := *e
		n.Lo, n.Hi, n.Body = newLo, newHi, newBody
		return &n
	case *core.DictRef:
		return e
	default:
		return e
	}
}

func sliceUnchanged(newSlice, oldSlice []core.CoreExpr) bool {
	if len(newSlice) != len(oldSlice) {
		return false
	}
	for i := range newSlice {
		if newSlice[i] != oldSlice[i] {
			return false
		}
	}
	return true
}

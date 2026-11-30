package pipeline

// Contract clauses are predicates (#2297): `run --verify-contracts` evaluates
// them, and the SMT verifier reads them as logic, so a clause must not
// perform an effect. Before this pass a clause was type-checked (#2248) but
// never effect-checked: the effect validator walks Core.Decls only, so a
// `pure func`'s `requires { noisy(x) > 0 }` could call an `! {IO}` helper and
// `check` passed it, while the precondition printed at run time.

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	ailerrors "github.com/sunholo-data/ailang/internal/errors"
	"github.com/sunholo-data/ailang/internal/types"
)

// CodeContractEffect (TC_CONTRACT_002): a requires/ensures clause requires an
// effect. Ghost effects (Debug) are erased first, as they are for a body.
const CodeContractEffect = "TC_CONTRACT_002"

// CheckContractEffects requires every contract clause of prog to be pure,
// with the effect checker's own collector, in function-name order so the
// first error reported is deterministic. Run it after the clauses have been
// type-checked (typeCheckContracts, or the REPL registry's equivalent): the
// collector reads the call rows that inference published for them. Both
// module pipelines call it, the CLI's and the REPL/WASM registry's (#2410).
func CheckContractEffects(surface *ast.File, prog *core.Program, tc *types.CoreTypeChecker) error {
	names := contractFuncNames(prog)
	if len(names) == 0 {
		return nil
	}
	declared, err := declaredFuncEffects(surface)
	if err != nil {
		return err
	}
	base := &effectCollector{typeInfo: tc.CoreTI, declared: declared,
		maskLookup: tc.ApplicationEffects, valueLookup: tc.EffectValueType,
		lambdaLookup: tc.DeclaredLambdaEffectRow, invariant: new(error)}
	funcParams := extractFuncParams(prog)
	for _, funcName := range names {
		// The clause sees the function's parameters (and `result`), which
		// shadow a module function of the same name.
		binders := append(append([]string{}, funcParams[funcName]...), "result")
		for _, contract := range prog.Meta[funcName].Contracts {
			if contract.Expr == nil {
				continue
			}
			rows, err := contractBinderRows(contract.Expr, binders, tc)
			if err != nil {
				return fmt.Errorf("%s clause of %s at %s: %w", contract.Kind, funcName, contract.Location, err)
			}
			collector := base.shadow(binders...)
			collector.binderRows = rows
			required := eraseGhostEffects(collector.collect(contract.Expr))
			if *collector.invariant != nil {
				return fmt.Errorf("%s clause of %s at %s: %w", contract.Kind, funcName, contract.Location, *collector.invariant)
			}
			if !types.SubsumeEffectRows(required, nil) {
				return contractEffectError(funcName, contract, required)
			}
		}
	}
	return nil
}

// contractFuncNames is the functions of prog with at least one contract
// clause, sorted.
func contractFuncNames(prog *core.Program) []string {
	if prog == nil || prog.Meta == nil {
		return nil
	}
	names := make([]string, 0, len(prog.Meta))
	for name, meta := range prog.Meta {
		if meta != nil && len(meta.Contracts) > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func contractEffectError(funcName string, c *core.Contract, required *types.Row) error {
	pos := c.Expr.Span()
	effects := types.FormatEffectRow(required)
	return ailerrors.WrapReport(&ailerrors.Report{
		Schema: "ailang.error/v1",
		Code:   CodeContractEffect,
		Phase:  "typecheck",
		Message: fmt.Sprintf("%s clause of %s at %s requires effects %s, but a contract is a predicate and must be pure (only the ghost effect Debug is allowed)",
			c.Kind, funcName, c.Location, effects),
		Span: &ast.Span{Start: pos, End: pos},
		Data: map[string]any{"function": funcName, "kind": c.Kind.String(), "effects": effects},
		Fix: &ailerrors.Fix{Suggestion: "call only pure functions in requires/ensures; " +
			"move an effectful check into the function body or an exported entry run with `ailang run --caps ...`"},
	})
}

// contractBinderRows is what the function's parameters (and `result`) own in
// expr, read from the types of their uses: the rows a lambda body's
// applications would record as owned, so a clause that calls an unannotated
// callback parameter is charged as the body is — the hand-off charges the
// caller — and not reported as an internal invariant. A row of an explicit
// `! {e}` parameter stays in the clause's requirement and is rejected: a
// pure body could not declare it either.
func contractBinderRows(expr core.CoreExpr, binders []string, tc *types.CoreTypeChecker) (*binderRows, error) {
	rows := &binderRows{owned: map[string]bool{}, implicit: map[string]bool{}}
	scope := make(map[string]bool, len(binders))
	for _, b := range binders {
		scope[b] = true
	}
	var firstErr error
	var walk func(e core.CoreExpr, scope map[string]bool)
	unbind := func(scope map[string]bool, names ...string) map[string]bool {
		inner := make(map[string]bool, len(scope))
		for k, v := range scope {
			inner[k] = v
		}
		for _, n := range names {
			delete(inner, n)
		}
		return inner
	}
	walk = func(e core.CoreExpr, scope map[string]bool) {
		if e == nil || firstErr != nil || len(scope) == 0 {
			return
		}
		switch x := e.(type) {
		case *core.Var:
			if !scope[x.Name] {
				return
			}
			t, ok := tc.CoreTI.Get(x.ID())
			if !ok {
				return
			}
			owned, implicit, err := tc.BinderRowOwnership(t)
			if err != nil {
				firstErr = err
				return
			}
			for k := range owned {
				rows.owned[k] = true
			}
			for k := range implicit {
				rows.implicit[k] = true
			}
		case *core.Lambda:
			walk(x.Body, unbind(scope, x.Params...))
		case *core.Let:
			walk(x.Value, scope)
			walk(x.Body, unbind(scope, x.Name))
		case *core.LetRec:
			inner := unbind(scope, recBindingNames(x.Bindings)...)
			for _, b := range x.Bindings {
				walk(b.Value, inner)
			}
			walk(x.Body, inner)
		case *core.App:
			walk(x.Func, scope)
			for _, a := range x.Args {
				walk(a, scope)
			}
		case *core.If:
			walk(x.Cond, scope)
			walk(x.Then, scope)
			walk(x.Else, scope)
		case *core.Match:
			walk(x.Scrutinee, scope)
			for _, arm := range x.Arms {
				inner := unbind(scope, patternBindingNames(arm.Pattern)...)
				walk(arm.Guard, inner)
				walk(arm.Body, inner)
			}
		case *core.Forall:
			walk(x.Lo, scope)
			walk(x.Hi, scope)
			walk(x.Body, unbind(scope, x.Var))
		default:
			for _, child := range lambdaWalkChildren(e) {
				walk(child, scope)
			}
		}
	}
	walk(expr, scope)
	return rows, firstErr
}

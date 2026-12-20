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

// CheckContractEffects requires every contract clause of prog to be pure:
// it is checked as the body of a `pure func` would be, with the effect
// checker's own collector, in function-name order so the first error
// reported is deterministic. Run it after the clauses have been type-checked
// with types.InferClause (typeCheckContracts, or the REPL registry's
// equivalent): the collector reads the call rows inference published for
// them, and InferClause makes the parameters the clause's own binders, so an
// unannotated callback parameter is charged to the caller at the hand-off
// (as in a body) while one with a written row, `! {IO}` or `! {e}`, is
// required by the clause and rejected — through any let, letrec, tuple,
// record or match too, since inference carries the row there (the two
// defaulting rules that dropped it: effect_row_declared_closure.go and
// resolveOwnedTypes). Both module pipelines call it, the CLI's and the
// REPL/WASM registry's (#2410).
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
		lambdaLookup: tc.DeclaredLambdaEffectRow, contractExtras: tc.ContractExtras, invariant: new(error)}
	funcParams := extractFuncParams(prog)
	for _, funcName := range names {
		// The clause sees the function's parameters (and `result`), which
		// shadow a module function of the same name.
		collector := base.shadow(append(append([]string{}, funcParams[funcName]...), "result")...)
		for _, contract := range prog.Meta[funcName].Contracts {
			if contract.Expr == nil {
				continue
			}
			required := eraseGhostEffects(collector.collect(contract.Expr))
			if *collector.invariant != nil {
				prefix := fmt.Sprintf("%s clause of %s at %s: ", contract.Kind, funcName, contract.Location)
				data := map[string]any{"function": funcName, "kind": contract.Kind.String(), "clause": contract.Location}
				if prefixed := prefixCallbackRowError(prefix, data, *collector.invariant); prefixed != nil {
					return prefixed
				}
				return fmt.Errorf("%s%w", prefix, *collector.invariant)
			}
			if !types.SubsumeEffectRows(required, nil) {
				shown := writtenRow(renameInternalTail(required, writtenRowVarsRead(surface, funcName, contract.Expr)))
				return contractEffectError(funcName, contract, shown, effectfulSite(collector, contract.Expr))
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

// scopedExpr is a sub-expression with the collector of its binders' scope.
type scopedExpr struct {
	c *effectCollector
	e core.CoreExpr
}

// effectfulSite is the innermost sub-expression of expr that still requires
// an effect — the call or hand-off to point at — found by descending into
// the first effectful child, in evaluation order, with each binder's scope.
func effectfulSite(c *effectCollector, expr core.CoreExpr) core.CoreExpr {
	site := expr
	for {
		next := -1
		children := effectSiteChildren(c, site)
		for i, ch := range children {
			if ch.e != nil && !types.SubsumeEffectRows(eraseGhostEffects(ch.c.collect(ch.e)), nil) {
				next = i
				break
			}
		}
		if next < 0 {
			return site
		}
		c, site = children[next].c, children[next].e
	}
}

func effectSiteChildren(c *effectCollector, site core.CoreExpr) []scopedExpr {
	var children []scopedExpr
	switch e := site.(type) {
	case *core.Lambda:
		children = []scopedExpr{{c.shadow(e.Params...), e.Body}}
	case *core.Let:
		children = []scopedExpr{{c, e.Value}, {c.shadow(e.Name), e.Body}}
	case *core.LetRec:
		inner := c.shadow(recBindingNames(e.Bindings)...)
		for _, b := range e.Bindings {
			children = append(children, scopedExpr{inner, b.Value})
		}
		children = append(children, scopedExpr{inner, e.Body})
	case *core.App:
		children = append(children, scopedExpr{c, e.Func})
		for _, a := range e.Args {
			children = append(children, scopedExpr{c, a})
		}
	case *core.If:
		children = []scopedExpr{{c, e.Cond}, {c, e.Then}, {c, e.Else}}
	case *core.Match:
		children = []scopedExpr{{c, e.Scrutinee}}
		for _, arm := range e.Arms {
			bound := patternBindingNames(arm.Pattern)
			inner := c.shadow(bound...)
			children = append(children, scopedExpr{inner, arm.Guard}, scopedExpr{inner, arm.Body})
		}
	case *core.Forall:
		children = []scopedExpr{{c, e.Lo}, {c, e.Hi}, {c.shadow(e.Var), e.Body}}
	default:
		for _, ch := range lambdaWalkChildren(site) {
			children = append(children, scopedExpr{c, ch})
		}
	}
	return children
}

func contractEffectError(funcName string, c *core.Contract, required *types.Row, site core.CoreExpr) error {
	pos := site.Span()
	if app, ok := site.(*core.App); ok && app.Func != nil && app.Func.Span().Line > 0 {
		pos = app.Func.Span() // the callee's name, not the call's parenthesis
	}
	effects := types.FormatEffectRow(required)
	return ailerrors.WrapReport(&ailerrors.Report{
		Schema: "ailang.error/v1",
		Code:   CodeContractEffect,
		Phase:  "typecheck",
		Message: fmt.Sprintf("%s clause of %s requires effects %s at %s, but a contract is a predicate and must be pure (only the ghost effect Debug is allowed)",
			c.Kind, funcName, effects, pos),
		Span: &ast.Span{Start: pos, End: pos},
		Data: map[string]any{"function": funcName, "kind": c.Kind.String(), "effects": effects, "clause": c.Location},
		Fix: &ailerrors.Fix{Suggestion: "call only pure functions in requires/ensures, and no callback whose type declares effects (`! {IO}`, `! {e}`); " +
			"move an effectful check into the function body or an exported entry run with `ailang run --caps ...`"},
	})
}

// writtenRow is required for the message: an inference-made tail (`ε_annot2`,
// `ρu2`: not an identifier a program can write) is dropped when the row also
// names effects, which are what the author can act on. A row whose only
// requirement is such a tail keeps it: something must be named.
func writtenRow(required *types.Row) *types.Row {
	if required == nil || required.Tail == nil || len(required.Labels) == 0 || writtenRowVar(required.Tail.Name) {
		return required
	}
	out := cloneEffectRow(required)
	out.Tail = nil
	return out
}

// writtenRowVar reports a row variable name a program can write: an ASCII
// lowercase identifier.
func writtenRowVar(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

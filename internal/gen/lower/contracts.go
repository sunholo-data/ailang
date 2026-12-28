package lower

import (
	"fmt"
	"slices"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
	"github.com/sunholo-data/ailang/internal/types"
)

// ForallBuiltin is the function a bounded forall becomes:
// (lo, hi, \i. body) -> bool. No program can write its name.
const ForallBuiltin = "$contract_forall"

// AddContracts makes the functions decls, lowered from prog, check their
// contracts when they run. Each clause becomes a function of its own, which
// AddContracts returns: it takes the parameters, and for ensures the result too.
// Only a run with --verify-contracts asks for them, so other code is unchanged.
// ContractClauses returns the same functions and leaves decls as they are.
func AddContracts(decls []stmt.FuncDecl, prog *core.Program, cti types.CoreTypeInfo) []stmt.FuncDecl {
	if prog == nil {
		return nil
	}
	values := map[string]core.CoreExpr{}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case *core.Let:
			values[d.Name] = d.Value
		case *core.LetRec:
			for _, b := range d.Bindings {
				values[b.Name] = b.Value
			}
		}
	}
	var checks []stmt.FuncDecl
	for i := range decls {
		fd := &decls[i]
		meta := prog.Meta[fd.Name]
		if meta == nil || len(meta.Contracts) == 0 || fd.LowerError != "" {
			continue // a function that stays on the evaluator is checked there
		}
		added, err := contractChecks(fd, values[fd.Name], meta.Contracts, cti)
		if err != nil {
			*fd = makeStub(fd.Name, values[fd.Name], err.Error())
			continue
		}
		checks = append(checks, added...)
	}
	return checks
}

// ContractClauses returns the functions that compute the contract clauses of decls,
// for a caller that calls them itself (`ailang test`). ClauseName names them.
func ContractClauses(decls []stmt.FuncDecl, prog *core.Program, cti types.CoreTypeInfo) []stmt.FuncDecl {
	return AddContracts(slices.Clone(decls), prog, cti)
}

// ClauseName is the name of the function for a clause of the function owner. The
// clauses of a contract are numbered together, in source order.
func ClauseName(owner string, kind core.ContractKind, n int) string {
	return fmt.Sprintf("%s$%s%d", owner, kind, n)
}

func contractChecks(fd *stmt.FuncDecl, value core.CoreExpr, contracts []*core.Contract, cti types.CoreTypeInfo) (checks []stmt.FuncDecl, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("lower panic: contract of %s: %v", fd.Name, r)
		}
	}()
	if da, ok := value.(*core.DictAbs); ok {
		value = da.Body
	}
	lam, ok := value.(*core.Lambda)
	if !ok {
		return nil, fmt.Errorf("%s has a contract but is not a function", fd.Name)
	}
	owner := fd.Name
	if base, ok := types.NumVariantBase(owner); ok {
		owner = base // as runtime.attachContracts
	}
	mode := stmt.FrameMode{}
	if fd.FrameMode != nil {
		mode = *fd.FrameMode
	}
	add := func(kind core.ContractKind, c *core.Contract) stmt.ContractClause {
		check := contractCheck(lam, c.Expr, kind == core.EnsuresKind, cti)
		check.Name = ClauseName(fd.Name, kind, len(checks))
		check.File, check.Line = fd.File, fd.Line
		checks = append(checks, check)
		return stmt.ContractClause{Check: check.Name, Function: owner, Message: c.Message, Location: c.Location}
	}
	for _, c := range contracts {
		if c.Kind == core.RequiresKind || c.Kind == core.InvariantKind {
			mode.Requires = append(mode.Requires, add(core.RequiresKind, c))
		}
		if c.Kind == core.EnsuresKind || c.Kind == core.InvariantKind {
			mode.Ensures = append(mode.Ensures, add(core.EnsuresKind, c))
		}
	}
	fd.FrameMode = &mode
	return checks, nil
}

// contractCheck is the function that computes predicate for a call of lam.
func contractCheck(lam *core.Lambda, predicate core.CoreExpr, ensures bool, cti types.CoreTypeInfo) stmt.FuncDecl {
	fn := &core.Lambda{CoreNode: lam.CoreNode, Params: slices.Clone(lam.Params), Body: predicate}
	if ensures {
		for i, p := range fn.Params {
			if p == "result" { // the result hides it
				fn.Params[i] = "result$parameter"
			}
		}
		fn.Params = append(fn.Params, "result")
	}
	fn = core.UniqueLocals(fn).(*core.Lambda)
	params := lowerParams(fn, cti) // by position, so from lam's type
	if ensures {
		params[len(params)-1].Type = resolveReturnType(lam, cti)
	}
	body, ret := FlattenBlock(fn.Body, cti)
	return stmt.FuncDecl{Params: params, ReturnType: ProjectType(types.TBool), Body: body, Return: ret}
}

// lowerForall is only reached in a contract: TC_FORALL_001 refuses it elsewhere.
func lowerForall(e *core.Forall, cti types.CoreTypeInfo) stmt.Expr {
	body, ret := FlattenBlock(e.Body, cti)
	return stmt.BuiltinCall{Name: ForallBuiltin, Args: []stmt.Expr{
		lowerExpr(e.Lo, cti),
		lowerExpr(e.Hi, cti),
		stmt.Lambda{Params: []stmt.Param{{Name: e.Var, Type: ProjectType(types.TInt)}}, Body: body, Return: ret},
	}}
}

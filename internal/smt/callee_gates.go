package smt

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// calleeGateRejections runs the gates on the callees a contracted function's
// body and contracts reach, before any of them is encoded. Each refuses a call
// the encoder would get wrong, as a skip instead of a wrong verdict or a Z3
// error:
//
//   - unannotated parameters (S5): a callee parameter without a type has no sort
//     and would reach Z3 as an unknown constant;
//   - callee sorts (M-SMT-CALLEE-SORT-GATE): an unencodable signature type (a
//     type variable, function type or bytes) would leak an undeclared
//     sort into the script. Contract predicates are gated too: their callees are
//     resolved as define-funs (resolveCalleesFromRoots).
//
// Cross-module function identity is handled by module-qualified function
// symbols ($f_<module>.<name>, M-VERIFY-SYMBOL-IDENTITY Stage 2), so shared
// function names across modules are no longer refused here.
func calleeGateRejections(
	funcName, owner string,
	body core.CoreExpr,
	contracts []*core.Contract,
	prog *core.Program,
	imported map[string]*core.Program,
	calleeASTFuncs map[string]*ast.FuncDecl,
	declarable map[string]int,
) []SMTRejectionReason {
	var out []SMTRejectionReason
	if callee, param := firstUnannotatedCalleeParamInModule(funcName, owner, body, contracts, prog, imported, calleeASTFuncs); callee != "" {
		out = append(out, SMTRejectionReason{
			Code:    RejectUnencodable,
			Message: fmt.Sprintf("Function %q calls %q, whose parameter %q has no type annotation and so no SMT sort", funcName, callee, param),
			Hint:    fmt.Sprintf("Annotate the parameter in %q, e.g. `%s: int`.", callee, param),
		})
	}
	if callee, badType := firstUnencodableCalleeInFuncInModule(funcName, owner, body, contracts, prog, imported, calleeASTFuncs, declarable); callee != "" {
		out = append(out, SMTRejectionReason{
			Code:    RejectUnencodable,
			Message: fmt.Sprintf("Function %q calls %q whose signature uses an unencodable type %q", funcName, callee, badType),
			Hint:    "Cross-function verification cannot encode type variables, function types or bytes in a callee signature (Option/Result, other ADTs at a concrete type, and tuples are fine). Give the callee a concrete signature, or inline its logic into the caller.",
		})
	}
	return out
}

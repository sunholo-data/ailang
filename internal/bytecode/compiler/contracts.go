package compiler

import (
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// addContracts puts the contract clauses of the declarations on their
// prototypes, once all of them have an index.
func addContracts(img *bytecode.BytecodeImage, prog *stmt.Program, funcIdx map[string]int) {
	for i := range prog.FuncDecls {
		fd := &prog.FuncDecls[i]
		if fd.FrameMode == nil {
			continue
		}
		clauses := func(cs []stmt.ContractClause) (out []bytecode.ContractClause) {
			for _, c := range cs {
				out = append(out, bytecode.ContractClause{
					Proto:    funcIdx[canonicalFuncName(fd.Module, c.Check)],
					Function: c.Function, Message: c.Message, Location: c.Location,
				})
			}
			return out
		}
		mode := img.Prototypes[funcIdx[canonicalFuncName(fd.Module, fd.Name)]].Frame
		mode.Requires, mode.Ensures = clauses(fd.FrameMode.Requires), clauses(fd.FrameMode.Ensures)
	}
}

// referClauses makes the clauses of p part of what its code refers to.
func referClauses(p *bytecode.FuncPrototype, edges map[int]bool) {
	if p.Frame == nil {
		return
	}
	for _, cs := range [][]bytecode.ContractClause{p.Frame.Requires, p.Frame.Ensures} {
		for _, c := range cs {
			edges[c.Proto] = true
		}
	}
}

// markUncheckable leaves a function to the evaluator, which checks its contract
// itself, if one of the clauses did not compile. It looks at the prototypes from
// the index from on.
func markUncheckable(img *bytecode.BytecodeImage, from int) {
	for _, p := range img.Prototypes[from:] {
		if p.Frame == nil {
			continue
		}
		edges := map[int]bool{}
		referClauses(p, edges)
		for _, i := range sortedKeys(edges) {
			if c := img.Prototypes[i]; c.EvalOnly && c.EvalReason != NotCompiled {
				clearCode(p)
				markEvalOnly(p, "contract: "+c.EvalReason)
				break
			}
		}
	}
}

package testing

import (
	"github.com/sunholo-data/ailang/internal/core"
)

// EnsuresParam pairs a function parameter name with its generated Core value
// for one iteration of an ensures property test.
type EnsuresParam struct {
	Name  string
	Value core.CoreExpr
}

// BuildEnsuresPropertyHarnessFromCore creates a Core expression that computes an
// ensures clause for one set of inputs, on the evaluator (the VM has a function for
// the clause, vm_program.go):
//
//	LetRec(f, λ...,
//	  Let("p1", val_1,
//	    ...
//	      Let("result", App(f, [p1, p2, ...]),
//	        <predicate>    -- may reference "result", "p1", "p2", ...
//	      )))
//
// predicateCore comes from Core.Meta[f].Contracts[i].Expr, which has been through
// OpLowering, so its operators are typed dictionary calls.
func BuildEnsuresPropertyHarnessFromCore(binding core.RecBinding, params []EnsuresParam, predicateCore core.CoreExpr) core.CoreExpr {

	funcVar := &core.Var{
		CoreNode: core.CoreNode{
			NodeID: nextNodeID(),
		},
		Name: binding.Name,
	}

	// Reference each bound parameter by name in the function call.
	callArgs := make([]core.CoreExpr, len(params))
	for i, p := range params {
		callArgs[i] = &core.Var{
			CoreNode: core.CoreNode{
				NodeID: nextNodeID(),
			},
			Name: p.Name,
		}
	}

	functionCall := &core.App{
		CoreNode: core.CoreNode{
			NodeID: nextNodeID(),
		},
		Func: funcVar,
		Args: callArgs,
	}

	// Innermost: Let("result", App(f, [p1, ...]), <predicate>).
	body := core.CoreExpr(&core.Let{
		CoreNode: core.CoreNode{
			NodeID: nextNodeID(),
		},
		Name:  "result",
		Value: functionCall,
		Body:  predicateCore,
	})

	// Wrap each parameter binding from innermost outward, so generated literals
	// are bound under their AILANG-source names and visible to the predicate.
	for i := len(params) - 1; i >= 0; i-- {
		body = &core.Let{
			CoreNode: core.CoreNode{
				NodeID: nextNodeID(),
			},
			Name:  params[i].Name,
			Value: params[i].Value,
			Body:  body,
		}
	}

	return &core.LetRec{
		CoreNode: core.CoreNode{
			NodeID: nextNodeID(),
		},
		Bindings: []core.RecBinding{binding},
		Body:     body,
	}
}

// BuildRequiresPropertyHarnessFromCore creates a synthetic Core expression for
// evaluating a single requires-clause predicate with generated parameter values.
//
// `requires` runs *before* the function call, so unlike ensures we:
//   - do not bind `result` (it doesn't exist yet),
//   - do not call the function at all (the predicate is over the inputs).
//
// Builds:
//
//	Let("p1", val_1,
//	  Let("p2", val_2,
//	    ...
//	    <predicate-as-already-lowered-Core>    -- references "p1", "p2", ...
//	    ))
//
// The predicate must already be through OpLowering (typically pulled from
// `Core.Meta[funcName].Contracts[i].Expr` where Kind == RequiresKind), so any
// arithmetic in the predicate already resolves to dictionary calls.
//
// Output evaluates to a BoolValue: true = requires holds for these inputs,
// false = requires violated (so the test should be discarded — calling the
// function with these inputs is "out of contract", not a function bug).
//
// M-DX26 Phase 5.2.
func BuildRequiresPropertyHarnessFromCore(params []EnsuresParam, predicateCore core.CoreExpr) core.CoreExpr {
	body := predicateCore
	for i := len(params) - 1; i >= 0; i-- {
		body = &core.Let{
			CoreNode: core.CoreNode{
				NodeID: nextNodeID(),
			},
			Name:  params[i].Name,
			Value: params[i].Value,
			Body:  body,
		}
	}
	return body
}

// Global node ID counter for test harness (simple approach for now).
var nodeIDCounter uint64 = 100000 // Start high to avoid conflicts

func nextNodeID() uint64 {
	nodeIDCounter++
	return nodeIDCounter
}

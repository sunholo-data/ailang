package testing

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/eval"
)

// WitnessReplayer runs a function on concrete inputs and checks its lowered
// requires/ensures at runtime — the ground truth `ailang verify` consults to
// decide an inconclusive bounded model (M-VERIFY-SOUNDNESS-COVERAGE M6). It
// reuses the property-test harness, so the contracts are evaluated exactly as
// `ailang test`'s generated ensures properties evaluate them.
type WitnessReplayer struct {
	exec    *Executor
	file    *ast.File
	timeout time.Duration
	loading sync.Mutex // a replay that did not finish in time still runs
}

// ReplayArg is one input: the parameter name and its value as a literal.
type ReplayArg struct {
	Name    string
	Literal ast.Expr
}

// NewWitnessReplayer prepares replay for the module at modulePath (its parsed
// surface file). Each replay is bounded by timeout; a replay that does not
// finish in time decides nothing.
func NewWitnessReplayer(modulePath string, file *ast.File, timeout time.Duration) *WitnessReplayer {
	exec := NewExecutor(modulePath)
	exec.SetSourceFile(file)
	return &WitnessReplayer{exec: exec, file: file, timeout: timeout}
}

// Replay reports violated=true only when every requires clause holds on args
// and some ensures clause is false at runtime. detail says which clause failed,
// or why the replay could not decide (requires not met, a runtime error, an
// unconvertible value, a timeout) — all of which leave the verdict unchanged.
func (w *WitnessReplayer) Replay(funcName string, args []ReplayArg) (violated bool, detail string) {
	violated, _, detail = w.ReplayStatus(funcName, args)
	return violated, detail
}

// ReplayStatus runs funcName on args and distinguishes a confirmed contract
// violation (violated=true) from a confirmed runtime pass where every requires
// held and every ensures returned true (held=true). Unconvertible inputs,
// unsatisfied requires, runtime errors, and timeouts return both false.
func (w *WitnessReplayer) ReplayStatus(funcName string, args []ReplayArg) (violated, held bool, detail string) {
	ctx := context.Background()
	var cancel context.CancelFunc = func() {}
	if w.timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, w.timeout)
	}
	defer cancel()
	return w.replay(ctx, funcName, args)
}

func (w *WitnessReplayer) replay(ctx context.Context, funcName string, args []ReplayArg) (violated, held bool, detail string) {
	w.loading.Lock()
	contract, err := w.exec.contractOfCtx(ctx, funcName)
	w.loading.Unlock()
	if err != nil {
		if isContextErr(err) {
			return false, false, fmt.Sprintf("did not finish within %s", w.timeout)
		}
		return false, false, fmt.Sprintf("could not load %s: %v", funcName, err)
	}
	if contract.requires+contract.ensures == 0 {
		return false, false, "no contracts found at runtime"
	}
	values := make([]eval.Value, len(args))
	shown := make([]string, len(args))
	for i, a := range args {
		if values[i], err = w.exec.literalValue(a.Literal); err != nil {
			return false, false, fmt.Sprintf("input %s: %v", a.Name, err)
		}
		shown[i] = fmt.Sprintf("%s = %s", a.Name, PrintAILANGSource(a.Literal)) // () for unit, not <nil>
	}
	input := strings.Join(shown, ", ")

	holds, err := contract.requiresHoldCtx(ctx, values)
	if err != nil {
		if isContextErr(err) {
			return false, false, fmt.Sprintf("did not finish within %s", w.timeout)
		}
		return false, false, fmt.Sprintf("requires could not be evaluated on %s: %v", input, err)
	}
	if !holds {
		return false, false, fmt.Sprintf("the solver's input %s does not satisfy requires at runtime", input)
	}
	for i := range contract.ensures {
		v, err := contract.clauseCtx(ctx, core.EnsuresKind, i, values)
		if err != nil {
			if isContextErr(err) {
				return false, false, fmt.Sprintf("did not finish within %s", w.timeout)
			}
			// A runtime error is not a postcondition failure in the verifier's
			// partial-correctness model; it decides nothing here.
			return false, false, fmt.Sprintf("running %s on %s raised: %v", funcName, input, err)
		}
		b, ok := v.(*eval.BoolValue)
		if !ok {
			return false, false, fmt.Sprintf("ensures returned %T", v)
		}
		if !b.Value {
			return true, false, fmt.Sprintf("ensures clause %d is false for %s", i+1, input)
		}
	}
	return false, true, fmt.Sprintf("contracts hold at runtime for %s", input)
}

// literalValue is the value of an input that the verifier found: a literal, a
// constructor without fields, or a list, a tuple or a record of them.
func (e *Executor) literalValue(expr ast.Expr) (eval.Value, error) {
	all := func(exprs []ast.Expr) ([]eval.Value, error) {
		out := make([]eval.Value, len(exprs))
		for i, x := range exprs {
			var err error
			if out[i], err = e.literalValue(x); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	switch x := expr.(type) {
	case *ast.List:
		vs, err := all(x.Elements)
		return &eval.ListValue{Elements: vs}, err
	case *ast.Tuple:
		vs, err := all(x.Elements)
		return &eval.TupleValue{Elements: vs}, err
	case *ast.Record:
		fields := make(map[string]eval.Value, len(x.Fields))
		for _, f := range x.Fields {
			v, err := e.literalValue(f.Value)
			if err != nil {
				return nil, err
			}
			fields[f.Name] = v
		}
		return &eval.RecordValue{Fields: fields}, nil
	case *ast.Identifier:
		env := eval.NewEnvironment()
		e.bindConstructors(env)
		if v, ok := env.Get(x.Name); ok {
			if ctor, ok := v.(*eval.TaggedValue); ok {
				return ctor, nil
			}
		}
		return nil, fmt.Errorf("%s is not a constructor without fields in this module", x.Name)
	case *ast.Literal:
		c, err := astExprToCore(x)
		if err != nil {
			return nil, err
		}
		return eval.NewCoreEvaluator().Eval(c)
	}
	return nil, fmt.Errorf("%T is not a literal", expr)
}

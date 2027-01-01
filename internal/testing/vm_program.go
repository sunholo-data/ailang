package testing

// Tests on the bytecode VM, the engine of `ailang run` (M-VM-SINGLE-ENGINE
// Phase 4). Everything a test runs is a function of a module: a body, a row and
// a property are generated ones (named_batch.go), and a contract clause is
// compiled as one. The module is compiled and loaded as `ailang run` does it, so
// a test finds what a run would find, and its top-level values are computed once.
//
// The VM runs all of a test or none of it. Only a function that the compiler
// leaves to the evaluator sends a test there, which is decided before it runs
// and is reported. An error while it runs is the result of the test.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	"github.com/sunholo-data/ailang/internal/runtime"
	"github.com/sunholo-data/ailang/internal/vm"
)

// EngineStats counts the tests and properties by the engine that ran them. It is
// not part of the report, which does not depend on the engine.
type EngineStats struct {
	OnVM           int
	OnEvaluator    int    // the compiler left something they need to the evaluator
	StrictFailures int    // the same, under --strict-bytecode
	FirstReason    string // why the first of them could not run on the VM
}

// Merge adds other's counts into s.
func (s *EngineStats) Merge(other EngineStats) {
	s.OnVM += other.OnVM
	s.OnEvaluator += other.OnEvaluator
	s.StrictFailures += other.StrictFailures
	if s.FirstReason == "" {
		s.FirstReason = other.FirstReason
	}
}

// Summary is the one-line engine report for stderr.
func (s EngineStats) Summary() string {
	msg := fmt.Sprintf("bytecode: %d ran on the VM, %d on the evaluator", s.OnVM, s.OnEvaluator)
	if s.StrictFailures > 0 {
		msg += fmt.Sprintf(", %d failed under --strict-bytecode", s.StrictFailures)
	}
	if s.FirstReason != "" {
		msg += " (first reason: " + firstLine(s.FirstReason) + ")"
	}
	return msg
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// notOnVM is why the VM cannot run something. It says nothing about the test.
type notOnVM struct{ err error }

func (e *notOnVM) Error() string { return e.err.Error() }
func (e *notOnVM) Unwrap() error { return e.err }

// choose prepares a test on the VM, unless the run asked for the evaluator, and
// reports whether the evaluator must run it instead. An error is the test's own.
func (e *Executor) choose(onVM func() error) (onEvaluator bool, err error) {
	if e.evaluator {
		return true, nil
	}
	err = onVM()
	var not *notOnVM
	if !errors.As(err, &not) {
		e.engine.OnVM++
		return false, err
	}
	if e.engine.FirstReason == "" {
		e.engine.FirstReason = err.Error()
	}
	if e.strictBytecode {
		e.engine.StrictFailures++
		return false, fmt.Errorf("--strict-bytecode: %w", err)
	}
	e.engine.OnEvaluator++
	return true, nil
}

// vmProgram is a compiled test file, loaded on the VM.
type vmProgram struct {
	*runtime.Program
	root     string // the module under test
	maxDepth int
}

// loadVMProgram loads the functions of the root module of res that are named in
// functions, which may be contract clauses. The error is a notOnVM, or an error of
// a top-level value.
func loadVMProgram(res pipeline.Result, maxDepth int, functions []string) (*vmProgram, error) {
	return loadVMProgramCtx(res, nil, maxDepth, functions)
}

func loadVMProgramCtx(res pipeline.Result, ctx context.Context, maxDepth int, functions []string) (p *vmProgram, err error) {
	defer func() {
		if r := recover(); r != nil {
			p, err = nil, &notOnVM{fmt.Errorf("compile panic: %v", r)}
		}
	}()
	root := runner.EntryModuleID(res)
	if root == "" {
		return nil, &notOnVM{errors.New("the program is not a module")}
	}
	rt := runtime.NewModuleRuntime(".")
	for path, m := range res.Modules {
		rt.PreloadModule(path, m)
	}
	rt.SetMaxRecursionDepth(maxDepth)
	effCtx := effects.NewEffContext(nil)
	effCtx.GoCtx = ctx
	rt.SetEffContext(effCtx)
	code, err := rt.CompileWithClauses(root, res.Modules, functions...)
	if err != nil {
		return nil, &notOnVM{fmt.Errorf("bytecode compile: %w", err)}
	}
	p = &vmProgram{root: root, maxDepth: maxDepth}
	if err := code.Image.Validate(); err != nil {
		return nil, &notOnVM{fmt.Errorf("bytecode validate: %w", err)}
	}
	if left := code.EvalOnly(); len(left) > 0 {
		return nil, &notOnVM{runner.StrictEvalOnlyError("the top-level values", left)}
	}
	if p.Program, err = rt.LoadProgram(code, nil); errors.Is(err, runtime.ErrNotCompiled) {
		return nil, &notOnVM{err}
	} else if err != nil {
		// A top-level value of an import failed. The evaluator loads the modules one
		// by one, so its error does not have the path of imports to that module.
		msg := err.Error()
		for strings.HasPrefix(msg, "failed to load dependency ") {
			_, msg, _ = strings.Cut(msg, ": ")
		}
		return nil, errors.New(msg)
	}
	return p, nil
}

// function returns a function of the module under test. A notOnVM says which
// functions it needs from the evaluator.
func (p *vmProgram) function(name string) (*bytecode.FuncPrototype, error) {
	proto := p.Export(name)
	if proto == nil {
		return nil, &notOnVM{fmt.Errorf("function %s is not in the bytecode image", name)}
	}
	return proto, p.runs(proto)
}

func (p *vmProgram) runs(proto *bytecode.FuncPrototype) error {
	if left := p.Image.EvalOnlyReachable([]int{p.Image.ProtoIndex(proto)}); len(left) > 0 {
		return &notOnVM{runner.StrictEvalOnlyError("the test", left)}
	}
	return nil
}

// vmCalls makes calls into a program, one after the other.
type vmCalls struct {
	program *vmProgram
	machine *vm.VM
}

func (p *vmProgram) calls() *vmCalls {
	return &vmCalls{p, p.NewVM(effects.NewEffContext(nil), p.maxDepth)}
}

func (c *vmCalls) run(proto *bytecode.FuncPrototype, args []bytecode.Value) (bytecode.Value, error) {
	if proto.Arity() == 1 && len(args) == 0 { // a function without parameters takes ()
		args = []bytecode.Value{bytecode.Unit()}
	}
	v, err := c.machine.Run(proto, args)
	if err != nil {
		// The report is the same on both engines, so without the function that failed.
		return v, &mappedError{msg: eval.ErrorText(err), err: err}
	}
	return v, nil
}

// values converts generated values to those of the VM. An ADT value of the
// module under test may name its module as the source does, and not by its identity.
func (c *vmCalls) values(vs []eval.Value) ([]bytecode.Value, error) {
	out := make([]bytecode.Value, len(vs))
	for i, v := range vs {
		var err error
		if out[i], err = c.machine.FromEval(c.qualified(v)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *vmCalls) qualified(v eval.Value) eval.Value {
	all := func(vs []eval.Value) []eval.Value {
		out := make([]eval.Value, len(vs))
		for i, v := range vs {
			out[i] = c.qualified(v)
		}
		return out
	}
	switch v := v.(type) {
	case *eval.TaggedValue:
		q := &eval.TaggedValue{ModulePath: v.ModulePath, TypeName: v.TypeName, CtorName: v.CtorName, Fields: all(v.Fields)}
		if c.program.Image.LookupADTType(q.ModulePath, q.TypeName) == nil {
			q.ModulePath = c.program.root
		}
		return q
	case *eval.ListValue:
		return &eval.ListValue{Elements: all(v.Elements)}
	case *eval.TupleValue:
		return &eval.TupleValue{Elements: all(v.Elements)}
	case *eval.RecordValue:
		fields := make(map[string]eval.Value, len(v.Fields))
		for name, f := range v.Fields {
			fields[name] = c.qualified(f)
		}
		return &eval.RecordValue{Fields: fields}
	}
	return v
}

// vmCall returns the function name as the predicate of a property is called.
func (p *vmProgram) vmCall(name string) (propertyCall, error) {
	proto, err := p.function(name)
	if err != nil {
		return nil, err
	}
	c := p.calls()
	return func(args []eval.Value) (eval.Value, error) {
		in, err := c.values(args)
		if err != nil {
			return nil, err
		}
		out, err := c.run(proto, in)
		if err != nil {
			return nil, err
		}
		return c.machine.ToEval(out)
	}, nil
}

// contractCall computes the clause with the given index among those of its kind.
// For ensures it calls the function first. A non-nil ctx bounds evaluation.
type contractCall func(ctx context.Context, kind core.ContractKind, index int, args []eval.Value) (eval.Value, error)

// vmContractCall returns the clauses of the function name, which are the functions
// named in clauses.
func (p *vmProgram) vmContractCall(name string, clauses map[core.ContractKind][]string) (contractCall, error) {
	proto, err := p.function(name)
	if err != nil {
		return nil, err
	}
	protos := map[core.ContractKind][]*bytecode.FuncPrototype{}
	for kind, names := range clauses {
		for _, clause := range names {
			c, err := p.function(clause)
			if err != nil {
				return nil, err
			}
			protos[kind] = append(protos[kind], c)
		}
	}
	c := p.calls()
	return func(ctx context.Context, kind core.ContractKind, index int, args []eval.Value) (eval.Value, error) {
		c.machine.SetContext(ctx)
		defer c.machine.SetContext(nil)
		in, err := c.values(args)
		if err != nil {
			return nil, err
		}
		if kind == core.EnsuresKind {
			result, err := c.run(proto, in)
			if err != nil {
				return nil, err
			}
			in = append(in, result)
		}
		out, err := c.run(protos[kind][index], in)
		if err != nil {
			return nil, err
		}
		return c.machine.ToEval(out)
	}, nil
}

package testing

// Rows of `tests [...]`. A row is a call of its function and an expected value:
// two generated functions of the module under test (named_batch.go). So a row has
// the names, the types and the numeric variant (inc$numF, #2392) that the same
// code has anywhere else in the module.

import (
	"errors"
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/eval"
)

// PurityError refuses the rows of a function that has effects: they run without
// capabilities.
type PurityError struct {
	FuncUnderTest string
	Effects       []string // sorted
}

func (e *PurityError) Error() string {
	return fmt.Sprintf(
		"cannot test '%s': it has effects %v. Inline tests check declared effects before running any case. Move the logic into a pure helper and test it there.",
		e.FuncUnderTest, e.Effects,
	)
}

// rowProblem returns why a row cannot run, or nil.
func (e *Executor) rowProblem(tc TestCase) error {
	for _, expr := range tc.Body {
		if problem := ast.RowExprSupported(expr); problem != nil {
			return fmt.Errorf("%s at %s: %s", tc.Name, problem.Pos, problem)
		}
	}
	if e.sourceFile == nil {
		return errors.New("source file not set on executor (call SetSourceFile first)")
	}
	if row, ok := tc.Body[0].(*ast.Tuple); !ok || len(row.Elements) != 2 {
		return fmt.Errorf("inline test: expected (input, expected) tuple, got %T", tc.Body[0])
	}
	for _, f := range e.sourceFile.Funcs {
		if f.Name != tc.FunctionCtx {
			continue
		}
		// A row variable stands for the effects of a callback, not for a demand.
		var labels []string
		for _, eff := range f.Effects {
			if !eff.IsRowVar {
				labels = append(labels, eff.Name)
			}
		}
		if len(labels) > 0 {
			sort.Strings(labels)
			return &PurityError{FuncUnderTest: f.Name, Effects: labels}
		}
		return nil
	}
	return fmt.Errorf("function '%s' not found in source file", tc.FunctionCtx)
}

func (es *entrySource) addRow(key string, tc TestCase) rowEntries {
	row := tc.Body[0].(*ast.Tuple)
	call := &ast.FuncCall{Func: &ast.Identifier{Name: tc.FunctionCtx}, Args: ast.RowCallArgs(row.Elements[0], tc.ParamCount)}
	ent := namedEntry{title: tc.Name, testLine: tc.Location.Line, label: "inline test"}
	return rowEntries{
		got:  es.add("got_"+key, "", PrintAILANGSource(call), ent),
		want: es.add("want_"+key, "", PrintAILANGSource(row.Elements[1]), ent),
	}
}

// evaluateRow returns the actual and the expected value of a row.
func (e *Executor) evaluateRow(tc TestCase) (got, want eval.Value, err error) {
	var c *testCompile
	var row rowEntries
	if e.batch != nil {
		c = e.batch.testCompile
		row = e.batch.rows[tc.Body[0]]
	}
	if row.got.name == "" {
		c, err = e.compileAlone(func(es *entrySource) namedEntry {
			row = es.addRow("alone", tc)
			return row.got
		})
		if err != nil {
			return nil, nil, err
		}
	}
	calls, err := e.callers(c, row.got, row.want)
	if err != nil {
		return nil, nil, fmt.Errorf("evaluation error: %w", err)
	}
	if got, err = calls[0](nil); err != nil {
		return nil, nil, fmt.Errorf("evaluation error: %w", err)
	}
	if want, err = calls[1](nil); err != nil {
		return nil, nil, fmt.Errorf("test 0: failed to evaluate expected: %w", err)
	}
	return got, want, nil
}

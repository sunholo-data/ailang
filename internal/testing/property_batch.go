package testing

// forall properties run as compiled functions (#624; M-TEST-RUNNER-COMPILE-ONCE
// Phase 2, design_docs/implemented/v0_52_2/m-test-runner-compile-once.md).
//
// A forall property used to be evaluated by splicing each generated value
// into the predicate as a literal and compiling the result as a module-less
// program: one compile per generated case (100 per property, plus shrinking).
// That program had no imports and no module scope, so every forall property
// failed on its first case ("empty program", or a parse error once the body
// called a module function: #624). The property is now one entry of the
// file's batch,
//
//	pure func __namedtest_prop_<k>(<binder>: <type>, ...) { <predicate> }
//
// and each generated case is a call with the generated values as arguments:
// no splice, no per-case compile. Binder types are annotated because the
// generated value's type must drive operator resolution (`x + 1.0` on a float
// binder must not default to int).

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/eval"
)

// propertyCall evaluates a forall predicate on one generated case.
type propertyCall func(args []eval.Value) (eval.Value, error)

// isForall reports whether a property runs on the forall path (runProperty
// routes ensures and requires to their own harnesses).
func isForall(p *ast.Property) bool {
	return p.Kind != ast.EnsuresKind && p.Kind != ast.RequiresKind
}

// binderParams renders the binders as a parameter list, `n: int, xs: [int]`.
func binderParams(p *ast.Property) string {
	params := make([]string, len(p.Binders))
	for i, b := range p.Binders {
		params[i] = b.Name + ": " + b.Type.String()
	}
	return strings.Join(params, ", ")
}

// forallCaller returns the call for a forall property: its function in the file's
// batch, or, when the batch is unavailable (D1), in a compile of this property
// alone. One VM or evaluator serves every case of the property: entries are pure.
func (e *Executor) forallCaller(p *ast.Property) (propertyCall, error) {
	if b := e.batch; b != nil {
		if ent, ok := b.props[p]; ok {
			return e.lateCaller(b.testCompile, ent), nil
		}
	}
	if e.sourceFile == nil {
		return nil, fmt.Errorf("source file not set on executor")
	}
	var ent namedEntry
	c, err := e.compileAlone(func(es *entrySource) namedEntry {
		title := ""
		for _, d := range e.sourceFile.Decls {
			if pd, ok := d.(*ast.PropertyDecl); ok && pd.Property == p {
				title = pd.Name
				break
			}
		}
		ent = es.addProperty("alone", title, p)
		return ent
	})
	if err != nil {
		return nil, err
	}
	return e.lateCaller(c, ent), nil
}

// lateCaller is callers for one function, with an error of loading the program as the result of each
// call: the property did compile.
func (e *Executor) lateCaller(c *testCompile, ent namedEntry) propertyCall {
	calls, err := e.callers(c, ent)
	if err != nil {
		return func([]eval.Value) (eval.Value, error) { return nil, err }
	}
	return calls[0]
}

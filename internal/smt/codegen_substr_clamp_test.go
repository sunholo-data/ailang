package smt

import (
	"fmt"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
)

// runtimeSubstrSMT is the runtime's _str_slice (internal/builtins/string.go,
// internal/vm/builtins_string.go) written out in SMT-LIB: clamp start<0 to 0,
// end<0 to 0 and end>len to len, then start>end to end, and take the exact
// in-range extraction.
const runtimeSubstrSMT = `
(define-fun rt_end () Int (ite (< b 0) 0 (ite (> b (str.len s)) (str.len s) b)))
(define-fun rt_start0 () Int (ite (< a 0) 0 a))
(define-fun rt_start () Int (ite (> rt_start0 rt_end) rt_end rt_start0))
(define-fun runtime () String (str.substr s rt_start (- rt_end rt_start)))
`

// TestSubstrEncodingMatchesRuntimeClamp asks Z3 for any s, a, b on which the
// encoding of substring(s, a, b) differs from the runtime. The old encoding,
// (str.substr s a (- b a)), had one: a negative start, where str.substr
// returns "" and the runtime starts at 0, so verify proved
// substring("abc", -1, 1) == "" for a call that returns "a" (#2741).
func TestSubstrEncodingMatchesRuntimeClamp(t *testing.T) {
	if !Z3Available() {
		t.Skip("z3 not available")
	}
	// bind ties the runtime's start a to a literal start; "" leaves it free.
	prog := func(bind, term string) string {
		return fmt.Sprintf("(declare-const s String)\n(declare-const a Int)\n(declare-const b Int)\n%s\n%s\n(assert (not (= runtime %s)))\n(check-sat)\n",
			runtimeSubstrSMT, bind, term)
	}

	// A literal start is folded rather than clamped (the clamp's case split
	// cost Z3 a timeout on a find/substring chain), so check those terms too.
	starts := []struct {
		expr core.CoreExpr
		bind string
	}{
		{&core.Var{Name: "a"}, ""},
		{&core.Lit{Kind: core.IntLit, Value: int64(0)}, "(assert (= a 0))"},
		{&core.Lit{Kind: core.IntLit, Value: int64(2)}, "(assert (= a 2))"},
		{&core.Lit{Kind: core.IntLit, Value: int64(-3)}, "(assert (= a (- 3)))"},
	}
	for _, st := range starts {
		encoded, err := EncodeExpr(&core.App{
			Func: &core.VarGlobal{Ref: core.GlobalRef{Module: "$builtin", Name: "_str_slice"}},
			Args: []core.CoreExpr{&core.Var{Name: "s"}, st.expr, &core.Var{Name: "b"}},
		})
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		res, err := Solve(prog(st.bind, encoded), DefaultSolverConfig())
		if err != nil {
			t.Fatalf("solve: %v", err)
		}
		if res.Status != StatusVerified {
			t.Errorf("encoding %s differs from the runtime clamp: status %s, model %v", encoded, res.Status, res.Model)
		}
	}

	// Control: the instrument must see the divergence it guards against.
	old, err := Solve(prog("", "(str.substr s a (- b a))"), DefaultSolverConfig())
	if err != nil {
		t.Fatalf("solve (control): %v", err)
	}
	if old.Status != StatusCounterexample {
		t.Fatalf("control: the unclamped encoding should differ from the runtime, got %s", old.Status)
	}
}

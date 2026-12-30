package smt

import (
	"strings"
	"testing"
)

// TST-VSI-04, TST-VSI-09: a script in which a name has two meanings is refused.
func TestCheckScript(t *testing.T) {
	const point = "(declare-datatype P ((mk_P ($fld_x Int)) (Nil)))"
	for name, c := range map[string]struct{ script, want string }{
		"clean":                  {point + "(define-fun $f_g ((p P)) Int (match p (((mk_P a) (+ a 1)) (Nil 0))))(assert (= ($f_g Nil) 0))", ""},
		"let and forall":         {"(assert (let (($l_a 1)) (forall (($q_i Int)) (< $l_a $q_i))))", ""},
		"text is not a name":     {`(assert (= "undeclared" "x"))`, ""},
		"field in two records":   {point + "(declare-datatype Q ((mk_Q ($fld_x Real))))", ""},
		"field twice in P":       {"(declare-datatype P ((A ($fld_x Int)) (B ($fld_x Real))))", "$fld_x is declared twice for P"},
		"grouped duplicate":      {"(declare-datatypes ((P 0) (Q 0)) (((A ($fld_x Int))) ((B ($fld_x Int) ($fld_x Real)))))", "$fld_x is declared twice for Q"},
		"field and constant":     {point + "(declare-const $fld_x Int)", "$fld_x is both"},
		"constructor and field":  {"(declare-datatype P (($fld_x ($fld_x Int))))", "$fld_x is both"},
		"same receiver":          {point + "(define-fun $fld_x (($ail_newtype P)) Int 0)", "$fld_x is declared twice for P"},
		"newtype projection":     {point + "(declare-datatype Box ((Box ($fld_Box_0 P))))(define-fun $fld_x (($ail_newtype Box)) Int ($fld_x ($fld_Box_0 $ail_newtype)))", ""},
		"parametric datatype":    {"(declare-datatypes ((O 1)) ((par (a) ((N) (S ($fld_S_0 a))))))(declare-const $p_o (O Int))(assert (= $p_o (as N (O Int))))", ""},
		"unmarked function":      {"(define-fun div ((a Int) (b Int)) Int 0)", "function div has no mark"},
		"unmarked constructor":   {"(declare-datatype P ((div ($fld_div_0 Int))))", "constructor div has no mark"},
		"unmarked field":         {"(declare-datatype P ((Mk (x Int))))", "field x has no mark"},
		"two functions":          {"(define-fun $f_a () Int 1)(define-fun $f_a () Int 2)", "$f_a is both"},
		"function, constructor":  {"(declare-datatype P ((Mk)))(define-fun Mk () Int 1)", "Mk is both"},
		"two constructors":       {"(declare-datatype P ((Mk)))(declare-datatype Q ((Mk ($fld_Mk_0 Int))))", "Mk is both"},
		"two types":              {"(declare-datatype P ((A)))(declare-datatype P ((B)))", "type P is declared twice"},
		"parameter hides":        {"(define-fun $f_a () Int 1)(define-fun $f_b (($f_a Int)) Int $f_a)", "variable hides the function $f_a"},
		"let hides":              {"(define-fun $f_a () Int 1)(assert (let (($f_a 2)) (= $f_a 2)))", "variable hides"},
		"forall hides":           {"(define-fun $f_a () Int 1)(assert (forall (($f_a Int)) (= $f_a 2)))", "variable hides"},
		"pattern hides":          {point + "(define-fun $f_a () Int 1)(define-fun $f_b ((p P)) Int (match p (((mk_P $f_a) 1) (Nil 0))))", "variable hides"},
		"undeclared":             {"(assert (= $p_x 1))", "$p_x is not declared"},
		"unknown operator":       {"(assert (re.foo 1))", "re.foo is not declared"},
		"pattern without a type": {"(define-fun $f_b ((p Int)) Int (match p (((Gone a) 1))))", "names no constructor"},
		"malformed":              {"(define-fun $f_a)", "malformed"},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkScript(c.script)
			switch {
			case c.want == "" && err != nil:
				t.Errorf("refused: %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Errorf("got %v, want an error with %q", err, c.want)
			}
			if c.want == "" {
				return
			}
			r, err := solveChecked(c.script+"(assert false)(check-sat)", DefaultSolverConfig())
			if err != nil || r.Status != StatusError {
				t.Fatalf("a refused script gave %+v, %v; want an error result", r, err)
			}
			status := map[bool]string{true: "skipped", false: "error"}[strings.Contains(c.want, "not declared")]
			if got := solverVerifyResult("f", r, 0, false); got.Status != status {
				t.Errorf("reported as %q, want %q", got.Status, status)
			}
		})
	}
}

// TST-VSI-05: an Int where a Real belongs is an error, not a conversion.
func TestSolveDoesNotConvertIntToReal(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 unavailable")
	}
	r, err := Solve("(set-logic ALL)\n(declare-const x Int)\n(assert (not (= (+ x 0.5) (+ 0.5 x))))\n(check-sat)\n", DefaultSolverConfig())
	if err != nil || r.Status != StatusError {
		t.Fatalf("got %+v, %v; want an error", r, err)
	}
}

// Strict typing must not cost a counterexample the inputs the solver did not need.
func TestSolveModelIsComplete(t *testing.T) {
	if !Z3Available() {
		t.Skip("Z3 unavailable")
	}
	r, err := Solve("(set-logic ALL)\n(declare-const $p_x Int)\n(declare-const $p_unused Int)\n(assert (> $p_x 2))\n(check-sat)\n(get-model)\n", DefaultSolverConfig())
	if err != nil || r.Status != StatusCounterexample || len(r.Model) != 2 {
		t.Fatalf("got %+v, %v; want a model with both constants", r, err)
	}
}

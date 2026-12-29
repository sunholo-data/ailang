package smt

import "testing"

const unicodeCall = `; $f_hé is a comment
(define-fun $f_hé (($a_数 Int)) Int (+ $a_数 1))
(declare-const $p_π Int)
(assert (= "$f_hé ""$p_π""" "$f_hé ""$p_π"""))
(assert (not (= ($f_hé $p_π) (+ $p_π 1))))
(check-sat)`

func TestUnicodeSolverSymbols(t *testing.T) {
	// Inspect the exact solver input even on machines without Z3.
	got, err := checkedScript(unicodeCall)
	if err != nil {
		t.Fatal(err)
	}
	const want = `; $f_hé is a comment
(define-fun |$f_hé| ((|$a_数| Int)) Int (+ |$a_数| 1))
(declare-const |$p_π| Int)
(assert (= "$f_hé ""$p_π""" "$f_hé ""$p_π"""))
(assert (not (= (|$f_hé| |$p_π|) (+ |$p_π| 1))))
(check-sat)`
	if got != want {
		t.Fatalf("solver input:\n%s\nwant:\n%s", got, want)
	}
}

func TestUnicodeModelInput(t *testing.T) {
	model := parseModel("sat\n((define-fun |$p_π| () Int 3))")
	if len(model) != 1 || model[0].Name != "$p_π" || model[0].Value != "3" {
		t.Fatalf("counterexample lost its input name: %+v", model)
	}
}

func TestUnicodeSolverProof(t *testing.T) {
	if !Z3Available() {
		t.Skip("requires Z3")
	}
	got, err := solveChecked(unicodeCall, DefaultSolverConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusVerified {
		t.Fatalf("expected proof, got %v: %s", got.Status, got.Error)
	}
}

func TestUnicodeSolverCounterexample(t *testing.T) {
	if !Z3Available() {
		t.Skip("requires Z3")
	}
	got, err := solveChecked(`(declare-const $p_π Int)
(assert (= $p_π 3))
(check-sat)
(get-model)`, DefaultSolverConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusCounterexample || len(got.Model) != 1 || got.Model[0].Name != "$p_π" || got.Model[0].Value != "3" {
		t.Fatalf("unexpected solver answer: %s (%s)", got.RawOutput, got.Error)
	}
}

func TestUnicodeSymbolGuard(t *testing.T) {
	for _, script := range []string{
		"(declare-const $p_π Int) (declare-const $p_π Int)",
		"(assert (= $p_π 1))",
		"(declare-const $p_π|x Int)",
		`(declare-const $p_π\x Int)`,
	} {
		if _, err := checkedScript(script); err == nil {
			t.Errorf("accepted malformed script %s", script)
		}
	}
}

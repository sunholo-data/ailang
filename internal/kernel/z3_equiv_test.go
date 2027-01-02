package kernel

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"math/rand"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Phase 3 Z3 translation validation tests (M-WASM-NUMERIC-KERNELS): for
// straight-line integer (and boolean) functions, prove via Z3 QF_BV bitvectors
// that the WebAssembly bytecode emitted by internal/kernel has the exact same
// fault domain and 64-bit two's-complement result as the source Statement IR
// for all 2^(64*k) inputs.

func assertZ3ProvesEqual(t *testing.T, z3Path string, fd stmt.FuncDecl) {
	t.Helper()
	f := compileStraightLine(t, fd)
	status, model, err := checkZ3Equivalence(z3Path, &fd, f.code)
	if err != nil {
		t.Fatalf("%s: Z3 check error: %v\nscript:\n%s", fd.Name, err, model)
	}
	if status != "unsat" {
		t.Fatalf("%s: generated WebAssembly disagrees with source (status=%s)\nmodel:\n%s", fd.Name, status, model)
	}
}

// TestKernelZ3_DivModLemmas proves the algebraic identities used by the
// straight-line equivalence suite without leaving any unproved assumptions:
//  1. For all 64-bit a != MinInt64: bvsdiv(a, -1) == -a (and -MinInt64 == MinInt64).
//  2. For all 64-bit a != MinInt64: bvsrem(a, -1) == 0.
//  3. Exhaustively on 8-bit bitvectors and over unbounded integers (QF_NIA):
//     a - trunc_div(a, b) * b == trunc_rem(a, b) (the lowering used instead of i64.rem_s).
func TestKernelZ3_DivModLemmas(t *testing.T) {
	z3Path := requireZ3(t)
	lemmas := []struct {
		name   string
		script string
	}{
		{
			name: "bv64_sdiv_neg1_is_neg",
			script: `(set-logic QF_BV)
(set-option :rlimit 5000000)
(declare-const a (_ BitVec 64))
(assert (not (= (ite (= a #x8000000000000000) #x8000000000000000 (bvsdiv a #xffffffffffffffff)) (bvneg a))))
(check-sat)`,
		},
		{
			name: "bv64_srem_neg1_is_zero",
			script: `(set-logic QF_BV)
(set-option :rlimit 5000000)
(declare-const a (_ BitVec 64))
(assert (not (= (ite (= a #x8000000000000000) #x0000000000000000 (bvsrem a #xffffffffffffffff)) #x0000000000000000)))
(check-sat)`,
		},
		{
			name: "bv8_sub_mul_div_is_srem",
			script: `(set-logic QF_BV)
(set-option :rlimit 5000000)
(declare-const a (_ BitVec 8))
(declare-const b (_ BitVec 8))
(assert (not (= b #x00)))
(assert (not (and (= a #x80) (= b #xff))))
(assert (not (= (bvsub a (bvmul (bvsdiv a b) b)) (bvsrem a b))))
(check-sat)`,
		},
		{
			name: "int_truncated_div_rem_identity",
			script: `(set-logic QF_NIA)
(set-option :rlimit 5000000)
(declare-const a Int)
(declare-const b Int)
(define-fun tdiv ((x Int) (y Int)) Int
  (ite (>= x 0)
       (ite (> y 0) (div x y) (- (div x (- y))))
       (ite (> y 0) (- (div (- x) y)) (div (- x) (- y)))))
(define-fun trem ((x Int) (y Int)) Int
  (ite (>= x 0)
       (ite (> y 0) (mod x y) (mod x (- y)))
       (ite (> y 0) (- (mod (- x) y)) (- (mod (- x) (- y))))))
(assert (not (= b 0)))
(assert (not (= (- a (* (tdiv a b) b)) (trem a b))))
(check-sat)`,
		},
	}

	for _, tc := range lemmas {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, z3Path, "-smt2", "-in")
			cmd.Stdin = strings.NewReader(tc.script + "\n")
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("z3 failed: %v (stderr=%q)", err, stderr.String())
			}
			if got := strings.TrimSpace(stdout.String()); got != "unsat" {
				t.Fatalf("lemma %s returned %q, want unsat", tc.name, got)
			}
		})
	}
}

func TestKernelZ3Equivalence_HandCrafted(t *testing.T) {
	z3Path := requireZ3(t)
	tInt := stmt.PrimitiveType{Kind: stmt.PrimInt}
	tBool := stmt.PrimitiveType{Kind: stmt.PrimBool}
	a, b, c := stmt.VarRef{Name: "a"}, stmt.VarRef{Name: "b"}, stmt.VarRef{Name: "c"}
	bin := func(op stmt.BinOpKind, l, r stmt.Expr) stmt.Expr { return stmt.BinOp{Op: op, Left: l, Right: r} }
	un := func(op stmt.UnOpKind, x stmt.Expr) stmt.Expr { return stmt.UnOp{Op: op, Operand: x} }
	lit := func(n int64) stmt.Expr { return stmt.LitInt{Value: n} }
	p2 := []stmt.Param{{Name: "a", Type: tInt}, {Name: "b", Type: tInt}}
	p3 := []stmt.Param{{Name: "a", Type: tInt}, {Name: "b", Type: tInt}, {Name: "c", Type: tInt}}

	cases := []stmt.FuncDecl{
		{Module: "m", Name: "arith_mix", Params: p3, ReturnType: tInt,
			Return: bin(stmt.OpAdd, bin(stmt.OpMul, bin(stmt.OpSub, a, b), c), un(stmt.OpNeg, a))},
		{Module: "m", Name: "min_int_const", Params: p2, ReturnType: tInt,
			Return: bin(stmt.OpAdd, bin(stmt.OpBitXor, a, lit(math.MinInt64)), lit(math.MaxInt64))},
		{Module: "m", Name: "div_var", Params: p2, ReturnType: tInt, Return: bin(stmt.OpDiv, a, b)},
		{Module: "m", Name: "mod_var", Params: p2, ReturnType: tInt, Return: bin(stmt.OpMod, a, b)},
		{Module: "m", Name: "div_safe_const", Params: p2, ReturnType: tInt, Return: bin(stmt.OpDiv, a, lit(7))},
		{Module: "m", Name: "mod_safe_const", Params: p2, ReturnType: tInt, Return: bin(stmt.OpMod, a, lit(-13))},
		{Module: "m", Name: "div_neg_one", Params: p2, ReturnType: tInt, Return: bin(stmt.OpDiv, a, lit(-1))},
		{Module: "m", Name: "mod_neg_one", Params: p2, ReturnType: tInt, Return: bin(stmt.OpMod, a, lit(-1))},
		{Module: "m", Name: "div_zero_const", Params: p2, ReturnType: tInt, Return: bin(stmt.OpDiv, a, lit(0))},
		{Module: "m", Name: "bitwise_all", Params: p3, ReturnType: tInt,
			Return: bin(stmt.OpBitXor, bin(stmt.OpBitOr, bin(stmt.OpBitAnd, a, b), un(stmt.OpBitNot, c)), a)},
		{Module: "m", Name: "bitand_cmp_zero_wazero2620", Params: p2, ReturnType: tBool,
			Return: bin(stmt.OpLt, lit(0), bin(stmt.OpBitAnd, a, b))},
		{Module: "m", Name: "shl_var", Params: p2, ReturnType: tInt, Return: bin(stmt.OpShl, a, b)},
		{Module: "m", Name: "shr_var", Params: p2, ReturnType: tInt, Return: bin(stmt.OpShr, a, b)},
		{Module: "m", Name: "ushr_var", Params: p2, ReturnType: tInt, Return: bin(stmt.OpUshr, a, b)},
		{Module: "m", Name: "shifts_safe_const", Params: p2, ReturnType: tInt,
			Return: bin(stmt.OpBitXor, bin(stmt.OpShl, a, lit(0)), bin(stmt.OpBitXor, bin(stmt.OpShr, b, lit(63)), bin(stmt.OpUshr, a, lit(17))))},
		{Module: "m", Name: "shifts_overshift_const", Params: p2, ReturnType: tInt,
			Return: bin(stmt.OpAdd, bin(stmt.OpShl, a, lit(64)), bin(stmt.OpAdd, bin(stmt.OpShr, a, lit(99)), bin(stmt.OpUshr, b, lit(64))))},
		{Module: "m", Name: "shift_negative_const", Params: p2, ReturnType: tInt,
			Return: bin(stmt.OpShl, a, lit(-1))},
		{Module: "m", Name: "short_circuit_or_guards_div", Params: p2, ReturnType: tBool,
			Return: bin(stmt.OpOr, bin(stmt.OpEq, b, lit(0)), bin(stmt.OpGt, bin(stmt.OpDiv, a, b), lit(5)))},
		{Module: "m", Name: "short_circuit_and_guards_mod", Params: p2, ReturnType: tBool,
			Return: bin(stmt.OpAnd, bin(stmt.OpNeq, b, lit(0)), bin(stmt.OpEq, bin(stmt.OpMod, a, b), lit(0)))},
		{Module: "m", Name: "bool_ops", Params: []stmt.Param{{Name: "a", Type: tBool}, {Name: "b", Type: tBool}}, ReturnType: tBool,
			Return: bin(stmt.OpNeq, un(stmt.OpNot, a), bin(stmt.OpEq, a, b))},
		{Module: "m", Name: "if_expr_and_comparisons", Params: p3, ReturnType: tInt,
			Return: stmt.IfExpr{
				Cond: bin(stmt.OpAnd, bin(stmt.OpLte, a, b), bin(stmt.OpGte, c, lit(0))),
				Then: bin(stmt.OpSub, b, a),
				Else: stmt.IfExpr{Cond: bin(stmt.OpLt, a, c), Then: c, Else: a},
			}},
		{Module: "m", Name: "abs_int_intrinsic", Params: p2, ReturnType: tInt,
			Return: stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "absInt"}, Args: []stmt.Expr{bin(stmt.OpSub, a, b)}}},
		{Module: "m", Name: "let_and_late_assign_ifstmt", Params: p2, ReturnType: tInt,
			Body: []stmt.Stmt{
				stmt.VarDecl{Name: "tmp", Value: bin(stmt.OpAdd, a, lit(1))},
				stmt.VarDecl{Name: "res", Value: nil},
				stmt.IfStmt{
					Cond: bin(stmt.OpNeq, b, lit(0)),
					Then: []stmt.Stmt{stmt.AssignStmt{Name: "res", Value: bin(stmt.OpDiv, stmt.VarRef{Name: "tmp"}, b)}},
					Else: []stmt.Stmt{stmt.AssignStmt{Name: "res", Value: un(stmt.OpNeg, stmt.VarRef{Name: "tmp"})}},
				},
			},
			Return: stmt.VarRef{Name: "res"}},
		{Module: "m", Name: "match_fail_in_branch", Params: p2, ReturnType: tInt,
			Body: []stmt.Stmt{
				stmt.IfStmt{
					Cond: bin(stmt.OpLt, a, lit(0)),
					Then: []stmt.Stmt{stmt.MatchFail{}},
					Else: []stmt.Stmt{stmt.ReturnStmt{Value: bin(stmt.OpAdd, a, b)}},
				},
			}},
	}

	for _, fd := range cases {
		t.Run(fd.Name, func(t *testing.T) {
			t.Parallel()
			assertZ3ProvesEqual(t, z3Path, fd)
		})
	}
}

func TestKernelZ3Equivalence_RandomStraightLine(t *testing.T) {
	z3Path := requireZ3(t)
	rng := rand.New(rand.NewSource(20270102))
	tInt := stmt.PrimitiveType{Kind: stmt.PrimInt}
	params := []stmt.Param{{Name: "x", Type: tInt}, {Name: "y", Type: tInt}, {Name: "z", Type: tInt}}

	intConsts := []int64{0, 1, -1, 2, -2, 7, 63, 64, -64, math.MinInt64, math.MaxInt64}
	arithOps := []stmt.BinOpKind{
		stmt.OpAdd, stmt.OpSub, stmt.OpMul,
		stmt.OpBitAnd, stmt.OpBitOr, stmt.OpBitXor,
		stmt.OpDiv, stmt.OpMod,
		stmt.OpShl, stmt.OpShr, stmt.OpUshr,
	}
	cmpOps := []stmt.BinOpKind{stmt.OpEq, stmt.OpNeq, stmt.OpLt, stmt.OpLte, stmt.OpGt, stmt.OpGte}

	var genInt func(vars []string, depth int) stmt.Expr
	var genBool func(vars []string, depth int) stmt.Expr

	genInt = func(vars []string, depth int) stmt.Expr {
		if depth <= 0 {
			if rng.Intn(3) == 0 {
				return stmt.LitInt{Value: intConsts[rng.Intn(len(intConsts))]}
			}
			return stmt.VarRef{Name: vars[rng.Intn(len(vars))]}
		}
		switch rng.Intn(10) {
		case 0:
			return stmt.UnOp{Op: stmt.OpNeg, Operand: genInt(vars, depth-1)}
		case 1:
			return stmt.UnOp{Op: stmt.OpBitNot, Operand: genInt(vars, depth-1)}
		case 2:
			return stmt.Call{Func: stmt.GlobalRef{Module: "std/math", Name: "absInt"}, Args: []stmt.Expr{genInt(vars, depth-1)}}
		case 3, 4:
			return stmt.IfExpr{Cond: genBool(vars, depth-1), Then: genInt(vars, depth-1), Else: genInt(vars, depth-1)}
		default:
			op := arithOps[rng.Intn(len(arithOps))]
			return stmt.BinOp{Op: op, Left: genInt(vars, depth-1), Right: genInt(vars, depth-1)}
		}
	}
	genBool = func(vars []string, depth int) stmt.Expr {
		if depth <= 0 {
			op := cmpOps[rng.Intn(len(cmpOps))]
			return stmt.BinOp{Op: op, Left: genInt(vars, 0), Right: genInt(vars, 0)}
		}
		switch rng.Intn(5) {
		case 0:
			return stmt.UnOp{Op: stmt.OpNot, Operand: genBool(vars, depth-1)}
		case 1:
			return stmt.BinOp{Op: stmt.OpAnd, Left: genBool(vars, depth-1), Right: genBool(vars, depth-1)}
		case 2:
			return stmt.BinOp{Op: stmt.OpOr, Left: genBool(vars, depth-1), Right: genBool(vars, depth-1)}
		default:
			op := cmpOps[rng.Intn(len(cmpOps))]
			return stmt.BinOp{Op: op, Left: genInt(vars, depth-1), Right: genInt(vars, depth-1)}
		}
	}

	const numProgs = 40
	progs := make([]stmt.FuncDecl, 0, numProgs)
	for i := range numProgs {
		vars := []string{"x", "y", "z"}
		var body []stmt.Stmt
		for j := range 2 {
			name := fmt.Sprintf("t%d", j)
			body = append(body, stmt.VarDecl{Name: name, Value: genInt(vars, 2)})
			vars = append(vars, name)
		}
		progs = append(progs, stmt.FuncDecl{
			Module:     "m",
			Name:       fmt.Sprintf("rand_%02d", i),
			Params:     params,
			ReturnType: tInt,
			Body:       body,
			Return:     genInt(vars, 3),
		})
	}
	for _, fd := range progs {
		t.Run(fd.Name, func(t *testing.T) {
			t.Parallel()
			assertZ3ProvesEqual(t, z3Path, fd)
		})
	}
}

// TestKernelZ3Equivalence_DetectsInjectedBugs is the non-vacuity control: each
// mutation corrupts the real compiled WebAssembly bytes in a distinct way and
// Z3 MUST return sat with a counterexample.
func TestKernelZ3Equivalence_DetectsInjectedBugs(t *testing.T) {
	z3Path := requireZ3(t)
	tInt := stmt.PrimitiveType{Kind: stmt.PrimInt}
	a, b := stmt.VarRef{Name: "a"}, stmt.VarRef{Name: "b"}
	p2 := []stmt.Param{{Name: "a", Type: tInt}, {Name: "b", Type: tInt}}

	replaceFirst := func(t *testing.T, code []byte, from, to byte) []byte {
		t.Helper()
		out := append([]byte(nil), code...)
		idx := bytes.IndexByte(out, from)
		if idx < 0 {
			t.Fatalf("byte 0x%02x not found in compiled code", from)
		}
		out[idx] = to
		return out
	}

	mutants := []struct {
		name   string
		fd     stmt.FuncDecl
		mutate func(t *testing.T, code []byte) []byte
	}{
		{
			name:   "wrong_arith_op_sub_to_add",
			fd:     stmt.FuncDecl{Module: "m", Name: "sub", Params: p2, ReturnType: tInt, Return: stmt.BinOp{Op: stmt.OpSub, Left: a, Right: b}},
			mutate: func(t *testing.T, code []byte) []byte { return replaceFirst(t, code, opI64Sub, opI64Add) },
		},
		{
			name:   "wrong_shift_signedness_shrs_to_shru",
			fd:     stmt.FuncDecl{Module: "m", Name: "shrs", Params: p2, ReturnType: tInt, Return: stmt.BinOp{Op: stmt.OpShr, Left: a, Right: stmt.LitInt{Value: 1}}},
			mutate: func(t *testing.T, code []byte) []byte { return replaceFirst(t, code, opI64ShrS, opI64ShrU) },
		},
		{
			name:   "inverted_shift_fault_guard",
			fd:     stmt.FuncDecl{Module: "m", Name: "shl_guard", Params: p2, ReturnType: tInt, Return: stmt.BinOp{Op: stmt.OpShl, Left: a, Right: b}},
			mutate: func(t *testing.T, code []byte) []byte { return replaceFirst(t, code, opI64LtS, opI64GeS) },
		},
		{
			name:   "broken_mod_formula_sub_to_add",
			fd:     stmt.FuncDecl{Module: "m", Name: "mod_const", Params: p2, ReturnType: tInt, Return: stmt.BinOp{Op: stmt.OpMod, Left: a, Right: stmt.LitInt{Value: 7}}},
			mutate: func(t *testing.T, code []byte) []byte { return replaceFirst(t, code, opI64Sub, opI64Add) },
		},
		{
			name:   "broken_minint_div_neg1_branch",
			fd:     stmt.FuncDecl{Module: "m", Name: "div_var", Params: p2, ReturnType: tInt, Return: stmt.BinOp{Op: stmt.OpDiv, Left: a, Right: b}},
			mutate: func(t *testing.T, code []byte) []byte { return replaceFirst(t, code, opI64Sub, opI64Add) },
		},
	}

	for _, tc := range mutants {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := compileStraightLine(t, tc.fd)
			if status, model, err := checkZ3Equivalence(z3Path, &tc.fd, f.code); err != nil || status != "unsat" {
				t.Fatalf("baseline failed: status=%s err=%v model=%s", status, err, model)
			}
			mutated := tc.mutate(t, f.code)
			status, model, err := checkZ3Equivalence(z3Path, &tc.fd, mutated)
			if err != nil {
				t.Fatalf("mutated Z3 error: %v", err)
			}
			if status != "sat" || model == "" {
				t.Fatalf("mutated code was NOT caught by Z3: status=%q model=%q", status, model)
			}
		})
	}
}

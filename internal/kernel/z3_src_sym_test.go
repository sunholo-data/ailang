package kernel

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Source Statement IR symbolic evaluator and Z3 solver driver for Phase 3
// translation validation (M-WASM-NUMERIC-KERNELS).

type srcVal struct {
	isBool bool
	expr   string // (_ BitVec 64) if !isBool, else Bool
}

type srcState struct {
	env      map[string]srcVal
	faulted  string // Bool
	returned string // Bool
	retVal   srcVal
	resBool  bool
}

func (s *srcState) clone() *srcState {
	c := *s
	c.env = maps.Clone(s.env)
	return &c
}

func (s *srcState) alive(b *smtBuilder) string {
	return b.freshBool(fmt.Sprintf("(and (not %s) (not %s))", s.faulted, s.returned))
}

func symExecStmtFunc(b *smtBuilder, fd *stmt.FuncDecl, paramVals map[string]srcVal) (srcState, error) {
	resBool := fd.ReturnType == (stmt.PrimitiveType{Kind: stmt.PrimBool})
	initRet := srcVal{isBool: resBool, expr: bv64Zero}
	if resBool {
		initRet.expr = "false"
	}
	st := &srcState{
		env:      maps.Clone(paramVals),
		faulted:  "false",
		returned: "false",
		retVal:   initRet,
		resBool:  resBool,
	}
	if err := symExecStmts(b, st, fd.Body); err != nil {
		return srcState{}, err
	}
	if fd.Return != nil {
		v, err := symExecExpr(b, st, fd.Return)
		if err != nil {
			return srcState{}, err
		}
		wasAlive := st.alive(b)
		st.retVal = mergeSrcVal(b, wasAlive, v, st.retVal)
		st.returned = b.freshBool(fmt.Sprintf("(or %s %s)", st.returned, wasAlive))
	}
	return *st, nil
}

func mergeSrcVal(b *smtBuilder, cond string, tVal, eVal srcVal) srcVal {
	if tVal.expr == eVal.expr {
		return tVal
	}
	if tVal.isBool {
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(ite %s %s %s)", cond, tVal.expr, eVal.expr))}
	}
	return srcVal{isBool: false, expr: b.freshBV64(fmt.Sprintf("(ite %s %s %s)", cond, tVal.expr, eVal.expr))}
}

func symExecStmts(b *smtBuilder, st *srcState, ss []stmt.Stmt) error {
	for _, s := range ss {
		switch s := s.(type) {
		case stmt.VarDecl:
			if s.Value == nil || s.Value == stmt.Expr(stmt.LitUnit{}) {
				continue
			}
			v, err := symExecExpr(b, st, s.Value)
			if err != nil {
				return err
			}
			st.env[s.Name] = v
		case stmt.AssignStmt:
			v, err := symExecExpr(b, st, s.Value)
			if err != nil {
				return err
			}
			if prev, ok := st.env[s.Name]; ok {
				st.env[s.Name] = mergeSrcVal(b, st.alive(b), v, prev)
			} else {
				st.env[s.Name] = v
			}
		case stmt.IfStmt:
			cv, err := symExecExpr(b, st, s.Cond)
			if err != nil {
				return err
			}
			if !cv.isBool {
				return fmt.Errorf("if condition is not bool")
			}
			thenSt := st.clone()
			elseSt := st.clone()
			if err := symExecStmts(b, thenSt, s.Then); err != nil {
				return err
			}
			if err := symExecStmts(b, elseSt, s.Else); err != nil {
				return err
			}
			st.faulted = b.freshBool(fmt.Sprintf("(ite %s %s %s)", cv.expr, thenSt.faulted, elseSt.faulted))
			st.returned = b.freshBool(fmt.Sprintf("(ite %s %s %s)", cv.expr, thenSt.returned, elseSt.returned))
			st.retVal = mergeSrcVal(b, cv.expr, thenSt.retVal, elseSt.retVal)
			for name, tv := range thenSt.env {
				if ev, ok := elseSt.env[name]; ok {
					st.env[name] = mergeSrcVal(b, cv.expr, tv, ev)
				} else {
					st.env[name] = tv
				}
			}
			for name, ev := range elseSt.env {
				if _, ok := thenSt.env[name]; !ok {
					st.env[name] = ev
				}
			}
		case stmt.ReturnStmt:
			v, err := symExecExpr(b, st, s.Value)
			if err != nil {
				return err
			}
			wasAlive := st.alive(b)
			st.retVal = mergeSrcVal(b, wasAlive, v, st.retVal)
			st.returned = b.freshBool(fmt.Sprintf("(or %s %s)", st.returned, wasAlive))
		case stmt.MatchFail:
			wasAlive := st.alive(b)
			st.faulted = b.freshBool(fmt.Sprintf("(or %s %s)", st.faulted, wasAlive))
		default:
			return fmt.Errorf("unsupported stmt %T in straight-line Z3 verifier", s)
		}
	}
	return nil
}

func symExecExpr(b *smtBuilder, st *srcState, e stmt.Expr) (srcVal, error) {
	switch e := e.(type) {
	case stmt.LitInt:
		return srcVal{expr: bv64(e.Value)}, nil
	case stmt.LitBool:
		if e.Value {
			return srcVal{isBool: true, expr: "true"}, nil
		}
		return srcVal{isBool: true, expr: "false"}, nil
	case stmt.VarRef:
		v, ok := st.env[e.Name]
		if !ok {
			return srcVal{}, fmt.Errorf("unbound var %q", e.Name)
		}
		return v, nil
	case stmt.UnOp:
		v, err := symExecExpr(b, st, e.Operand)
		if err != nil {
			return srcVal{}, err
		}
		switch e.Op {
		case stmt.OpNot:
			return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(not %s)", v.expr))}, nil
		case stmt.OpBitNot:
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvnot %s)", v.expr))}, nil
		case stmt.OpNeg:
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvneg %s)", v.expr))}, nil
		default:
			return srcVal{}, fmt.Errorf("unsupported unop %v", e.Op)
		}
	case stmt.IfExpr:
		cv, err := symExecExpr(b, st, e.Cond)
		if err != nil {
			return srcVal{}, err
		}
		thenSt := st.clone()
		elseSt := st.clone()
		tv, err := symExecExpr(b, thenSt, e.Then)
		if err != nil {
			return srcVal{}, err
		}
		ev, err := symExecExpr(b, elseSt, e.Else)
		if err != nil {
			return srcVal{}, err
		}
		st.faulted = b.freshBool(fmt.Sprintf("(ite %s %s %s)", cv.expr, thenSt.faulted, elseSt.faulted))
		return mergeSrcVal(b, cv.expr, tv, ev), nil
	case stmt.Call:
		if g, ok := e.Func.(stmt.GlobalRef); ok && g.Module == "std/math" && g.Name == "absInt" && len(e.Args) == 1 {
			v, err := symExecExpr(b, st, e.Args[0])
			if err != nil {
				return srcVal{}, err
			}
			neg := b.freshBool(fmt.Sprintf("(bvslt %s %s)", v.expr, bv64Zero))
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(ite %s (bvneg %s) %s)", neg, v.expr, v.expr))}, nil
		}
		return srcVal{}, fmt.Errorf("unsupported call %+v in straight-line Z3 verifier", e.Func)
	case stmt.BinOp:
		return symExecBinOp(b, st, e)
	default:
		return srcVal{}, fmt.Errorf("unsupported expr %T in straight-line Z3 verifier", e)
	}
}

func symExecBinOp(b *smtBuilder, st *srcState, e stmt.BinOp) (srcVal, error) {
	// Short-circuit boolean operators guard right-hand faults.
	if e.Op == stmt.OpAnd || e.Op == stmt.OpOr {
		lv, err := symExecExpr(b, st, e.Left)
		if err != nil {
			return srcVal{}, err
		}
		rhsSt := st.clone()
		rv, err := symExecExpr(b, rhsSt, e.Right)
		if err != nil {
			return srcVal{}, err
		}
		if e.Op == stmt.OpAnd {
			st.faulted = b.freshBool(fmt.Sprintf("(ite %s %s %s)", lv.expr, rhsSt.faulted, st.faulted))
			return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(and %s %s)", lv.expr, rv.expr))}, nil
		}
		st.faulted = b.freshBool(fmt.Sprintf("(ite %s %s %s)", lv.expr, st.faulted, rhsSt.faulted))
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(or %s %s)", lv.expr, rv.expr))}, nil
	}

	lv, err := symExecExpr(b, st, e.Left)
	if err != nil {
		return srcVal{}, err
	}
	rv, err := symExecExpr(b, st, e.Right)
	if err != nil {
		return srcVal{}, err
	}
	if lv.isBool {
		switch e.Op {
		case stmt.OpEq:
			return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(= %s %s)", lv.expr, rv.expr))}, nil
		case stmt.OpNeq:
			return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(not (= %s %s))", lv.expr, rv.expr))}, nil
		default:
			return srcVal{}, fmt.Errorf("unsupported bool binop %v", e.Op)
		}
	}
	switch e.Op {
	case stmt.OpAdd:
		return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvadd %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpSub:
		return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvsub %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpMul:
		return srcVal{expr: b.bvMul(lv.expr, rv.expr)}, nil
	case stmt.OpBitAnd:
		return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvand %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpBitOr:
		return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvor %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpBitXor:
		return srcVal{expr: b.freshBV64(fmt.Sprintf("(bvxor %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpEq:
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(= %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpNeq:
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(not (= %s %s))", lv.expr, rv.expr))}, nil
	case stmt.OpLt:
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(bvslt %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpLte:
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(bvsle %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpGt:
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(bvsgt %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpGte:
		return srcVal{isBool: true, expr: b.freshBool(fmt.Sprintf("(bvsge %s %s)", lv.expr, rv.expr))}, nil
	case stmt.OpDiv, stmt.OpMod:
		// AILANG / Go int64 semantics: divisor == 0 faults; MinInt64 / -1 wraps
		// to MinInt64 and MinInt64 % -1 is 0. TestKernelZ3_DivModLemmas proves:
		//   (a == MinInt64 ? MinInt64 : bvsdiv(a, -1)) == bvneg(a)
		//   (a == MinInt64 ? 0 : bvsrem(a, -1)) == 0
		//   bvsrem(a, b) == bvsub(a, bvmul(bvsdiv(a, b), b))
		zeroDiv := b.freshBool(fmt.Sprintf("(= %s %s)", rv.expr, bv64Zero))
		wasAlive := st.alive(b)
		st.faulted = b.freshBool(fmt.Sprintf("(or %s (and %s %s))", st.faulted, wasAlive, zeroDiv))
		isNeg1 := b.freshBool(fmt.Sprintf("(= %s %s)", rv.expr, bv64Neg1))
		if e.Op == stmt.OpDiv {
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(ite %s (bvneg %s) %s)", isNeg1, lv.expr, b.bvSDiv(lv.expr, rv.expr)))}, nil
		}
		q := b.bvSDiv(lv.expr, rv.expr)
		return srcVal{expr: b.freshBV64(fmt.Sprintf("(ite %s %s (bvsub %s %s))", isNeg1, bv64Zero, lv.expr, b.bvMul(q, rv.expr)))}, nil
	case stmt.OpShl, stmt.OpShr, stmt.OpUshr:
		// AILANG / Go int64 shift semantics: negative count faults; count >= 64
		// shifts all bits out (sign bit for arithmetic >>, 0 for << and >>>).
		negShift := b.freshBool(fmt.Sprintf("(bvslt %s %s)", rv.expr, bv64Zero))
		wasAlive := st.alive(b)
		st.faulted = b.freshBool(fmt.Sprintf("(or %s (and %s %s))", st.faulted, wasAlive, negShift))
		overshift := b.freshBool(fmt.Sprintf("(bvsge %s %s)", rv.expr, bv64_64))
		switch e.Op {
		case stmt.OpShl:
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(ite %s %s %s)", overshift, bv64Zero, b.bvShift("bvshl", lv.expr, rv.expr)))}, nil
		case stmt.OpShr:
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(ite %s %s %s)", overshift, b.bvShift("bvashr", lv.expr, bv64_63), b.bvShift("bvashr", lv.expr, rv.expr)))}, nil
		default: // OpUshr
			return srcVal{expr: b.freshBV64(fmt.Sprintf("(ite %s %s %s)", overshift, bv64Zero, b.bvShift("bvlshr", lv.expr, rv.expr)))}, nil
		}
	default:
		return srcVal{}, fmt.Errorf("unsupported int binop %v", e.Op)
	}
}

func requireZ3(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("z3")
	if err != nil {
		t.Skip("z3 not installed on PATH")
	}
	return path
}

// compileStraightLine compiles one FuncDecl through internal/kernel's real
// code-generation pipeline and returns its emitted WebAssembly body bytes.
func compileStraightLine(t *testing.T, fd stmt.FuncDecl) *fn {
	t.Helper()
	p := &stmt.Program{FuncDecls: []stmt.FuncDecl{fd}}
	a := analyse(p, Options{All: true})
	name := canon(fd.Module, fd.Name)
	fs := a.choose([]string{name})
	if len(fs) != 1 {
		t.Fatalf("kernel refused %s: %v", name, a.why)
	}
	a.write(fs, false)
	return fs[0]
}

// checkZ3Equivalence builds the equivalence proof obligation between fd and
// wasmCode and runs Z3 using a sound two-stage strategy:
//  1. When bvsdiv, bvmul, or shifts are present, try QF_UFBV with those ops
//     abstracted as uninterpreted functions (unsat over all functions strictly
//     implies unsat for the concrete bitvector operators).
//  2. Whenever stage 1 does not prove unsat, run exact QF_BV so algebraic
//     identities and concrete counterexample models are checked faithfully.
func checkZ3Equivalence(z3Path string, fd *stmt.FuncDecl, wasmCode []byte) (string, string, error) {
	script, err := buildZ3EquivScript(fd, wasmCode, false)
	if err != nil {
		return "", "", err
	}
	if strings.Contains(script, "(bvsdiv ") || strings.Contains(script, "(bvmul ") ||
		strings.Contains(script, "(bvshl ") || strings.Contains(script, "(bvashr ") || strings.Contains(script, "(bvlshr ") {
		ufScript, err := buildZ3EquivScript(fd, wasmCode, true)
		if err != nil {
			return "", "", err
		}
		if status, _, err := runZ3Script(z3Path, ufScript); err == nil && status == "unsat" {
			return "unsat", "", nil
		}
	}
	return runZ3Script(z3Path, script)
}

func buildZ3EquivScript(fd *stmt.FuncDecl, wasmCode []byte, abstractHeavy bool) (string, error) {
	b := &smtBuilder{abstractHeavy: abstractHeavy}
	if abstractHeavy {
		b.line("(set-logic QF_UFBV)")
		b.line("(set-option :rlimit 20000000)")
		b.line("(declare-fun sdiv64 ((_ BitVec 64) (_ BitVec 64)) (_ BitVec 64))")
		b.line("(declare-fun mul64 ((_ BitVec 64) (_ BitVec 64)) (_ BitVec 64))")
		b.line("(declare-fun bvshl_uf ((_ BitVec 64) (_ BitVec 64)) (_ BitVec 64))")
		b.line("(declare-fun bvashr_uf ((_ BitVec 64) (_ BitVec 64)) (_ BitVec 64))")
		b.line("(declare-fun bvlshr_uf ((_ BitVec 64) (_ BitVec 64)) (_ BitVec 64))")
	} else {
		b.line("(set-logic QF_BV)")
		b.line("(set-option :rlimit 10000000)")
	}

	srcParams := make(map[string]srcVal, len(fd.Params))
	wasmParams := make([]wasmVal, 0, len(fd.Params))
	for i, p := range fd.Params {
		switch p.Type {
		case stmt.PrimitiveType{Kind: stmt.PrimInt}:
			sym := fmt.Sprintf("arg_%d_%s", i, p.Name)
			b.line(fmt.Sprintf("(declare-const %s (_ BitVec 64))", sym))
			srcParams[p.Name] = srcVal{expr: sym}
			wasmParams = append(wasmParams, wasmVal{kind: i64, expr: sym})
		case stmt.PrimitiveType{Kind: stmt.PrimBool}:
			sym := fmt.Sprintf("arg_%d_%s", i, p.Name)
			b.line(fmt.Sprintf("(declare-const %s Bool)", sym))
			srcParams[p.Name] = srcVal{isBool: true, expr: sym}
			wasmParams = append(wasmParams, wasmVal{kind: i32, expr: b.boolToI32(sym)})
		default:
			return "", fmt.Errorf("unsupported param type %T", p.Type)
		}
	}

	resKind := i64
	if fd.ReturnType == (stmt.PrimitiveType{Kind: stmt.PrimBool}) {
		resKind = i32
	}

	srcRes, err := symExecStmtFunc(b, fd, srcParams)
	if err != nil {
		return "", fmt.Errorf("source symbolic exec: %w", err)
	}
	wasmRes, err := symExecWasm(b, wasmCode, wasmParams, resKind)
	if err != nil {
		return "", fmt.Errorf("wasm symbolic exec: %w", err)
	}

	var valEq string
	if srcRes.resBool {
		wasmBool := b.i32ToBool(wasmRes.retVal.expr)
		valEq = fmt.Sprintf("(= %s %s)", srcRes.retVal.expr, wasmBool)
	} else {
		valEq = fmt.Sprintf("(= %s %s)", srcRes.retVal.expr, wasmRes.retVal.expr)
	}

	// Assert the negation of total equivalence:
	//   1. Wasm never hits an unexpected trap (e.g. unguarded i64.div_s).
	//   2. Source faults iff Wasm faults via trapFault.
	//   3. Whenever neither faults, Wasm returns and the results are bit-identical.
	equiv := fmt.Sprintf("(and (not %s) (= %s %s) (or %s (and %s %s)))",
		wasmRes.unexpected, srcRes.faulted, wasmRes.faulted, srcRes.faulted, wasmRes.returned, valEq)
	b.line(fmt.Sprintf("(assert (not %s))", equiv))
	if abstractHeavy {
		b.line("(check-sat-using (then (using-params simplify :ite-extra-rules true) ackermannize_bv qfbv))")
	} else {
		b.line("(check-sat-using (then (using-params simplify :ite-extra-rules true) qfbv))")
	}
	b.line("(get-info :reason-unknown)")
	b.line("(get-model)")

	return b.string(), nil
}

func runZ3Script(z3Path, script string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, z3Path, "-smt2", "-in")
	cmd.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run() // z3 returns non-zero when get-model runs after unsat; inspect first line.

	out := strings.TrimSpace(stdout.String())
	firstLine, rest, _ := strings.Cut(out, "\n")
	firstLine = strings.TrimSpace(firstLine)
	switch firstLine {
	case "unsat":
		return "unsat", "", nil
	case "sat":
		return "sat", strings.TrimSpace(rest), nil
	default:
		return firstLine, script, fmt.Errorf("z3 returned %q (details=%q stderr=%q)", firstLine, strings.TrimSpace(rest), strings.TrimSpace(stderr.String()))
	}
}

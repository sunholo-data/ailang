package kernel

import "math"

// In-module WebAssembly implementations of log, log10, log2, and log1p
// (internal/mathx/{log,log1p,special}.go, go1.26.6 BSD).

// emitMathLog implements internal/mathx.Log.
func emitMathLog(h *gen) {
	const (
		ln2Hi = 6.93147180369123816490e-01
		ln2Lo = 1.90821492927058770002e-10
		l1    = 6.666666666666735130e-01
		l2    = 3.999999999940941908e-01
		l3    = 2.857142874366239149e-01
		l4    = 2.222219843214978396e-01
		l5    = 1.818357216161805012e-01
		l6    = 1.531383769920937332e-01
		l7    = 1.479819860511658591e-01
	)
	const x = 0
	ki := h.local(i64)
	f1, f, k, s, s2, s4, r, hfsq := h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64)

	h.retIf(func() { h.isNaN(x); h.fop(x, math.Inf(1), opF64Eq); h.op(opI32Or) }, func() { h.get(x) })
	h.retIf(func() { h.fop(x, 0, opF64Lt) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(x, 0, opF64Eq) }, func() { h.f64c(math.Inf(-1)) })

	frexpIdx := h.helper("math:frexp", []byte{f64}, []byte{f64, i64}, emitFrexp)
	h.get(x)
	h.callIdx(frexpIdx)
	h.set(ki)
	h.set(f1)

	h.fop(f1, math.Sqrt2/2, opF64Lt)
	h.open(opIf, blockVoid)
	h.setFop(f1, f1, 2, opF64Mul)
	h.setIop(ki, ki, 1, opI64Sub)
	h.end()

	h.fop(f1, 1, opF64Sub)
	h.tee(f)
	h.fop(f, 2, opF64Add)
	h.op(opF64Div)
	h.tee(s)
	h.get(s)
	h.op(opF64Mul)
	h.tee(s2)
	h.get(s2)
	h.op(opF64Mul)
	h.set(s4)
	h.get(ki)
	h.op(opF64ConvertI64S)
	h.set(k)

	// R = s2*(L1 + s4*(L3 + s4*(L5 + s4*L7))) + s4*(L2 + s4*(L4 + s4*L6))
	h.get(s2)
	h.horner(s4, l7, l5, l3, l1)
	h.op(opF64Mul)
	h.get(s4)
	h.horner(s4, l6, l4, l2)
	h.op(opF64Mul, opF64Add)
	h.set(r)

	h.f64c(0.5)
	h.get(f)
	h.op(opF64Mul)
	h.get(f)
	h.op(opF64Mul)
	h.set(hfsq)

	h.fop(k, ln2Hi, opF64Mul)
	h.get(hfsq)
	h.get(s)
	h.bin(hfsq, r, opF64Add)
	h.op(opF64Mul)
	h.fop(k, ln2Lo, opF64Mul)
	h.op(opF64Add, opF64Sub)
	h.get(f)
	h.op(opF64Sub, opF64Sub)
}

// emitMathLog10 implements internal/mathx.Log10.
func emitMathLog10(h *gen) {
	logIdx := h.helper("math:log", []byte{f64}, []byte{f64}, emitMathLog)
	h.get(0)
	h.callIdx(logIdx)
	h.f64c(1 / math.Ln10)
	h.op(opF64Mul)
}

// emitMathLog2 implements internal/mathx.Log2.
func emitMathLog2(h *gen) {
	frac, exp := h.local(f64), h.local(i64)
	frexpIdx := h.helper("math:frexp", []byte{f64}, []byte{f64, i64}, emitFrexp)
	logIdx := h.helper("math:log", []byte{f64}, []byte{f64}, emitMathLog)

	h.get(0)
	h.callIdx(frexpIdx)
	h.set(exp)
	h.set(frac)

	h.fop(frac, 0.5, opF64Eq)
	h.open(opIf, f64)
	h.iop(exp, 1, opI64Sub)
	h.op(opF64ConvertI64S, opElse)
	h.get(frac)
	h.callIdx(logIdx)
	h.f64c(1 / math.Ln2)
	h.op(opF64Mul)
	h.get(exp)
	h.op(opF64ConvertI64S, opF64Add)
	h.end()
}

// emitMathLog1p implements internal/mathx.Log1p.
func emitMathLog1p(h *gen) {
	const (
		sqrt2M1     = 4.142135623730950488017e-01
		sqrt2HalfM1 = -2.928932188134524755992e-01
		small       = 1.0 / (1 << 29)
		tiny        = 1.0 / (1 << 54)
		two53       = float64(1 << 53)
		ln2Hi       = 6.93147180369123816490e-01
		ln2Lo       = 1.90821492927058770002e-10
		lp1         = 6.666666666666735130e-01
		lp2         = 3.999999999940941908e-01
		lp3         = 2.857142874366239149e-01
		lp4         = 2.222219843214978396e-01
		lp5         = 1.818357216161805012e-01
		lp6         = 1.531383769920937332e-01
		lp7         = 1.479819860511658591e-01
	)
	const x = 0
	absx, f, u, c, hfsq := h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64)
	s, z, r, kf := h.local(f64), h.local(f64), h.local(f64), h.local(f64)
	k, iu := h.local(i64), h.local(i64)

	h.retIf(func() { h.fop(x, -1, opF64Ge); h.op(opI32Eqz) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(x, -1, opF64Eq) }, func() { h.f64c(math.Inf(-1)) })
	h.retIf(func() { h.fop(x, math.Inf(1), opF64Eq) }, func() { h.f64c(math.Inf(1)) })

	h.get(x)
	h.op(opF64Abs)
	h.set(absx)
	h.i64c(1)
	h.set(k)

	h.fop(absx, sqrt2M1, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(absx, small, opF64Lt)
	h.open(opIf, blockVoid)
	h.retIf(func() { h.fop(absx, tiny, opF64Lt) }, func() { h.get(x) })
	h.get(x)
	h.bin(x, x, opF64Mul)
	h.f64c(0.5)
	h.op(opF64Mul, opF64Sub, opReturn)
	h.end()
	h.fop(x, sqrt2HalfM1, opF64Gt)
	h.open(opIf, blockVoid)
	h.setIop(k, k, 0, opI64And)
	h.get(x)
	h.set(f)
	h.i64c(1)
	h.set(iu)
	h.end()
	h.end()

	h.get(k)
	h.op(opI64Eqz, opI32Eqz)
	h.open(opIf, blockVoid)
	h.fop(absx, two53, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(x, 1, opF64Add)
	h.tee(u)
	h.op(opI64Reinterpret)
	h.tee(iu)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(1023)
	h.op(opI64Sub)
	h.tee(k)
	h.i64c(0)
	h.op(opI64GtS)
	h.open(opIf, f64)
	h.f64c(1)
	h.bin(u, x, opF64Sub)
	h.op(opF64Sub, opElse)
	h.get(x)
	h.fop(u, 1, opF64Sub)
	h.op(opF64Sub)
	h.end()
	h.get(u)
	h.op(opF64Div)
	h.set(c)
	h.op(opElse)
	h.get(x)
	h.tee(u)
	h.op(opI64Reinterpret)
	h.tee(iu)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(1023)
	h.op(opI64Sub)
	h.set(k)
	h.f64c(0)
	h.set(c)
	h.end()

	h.iop(iu, 0x000fffffffffffff, opI64And)
	h.tee(iu)
	h.i64c(0x0006a09e667f3bcd)
	h.op(opI64LtU)
	h.open(opIf, blockVoid)
	h.iop(iu, 0x3ff0000000000000, opI64Or)
	h.op(opF64Reinterpret)
	h.set(u)
	h.op(opElse)
	h.setIop(k, k, 1, opI64Add)
	h.iop(iu, 0x3fe0000000000000, opI64Or)
	h.op(opF64Reinterpret)
	h.set(u)
	h.i64c(0x0010000000000000)
	h.get(iu)
	h.op(opI64Sub)
	h.i64c(2)
	h.op(opI64ShrU)
	h.set(iu)
	h.end()
	h.setFop(f, u, 1, opF64Sub)
	h.end()

	h.get(k)
	h.op(opF64ConvertI64S)
	h.set(kf)
	h.f64c(0.5)
	h.get(f)
	h.op(opF64Mul)
	h.get(f)
	h.op(opF64Mul)
	h.set(hfsq)

	h.get(iu)
	h.op(opI64Eqz)
	h.open(opIf, blockVoid)
	h.fop(f, 0, opF64Eq)
	h.open(opIf, blockVoid)
	h.retIf(func() { h.get(k); h.op(opI64Eqz) }, func() { h.f64c(0) })
	h.fop(kf, ln2Hi, opF64Mul)
	h.get(c)
	h.fop(kf, ln2Lo, opF64Mul)
	h.op(opF64Add, opF64Add, opReturn)
	h.end()
	h.get(hfsq)
	h.f64c(1)
	h.fop(f, 0.66666666666666666, opF64Mul)
	h.op(opF64Sub, opF64Mul)
	h.set(r)
	h.retIf(func() { h.get(k); h.op(opI64Eqz) }, func() { h.bin(f, r, opF64Sub) })
	h.fop(kf, ln2Hi, opF64Mul)
	h.get(r)
	h.fop(kf, ln2Lo, opF64Mul)
	h.get(c)
	h.op(opF64Add, opF64Sub)
	h.get(f)
	h.op(opF64Sub, opF64Sub, opReturn)
	h.end()

	h.get(f)
	h.fop(f, 2, opF64Add)
	h.op(opF64Div)
	h.tee(s)
	h.get(s)
	h.op(opF64Mul)
	h.tee(z)
	h.horner(z, lp7, lp6, lp5, lp4, lp3, lp2, lp1)
	h.op(opF64Mul)
	h.set(r)

	h.get(k)
	h.op(opI64Eqz)
	h.open(opIf, f64)
	h.get(f)
	h.get(hfsq)
	h.get(s)
	h.bin(hfsq, r, opF64Add)
	h.op(opF64Mul, opF64Sub, opF64Sub, opElse)
	h.fop(kf, ln2Hi, opF64Mul)
	h.get(hfsq)
	h.get(s)
	h.bin(hfsq, r, opF64Add)
	h.op(opF64Mul)
	h.fop(kf, ln2Lo, opF64Mul)
	h.get(c)
	h.op(opF64Add, opF64Add, opF64Sub)
	h.get(f)
	h.op(opF64Sub, opF64Sub)
	h.end()
}

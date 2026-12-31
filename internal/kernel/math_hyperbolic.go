package kernel

import "math"

// In-module WebAssembly implementations of sinh, cosh, tanh, asinh, acosh, and
// atanh (internal/mathx/hyperbolic.go, go1.26.12 BSD).

// emitMathSinh implements internal/mathx.Sinh.
func emitMathSinh(h *gen) {
	const (
		p0 = -0.6307673640497716991184787251e+6
		p1 = -0.8991272022039509355398013511e+5
		p2 = -0.2894211355989563807284660366e+4
		p3 = -0.2630563213397497062819489e+2
		q0 = -0.6307673640497716991212077277e+6
		q1 = 0.1521517378790019070696485176e+5
		q2 = -0.173678953558233699533450911e+3
	)
	const x = 0
	expIdx := h.helper("math:exp", []byte{f64}, []byte{f64}, emitMathExp)
	sign := h.local(i32)
	temp, ex, sq := h.local(f64), h.local(f64), h.local(f64)

	h.takeAbsSign(x, sign)

	h.fop(x, 21, opF64Gt)
	h.open(opIf, f64)
	h.get(x)
	h.callIdx(expIdx)
	h.f64c(0.5)
	h.op(opF64Mul, opElse)
	h.fop(x, 0.5, opF64Gt)
	h.open(opIf, f64)
	h.get(x)
	h.callIdx(expIdx)
	h.tee(ex)
	h.f64c(1)
	h.get(ex)
	h.op(opF64Div, opF64Sub)
	h.f64c(0.5)
	h.op(opF64Mul, opElse)
	h.bin(x, x, opF64Mul)
	h.set(sq)
	h.horner(sq, p3, p2, p1, p0)
	h.get(x)
	h.op(opF64Mul)
	h.hornerMonic(sq, q2, q1, q0)
	h.op(opF64Div)
	h.end()
	h.end()
	h.negateIf(temp, sign)
}

// emitMathCosh implements internal/mathx.Cosh.
func emitMathCosh(h *gen) {
	const x = 0
	expIdx := h.helper("math:exp", []byte{f64}, []byte{f64}, emitMathExp)
	ex := h.local(f64)

	h.get(x)
	h.op(opF64Abs)
	h.tee(x)
	h.f64c(21)
	h.op(opF64Gt)
	h.open(opIf, f64)
	h.get(x)
	h.callIdx(expIdx)
	h.f64c(0.5)
	h.op(opF64Mul, opElse)
	h.get(x)
	h.callIdx(expIdx)
	h.tee(ex)
	h.f64c(1)
	h.get(ex)
	h.op(opF64Div, opF64Add)
	h.f64c(0.5)
	h.op(opF64Mul)
	h.end()
}

// emitMathTanh implements internal/mathx.Tanh.
func emitMathTanh(h *gen) {
	const (
		halfMaxLog = 0.5 * 8.8029691931113054295988e+01
		tp0        = -9.64399179425052238628e-1
		tp1        = -9.92877231001918586564e1
		tp2        = -1.61468768441708447952e3
		tq0        = 1.12811678491632931402e2
		tq1        = 2.23548839060100448583e3
		tq2        = 4.84406305325125486048e3
	)
	const x = 0
	expIdx := h.helper("math:exp", []byte{f64}, []byte{f64}, emitMathExp)
	z, s := h.local(f64), h.local(f64)

	h.get(x)
	h.op(opF64Abs)
	h.set(z)
	h.retIf(func() { h.fop(z, halfMaxLog, opF64Gt) }, func() {
		h.f64c(-1)
		h.f64c(1)
		h.fop(x, 0, opF64Lt)
		h.op(opSelect)
	})
	h.retIf(func() { h.fop(z, 0.625, opF64Ge) }, func() {
		h.f64c(1)
		h.f64c(2)
		h.fop(z, 2, opF64Mul)
		h.callIdx(expIdx)
		h.f64c(1)
		h.op(opF64Add, opF64Div, opF64Sub)
		h.tee(z)
		h.op(opF64Neg)
		h.get(z)
		h.fop(x, 0, opF64Lt)
		h.op(opSelect)
	})
	h.retIf(func() { h.fop(x, 0, opF64Eq) }, func() { h.get(x) })

	h.bin(x, x, opF64Mul)
	h.set(s)
	h.get(x)
	h.bin(x, s, opF64Mul)
	h.horner(s, tp0, tp1, tp2)
	h.op(opF64Mul)
	h.hornerMonic(s, tq0, tq1, tq2)
	h.op(opF64Div, opF64Add)
}

// emitMathAsinh implements internal/mathx.Asinh.
func emitMathAsinh(h *gen) {
	const (
		ln2      = 6.93147180559945286227e-01
		nearZero = 1.0 / (1 << 28)
		large    = float64(1 << 28)
	)
	const x = 0
	logIdx := h.helper("math:log", []byte{f64}, []byte{f64}, emitMathLog)
	log1pIdx := h.helper("math:log1p", []byte{f64}, []byte{f64}, emitMathLog1p)
	sign := h.local(i32)
	temp, xx := h.local(f64), h.local(f64)

	h.retIf(func() { emitIsNonFinite(h, x) }, func() { h.get(x) })
	h.takeAbsSign(x, sign)

	h.fop(x, large, opF64Gt)
	h.open(opIf, f64)
	h.get(x)
	h.callIdx(logIdx)
	h.f64c(ln2)
	h.op(opF64Add, opElse)
	h.fop(x, 2, opF64Gt)
	h.open(opIf, f64)
	h.fop(x, 2, opF64Mul)
	h.f64c(1)
	h.bin(x, x, opF64Mul)
	h.f64c(1)
	h.op(opF64Add, opF64Sqrt)
	h.get(x)
	h.op(opF64Add, opF64Div, opF64Add)
	h.callIdx(logIdx)
	h.op(opElse)
	h.fop(x, nearZero, opF64Lt)
	h.open(opIf, f64)
	h.get(x)
	h.op(opElse)
	h.bin(x, x, opF64Mul)
	h.set(xx)
	h.get(x)
	h.get(xx)
	h.f64c(1)
	h.fop(xx, 1, opF64Add)
	h.op(opF64Sqrt, opF64Add, opF64Div, opF64Add)
	h.callIdx(log1pIdx)
	h.end()
	h.end()
	h.end()
	h.negateIf(temp, sign)
}

// emitMathAcosh implements internal/mathx.Acosh.
func emitMathAcosh(h *gen) {
	const large = float64(1 << 28)
	const x = 0
	logIdx := h.helper("math:log", []byte{f64}, []byte{f64}, emitMathLog)
	log1pIdx := h.helper("math:log1p", []byte{f64}, []byte{f64}, emitMathLog1p)
	t := h.local(f64)

	h.retIf(func() { h.fop(x, 1, opF64Ge); h.op(opI32Eqz) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(x, 1, opF64Eq) }, func() { h.f64c(0) })
	h.retIf(func() { h.fop(x, large, opF64Ge) }, func() { h.get(x); h.callIdx(logIdx); h.f64c(math.Ln2); h.op(opF64Add) })
	h.retIf(func() { h.fop(x, 2, opF64Gt) }, func() {
		h.fop(x, 2, opF64Mul)
		h.f64c(1)
		h.get(x)
		h.bin(x, x, opF64Mul)
		h.f64c(1)
		h.op(opF64Sub, opF64Sqrt, opF64Add, opF64Div, opF64Sub)
		h.callIdx(logIdx)
	})

	h.fop(x, 1, opF64Sub)
	h.tee(t)
	h.fop(t, 2, opF64Mul)
	h.bin(t, t, opF64Mul)
	h.op(opF64Add, opF64Sqrt, opF64Add)
	h.callIdx(log1pIdx)
}

// emitMathAtanh implements internal/mathx.Atanh.
func emitMathAtanh(h *gen) {
	const nearZero = 1.0 / (1 << 28)
	const x = 0
	log1pIdx := h.helper("math:log1p", []byte{f64}, []byte{f64}, emitMathLog1p)
	sign := h.local(i32)
	temp := h.local(f64)

	h.retIf(func() { h.fop(x, -1, opF64Ge); h.fop(x, 1, opF64Le); h.op(opI32And, opI32Eqz) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(x, 1, opF64Eq) }, func() { h.f64c(math.Inf(1)) })
	h.retIf(func() { h.fop(x, -1, opF64Eq) }, func() { h.f64c(math.Inf(-1)) })

	h.takeAbsSign(x, sign)

	h.fop(x, nearZero, opF64Lt)
	h.open(opIf, f64)
	h.get(x)
	h.op(opElse)
	h.fop(x, 0.5, opF64Lt)
	h.open(opIf, f64)
	h.bin(x, x, opF64Add)
	h.set(temp)
	h.f64c(0.5)
	h.get(temp)
	h.bin(temp, x, opF64Mul)
	h.f64c(1)
	h.get(x)
	h.op(opF64Sub, opF64Div, opF64Add)
	h.callIdx(log1pIdx)
	h.op(opF64Mul, opElse)
	h.f64c(0.5)
	h.bin(x, x, opF64Add)
	h.f64c(1)
	h.get(x)
	h.op(opF64Sub, opF64Div)
	h.callIdx(log1pIdx)
	h.op(opF64Mul)
	h.end()
	h.end()
	h.negateIf(temp, sign)
}

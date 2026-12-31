package kernel

import "math"

// In-module WebAssembly implementations of atan, atan2, asin, and acos
// (internal/mathx/atan.go, go1.26.6 BSD).

// emitXatan implements internal/mathx.xatan on [0, 0.66].
func emitXatan(h *gen) {
	const (
		p0 = -8.750608600031904122785e-01
		p1 = -1.615753718733365076637e+01
		p2 = -7.500855792314704667340e+01
		p3 = -1.228866684490136173410e+02
		p4 = -6.485021904942025371773e+01
		q0 = +2.485846490142306297962e+01
		q1 = +1.650270098316988542046e+02
		q2 = +4.328810604912902668951e+02
		q3 = +4.853903996359136964868e+02
		q4 = +1.945506571482613964425e+02
	)
	const x = 0
	z := h.local(f64)
	h.bin(x, x, opF64Mul)
	h.set(z)

	h.get(x)
	h.get(z)
	h.horner(z, p0, p1, p2, p3, p4)
	h.op(opF64Mul)
	h.hornerMonic(z, q0, q1, q2, q3, q4)
	h.op(opF64Div, opF64Mul)
	h.get(x)
	h.op(opF64Add)
}

// emitSatan implements internal/mathx.satan for positive x.
func emitSatan(h *gen) {
	const (
		morebits = 6.123233995736765886130e-17
		tan3pio8 = 2.41421356237309504880
	)
	const x = 0
	xatanIdx := h.helper("math:xatan", []byte{f64}, []byte{f64}, emitXatan)

	h.retIf(func() { h.fop(x, 0.66, opF64Le) }, func() { h.get(x); h.callIdx(xatanIdx) })
	h.retIf(func() { h.fop(x, tan3pio8, opF64Gt) }, func() {
		h.f64c(math.Pi / 2)
		h.f64c(1)
		h.get(x)
		h.op(opF64Div)
		h.callIdx(xatanIdx)
		h.op(opF64Sub)
		h.f64c(morebits)
		h.op(opF64Add)
	})

	h.f64c(math.Pi / 4)
	h.fop(x, 1, opF64Sub)
	h.fop(x, 1, opF64Add)
	h.op(opF64Div)
	h.callIdx(xatanIdx)
	h.op(opF64Add)
	h.f64c(0.5 * morebits)
	h.op(opF64Add)
}

// emitMathAtan implements internal/mathx.Atan.
func emitMathAtan(h *gen) {
	const x = 0
	satanIdx := h.helper("math:satan", []byte{f64}, []byte{f64}, emitSatan)
	h.retIf(func() { h.fop(x, 0, opF64Eq) }, func() { h.get(x) })
	h.fop(x, 0, opF64Gt)
	h.open(opIf, f64)
	h.get(x)
	h.callIdx(satanIdx)
	h.op(opElse)
	h.get(x)
	h.op(opF64Neg)
	h.callIdx(satanIdx)
	h.op(opF64Neg)
	h.end()
}

// emitMathAsin implements internal/mathx.Asin.
func emitMathAsin(h *gen) {
	const x = 0
	satanIdx := h.helper("math:satan", []byte{f64}, []byte{f64}, emitSatan)
	sign, temp := h.local(i32), h.local(f64)

	h.retIf(func() { h.fop(x, 0, opF64Eq) }, func() { h.get(x) })
	h.takeAbsSign(x, sign)
	h.retIf(func() { h.fop(x, 1, opF64Le); h.op(opI32Eqz) }, func() { h.f64c(math.NaN()) })

	h.f64c(1)
	h.bin(x, x, opF64Mul)
	h.op(opF64Sub, opF64Sqrt)
	h.set(temp)

	h.fop(x, 0.7, opF64Gt)
	h.open(opIf, f64)
	h.f64c(math.Pi / 2)
	h.bin(temp, x, opF64Div)
	h.callIdx(satanIdx)
	h.op(opF64Sub, opElse)
	h.bin(x, temp, opF64Div)
	h.callIdx(satanIdx)
	h.end()
	h.negateIf(temp, sign)
}

// emitMathAcos implements internal/mathx.Acos.
func emitMathAcos(h *gen) {
	asinIdx := h.helper("math:asin", []byte{f64}, []byte{f64}, emitMathAsin)
	h.f64c(math.Pi / 2)
	h.get(0)
	h.callIdx(asinIdx)
	h.op(opF64Sub)
}

// emitMathAtan2 implements internal/mathx.Atan2.
func emitMathAtan2(h *gen) {
	const y, x = 0, 1
	atanIdx := h.helper("math:atan", []byte{f64}, []byte{f64}, emitMathAtan)
	q := h.local(f64)

	h.retIf(func() { h.isNaN(y); h.isNaN(x); h.op(opI32Or) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(y, 0, opF64Eq) }, func() {
		h.f64c(0)
		h.f64c(math.Pi)
		h.get(x)
		h.op(opI64Reinterpret)
		h.i64c(0)
		h.op(opI64GeS, opSelect)
		h.get(y)
		h.op(opF64Copysign)
	})
	h.retIf(func() { h.fop(x, 0, opF64Eq) }, func() { h.f64c(math.Pi / 2); h.get(y); h.op(opF64Copysign) })

	emitIsInf(h, x)
	h.open(opIf, blockVoid)
	h.retIf(func() { h.fop(x, math.Inf(1), opF64Eq) }, func() {
		h.f64c(math.Pi / 4)
		h.f64c(0)
		emitIsInf(h, y)
		h.op(opSelect)
		h.get(y)
		h.op(opF64Copysign)
	})
	h.f64c(3 * math.Pi / 4)
	h.f64c(math.Pi)
	emitIsInf(h, y)
	h.op(opSelect)
	h.get(y)
	h.op(opF64Copysign, opReturn)
	h.end()

	h.retIf(func() { emitIsInf(h, y) }, func() { h.f64c(math.Pi / 2); h.get(y); h.op(opF64Copysign) })

	h.bin(y, x, opF64Div)
	h.callIdx(atanIdx)
	h.set(q)

	h.fop(x, 0, opF64Lt)
	h.open(opIf, blockVoid)
	h.retIf(func() { h.fop(q, 0, opF64Le) }, func() { h.fop(q, math.Pi, opF64Add) })
	h.fop(q, math.Pi, opF64Sub)
	h.op(opReturn)
	h.end()
	h.get(q)
}

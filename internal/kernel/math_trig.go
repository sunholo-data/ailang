package kernel

import "math"

// In-module WebAssembly implementations of sin, cos, and tan, including
// Cody-Waite fast reduction and Payne-Hanek range reduction for huge inputs
// (internal/mathx/trig.go and trig_reduce.go, go1.26.6 BSD).

var (
	wasmSinCoef = [...]float64{
		1.58962301576546568060e-10,
		-2.50507477628578072866e-8,
		2.75573136213857245213e-6,
		-1.98412698295895385996e-4,
		8.33333333332211858878e-3,
		-1.66666666666666307295e-1,
	}
	wasmCosCoef = [...]float64{
		-1.13585365213876817300e-11,
		2.08757008419747316778e-9,
		-2.75573141792967388112e-7,
		2.48015872888517045348e-5,
		-1.38888888888730564116e-3,
		4.16666666666665929218e-2,
	}
	wasmTanP = [...]float64{
		-1.30936939181383777646e4,
		1.15351664838587416140e6,
		-1.79565251976484877988e7,
	}
	wasmTanQ = [...]float64{
		1.00000000000000000000e0,
		1.36812963470692954678e4,
		-1.32089234440210967447e6,
		2.50083801823357915839e7,
		-5.38695755929454629881e7,
	}
	wasmMPi4 = [...]uint64{
		0x0000000000000001,
		0x45f306dc9c882a53,
		0xf84eafa3ea69bb81,
		0xb6c52b3278872083,
		0xfca2c757bd778ac3,
		0x6e48dc74849ba5c0,
		0x0c925dd413a32439,
		0xfc3bd63962534e7d,
		0xd1046bea5d768909,
		0xd338e04d68befc82,
		0x7323ac7306a673e9,
		0x3908bf177bf25076,
		0x3ff12fffbc0b301f,
		0xde5e2316b414da3e,
		0xda6cfd9e4f96136e,
		0x9e8c7ecd3cbfd45a,
		0xea4f758fd7cbe2f6,
		0x7a0e73ef14a525d4,
		0xd7f6bf623f1aba10,
		0xac06608df8f6d757,
	}
)

const (
	wasmPi4A            = 7.85398125648498535156e-1
	wasmPi4B            = 3.77489470793079817668e-8
	wasmPi4C            = 2.69515142907905952645e-15
	wasmReduceThreshold = float64(1 << 29)
)

// emitMPi4 returns wasmMPi4[idx] (idx: i32 in [0, 19]) via a balanced decision tree.
func emitMPi4(h *gen) {
	var tree func(lo, hi int)
	tree = func(lo, hi int) {
		if hi-lo == 1 {
			h.i64c(int64(wasmMPi4[lo]))
			return
		}
		mid := (lo + hi) / 2
		h.get(0)
		h.i32c(mid)
		h.op(opI32LtS)
		h.open(opIf, i64)
		tree(lo, mid)
		h.op(opElse)
		tree(mid, hi)
		h.end()
	}
	tree(0, len(wasmMPi4))
}

// emitMul64Hi computes the upper 64 bits of unsigned 64x64 multiplication a*b
// (identical to math/bits.Mul64's hi result).
func emitMul64Hi(h *gen) {
	const a, b = 0, 1
	a0, a1 := h.local(i64), h.local(i64)
	b0, b1 := h.local(i64), h.local(i64)
	w0, t, w1, w2 := h.local(i64), h.local(i64), h.local(i64), h.local(i64)

	const mask32 = int64(0xffffffff)
	h.get(a)
	h.i64c(mask32)
	h.op(opI64And)
	h.set(a0)
	h.get(a)
	h.i64c(32)
	h.op(opI64ShrU)
	h.set(a1)

	h.get(b)
	h.i64c(mask32)
	h.op(opI64And)
	h.set(b0)
	h.get(b)
	h.i64c(32)
	h.op(opI64ShrU)
	h.set(b1)

	// w0 = a0 * b0
	h.get(a0)
	h.get(b0)
	h.op(opI64Mul)
	h.set(w0)

	// t = a1*b0 + (w0 >> 32)
	h.get(a1)
	h.get(b0)
	h.op(opI64Mul)
	h.get(w0)
	h.i64c(32)
	h.op(opI64ShrU, opI64Add)
	h.tee(t)
	h.i64c(mask32)
	h.op(opI64And)
	h.set(w1)

	h.get(t)
	h.i64c(32)
	h.op(opI64ShrU)
	h.set(w2)

	// w1 = a0*b1 + w1
	h.get(a0)
	h.get(b1)
	h.op(opI64Mul)
	h.get(w1)
	h.op(opI64Add)
	h.set(w1)

	// return a1*b1 + w2 + (w1 >> 32)
	h.get(a1)
	h.get(b1)
	h.op(opI64Mul)
	h.get(w2)
	h.op(opI64Add)
	h.get(w1)
	h.i64c(32)
	h.op(opI64ShrU, opI64Add)
}

// emitTrigReduce implements Payne-Hanek range reduction (internal/mathx/trig_reduce.go)
// for finite x >= wasmReduceThreshold. Returns (j i64, z f64).
func emitTrigReduce(h *gen) {
	const x = 0
	mPi4Idx := h.helper("math:mPi4", []byte{i32}, []byte{i64}, emitMPi4)
	mulHiIdx := h.helper("math:mul64Hi", []byte{i64, i64}, []byte{i64}, emitMul64Hi)

	ix := h.local(i64)
	n := h.local(i64)
	digit := h.local(i32)
	bitshift := h.local(i64)
	inv := h.local(i64)
	w0, w1, w2, w3 := h.local(i64), h.local(i64), h.local(i64), h.local(i64)
	z0, z1, z2 := h.local(i64), h.local(i64), h.local(i64)
	z1lo, lo, hi, j, lz, e, s := h.local(i64), h.local(i64), h.local(i64), h.local(i64), h.local(i64), h.local(i64), h.local(i64)
	z := h.local(f64)

	// ix = Float64bits(x); exp = int(ix>>52 & 0x7ff) - 1023 - 52; n = exp + 61
	h.get(x)
	h.op(opI64Reinterpret)
	h.tee(ix)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(0x7ff)
	h.op(opI64And)
	h.i64c(1023 + 52 - 61)
	h.op(opI64Sub)
	h.set(n)

	// ix = (ix &^ (0x7ff << 52)) | (1 << 52)
	h.get(ix)
	h.i64c(^int64(0x7ff << 52))
	h.op(opI64And)
	h.i64c(1 << 52)
	h.op(opI64Or)
	h.set(ix)

	// digit = uint(n) >> 6; bitshift = uint(n) & 63
	h.get(n)
	h.i64c(6)
	h.op(opI64ShrU, opI32Wrap)
	h.set(digit)
	h.get(n)
	h.i64c(63)
	h.op(opI64And)
	h.set(bitshift)

	loadWord := func(off int, dst int) {
		h.get(digit)
		if off > 0 {
			h.i32c(off)
			h.op(opI32Add)
		}
		h.op(opCall)
		h.u(mPi4Idx)
		h.set(dst)
	}
	loadWord(0, w0)
	loadWord(1, w1)
	loadWord(2, w2)

	// Guard bitshift == 0 because Wasm i64.shr_u shifts mod 64 (whereas Go u>>64 == 0).
	h.get(bitshift)
	h.op(opI64Eqz)
	h.open(opIf, blockVoid)
	h.get(w0)
	h.set(z0)
	h.get(w1)
	h.set(z1)
	h.get(w2)
	h.set(z2)
	h.op(opElse)
	loadWord(3, w3)
	h.i64c(64)
	h.get(bitshift)
	h.op(opI64Sub)
	h.set(inv)
	shiftPair := func(a, b, dst int) {
		h.get(a)
		h.get(bitshift)
		h.op(opI64Shl)
		h.get(b)
		h.get(inv)
		h.op(opI64ShrU, opI64Or)
		h.set(dst)
	}
	shiftPair(w0, w1, z0)
	shiftPair(w1, w2, z1)
	shiftPair(w2, w3, z2)
	h.end()

	// z2hi = mul64Hi(z2, ix); z1lo = z1 * ix; lo = z1lo + z2hi; carry = lo <u z1lo
	h.get(z1)
	h.get(ix)
	h.op(opI64Mul)
	h.tee(z1lo)
	h.get(z2)
	h.get(ix)
	h.op(opCall)
	h.u(mulHiIdx)
	h.op(opI64Add)
	h.set(lo)

	// hi = z0*ix + mul64Hi(z1, ix) + carry
	h.get(z0)
	h.get(ix)
	h.op(opI64Mul)
	h.get(z1)
	h.get(ix)
	h.op(opCall)
	h.u(mulHiIdx)
	h.op(opI64Add)
	h.get(lo)
	h.get(z1lo)
	h.op(opI64LtU, opI64ExtendU, opI64Add)
	h.set(hi)

	// j = hi >> 61; hi = (hi << 3) | (lo >> 61)
	h.get(hi)
	h.i64c(61)
	h.op(opI64ShrU)
	h.set(j)

	h.get(hi)
	h.i64c(3)
	h.op(opI64Shl)
	h.get(lo)
	h.i64c(61)
	h.op(opI64ShrU, opI64Or)
	h.tee(hi)

	// lz = clz(hi); s = lz + 1; e = 1023 - s
	h.op(opI64Clz)
	h.tee(lz)
	h.i64c(1)
	h.op(opI64Add)
	h.set(s)

	h.i64c(1023)
	h.get(s)
	h.op(opI64Sub)
	h.set(e)

	// hi = (hi << s) | (lo >> (64 - s)), guarded against s >= 64 (Wasm shifts mod 64)
	h.get(s)
	h.i64c(64)
	h.op(opI64GeU)
	h.open(opIf, blockVoid)
	h.get(s)
	h.i64c(64)
	h.op(opI64Eq)
	h.open(opIf, i64)
	h.get(lo)
	h.op(opElse)
	h.i64c(0)
	h.end()
	h.set(hi)
	h.op(opElse)
	h.get(hi)
	h.get(s)
	h.op(opI64Shl)
	h.get(lo)
	h.i64c(64)
	h.get(s)
	h.op(opI64Sub, opI64ShrU, opI64Or)
	h.set(hi)
	h.end()

	// z = Float64frombits((hi >> 12) | (e << 52))
	h.get(hi)
	h.i64c(12)
	h.op(opI64ShrU)
	h.get(e)
	h.i64c(52)
	h.op(opI64Shl, opI64Or, opF64Reinterpret)
	h.set(z)

	// if j&1 == 1 { j = (j + 1) & 7; z -= 1 }
	h.get(j)
	h.i64c(1)
	h.op(opI64And, opI64Eqz, opI32Eqz)
	h.open(opIf, blockVoid)
	h.get(j)
	h.i64c(1)
	h.op(opI64Add)
	h.i64c(7)
	h.op(opI64And)
	h.set(j)
	h.get(z)
	h.f64c(1)
	h.op(opF64Sub)
	h.set(z)
	h.end()

	// return j, z * (Pi/4)
	h.get(j)
	h.get(z)
	h.f64c(math.Pi / 4)
	h.op(opF64Mul)
}

// emitReduceOctantFast emits branchless fast-path reduction for 0 <= ax < 1<<29.
// Because j < 2^30 fits exactly in float64, (j + (j&1)) converted to float64 is
// bit-identical to Go's conditional y++.
func emitReduceOctantFast(h *gen, ax, j, z int) {
	y := h.local(f64)
	h.get(ax)
	h.f64c(4 / math.Pi)
	h.op(opF64Mul, opSatPrefix, satI64F64U)
	h.tee(j)
	h.get(j)
	h.i64c(1)
	h.op(opI64And, opI64Add)
	h.tee(j)
	h.op(opF64ConvertI64U)
	h.set(y)
	// z = ((ax - y*pi4A) - y*pi4B) - y*pi4C
	h.get(ax)
	h.get(y)
	h.f64c(wasmPi4A)
	h.op(opF64Mul, opF64Sub)
	h.get(y)
	h.f64c(wasmPi4B)
	h.op(opF64Mul, opF64Sub)
	h.get(y)
	h.f64c(wasmPi4C)
	h.op(opF64Mul, opF64Sub)
	h.set(z)
}

// emitTrigOddPrologue handles ±0, NaN, ±Inf, and octant reduction for odd
// functions (sin and tan), preserving ±0 and NaN inputs unchanged.
func emitTrigOddPrologue(h *gen, x, ax, j, z int) {
	h.get(x)
	h.op(opF64Abs)
	h.tee(ax)
	// Fast path: |x| < 2^29 is false for NaN, ±Inf, and huge args alike.
	h.f64c(wasmReduceThreshold)
	h.op(opF64Lt)
	h.open(opIf, blockVoid)
	h.get(ax)
	h.f64c(0)
	h.op(opF64Eq)
	h.open(opIf, blockVoid)
	h.get(x) // preserves ±0
	h.op(opReturn)
	h.end()
	emitReduceOctantFast(h, ax, j, z)
	h.op(opElse)
	h.get(x)
	h.get(x)
	h.op(opF64Ne)
	h.open(opIf, blockVoid)
	h.get(x) // preserves NaN
	h.op(opReturn)
	h.end()
	emitIsNonFinite(h, ax)
	h.open(opIf, blockVoid)
	h.f64c(math.NaN())
	h.op(opReturn)
	h.end()
	h.get(ax)
	h.op(opCall)
	h.u(h.helper("math:trigReduce", []byte{f64}, []byte{i64, f64}, emitTrigReduce))
	h.set(z)
	h.set(j)
	h.end()
}

// emitSinPoly pushes z + (z*zz)*S(zz).
func emitSinPoly(h *gen, z, zz int) {
	h.get(z)
	h.get(z)
	h.get(zz)
	h.op(opF64Mul)
	h.f64c(wasmSinCoef[0])
	for _, coef := range wasmSinCoef[1:] {
		h.get(zz)
		h.op(opF64Mul)
		h.f64c(coef)
		h.op(opF64Add)
	}
	h.op(opF64Mul, opF64Add)
}

// emitCosPoly pushes (1.0 - 0.5*zz) + (zz*zz)*C(zz).
func emitCosPoly(h *gen, zz int) {
	h.f64c(1)
	h.f64c(0.5)
	h.get(zz)
	h.op(opF64Mul, opF64Sub)
	h.get(zz)
	h.get(zz)
	h.op(opF64Mul)
	h.f64c(wasmCosCoef[0])
	for _, coef := range wasmCosCoef[1:] {
		h.get(zz)
		h.op(opF64Mul)
		h.f64c(coef)
		h.op(opF64Add)
	}
	h.op(opF64Mul, opF64Add)
}

// emitMathCos implements internal/mathx.Cos.
func emitMathCos(h *gen) {
	const x = 0
	j := h.local(i64)
	z := h.local(f64)
	zz := h.local(f64)
	y := h.local(f64)

	h.get(x)
	h.op(opF64Abs)
	h.tee(x)
	// Fast path: x < 2^29 is false for NaN, +Inf, and huge args alike.
	h.f64c(wasmReduceThreshold)
	h.op(opF64Lt)
	h.open(opIf, blockVoid)
	emitReduceOctantFast(h, x, j, z)
	h.op(opElse)
	emitIsNonFinite(h, x)
	h.open(opIf, blockVoid)
	h.f64c(math.NaN())
	h.op(opReturn)
	h.end()
	h.get(x)
	h.op(opCall)
	h.u(h.helper("math:trigReduce", []byte{f64}, []byte{i64, f64}, emitTrigReduce))
	h.set(z)
	h.set(j)
	h.end()

	h.get(z)
	h.get(z)
	h.op(opF64Mul)
	h.set(zz)

	// Modulo 8: sinPoly for j∈{1,2,5,6} <=> ((j+1)&2)!=0; negate for j∈{2,3,4,5} <=> ((j+2)&4)!=0.
	h.get(j)
	h.i64c(1)
	h.op(opI64Add)
	h.i64c(2)
	h.op(opI64And, opI64Eqz, opI32Eqz)
	h.open(opIf, f64)
	emitSinPoly(h, z, zz)
	h.op(opElse)
	emitCosPoly(h, zz)
	h.end()
	h.tee(y)
	h.op(opF64Neg)
	h.get(y)
	h.get(j)
	h.i64c(2)
	h.op(opI64Add)
	h.i64c(4)
	h.op(opI64And, opI64Eqz, opI32Eqz, opSelect)
}

// emitMathSin implements internal/mathx.Sin.
func emitMathSin(h *gen) {
	const x = 0
	ax := h.local(f64)
	j := h.local(i64)
	z := h.local(f64)
	zz := h.local(f64)
	y := h.local(f64)

	emitTrigOddPrologue(h, x, ax, j, z)

	h.get(z)
	h.get(z)
	h.op(opF64Mul)
	h.set(zz)

	// Modulo 8: cosPoly for j∈{1,2,5,6} <=> ((j+1)&2)!=0; negate iff (x<0) xor ((j&4)!=0).
	h.get(j)
	h.i64c(1)
	h.op(opI64Add)
	h.i64c(2)
	h.op(opI64And, opI64Eqz, opI32Eqz)
	h.open(opIf, f64)
	emitCosPoly(h, zz)
	h.op(opElse)
	emitSinPoly(h, z, zz)
	h.end()
	h.tee(y)
	h.op(opF64Neg)
	h.get(y)
	h.get(x)
	h.f64c(0)
	h.op(opF64Lt)
	h.get(j)
	h.i64c(4)
	h.op(opI64And, opI64Eqz, opI32Eqz, opI32Xor, opSelect)
}

// emitMathTan implements internal/mathx.Tan.
func emitMathTan(h *gen) {
	const x = 0
	ax := h.local(f64)
	j := h.local(i64)
	z := h.local(f64)
	zz := h.local(f64)
	y := h.local(f64)

	emitTrigOddPrologue(h, x, ax, j, z)

	h.get(z)
	h.get(z)
	h.op(opF64Mul)
	h.set(zz)

	// if zz > 1e-14 { y = z + z*((zz*p)/q) } else { y = z }
	h.get(zz)
	h.f64c(1e-14)
	h.op(opF64Gt)
	h.open(opIf, f64)
	h.get(z)
	h.get(z)
	h.get(zz)
	h.f64c(wasmTanP[0])
	h.get(zz)
	h.op(opF64Mul)
	h.f64c(wasmTanP[1])
	h.op(opF64Add)
	h.get(zz)
	h.op(opF64Mul)
	h.f64c(wasmTanP[2])
	h.op(opF64Add, opF64Mul)
	h.get(zz)
	for _, coef := range wasmTanQ[1:] {
		h.f64c(coef)
		h.op(opF64Add)
		if coef != wasmTanQ[len(wasmTanQ)-1] {
			h.get(zz)
			h.op(opF64Mul)
		}
	}
	h.op(opF64Div, opF64Mul, opF64Add, opElse)
	h.get(z)
	h.end()
	h.set(y)

	// if j&2 == 2 { y = -1 / y }
	h.get(j)
	h.i64c(2)
	h.op(opI64And, opI64Eqz, opI32Eqz)
	h.open(opIf, blockVoid)
	h.f64c(-1)
	h.get(y)
	h.op(opF64Div)
	h.set(y)
	h.end()

	h.get(y)
	h.op(opF64Neg)
	h.get(y)
	h.get(x)
	h.f64c(0)
	h.op(opF64Lt, opSelect)
}

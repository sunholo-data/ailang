package kernel

import "math"

// In-module WebAssembly implementations of std/math transcendentals
// (M-KERNEL-MATH-IN-MODULE).
//
// Each ported function transliterates internal/mathx (go1.26.6 pure-Go
// algorithms, BSD, see internal/mathx/LICENSE-GO) into lazily-emitted module
// helpers. WebAssembly 1.0 has no fused multiply-add, so every f64.mul/add/div
// is a separately rounded IEEE 754 binary64 operation — matching internal/mathx
// bit for bit on every architecture without crossing the wazero host boundary.
//
// NOTE: Per M-WASM-NUMERIC-KERNELS (#2508), never emit WebAssembly remainder
// instructions (i32/i64 rem_s/rem_u); use shifts and masks instead.
//
// NOTE: convert to an integer with the saturating form, never i64.trunc_f64_*
// (0xb0, 0xb1). On ARM wazero clears and reads the floating-point status register
// around each trapping conversion, which made sin, cos, exp and pow slower here than
// as host calls. Every conversion below has checked its range, so both forms agree.

const (
	opI32LtS         = 0x48
	opI32And         = 0x71
	opI32Or          = 0x72
	opI64Ne          = 0x52
	opI64LtU         = 0x54
	opI64LeS         = 0x57
	opI64Clz         = 0x79
	opI64DivU        = 0x80
	opI64Or          = 0x84
	opF64Le          = 0x65
	opF64Abs         = 0x99
	opF64Floor       = 0x9c
	opF64Trunc       = 0x9d
	opF64Sqrt        = 0x9f
	opF64Div         = 0xa3
	opF64Copysign    = 0xa6
	opSatPrefix      = 0xfc // then one of the two below
	satI64F64S       = 0x06 // i64.trunc_sat_f64_s
	satI64F64U       = 0x07 // i64.trunc_sat_f64_u
	opF64ConvertI64S = 0xb9
	opF64ConvertI64U = 0xba
	opI64Reinterpret = 0xbd
	opF64Reinterpret = 0xbf
)

type mathWasmSpec struct {
	params, results []byte
	body            func(h *gen)
}

// mathWasm lists the std/math functions emitted as module-internal helpers
// instead of host imports. Every entry is gated by bit-parity tests against
// internal/mathx (and Go stdlib for round/copysign/predicates) over the full
// sweep corpus and pinned SHA-256 golden digests.
var mathWasm = map[string]mathWasmSpec{
	// Phase 1: trig + exp
	"exp": {[]byte{f64}, []byte{f64}, emitMathExp},
	"sin": {[]byte{f64}, []byte{f64}, emitMathSin},
	"cos": {[]byte{f64}, []byte{f64}, emitMathCos},
	"tan": {[]byte{f64}, []byte{f64}, emitMathTan},
	// Phase 2: log/expm1/pow, hyperbolic, inverse trig, misc, predicates
	"log":      {[]byte{f64}, []byte{f64}, emitMathLog},
	"log10":    {[]byte{f64}, []byte{f64}, emitMathLog10},
	"log2":     {[]byte{f64}, []byte{f64}, emitMathLog2},
	"log1p":    {[]byte{f64}, []byte{f64}, emitMathLog1p},
	"expm1":    {[]byte{f64}, []byte{f64}, emitMathExpm1},
	"pow":      {[]byte{f64, f64}, []byte{f64}, emitMathPow},
	"sinh":     {[]byte{f64}, []byte{f64}, emitMathSinh},
	"cosh":     {[]byte{f64}, []byte{f64}, emitMathCosh},
	"tanh":     {[]byte{f64}, []byte{f64}, emitMathTanh},
	"asinh":    {[]byte{f64}, []byte{f64}, emitMathAsinh},
	"acosh":    {[]byte{f64}, []byte{f64}, emitMathAcosh},
	"atanh":    {[]byte{f64}, []byte{f64}, emitMathAtanh},
	"asin":     {[]byte{f64}, []byte{f64}, emitMathAsin},
	"acos":     {[]byte{f64}, []byte{f64}, emitMathAcos},
	"atan":     {[]byte{f64}, []byte{f64}, emitMathAtan},
	"atan2":    {[]byte{f64, f64}, []byte{f64}, emitMathAtan2},
	"hypot":    {[]byte{f64, f64}, []byte{f64}, emitMathHypot},
	"copysign": {[]byte{f64, f64}, []byte{f64}, emitMathCopysign},
	"cbrt":     {[]byte{f64}, []byte{f64}, emitMathCbrt},
	"round":    {[]byte{f64}, []byte{f64}, emitMathRound},
	"isInf":    {[]byte{f64}, []byte{i32}, emitMathIsInf},
	"isFinite": {[]byte{f64}, []byte{i32}, emitMathIsFinite},
	// Phase 3: special functions
	"erf":    {[]byte{f64}, []byte{f64}, emitMathErf},
	"erfc":   {[]byte{f64}, []byte{f64}, emitMathErfc},
	"lgamma": {[]byte{f64}, []byte{f64}, emitMathLgamma},
}

func (c *gen) mathCall(name string, m mathWasmSpec) {
	c.callIdx(c.helper("math:"+name, m.params, m.results, m.body))
}

// Compact math emitter helpers (preserve exact IEEE 754 operation order).
func (h *gen) callIdx(idx int)                       { h.op(opCall); h.u(idx) }
func (h *gen) bin(a, b int, op byte)                 { h.get(a); h.get(b); h.op(op) }
func (h *gen) fop(x int, c float64, op byte)         { h.get(x); h.f64c(c); h.op(op) }
func (h *gen) iop(x int, c int64, op byte)           { h.get(x); h.i64c(c); h.op(op) }
func (h *gen) setBin(dst, a, b int, op byte)         { h.bin(a, b, op); h.set(dst) }
func (h *gen) setFop(dst, x int, c float64, op byte) { h.fop(x, c, op); h.set(dst) }
func (h *gen) setIop(dst, x int, c int64, op byte)   { h.iop(x, c, op); h.set(dst) }
func (h *gen) isNaN(x int)                           { h.bin(x, x, opF64Ne) }

func (h *gen) takeAbsSign(x, sign int) {
	h.fop(x, 0, opF64Lt)
	h.open(opIf, blockVoid)
	h.get(x)
	h.op(opF64Neg)
	h.set(x)
	h.i32c(1)
	h.set(sign)
	h.end()
}

func (h *gen) retIf(cond, val func()) {
	cond()
	h.open(opIf, blockVoid)
	val()
	h.op(opReturn)
	h.end()
}

// horner evaluates ((c[0]*x + c[1])*x + ... + c[n-1]) using local x.
func (h *gen) horner(x int, coefs ...float64) {
	h.f64c(coefs[0])
	for _, c := range coefs[1:] {
		h.get(x)
		h.op(opF64Mul)
		h.f64c(c)
		h.op(opF64Add)
	}
}

// hornerMonic evaluates ((x + c[0])*x + c[1])*x + ... + c[n-1] using local x.
func (h *gen) hornerMonic(x int, coefs ...float64) {
	h.get(x)
	for i, c := range coefs {
		h.f64c(c)
		h.op(opF64Add)
		if i+1 < len(coefs) {
			h.get(x)
			h.op(opF64Mul)
		}
	}
}

// negateIf negates top-of-stack f64 (stored into tmp) iff i32 sign != 0.
func (h *gen) negateIf(tmp, sign int) {
	h.tee(tmp)
	h.op(opF64Neg)
	h.get(tmp)
	h.get(sign)
	h.op(opSelect)
}

// emitIsNonFinite pushes i32 1 iff x is NaN or ±Inf (exponent bits == 0x7ff).
func emitIsNonFinite(h *gen, x int) {
	h.get(x)
	h.op(opI64Reinterpret)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(0x7ff)
	h.op(opI64And)
	h.i64c(0x7ff)
	h.op(opI64Eq)
}

// emitIsInf pushes i32 1 iff x is +Inf or -Inf.
func emitIsInf(h *gen, x int) {
	h.get(x)
	h.op(opI64Reinterpret)
	h.i64c(0x7fffffffffffffff)
	h.op(opI64And)
	h.i64c(0x7ff0000000000000)
	h.op(opI64Eq)
}

func emitMathIsInf(h *gen)    { emitIsInf(h, 0) }
func emitMathIsFinite(h *gen) { emitIsNonFinite(h, 0); h.op(opI32Eqz) }
func emitMathCopysign(h *gen) { h.bin(0, 1, opF64Copysign) }

// emitFrexp implements Go math.Frexp(f) -> (frac f64, exp i64).
func emitFrexp(h *gen) {
	const f = 0
	const smallestNormal = 2.22507385850720138309e-308
	exp, bits := h.local(i64), h.local(i64)

	h.retIf(func() { h.fop(f, 0, opF64Eq); emitIsNonFinite(h, f); h.op(opI32Or) },
		func() { h.get(f); h.i64c(0) })

	h.get(f)
	h.op(opF64Abs)
	h.f64c(smallestNormal)
	h.op(opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(f, 1<<52, opF64Mul)
	h.set(f)
	h.i64c(-52)
	h.set(exp)
	h.end()

	h.get(f)
	h.op(opI64Reinterpret)
	h.tee(bits)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(0x7ff)
	h.op(opI64And)
	h.i64c(1022)
	h.op(opI64Sub)
	h.get(exp)
	h.op(opI64Add)
	h.set(exp)

	h.iop(bits, ^int64(0x7ff<<52), opI64And)
	h.i64c(1022 << 52)
	h.op(opI64Or, opF64Reinterpret)
	h.get(exp)
}

// emitLdexp implements Go math.Ldexp(frac f64, exp i64) -> f64.
func emitLdexp(h *gen) {
	const frac, exp = 0, 1
	const smallestNormal = 2.22507385850720138309e-308
	bits, m := h.local(i64), h.local(f64)

	h.retIf(func() { h.fop(frac, 0, opF64Eq); emitIsNonFinite(h, frac); h.op(opI32Or) },
		func() { h.get(frac) })

	h.get(frac)
	h.op(opF64Abs)
	h.f64c(smallestNormal)
	h.op(opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(frac, 1<<52, opF64Mul)
	h.set(frac)
	h.iop(exp, -52, opI64Add)
	h.set(exp)
	h.end()

	h.get(frac)
	h.op(opI64Reinterpret)
	h.tee(bits)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(0x7ff)
	h.op(opI64And)
	h.i64c(1023)
	h.op(opI64Sub)
	h.get(exp)
	h.op(opI64Add)
	h.set(exp)

	h.retIf(func() { h.iop(exp, -1075, opI64LtS) }, func() { h.f64c(0); h.get(frac); h.op(opF64Copysign) })
	h.retIf(func() { h.iop(exp, 1023, opI64GtS) }, func() { h.f64c(math.Inf(1)); h.get(frac); h.op(opF64Copysign) })

	h.f64c(1)
	h.set(m)
	h.iop(exp, -1022, opI64LtS)
	h.open(opIf, blockVoid)
	h.iop(exp, 53, opI64Add)
	h.set(exp)
	h.f64c(1.0 / (1 << 53))
	h.set(m)
	h.end()

	h.get(m)
	h.iop(bits, ^int64(0x7ff<<52), opI64And)
	h.iop(exp, 1023, opI64Add)
	h.i64c(52)
	h.op(opI64Shl, opI64Or, opF64Reinterpret, opF64Mul)
}

// emitMathRound implements Go math.Round (round half away from zero).
func emitMathRound(h *gen) {
	const x = 0
	bits, e := h.local(i64), h.local(i64)

	h.get(x)
	h.op(opI64Reinterpret)
	h.tee(bits)
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(0x7ff)
	h.op(opI64And)
	h.tee(e)
	h.i64c(1023)
	h.op(opI64LtU)
	h.open(opIf, blockVoid)
	h.iop(bits, -1<<63, opI64And)
	h.set(bits)
	h.iop(e, 1022, opI64Eq)
	h.open(opIf, blockVoid)
	h.iop(bits, 0x3ff0000000000000, opI64Or)
	h.set(bits)
	h.end()
	h.op(opElse)
	h.iop(e, 1023+52, opI64LtU)
	h.open(opIf, blockVoid)
	h.iop(e, 1023, opI64Sub)
	h.set(e)
	h.get(bits)
	h.i64c(1 << 51)
	h.get(e)
	h.op(opI64ShrU, opI64Add)
	h.i64c((1 << 52) - 1)
	h.get(e)
	h.op(opI64ShrU)
	h.i64c(-1)
	h.op(opI64Xor, opI64And)
	h.set(bits)
	h.end()
	h.end()
	h.get(bits)
	h.op(opF64Reinterpret)
}

// emitMathHypot implements internal/mathx.Hypot.
func emitMathHypot(h *gen) {
	const p, q = 0, 1
	tmp := h.local(f64)
	h.get(p)
	h.op(opF64Abs)
	h.set(p)
	h.get(q)
	h.op(opF64Abs)
	h.set(q)

	h.retIf(func() { h.fop(p, math.Inf(1), opF64Eq); h.fop(q, math.Inf(1), opF64Eq); h.op(opI32Or) },
		func() { h.f64c(math.Inf(1)) })
	h.retIf(func() { h.isNaN(p); h.isNaN(q); h.op(opI32Or) }, func() { h.f64c(math.NaN()) })

	h.bin(p, q, opF64Lt)
	h.open(opIf, blockVoid)
	h.get(p)
	h.set(tmp)
	h.get(q)
	h.set(p)
	h.get(tmp)
	h.set(q)
	h.end()
	h.retIf(func() { h.fop(p, 0, opF64Eq) }, func() { h.f64c(0) })

	h.bin(q, p, opF64Div)
	h.tee(q)
	h.get(q)
	h.op(opF64Mul)
	h.f64c(1)
	h.op(opF64Add, opF64Sqrt)
	h.get(p)
	h.op(opF64Mul)
}

// emitMathCbrt implements internal/mathx.Cbrt.
func emitMathCbrt(h *gen) {
	const (
		b1             = int64(715094163) << 32
		b2             = int64(696219795) << 32
		cC             = 5.42857142857142815906e-01
		cD             = -7.05306122448979611050e-01
		cE             = 1.41428571428571436819e+00
		cF             = 1.60714285714285720630e+00
		cG             = 3.57142857142857150787e-01
		smallestNormal = 2.22507385850720138309e-308
	)
	const x = 0
	sign := h.local(i32)
	t, r, s := h.local(f64), h.local(f64), h.local(f64)

	h.retIf(func() { h.fop(x, 0, opF64Eq); emitIsNonFinite(h, x); h.op(opI32Or) }, func() { h.get(x) })
	h.takeAbsSign(x, sign)

	h.fop(x, smallestNormal, opF64Lt)
	h.open(opIf, f64)
	h.fop(x, 1<<54, opF64Mul)
	h.op(opI64Reinterpret)
	h.i64c(3)
	h.op(opI64DivU)
	h.i64c(b2)
	h.op(opI64Add, opF64Reinterpret, opElse)
	h.get(x)
	h.op(opI64Reinterpret)
	h.i64c(3)
	h.op(opI64DivU)
	h.i64c(b1)
	h.op(opI64Add, opF64Reinterpret)
	h.end()
	h.set(t)

	h.bin(t, t, opF64Mul)
	h.get(x)
	h.op(opF64Div)
	h.get(t)
	h.op(opF64Mul)
	h.f64c(cC)
	h.op(opF64Add)
	h.set(s)

	h.get(t)
	h.f64c(cG)
	h.f64c(cF)
	h.fop(s, cE, opF64Add)
	h.f64c(cD)
	h.get(s)
	h.op(opF64Div, opF64Add, opF64Div, opF64Add, opF64Mul, opI64Reinterpret)
	h.i64c(^int64(0x3fffffff))
	h.op(opI64And)
	h.i64c(1 << 30)
	h.op(opI64Add, opF64Reinterpret)
	h.tee(t)

	h.get(t)
	h.op(opF64Mul)
	h.set(s)
	h.bin(x, s, opF64Div)
	h.set(r)
	h.bin(r, t, opF64Sub)
	h.bin(t, t, opF64Add)
	h.get(r)
	h.op(opF64Add, opF64Div)
	h.set(r)
	h.get(t)
	h.bin(t, r, opF64Mul)
	h.op(opF64Add)
	h.negateIf(t, sign)
}

// emitMathExp implements internal/mathx.Exp (go1.26.6 src/math/exp.go + ldexp.go).
func emitMathExp(h *gen) {
	const (
		ln2Hi     = 6.93147180369123816490e-01
		ln2Lo     = 1.90821492927058770002e-10
		log2e     = 1.44269504088896338700e+00
		overflow  = 7.09782712893383973096e+02
		underflow = -7.45133219101941108420e+02
		nearZero  = 1.0 / (1 << 28)

		p1 = 1.66666666666666657415e-01
		p2 = -2.77777777770155933842e-03
		p3 = 6.61375632143793436117e-05
		p4 = -1.65339022054652515390e-06
		p5 = 4.13813679705723846039e-08
	)

	const x = 0
	k := h.local(i64)
	kf := h.local(f64)
	hi := h.local(f64)
	lo := h.local(f64)
	r := h.local(f64)
	t := h.local(f64)
	c := h.local(f64)
	xb := h.local(i64)
	biased := h.local(i64)

	// Fast-path bounds check: !(underflow <= x && x <= overflow) catches NaN, ±Inf,
	// overflow, and underflow in a single branch on the hot path.
	h.get(x)
	h.f64c(underflow)
	h.op(opF64Ge)
	h.get(x)
	h.f64c(overflow)
	h.op(opF64Gt, opI32Eqz, opI32And, opI32Eqz)
	h.open(opIf, blockVoid)
	// Slow path: NaN -> x, x > overflow -> +Inf, x < underflow -> 0.
	h.get(x)
	h.get(x)
	h.op(opF64Ne)
	h.open(opIf, blockVoid)
	h.get(x)
	h.op(opReturn)
	h.end()
	h.get(x)
	h.f64c(overflow)
	h.op(opF64Gt)
	h.open(opIf, blockVoid)
	h.f64c(math.Inf(1))
	h.op(opReturn)
	h.end()
	h.f64c(0)
	h.op(opReturn)
	h.end()

	// if |x| < nearZero { return 1 + x } (x is finite here)
	h.get(x)
	h.op(opF64Abs)
	h.f64c(nearZero)
	h.op(opF64Lt)
	h.open(opIf, blockVoid)
	h.f64c(1)
	h.get(x)
	h.op(opF64Add, opReturn)
	h.end()

	// k = int(log2e*x + select(-0.5, 0.5, x < 0)); x is nonzero and in [underflow, overflow]
	h.f64c(log2e)
	h.get(x)
	h.op(opF64Mul)
	h.f64c(-0.5)
	h.f64c(0.5)
	h.get(x)
	h.f64c(0)
	h.op(opF64Lt, opSelect, opF64Add, opSatPrefix, satI64F64S)
	h.tee(k)
	h.op(opF64ConvertI64S)
	h.set(kf)

	// hi = x - kf*ln2Hi; lo = kf*ln2Lo; r = hi - lo; t = r * r
	h.get(x)
	h.get(kf)
	h.f64c(ln2Hi)
	h.op(opF64Mul, opF64Sub)
	h.tee(hi)
	h.get(kf)
	h.f64c(ln2Lo)
	h.op(opF64Mul)
	h.tee(lo)
	h.op(opF64Sub)
	h.tee(r)
	h.get(r)
	h.op(opF64Mul)
	h.set(t)

	// c = r - t*((((t*p5 + p4)*t + p3)*t + p2)*t + p1)
	h.get(r)
	h.get(t)
	h.get(t)
	h.f64c(p5)
	h.op(opF64Mul)
	h.f64c(p4)
	h.op(opF64Add)
	h.get(t)
	h.op(opF64Mul)
	h.f64c(p3)
	h.op(opF64Add)
	h.get(t)
	h.op(opF64Mul)
	h.f64c(p2)
	h.op(opF64Add)
	h.get(t)
	h.op(opF64Mul)
	h.f64c(p1)
	h.op(opF64Add, opF64Mul, opF64Sub)
	h.set(c)

	// y = 1 - ((lo - (r*c)/(2-c)) - hi); xb = Float64bits(y)
	// y is positive normal in ~[0.707, 1.415], so its biased exponent is 1022 or 1023.
	h.f64c(1)
	h.get(lo)
	h.get(r)
	h.get(c)
	h.op(opF64Mul)
	h.f64c(2)
	h.get(c)
	h.op(opF64Sub, opF64Div, opF64Sub)
	h.get(hi)
	h.op(opF64Sub, opF64Sub, opI64Reinterpret)
	h.tee(xb)

	// newBiased = ((xb >> 52) & 0x7ff) + k.
	// Fast path: 1 <= newBiased <= 2046 (uint(newBiased - 1) < 2046) — just add k<<52.
	h.i64c(52)
	h.op(opI64ShrU)
	h.i64c(0x7ff)
	h.op(opI64And)
	h.get(k)
	h.op(opI64Add)
	h.tee(biased)
	h.i64c(1)
	h.op(opI64Sub)
	h.i64c(2046)
	h.op(opI64LtU)
	h.open(opIf, f64)
	h.get(xb)
	h.get(k)
	h.i64c(52)
	h.op(opI64Shl, opI64Add, opF64Reinterpret, opElse)
	// Slow path (subnormal, underflow, or overflow): exact match to math.ldexp.
	// exp = biased - 1023; exp < -1075 <=> biased < -52; exp > 1023 <=> biased > 2046.
	h.get(biased)
	h.i64c(-52)
	h.op(opI64LtS)
	h.open(opIf, f64)
	h.f64c(0)
	h.op(opElse)
	h.get(biased)
	h.i64c(2046)
	h.op(opI64GtS)
	h.open(opIf, f64)
	h.f64c(math.Inf(1))
	h.op(opElse)
	// Subnormal: biased in [-52, 0] -> add 53 so biased+53 in [1, 53], scale by 2^-53.
	h.f64c(1.0 / (1 << 53))
	h.get(xb)
	h.i64c(^int64(0x7ff << 52))
	h.op(opI64And)
	h.get(biased)
	h.i64c(53)
	h.op(opI64Add)
	h.i64c(52)
	h.op(opI64Shl, opI64Or, opF64Reinterpret, opF64Mul)
	h.end()
	h.end()
	h.end()
}

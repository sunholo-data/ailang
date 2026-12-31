package kernel

import "math"

// In-module WebAssembly implementations of erf, erfc, and lgamma
// (internal/mathx/special.go, go1.26.12 BSD, derived from FreeBSD libm msun).

const (
	erfErx  = 8.45062911510467529297e-01  // 0x3FEB0AC160000000
	erfEfx  = 1.28379167095512586316e-01  // 0x3FC06EBA8214DB69
	erfEfx8 = 1.02703333676410069053e+00  // 0x3FF06EBA8214DB69
	erfPP0  = 1.28379167095512558561e-01  // 0x3FC06EBA8214DB68
	erfPP1  = -3.25042107247001499370e-01 // 0xBFD4CD7D691CB913
	erfPP2  = -2.84817495755985104766e-02 // 0xBF9D2A51DBD7194F
	erfPP3  = -5.77027029648944159157e-03 // 0xBF77A291236668E4
	erfPP4  = -2.37630166566501626084e-05 // 0xBEF8EAD6120016AC
	erfQQ1  = 3.97917223959155352819e-01  // 0x3FD97779CDDADC09
	erfQQ2  = 6.50222499887672944485e-02  // 0x3FB0A54C5536CEBA
	erfQQ3  = 5.08130628187576562776e-03  // 0x3F74D022C4D36B0F
	erfQQ4  = 1.32494738004321644526e-04  // 0x3F215DC9221C1A10
	erfQQ5  = -3.96022827877536812320e-06 // 0xBED09C4342A26120
	erfPA0  = -2.36211856075265944077e-03 // 0xBF6359B8BEF77538
	erfPA1  = 4.14856118683748331666e-01  // 0x3FDA8D00AD92B34D
	erfPA2  = -3.72207876035701323847e-01 // 0xBFD7D240FBB8C3F1
	erfPA3  = 3.18346619901161753674e-01  // 0x3FD45FCA805120E4
	erfPA4  = -1.10894694282396677476e-01 // 0xBFBC63983D3E28EC
	erfPA5  = 3.54783043256182359371e-02  // 0x3FA22A36599795EB
	erfPA6  = -2.16637559486879084300e-03 // 0xBF61BF380A96073F
	erfQA1  = 1.06420880400844228286e-01  // 0x3FBB3E6618EEE323
	erfQA2  = 5.40397917702171048937e-01  // 0x3FE14AF092EB6F33
	erfQA3  = 7.18286544141962662868e-02  // 0x3FB2635CD99FE9A7
	erfQA4  = 1.26171219808761642112e-01  // 0x3FC02660E763351F
	erfQA5  = 1.36370839120290507362e-02  // 0x3F8BEDC26B51DD1C
	erfQA6  = 1.19844998467991074170e-02  // 0x3F888B545735151D
	erfRA0  = -9.86494403484714822705e-03 // 0xBF843412600D6435
	erfRA1  = -6.93858572707181764372e-01 // 0xBFE63416E4BA7360
	erfRA2  = -1.05586262253232909814e+01 // 0xC0251E0441B0E726
	erfRA3  = -6.23753324503260060396e+01 // 0xC04F300AE4CBA38D
	erfRA4  = -1.62396669462573470355e+02 // 0xC0644CB184282266
	erfRA5  = -1.84605092906711035994e+02 // 0xC067135CEBCCABB2
	erfRA6  = -8.12874355063065934246e+01 // 0xC054526557E4D2F2
	erfRA7  = -9.81432934416914548592e+00 // 0xC023A0EFC69AC25C
	erfSA1  = 1.96512716674392571292e+01  // 0x4033A6B9BD707687
	erfSA2  = 1.37657754143519042600e+02  // 0x4061350C526AE721
	erfSA3  = 4.34565877475229228821e+02  // 0x407B290DD58A1A71
	erfSA4  = 6.45387271733267880336e+02  // 0x40842B1921EC2868
	erfSA5  = 4.29008140027567833386e+02  // 0x407AD02157700314
	erfSA6  = 1.08635005541779435134e+02  // 0x405B28A3EE48AE2C
	erfSA7  = 6.57024977031928170135e+00  // 0x401A47EF8E484A93
	erfSA8  = -6.04244152148580987438e-02 // 0xBFAEEFF2EE749A62
	erfRB0  = -9.86494292470009928597e-03 // 0xBF84341239E86F4A
	erfRB1  = -7.99283237680523006574e-01 // 0xBFE993BA70C285DE
	erfRB2  = -1.77579549177547519889e+01 // 0xC031C209555F995A
	erfRB3  = -1.60636384855821916062e+02 // 0xC064145D43C5ED98
	erfRB4  = -6.37566443368389627722e+02 // 0xC083EC881375F228
	erfRB5  = -1.02509513161107724954e+03 // 0xC09004616A2E5992
	erfRB6  = -4.83519191608651397019e+02 // 0xC07E384E9BDC383F
	erfSB1  = 3.03380607434824582924e+01  // 0x403E568B261D5190
	erfSB2  = 3.25792512996573918826e+02  // 0x40745CAE221B9F0A
	erfSB3  = 1.53672958608443695994e+03  // 0x409802EB189D5118
	erfSB4  = 3.19985821950859553908e+03  // 0x40A8FFB7688C246A
	erfSB5  = 2.55305040643316442583e+03  // 0x40A3F219CEDF3BE6
	erfSB6  = 4.74528541206955367215e+02  // 0x407DA874E79FE763
	erfSB7  = -2.24409524465858183362e+01 // 0xC03670E242712D62
)

var (
	lgamA = [...]float64{
		7.72156649015328655494e-02, 3.22467033424113591611e-01, 6.73523010531292681824e-02,
		2.05808084325167332806e-02, 7.38555086081402883957e-03, 2.89051383673415629091e-03,
		1.19270763183362067845e-03, 5.10069792153511336608e-04, 2.20862790713908385557e-04,
		1.08011567247583939954e-04, 2.52144565451257326939e-05, 4.48640949618915160150e-05,
	}
	lgamR = [...]float64{
		1.0, 1.39200533467621045958e+00, 7.21935547567138069525e-01,
		1.71933865632803078993e-01, 1.86459191715652901344e-02, 7.77942496381893596434e-04,
		7.32668430744625636189e-06,
	}
	lgamS = [...]float64{
		-7.72156649015328655494e-02, 2.14982415960608852501e-01, 3.25778796408930981787e-01,
		1.46350472652464452805e-01, 2.66422703033638609560e-02, 1.84028451407337715652e-03,
		3.19475326584100867617e-05,
	}
	lgamT = [...]float64{
		4.83836122723810047042e-01, -1.47587722994593911752e-01, 6.46249402391333854778e-02,
		-3.27885410759859649565e-02, 1.79706750811820387126e-02, -1.03142241298341437450e-02,
		6.10053870246291332635e-03, -3.68452016781138256760e-03, 2.25964780900612472250e-03,
		-1.40346469989232843813e-03, 8.81081882437654011382e-04, -5.38595305356740546715e-04,
		3.15632070903625950361e-04, -3.12754168375120860518e-04, 3.35529192635519073543e-04,
	}
	lgamU = [...]float64{
		-7.72156649015328655494e-02, 6.32827064025093366517e-01, 1.45492250137234768737e+00,
		9.77717527963372745603e-01, 2.28963728064692451092e-01, 1.33810918536787660377e-02,
	}
	lgamV = [...]float64{
		1.0, 2.45597793713041134822e+00, 2.12848976379893395361e+00,
		7.69285150456672783825e-01, 1.04222645593369134254e-01, 3.21709242282423911810e-03,
	}
	lgamW = [...]float64{
		4.18938533204672725052e-01, 8.33333333333329678849e-02, -2.77777777728775536470e-03,
		7.93650558643019558500e-04, -5.95187557450339963135e-04, 8.36339918996282139126e-04,
		-1.63092934096575273989e-03,
	}
)

// emitErfP0Q0 implements internal/mathx.erfP0Q0.
func emitErfP0Q0(h *gen) {
	h.horner(0, erfPP4, erfPP3, erfPP2, erfPP1, erfPP0)
	h.horner(0, erfQQ5, erfQQ4, erfQQ3, erfQQ2, erfQQ1, 1)
	h.op(opF64Div)
}

// emitErfP1Q1 implements internal/mathx.erfP1Q1.
func emitErfP1Q1(h *gen) {
	h.horner(0, erfPA6, erfPA5, erfPA4, erfPA3, erfPA2, erfPA1, erfPA0)
	h.horner(0, erfQA6, erfQA5, erfQA4, erfQA3, erfQA2, erfQA1, 1)
	h.op(opF64Div)
}

// emitErfcRS implements internal/mathx.erfcRS.
func emitErfcRS(h *gen) {
	const x, s = 0, 1
	h.fop(x, 1/0.35, opF64Lt)
	h.open(opIf, f64)
	h.horner(s, erfRA7, erfRA6, erfRA5, erfRA4, erfRA3, erfRA2, erfRA1, erfRA0)
	h.horner(s, erfSA8, erfSA7, erfSA6, erfSA5, erfSA4, erfSA3, erfSA2, erfSA1, 1)
	h.op(opF64Div, opElse)
	h.horner(s, erfRB6, erfRB5, erfRB4, erfRB3, erfRB2, erfRB1, erfRB0)
	h.horner(s, erfSB7, erfSB6, erfSB5, erfSB4, erfSB3, erfSB2, erfSB1, 1)
	h.op(opF64Div)
	h.end()
}

// emitErfcAsymptoticR computes Exp(-z*z - 0.5625) * Exp((z-x)*(z+x) + erfcRS(x, 1/(x*x)))
// where z is x truncated to 20-bit mantissa precision, leaving r on the stack.
func emitErfcAsymptoticR(h *gen, x, rs, z, erfcRSIdx, expIdx int) {
	h.get(x)
	h.f64c(1)
	h.bin(x, x, opF64Mul)
	h.op(opF64Div)
	h.callIdx(erfcRSIdx)
	h.set(rs)

	h.get(x)
	h.op(opI64Reinterpret)
	h.i64c(^int64(0xffffffff))
	h.op(opI64And, opF64Reinterpret)
	h.set(z)

	h.bin(z, z, opF64Mul)
	h.op(opF64Neg)
	h.f64c(0.5625)
	h.op(opF64Sub)
	h.callIdx(expIdx)

	h.bin(z, x, opF64Sub)
	h.bin(z, x, opF64Add)
	h.op(opF64Mul)
	h.get(rs)
	h.op(opF64Add)
	h.callIdx(expIdx)
	h.op(opF64Mul)
}

// emitMathErf implements internal/mathx.Erf.
func emitMathErf(h *gen) {
	const (
		x        = 0
		veryTiny = 2.848094538889218e-306
		small    = 1.0 / (1 << 28)
	)
	p0q0Idx := h.helper("math:erfP0Q0", []byte{f64}, []byte{f64}, emitErfP0Q0)
	p1q1Idx := h.helper("math:erfP1Q1", []byte{f64}, []byte{f64}, emitErfP1Q1)
	rsIdx := h.helper("math:erfcRS", []byte{f64, f64}, []byte{f64}, emitErfcRS)
	expIdx := h.helper("math:exp", []byte{f64}, []byte{f64}, emitMathExp)
	sign := h.local(i32)
	temp, rs, z := h.local(f64), h.local(f64), h.local(f64)

	h.retIf(func() { h.isNaN(x) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(x, math.Inf(1), opF64Eq) }, func() { h.f64c(1) })
	h.retIf(func() { h.fop(x, math.Inf(-1), opF64Eq) }, func() { h.f64c(-1) })

	h.takeAbsSign(x, sign)

	h.fop(x, 0.84375, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(x, small, opF64Lt)
	h.open(opIf, f64)
	h.fop(x, veryTiny, opF64Lt)
	h.open(opIf, f64)
	h.f64c(0.125)
	h.fop(x, 8.0, opF64Mul)
	h.fop(x, erfEfx8, opF64Mul)
	h.op(opF64Add, opF64Mul, opElse)
	h.get(x)
	h.fop(x, erfEfx, opF64Mul)
	h.op(opF64Add)
	h.end()
	h.op(opElse)
	h.get(x)
	h.get(x)
	h.bin(x, x, opF64Mul)
	h.callIdx(p0q0Idx)
	h.op(opF64Mul, opF64Add)
	h.end()
	h.negateIf(temp, sign)
	h.op(opReturn)
	h.end()

	h.fop(x, 1.25, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(x, 1, opF64Sub)
	h.callIdx(p1q1Idx)
	h.set(temp)
	h.get(sign)
	h.open(opIf, f64)
	h.f64c(-erfErx)
	h.get(temp)
	h.op(opF64Sub, opElse)
	h.f64c(erfErx)
	h.get(temp)
	h.op(opF64Add)
	h.end()
	h.op(opReturn)
	h.end()

	h.retIf(func() { h.fop(x, 6, opF64Ge) }, func() {
		h.f64c(-1)
		h.f64c(1)
		h.get(sign)
		h.op(opSelect)
	})

	emitErfcAsymptoticR(h, x, rs, z, rsIdx, expIdx)
	h.get(x)
	h.op(opF64Div)
	h.set(temp)
	h.get(sign)
	h.open(opIf, f64)
	h.fop(temp, 1, opF64Sub)
	h.op(opElse)
	h.f64c(1)
	h.get(temp)
	h.op(opF64Sub)
	h.end()
}

// emitMathErfc implements internal/mathx.Erfc.
func emitMathErfc(h *gen) {
	const (
		x    = 0
		tiny = 1.0 / (1 << 56)
	)
	p0q0Idx := h.helper("math:erfP0Q0", []byte{f64}, []byte{f64}, emitErfP0Q0)
	p1q1Idx := h.helper("math:erfP1Q1", []byte{f64}, []byte{f64}, emitErfP1Q1)
	rsIdx := h.helper("math:erfcRS", []byte{f64, f64}, []byte{f64}, emitErfcRS)
	expIdx := h.helper("math:exp", []byte{f64}, []byte{f64}, emitMathExp)
	sign := h.local(i32)
	temp, y, rs, z := h.local(f64), h.local(f64), h.local(f64), h.local(f64)

	h.retIf(func() { h.isNaN(x) }, func() { h.f64c(math.NaN()) })
	h.retIf(func() { h.fop(x, math.Inf(1), opF64Eq) }, func() { h.f64c(0) })
	h.retIf(func() { h.fop(x, math.Inf(-1), opF64Eq) }, func() { h.f64c(2) })

	h.takeAbsSign(x, sign)

	h.fop(x, 0.84375, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(x, tiny, opF64Lt)
	h.open(opIf, f64)
	h.get(x)
	h.op(opElse)
	h.bin(x, x, opF64Mul)
	h.callIdx(p0q0Idx)
	h.set(y)
	h.fop(x, 0.25, opF64Lt)
	h.open(opIf, f64)
	h.get(x)
	h.bin(x, y, opF64Mul)
	h.op(opF64Add, opElse)
	h.f64c(0.5)
	h.bin(x, y, opF64Mul)
	h.fop(x, 0.5, opF64Sub)
	h.op(opF64Add, opF64Add)
	h.end()
	h.end()
	h.set(temp)
	h.get(sign)
	h.open(opIf, f64)
	h.f64c(1)
	h.get(temp)
	h.op(opF64Add, opElse)
	h.f64c(1)
	h.get(temp)
	h.op(opF64Sub)
	h.end()
	h.op(opReturn)
	h.end()

	h.fop(x, 1.25, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(x, 1, opF64Sub)
	h.callIdx(p1q1Idx)
	h.set(temp)
	h.get(sign)
	h.open(opIf, f64)
	h.f64c(1 + erfErx)
	h.get(temp)
	h.op(opF64Add, opElse)
	h.f64c(1 - erfErx)
	h.get(temp)
	h.op(opF64Sub)
	h.end()
	h.op(opReturn)
	h.end()

	h.fop(x, 28, opF64Lt)
	h.open(opIf, blockVoid)
	h.retIf(func() {
		h.get(sign)
		h.fop(x, 1/0.35, opF64Ge)
		h.op(opI32And)
		h.fop(x, 6, opF64Gt)
		h.op(opI32And)
	}, func() { h.f64c(2) })
	emitErfcAsymptoticR(h, x, rs, z, rsIdx, expIdx)
	h.get(x)
	h.op(opF64Div)
	h.set(temp)
	h.get(sign)
	h.open(opIf, f64)
	h.f64c(2)
	h.get(temp)
	h.op(opF64Sub, opElse)
	h.get(temp)
	h.end()
	h.op(opReturn)
	h.end()

	h.f64c(2)
	h.f64c(0)
	h.get(sign)
	h.op(opSelect)
}

// emitSinPi implements internal/mathx.sinPi for positive finite x.
func emitSinPi(h *gen) {
	const (
		x     = 0
		two52 = 1 << 52
		two53 = 1 << 53
	)
	sinIdx := h.helper("math:sin", []byte{f64}, []byte{f64}, emitMathSin)
	cosIdx := h.helper("math:cos", []byte{f64}, []byte{f64}, emitMathCos)
	z := h.local(f64)
	n := h.local(i64)

	h.retIf(func() { h.fop(x, 0.25, opF64Lt) }, func() {
		h.fop(x, math.Pi, opF64Mul)
		h.callIdx(sinIdx)
		h.op(opF64Neg)
	})

	h.get(x)
	h.op(opF64Floor)
	h.tee(z)
	h.get(x)
	h.op(opF64Ne)
	h.open(opIf, blockVoid)
	// For non-integer x in [0.25, 2^52), x - 2*floor(x*0.5) equals math.Mod(x, 2)
	// with zero rounding error because 2*floor(x*0.5) is an exact even integer <= x.
	h.get(x)
	h.fop(x, 0.5, opF64Mul)
	h.op(opF64Floor)
	h.f64c(2)
	h.op(opF64Mul, opF64Sub)
	h.tee(x)
	h.f64c(4)
	h.op(opF64Mul, opSatPrefix, satI64F64S)
	h.set(n)
	h.op(opElse)
	h.fop(x, two53, opF64Ge)
	h.open(opIf, blockVoid)
	h.f64c(0)
	h.set(x)
	h.i64c(0)
	h.set(n)
	h.op(opElse)
	h.fop(x, two52, opF64Lt)
	h.open(opIf, blockVoid)
	h.setFop(z, x, two52, opF64Add)
	h.end()
	h.get(z)
	h.op(opI64Reinterpret)
	h.i64c(1)
	h.op(opI64And)
	h.tee(n)
	h.op(opF64ConvertI64S)
	h.set(x)
	h.setIop(n, n, 2, opI64Shl)
	h.end()
	h.end()

	// switch n
	h.iop(n, 0, opI64Eq)
	h.open(opIf, f64)
	h.fop(x, math.Pi, opF64Mul)
	h.callIdx(sinIdx)
	h.op(opElse)
	h.iop(n, 2, opI64LeS)
	h.open(opIf, f64)
	h.f64c(math.Pi)
	h.f64c(0.5)
	h.get(x)
	h.op(opF64Sub, opF64Mul)
	h.callIdx(cosIdx)
	h.op(opElse)
	h.iop(n, 4, opI64LeS)
	h.open(opIf, f64)
	h.f64c(math.Pi)
	h.f64c(1)
	h.get(x)
	h.op(opF64Sub, opF64Mul)
	h.callIdx(sinIdx)
	h.op(opElse)
	h.iop(n, 6, opI64LeS)
	h.open(opIf, f64)
	h.f64c(math.Pi)
	h.fop(x, 1.5, opF64Sub)
	h.op(opF64Mul)
	h.callIdx(cosIdx)
	h.op(opF64Neg, opElse)
	h.f64c(math.Pi)
	h.fop(x, 2, opF64Sub)
	h.op(opF64Mul)
	h.callIdx(sinIdx)
	h.end()
	h.end()
	h.end()
	h.end()
	h.op(opF64Neg)
}

// emitMathLgamma implements internal/mathx.Lgamma.
func emitMathLgamma(h *gen) {
	const (
		x     = 0
		ymin  = 1.461632144968362245
		two52 = 1 << 52
		two58 = 1 << 58
		tiny  = 1.0 / (1 << 70)
		tc    = 1.46163214496836224576e+00
		tf    = -1.21486290535849611461e-01
		tt    = -3.63867699703950536541e-18
	)
	logIdx := h.helper("math:log", []byte{f64}, []byte{f64}, emitMathLog)
	sinPiIdx := h.helper("math:sinPi", []byte{f64}, []byte{f64}, emitSinPi)
	neg := h.local(i32)
	iv := h.local(i64)
	nadj, lg, y, z, w, p1, p2, p3, t := h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64), h.local(f64)

	h.retIf(func() { emitIsNonFinite(h, x) }, func() { h.get(x) })
	h.retIf(func() { h.fop(x, 0, opF64Eq) }, func() { h.f64c(math.Inf(1)) })

	h.takeAbsSign(x, neg)
	h.retIf(func() { h.fop(x, tiny, opF64Lt) }, func() {
		h.get(x)
		h.callIdx(logIdx)
		h.op(opF64Neg)
	})

	h.get(neg)
	h.open(opIf, blockVoid)
	h.retIf(func() { h.fop(x, two52, opF64Ge) }, func() { h.f64c(math.Inf(1)) })
	h.get(x)
	h.callIdx(sinPiIdx)
	h.set(t)
	h.retIf(func() { h.fop(t, 0, opF64Eq) }, func() { h.f64c(math.Inf(1)) })
	h.f64c(math.Pi)
	h.bin(t, x, opF64Mul)
	h.op(opF64Abs, opF64Div)
	h.callIdx(logIdx)
	h.set(nadj)
	h.end()

	h.retIf(func() { h.fop(x, 1, opF64Eq); h.fop(x, 2, opF64Eq); h.op(opI32Or) }, func() { h.f64c(0) })

	h.fop(x, 2, opF64Lt)
	h.open(opIf, blockVoid)
	h.fop(x, 0.9, opF64Le)
	h.open(opIf, blockVoid)
	h.get(x)
	h.callIdx(logIdx)
	h.op(opF64Neg)
	h.set(lg)
	h.fop(x, ymin-1+0.27, opF64Ge)
	h.open(opIf, blockVoid)
	h.f64c(1)
	h.get(x)
	h.op(opF64Sub)
	h.set(y)
	h.i64c(0)
	h.set(iv)
	h.op(opElse)
	h.fop(x, ymin-1-0.27, opF64Ge)
	h.open(opIf, blockVoid)
	h.setFop(y, x, tc-1, opF64Sub)
	h.i64c(1)
	h.set(iv)
	h.op(opElse)
	h.get(x)
	h.set(y)
	h.i64c(2)
	h.set(iv)
	h.end()
	h.end()
	h.op(opElse)
	h.f64c(0)
	h.set(lg)
	h.fop(x, ymin+0.27, opF64Ge)
	h.open(opIf, blockVoid)
	h.f64c(2)
	h.get(x)
	h.op(opF64Sub)
	h.set(y)
	h.i64c(0)
	h.set(iv)
	h.op(opElse)
	h.fop(x, ymin-0.27, opF64Ge)
	h.open(opIf, blockVoid)
	h.setFop(y, x, tc, opF64Sub)
	h.i64c(1)
	h.set(iv)
	h.op(opElse)
	h.setFop(y, x, 1, opF64Sub)
	h.i64c(2)
	h.set(iv)
	h.end()
	h.end()
	h.end()

	// switch i (0, 1, 2)
	h.iop(iv, 0, opI64Eq)
	h.open(opIf, blockVoid)
	h.setBin(z, y, y, opF64Mul)
	h.horner(z, lgamA[10], lgamA[8], lgamA[6], lgamA[4], lgamA[2], lgamA[0])
	h.set(p1)
	h.get(z)
	h.horner(z, lgamA[11], lgamA[9], lgamA[7], lgamA[5], lgamA[3], lgamA[1])
	h.op(opF64Mul)
	h.set(p2)
	h.get(lg)
	h.bin(y, p1, opF64Mul)
	h.get(p2)
	h.op(opF64Add)
	h.fop(y, 0.5, opF64Mul)
	h.op(opF64Sub, opF64Add)
	h.set(lg)
	h.op(opElse)
	h.iop(iv, 1, opI64Eq)
	h.open(opIf, blockVoid)
	h.setBin(z, y, y, opF64Mul)
	h.setBin(w, z, y, opF64Mul)
	h.horner(w, lgamT[12], lgamT[9], lgamT[6], lgamT[3], lgamT[0])
	h.set(p1)
	h.horner(w, lgamT[13], lgamT[10], lgamT[7], lgamT[4], lgamT[1])
	h.set(p2)
	h.horner(w, lgamT[14], lgamT[11], lgamT[8], lgamT[5], lgamT[2])
	h.set(p3)
	// lgamma += Tf + (z*p1 - (Tt - w*(p2 + y*p3)))
	h.get(lg)
	h.f64c(tf)
	h.bin(z, p1, opF64Mul)
	h.f64c(tt)
	h.get(w)
	h.get(p2)
	h.bin(y, p3, opF64Mul)
	h.op(opF64Add, opF64Mul, opF64Sub, opF64Sub, opF64Add, opF64Add)
	h.set(lg)
	h.op(opElse)
	// i == 2: lgamma += -0.5*y + (y*U(y))/V(y)
	h.get(lg)
	h.fop(y, -0.5, opF64Mul)
	h.get(y)
	h.horner(y, lgamU[5], lgamU[4], lgamU[3], lgamU[2], lgamU[1], lgamU[0])
	h.op(opF64Mul)
	h.horner(y, lgamV[5], lgamV[4], lgamV[3], lgamV[2], lgamV[1], 1)
	h.op(opF64Div, opF64Add, opF64Add)
	h.set(lg)
	h.end()
	h.end()
	h.op(opElse)

	h.fop(x, 8, opF64Lt)
	h.open(opIf, blockVoid)
	h.get(x)
	h.op(opSatPrefix, satI64F64S)
	h.tee(iv)
	h.op(opF64ConvertI64S)
	h.set(t)
	h.setBin(y, x, t, opF64Sub)
	h.fop(y, 0.5, opF64Mul)
	h.get(y)
	h.horner(y, lgamS[6], lgamS[5], lgamS[4], lgamS[3], lgamS[2], lgamS[1], lgamS[0])
	h.op(opF64Mul)
	h.horner(y, lgamR[6], lgamR[5], lgamR[4], lgamR[3], lgamR[2], lgamR[1], 1)
	h.op(opF64Div, opF64Add)
	h.set(lg)
	h.f64c(1)
	h.set(z)
	h.iop(iv, 3, opI64GeS)
	h.open(opIf, blockVoid)
	for _, step := range []struct {
		minI int64
		add  float64
	}{{7, 6}, {6, 5}, {5, 4}, {4, 3}} {
		h.iop(iv, step.minI, opI64GeS)
		h.open(opIf, blockVoid)
		h.get(z)
		h.fop(y, step.add, opF64Add)
		h.op(opF64Mul)
		h.set(z)
		h.end()
	}
	h.get(z)
	h.fop(y, 2, opF64Add)
	h.op(opF64Mul)
	h.callIdx(logIdx)
	h.get(lg)
	h.op(opF64Add)
	h.set(lg)
	h.end()
	h.op(opElse)

	h.fop(x, two58, opF64Lt)
	h.open(opIf, blockVoid)
	h.get(x)
	h.callIdx(logIdx)
	h.set(t)
	h.f64c(1)
	h.get(x)
	h.op(opF64Div)
	h.tee(z)
	h.get(z)
	h.op(opF64Mul)
	h.set(y)
	h.get(z)
	h.horner(y, lgamW[6], lgamW[5], lgamW[4], lgamW[3], lgamW[2], lgamW[1])
	h.op(opF64Mul)
	h.f64c(lgamW[0])
	h.op(opF64Add)
	h.set(w)
	h.fop(x, 0.5, opF64Sub)
	h.fop(t, 1, opF64Sub)
	h.op(opF64Mul)
	h.get(w)
	h.op(opF64Add)
	h.set(lg)
	h.op(opElse)
	h.get(x)
	h.get(x)
	h.callIdx(logIdx)
	h.f64c(1)
	h.op(opF64Sub, opF64Mul)
	h.set(lg)
	h.end()
	h.end()
	h.end()

	h.get(neg)
	h.open(opIf, f64)
	h.bin(nadj, lg, opF64Sub)
	h.op(opElse)
	h.get(lg)
	h.end()
}

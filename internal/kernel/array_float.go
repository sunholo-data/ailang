package kernel

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// WebAssembly float array kernels for std/array.{sum,dot,argmax,scale,add,sub,mul,axpy,matvec,matmul}.
//
// All operations run directly in linear memory with zero extra host imports.
// WebAssembly 1.0 f64.mul and f64.add are strictly non-fused IEEE-754 ops,
// matching the evaluator's anti-FMA float64(...) barriers bit-for-bit (#1465).
// Length/dimension mismatches and empty argmax trap with trapFault so the VM
// produces the canonical error message.

const (
	opF64Eq  = 0x61
	opF64Ne  = 0x62
	opF64Gt  = 0x64
	opF64Add = 0xa0
	opF64Sub = 0xa1
	opF64Mul = 0xa2
)

// floatArrayArg checks that e evaluates to Array[float] and returns its local.
func (c *gen) floatArrayArg(e stmt.Expr) local {
	l := c.sequence(e)
	if l.t.k != kArray || l.t.elem() != tFloat {
		refuse("expected Array[float], got %s", l.t)
	}
	return l
}

// loadFloatAt pushes float64(base + i*8) where base is an i32 local and i is an i64 local.
func (c *gen) loadFloatAt(base, i int) {
	c.get(base)
	c.get(i)
	c.op(opI32Wrap)
	c.i32c(8)
	c.op(opI32Mul, opI32Add)
	c.op(loadOps[f64], 2, 0)
}

// loadFloatPtr pushes float64(addr) where addr is an i32 local.
func (c *gen) loadFloatPtr(addr int) {
	c.get(addr)
	c.op(loadOps[f64], 2, 0)
}

// storeFloatAdvance writes the f64 on top of the stack to the i32 pointer at
// local at and advances at by 8. Uses a scratch f64 local.
func (c *gen) storeFloatAdvance(at, tmp int) {
	c.set(tmp)
	c.get(at)
	c.get(tmp)
	c.op(storeOps[f64], 2, 0)
	c.get(at)
	c.i32c(8)
	c.op(opI32Add)
	c.set(at)
}

// checkSameLen traps with trapFault if arrays a and b differ in length.
func (c *gen) checkSameLen(a, b local) {
	c.get(a.i + 1)
	c.get(b.i + 1)
	c.op(opI32Ne)
	c.fail(trapFault)
}

// forRange emits a counted loop for i in [start, end) (i64 locals/expr) calling body.
func (c *gen) forRange(i, end int, start int64, body func()) {
	c.f.loops = true
	c.i64c(start)
	c.set(i)
	done := c.open(opBlock, blockVoid)
	top := c.open(opLoop, blockVoid)
	c.poll()
	c.get(i)
	c.get(end)
	c.op(opI64GeS)
	c.br(opBrIf, done)
	body()
	c.get(i)
	c.i64c(1)
	c.op(opI64Add)
	c.set(i)
	c.br(opBr, top)
	c.end()
	c.end()
}

// arrayLenI64 stores uint32 length of l into a fresh i64 local and returns it.
func (c *gen) arrayLenI64(l local) int {
	n := c.local(i64)
	c.get(l.i + 1)
	c.op(opI64ExtendU)
	c.set(n)
	return n
}

// arrayFloatSum compiles std/array.sum(v).
func (c *gen) arrayFloatSum(arg stmt.Expr) *typ {
	a := c.floatArrayArg(arg)
	n := c.arrayLenI64(a)
	i, acc := c.local(i64), c.local(f64)
	c.f64c(0)
	c.set(acc)
	c.forRange(i, n, 0, func() {
		c.get(acc)
		c.loadFloatAt(a.i, i)
		c.op(opF64Add)
		c.set(acc)
	})
	c.get(acc)
	return tFloat
}

// arrayFloatDot compiles std/array.dot(a, b).
func (c *gen) arrayFloatDot(argA, argB stmt.Expr) *typ {
	a := c.floatArrayArg(argA)
	b := c.floatArrayArg(argB)
	c.checkSameLen(a, b)
	n := c.arrayLenI64(a)
	i, acc := c.local(i64), c.local(f64)
	c.f64c(0)
	c.set(acc)
	c.forRange(i, n, 0, func() {
		c.get(acc)
		c.loadFloatAt(a.i, i)
		c.loadFloatAt(b.i, i)
		c.op(opF64Mul, opF64Add)
		c.set(acc)
	})
	c.get(acc)
	return tFloat
}

// arrayFloatArgmax compiles std/array.argmax(v).
func (c *gen) arrayFloatArgmax(arg stmt.Expr) *typ {
	a := c.floatArrayArg(arg)
	c.get(a.i + 1)
	c.op(opI32Eqz)
	c.fail(trapFault)
	n := c.arrayLenI64(a)
	i, best, bestVal, x := c.local(i64), c.local(i64), c.local(f64), c.local(f64)
	c.i64c(0)
	c.set(best)
	c.get(a.i)
	c.op(loadOps[f64], 2, 0)
	c.set(bestVal)
	c.forRange(i, n, 1, func() {
		c.loadFloatAt(a.i, i)
		c.tee(x)
		c.get(bestVal)
		c.op(opF64Gt)
		c.get(bestVal)
		c.get(bestVal)
		c.op(opF64Ne) // bestVal is NaN
		c.get(x)
		c.get(x)
		c.op(opF64Eq) // x is not NaN
		c.op(0x71)    // i32.and
		c.op(0x72)    // i32.or
		c.open(opIf, blockVoid)
		c.get(i)
		c.set(best)
		c.get(x)
		c.set(bestVal)
		c.end()
	})
	c.get(best)
	return tInt
}

// arrayFloatScale compiles std/array.scale(s, v).
func (c *gen) arrayFloatScale(argS, argV stmt.Expr) *typ {
	c.want(argS, tFloat)
	s := c.kept(tFloat)
	v := c.floatArrayArg(argV)
	n := c.arrayLenI64(v)
	at, i, tmp := c.local(i32), c.local(i64), c.local(f64)
	out := c.alloc(n, v.t, at)
	c.forRange(i, n, 0, func() {
		c.get(s.i)
		c.loadFloatAt(v.i, i)
		c.op(opF64Mul)
		c.storeFloatAdvance(at, tmp)
	})
	c.load(out)
	return v.t
}

// arrayFloatBinary compiles std/array.{add,sub,mul}(a, b).
func (c *gen) arrayFloatBinary(argA, argB stmt.Expr, op byte) *typ {
	a := c.floatArrayArg(argA)
	b := c.floatArrayArg(argB)
	c.checkSameLen(a, b)
	n := c.arrayLenI64(a)
	at, i, tmp := c.local(i32), c.local(i64), c.local(f64)
	out := c.alloc(n, a.t, at)
	c.forRange(i, n, 0, func() {
		c.loadFloatAt(a.i, i)
		c.loadFloatAt(b.i, i)
		c.op(op)
		c.storeFloatAdvance(at, tmp)
	})
	c.load(out)
	return a.t
}

// arrayFloatAxpy compiles std/array.axpy(a, x, y).
func (c *gen) arrayFloatAxpy(argA, argX, argY stmt.Expr) *typ {
	c.want(argA, tFloat)
	a := c.kept(tFloat)
	x := c.floatArrayArg(argX)
	y := c.floatArrayArg(argY)
	c.checkSameLen(x, y)
	n := c.arrayLenI64(x)
	at, i, tmp := c.local(i32), c.local(i64), c.local(f64)
	out := c.alloc(n, x.t, at)
	c.forRange(i, n, 0, func() {
		c.loadFloatAt(y.i, i)
		c.get(a.i)
		c.loadFloatAt(x.i, i)
		c.op(opF64Mul, opF64Add)
		c.storeFloatAdvance(at, tmp)
	})
	c.load(out)
	return x.t
}

// checkMatrixDims traps with trapFault if rows < 0, cols < 0, or rows*cols != len(a)
// without risking signed int64 overflow (len(a) in WASM memory is < 2^29).
func (c *gen) checkMatrixDims(rows, cols, lenA int) {
	c.get(rows)
	c.i64c(0)
	c.op(opI64LtS)
	c.get(cols)
	c.i64c(0)
	c.op(opI64LtS, 0x72) // i32.or
	c.fail(trapFault)
	// When both rows > 0 and cols > 0, rows*cols == lenA implies rows <= lenA && cols <= lenA.
	c.get(rows)
	c.i64c(0)
	c.op(opI64GtS)
	c.get(cols)
	c.i64c(0)
	c.op(opI64GtS, 0x71) // i32.and
	c.open(opIf, blockVoid)
	c.get(rows)
	c.get(lenA)
	c.op(opI64GtS)
	c.get(cols)
	c.get(lenA)
	c.op(opI64GtS, 0x72) // i32.or
	c.fail(trapFault)
	c.end()
	c.get(rows)
	c.get(cols)
	c.op(opI64Mul)
	c.get(lenA)
	c.op(0x52) // i64.ne
	c.fail(trapFault)
}

// arrayFloatMatvec compiles std/array.matvec(a, rows, cols, x).
func (c *gen) arrayFloatMatvec(argA, argRows, argCols, argX stmt.Expr) *typ {
	a := c.floatArrayArg(argA)
	c.want(argRows, tInt)
	rows := c.kept(tInt).i
	c.want(argCols, tInt)
	cols := c.kept(tInt).i
	x := c.floatArrayArg(argX)
	lenA := c.arrayLenI64(a)
	lenX := c.arrayLenI64(x)
	c.checkMatrixDims(rows, cols, lenA)
	c.get(lenX)
	c.get(cols)
	c.op(0x52) // i64.ne
	c.fail(trapFault)

	at, i, j, rowPtr, xPtr, acc, tmp := c.local(i32), c.local(i64), c.local(i64), c.local(i32), c.local(i32), c.local(f64), c.local(f64)
	out := c.alloc(rows, a.t, at)
	c.get(a.i)
	c.set(rowPtr)
	c.forRange(i, rows, 0, func() {
		c.f64c(0)
		c.set(acc)
		c.get(x.i)
		c.set(xPtr)
		c.forRange(j, cols, 0, func() {
			c.get(acc)
			c.loadFloatPtr(rowPtr)
			c.loadFloatPtr(xPtr)
			c.op(opF64Mul, opF64Add)
			c.set(acc)
			c.get(rowPtr)
			c.i32c(8)
			c.op(opI32Add)
			c.set(rowPtr)
			c.get(xPtr)
			c.i32c(8)
			c.op(opI32Add)
			c.set(xPtr)
		})
		c.get(acc)
		c.storeFloatAdvance(at, tmp)
	})
	c.load(out)
	return a.t
}

// arrayFloatMatmul compiles std/array.matmul(a, m, k, b, n).
func (c *gen) arrayFloatMatmul(argA, argM, argK, argB, argN stmt.Expr) *typ {
	a := c.floatArrayArg(argA)
	c.want(argM, tInt)
	m := c.kept(tInt).i
	c.want(argK, tInt)
	k := c.kept(tInt).i
	b := c.floatArrayArg(argB)
	c.want(argN, tInt)
	n := c.kept(tInt).i
	lenA := c.arrayLenI64(a)
	lenB := c.arrayLenI64(b)
	c.checkMatrixDims(m, k, lenA)
	c.checkMatrixDims(k, n, lenB)

	// Guard m*n against i64 overflow before passing to c.alloc.
	outLen := c.local(i64)
	c.get(m)
	c.i64c(0)
	c.op(opI64GtS)
	c.get(n)
	c.i64c(0)
	c.op(opI64GtS, 0x71) // i32.and
	c.open(opIf, blockVoid)
	c.get(m)
	c.i64c(1 << 29)
	c.op(opI64GtS)
	c.get(n)
	c.i64c(1 << 29)
	c.op(opI64GtS, 0x72) // i32.or
	c.fail(trapLimit)
	c.end()
	c.get(m)
	c.get(n)
	c.op(opI64Mul)
	c.set(outLen)

	at, i, j, p := c.local(i32), c.local(i64), c.local(i64), c.local(i64)
	rowBase, bStep, aPtr, bPtr := c.local(i32), c.local(i32), c.local(i32), c.local(i32)
	acc, tmp := c.local(f64), c.local(f64)
	out := c.alloc(outLen, a.t, at)
	c.get(n)
	c.op(opI32Wrap)
	c.i32c(8)
	c.op(opI32Mul)
	c.set(bStep)
	c.get(a.i)
	c.set(rowBase)
	c.forRange(i, m, 0, func() {
		c.forRange(j, n, 0, func() {
			c.f64c(0)
			c.set(acc)
			c.get(rowBase)
			c.set(aPtr)
			c.get(b.i)
			c.get(j)
			c.op(opI32Wrap)
			c.i32c(8)
			c.op(opI32Mul, opI32Add)
			c.set(bPtr)
			c.forRange(p, k, 0, func() {
				c.get(acc)
				c.loadFloatPtr(aPtr)
				c.loadFloatPtr(bPtr)
				c.op(opF64Mul, opF64Add)
				c.set(acc)
				c.get(aPtr)
				c.i32c(8)
				c.op(opI32Add)
				c.set(aPtr)
				c.get(bPtr)
				c.get(bStep)
				c.op(opI32Add)
				c.set(bPtr)
			})
			c.get(acc)
			c.storeFloatAdvance(at, tmp)
		})
		c.get(rowBase)
		c.get(k)
		c.op(opI32Wrap)
		c.i32c(8)
		c.op(opI32Mul, opI32Add)
		c.set(rowBase)
	})
	c.load(out)
	return a.t
}

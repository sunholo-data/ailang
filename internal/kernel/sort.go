package kernel

import "github.com/sunholo-data/ailang/internal/gen/stmt"

// sortBy makes the comparisons that sort.SliceStable makes, which the VM uses,
// with the same outcome of each. So the result is the VM's also where the
// comparator is not a consistent ordering, and a comparator that fails on some
// pair fails in both. The algorithm is Go's (insertion sort of runs of 20, then
// SymMerge); if a later Go changes it, TestKernelSortMatchesVM fails.
//
// What is sorted is the elements' addresses. The comparator is a lambda with
// access to the locals of the function around it, so it cannot be called from a
// helper. Instead the helper sortStep returns at each comparison, with the two
// addresses to compare, and goes on from there when it is called with the answer.
//
// The memory it works in: these words, then n addresses, then room for n more.
const (
	sKind  = iota // sortRuns, or which search of symMerge goes on
	sI            // insertion sort: which element is being inserted,
	sJ            // where it is now,
	sHeld         // its address,
	sStart        // and the run it belongs to
	sEnd
	sBlock // merging: the length of the runs,
	sNext  // where the next two begin,
	sTasks // and how many merges wait in the stack
	sA     // the merge going on: of [a, m) and [m, b)
	sM
	sB
	sLo // its binary search
	sHi
	sStack                 // three words each: a, m and b
	sWords = sStack + 3*40 // a merge splits into halves, so no more than 32 wait
	sAddrs = 4 * sWords    // the offset of the addresses, a multiple of 8
	sRun   = 20            // blockSize in Go's stable
)

const (
	opI32Shl  = 0x74
	opI32ShrU = 0x76
	opI32Xor  = 0x73
)

// What sKind says: which of the three binary searches in symMerge it is.
const (
	sortRuns  = iota
	sortLeft  // where the only element of the left run goes
	sortRight // where the only element of the right run goes
	sortSplit // which parts of the two runs to exchange
)

func (c *gen) sortBy(cmp, list stmt.Expr) *typ {
	f := c.lambda(cmp, 2)
	l := c.sequence(list)
	elem := l.t.elem()
	if elem == tUnknown { // [], or a fold's accumulator before its type is known
		c.load(l)
		return must(c.ts.seq(kList, elem))
	}
	q := c.inMemory(l)
	xa, ya, less := c.local(i32), c.local(i32), c.local(i32)
	body, before := c.region(func() {
		r := c.inline(f, c.env, c.fetchAt(elem, xa), c.fetchAt(elem, ya))
		c.same(tInt, r.t)
		c.get(r.i)
		c.i64c(0)
		c.op(opI64LtS)
		c.set(less)
	}, c.reset)
	at, n, st, mark := c.local(i32), c.local(i64), c.local(i32), c.local(i32)
	out := c.alloc(q.n, must(c.ts.seq(kList, elem)), at)
	c.gget(gHP)
	c.set(mark)
	c.get(q.n)
	c.i64c(sAddrs/8 + 1) // step reads and writes the first address even if n is 0
	c.op(opI64Add)
	c.set(n)
	c.alloc(n, must(c.ts.seq(kList, tInt)), st)
	c.get(st)
	c.get(l.i + 1)
	c.get(l.i)
	c.i32c(elem.stride())
	c.op(opCall)
	c.u(c.sortInit())
	c.i32c(0)
	c.set(less)
	before()

	c.f.loops = true
	done := c.open(opBlock, blockVoid)
	top := c.open(opLoop, blockVoid)
	c.poll()
	c.get(st)
	c.get(l.i + 1)
	c.get(less)
	c.op(opCall)
	c.u(c.sortStep())
	c.set(ya)
	c.tee(xa)
	c.op(opI32Eqz)
	c.br(opBrIf, done)
	c.op(body...)
	c.br(opBr, top)
	c.end()
	c.end()

	i := c.local(i64)
	take, _ := c.aside(func() {
		c.get(st)
		c.load32(sAddrs)
		c.set(xa)
		c.get(st)
		c.i32c(4)
		c.op(opI32Add)
		c.set(st)
		c.put(at, c.fetchAt(elem, xa))
	})
	c.each(q, i, take)
	c.reset(mark)
	c.load(out)
	return out.t
}

// sortInit is the function (state, n, address, stride) that prepares to sort n
// elements from address on.
func (c *gen) sortInit() int {
	return c.helper("sortInit", []byte{i32, i32, i32, i32}, nil, func(c *gen) {
		st, n, addr, stride := 0, 1, 2, 3
		for _, w := range [][2]int{{sKind, sortRuns}, {sI, 0}, {sJ, 0}, {sStart, 0}, {sEnd, sRun}} {
			c.get(st)
			c.i32c(w[1])
			c.store32(4 * w[0])
		}
		c.get(st)
		c.get(addr)
		c.store32(4 * sHeld)
		c.open(opBlock, blockVoid)
		c.open(opLoop, blockVoid)
		c.poll()
		c.get(n)
		c.op(opI32Eqz, opBrIf, 1)
		c.get(st)
		c.get(addr)
		c.store32(sAddrs)
		c.add(st, st, 4)
		c.get(addr)
		c.get(stride)
		c.op(opI32Add)
		c.set(addr)
		c.add(n, n, -1)
		c.op(opBr, 0)
		c.end()
		c.end()
	})
}

// add sets the i32 local to to l + k.
func (c *gen) add(to, l, k int) {
	c.get(l)
	c.i32c(k)
	c.op(opI32Add)
	c.set(to)
}

// sorter writes sortStep. Its fields are locals.
type sorter struct {
	*gen
	st, n, less int
	a, m, b     int
	lo, hi      int
}

func (s *sorter) word(w, to int) { s.get(s.st); s.load32(4 * w); s.set(to) }
func (s *sorter) save(w, l int)  { s.get(s.st); s.get(l); s.store32(4 * w) }
func (s *sorter) saveK(w, k int) { s.get(s.st); s.i32c(k); s.store32(4 * w) }

// addr leaves the address of word l from st on, to use with an offset.
func (s *sorter) addr(l int) {
	s.get(l)
	s.i32c(2)
	s.op(opI32Shl)
	s.get(s.st)
	s.op(opI32Add)
}

// item leaves the address of the element that is at place l now.
func (s *sorter) item(l int) { s.addr(l); s.load32(sAddrs) }

// compare leaves whether x op y.
func (s *sorter) compare(x int, op byte, y int) { s.get(x); s.get(y); s.op(op) }

// when runs then if the i32 on the stack is not 0.
func (s *sorter) when(then func()) {
	s.open(opIf, blockVoid)
	then()
	s.end()
}

func (s *sorter) either(then, other func()) {
	s.open(opIf, blockVoid)
	then()
	s.op(opElse)
	other()
	s.end()
}

// sortStep is the function (state, n, less) that goes on sorting n elements
// until two must be compared. less is the outcome of the comparison before. It
// returns the addresses of the two, or 0 and 0 when the elements are sorted.
func (c *gen) sortStep() int {
	return c.helper("sortStep", []byte{i32, i32, i32}, []byte{i32, i32}, func(c *gen) {
		s := &sorter{gen: c, st: 0, n: 1, less: 2}
		s.a, s.m, s.b, s.lo, s.hi = c.local(i32), c.local(i32), c.local(i32), c.local(i32), c.local(i32)
		kind := c.local(i32)
		s.word(sKind, kind)
		s.get(kind)
		s.either(func() {
			s.search(kind)
			s.compare(s.lo, opI32LtU, s.hi)
			s.when(func() { s.probe(kind) })
			s.finish(kind)
		}, s.insert)
		s.nextMerge(kind)
		s.probe(kind)
	})
}

// insert goes on with the insertion sort of the runs. It returns from sortStep
// at each comparison, and otherwise prepares to merge the runs.
func (s *sorter) insert() {
	i, j, held, end := s.local(i32), s.local(i32), s.local(i32), s.local(i32)
	before := s.local(i32)
	compare := func() { // held with the one before j
		s.save(sJ, j)
		s.get(held)
		s.add(before, j, -1)
		s.item(before)
		s.op(opReturn)
	}
	s.word(sJ, j)
	s.word(sHeld, held)
	s.get(s.less)
	s.when(func() {
		s.add(before, j, -1)
		s.addr(j)
		s.item(before)
		s.store32(sAddrs)
		s.get(before)
		s.set(j)
		s.get(j)
		s.get(s.st)
		s.load32(4 * sStart)
		s.op(opI32GtU)
		s.when(compare)
	})
	s.addr(j)
	s.get(held)
	s.store32(sAddrs)
	s.word(sI, i)
	s.add(i, i, 1)
	s.word(sEnd, end)
	s.compare(i, opI32Eq, end)
	s.when(func() { // the first of a run has nothing before it
		s.save(sStart, i)
		s.add(end, end, sRun)
		s.save(sEnd, end)
		s.add(i, i, 1)
	})
	s.compare(i, opI32LtU, s.n)
	s.when(func() {
		s.save(sI, i)
		s.item(i)
		s.set(held)
		s.save(sHeld, held)
		s.get(i)
		s.set(j)
		compare()
	})
	s.saveK(sBlock, sRun)
	s.saveK(sNext, 0)
	s.saveK(sTasks, 0)
}

// search takes the outcome of the comparison at the middle of lo and hi.
func (s *sorter) search(kind int) {
	mid := s.local(i32)
	s.word(sA, s.a)
	s.word(sM, s.m)
	s.word(sB, s.b)
	s.word(sLo, s.lo)
	s.word(sHi, s.hi)
	s.middle(s.lo, s.hi, mid)
	s.get(s.less)
	s.get(kind)
	s.i32c(sortLeft)
	s.op(opI32Ne, opI32Xor) // the other two ask for "not less"
	s.either(func() { s.add(s.lo, mid, 1) }, func() { s.get(mid); s.set(s.hi) })
}

func (s *sorter) middle(x, y, to int) {
	s.get(x)
	s.get(y)
	s.op(opI32Add)
	s.i32c(1)
	s.op(opI32ShrU)
	s.set(to)
}

// probe returns from sortStep with the two to compare at the middle of lo and hi.
func (s *sorter) probe(kind int) {
	mid := s.local(i32)
	s.save(sLo, s.lo)
	s.save(sHi, s.hi)
	s.middle(s.lo, s.hi, mid)
	is := func(k int) { s.get(kind); s.i32c(k); s.op(opI32Eq) }
	is(sortLeft)
	s.when(func() { s.item(mid); s.item(s.a); s.op(opReturn) })
	is(sortRight)
	s.when(func() { s.item(s.m); s.item(mid); s.op(opReturn) })
	other := s.local(i32) // (a+b)/2 + m - 1 - mid
	s.middle(s.a, s.b, other)
	s.get(other)
	s.get(s.m)
	s.op(opI32Add)
	s.get(mid)
	s.op(opI32Sub)
	s.set(other)
	s.add(other, other, -1)
	s.item(other)
	s.item(mid)
	s.op(opReturn)
}

// finish does what the result of a search, in lo, is for.
func (s *sorter) finish(kind int) {
	mid, end := s.local(i32), s.local(i32)
	s.get(kind)
	s.i32c(sortLeft)
	s.op(opI32Eq)
	s.either(func() { s.rotate(s.a, s.m, s.lo) }, func() {
		s.get(kind)
		s.i32c(sortRight)
		s.op(opI32Eq)
		s.either(func() { s.rotate(s.lo, s.m, s.b) }, func() {
			s.middle(s.a, s.b, mid)
			s.get(mid)
			s.get(s.m)
			s.op(opI32Add)
			s.get(s.lo)
			s.op(opI32Sub)
			s.set(end)
			s.rotate(s.lo, s.m, end)
			s.push(mid, end, s.b)
			s.push(s.a, s.lo, mid)
		})
	})
}

// push notes a merge to do, unless a run is empty.
func (s *sorter) push(a, m, b int) {
	tasks, top := s.local(i32), s.local(i32)
	s.compare(a, opI32LtU, m)
	s.compare(m, opI32LtU, b)
	s.op(0x71) // i32.and
	s.when(func() {
		s.word(sTasks, tasks)
		s.get(tasks)
		s.i32c(3)
		s.op(opI32Mul)
		s.set(top)
		for i, l := range []int{a, m, b} {
			s.addr(top)
			s.get(l)
			s.store32(4 * (sStack + i))
		}
		s.add(tasks, tasks, 1)
		s.save(sTasks, tasks)
	})
}

// nextMerge takes a merge from the stack, or the next two runs, and prepares
// its search. It returns from sortStep when there is none.
func (s *sorter) nextMerge(kind int) {
	tasks, top, block, next, mid := s.local(i32), s.local(i32), s.local(i32), s.local(i32), s.local(i32)
	s.word(sTasks, tasks)
	s.get(tasks)
	s.either(func() {
		s.add(tasks, tasks, -1)
		s.save(sTasks, tasks)
		s.get(tasks)
		s.i32c(3)
		s.op(opI32Mul)
		s.set(top)
		for i, l := range []int{s.a, s.m, s.b} {
			s.addr(top)
			s.load32(4 * (sStack + i))
			s.set(l)
		}
	}, func() {
		s.word(sBlock, block)
		s.word(sNext, next)
		runs := func() { // a is next, m the end of its run
			s.get(next)
			s.set(s.a)
			s.get(next)
			s.get(block)
			s.op(opI32Add)
			s.set(s.m)
		}
		runs()
		s.compare(s.m, opI32GeU, s.n)
		s.when(func() { // no two runs are left: go on with longer ones
			s.compare(block, opI32Add, block)
			s.set(block)
			s.save(sBlock, block)
			s.i32c(0)
			s.set(next)
			runs()
		})
		s.compare(block, opI32GeU, s.n)
		s.when(func() { s.i32c(0); s.i32c(0); s.op(opReturn) })
		s.compare(s.m, opI32Add, block)
		s.set(s.b)
		s.save(sNext, s.b)
		s.get(s.b)
		s.get(s.n)
		s.compare(s.b, opI32LtU, s.n)
		s.op(opSelect)
		s.set(s.b)
	})
	s.save(sA, s.a)
	s.save(sM, s.m)
	s.save(sB, s.b)
	to := func(k int, lo, hi int) {
		s.i32c(k)
		s.set(kind)
		s.get(lo)
		s.set(s.lo)
		s.get(hi)
		s.set(s.hi)
	}
	one := func(x, y int) { s.compare(y, opI32Sub, x); s.i32c(1); s.op(opI32Eq) }
	one(s.a, s.m)
	s.either(func() { to(sortLeft, s.m, s.b) }, func() {
		one(s.m, s.b)
		s.either(func() { to(sortRight, s.a, s.m) }, func() {
			s.middle(s.a, s.b, mid)
			to(sortSplit, s.a, s.m)
			s.compare(s.m, opI32GtU, mid)
			s.when(func() {
				s.compare(mid, opI32Add, s.m)
				s.get(s.b)
				s.op(opI32Sub)
				s.set(s.lo)
				s.get(mid)
				s.set(s.hi)
			})
		})
	})
	s.save(sKind, kind)
}

// rotate exchanges the neighbours [x, m) and [m, y), by way of the room behind
// the addresses, for the shorter of the two.
func (s *sorter) rotate(x, m, y int) {
	s.get(s.st)
	s.get(s.n)
	s.get(x)
	s.get(m)
	s.get(y)
	s.op(opCall)
	s.u(s.rotator())
}

func (c *gen) rotator() int {
	return c.helper("rotate", []byte{i32, i32, i32, i32, i32}, nil, func(c *gen) {
		s := &sorter{gen: c, st: 0, n: 1}
		x, m, y, left, right, to := 2, 3, 4, c.local(i32), c.local(i32), c.local(i32)
		place := func(l int) { s.addr(l); s.i32c(sAddrs); s.op(opI32Add) }
		copyTo := func(dst, src, n int) {
			place(dst)
			place(src)
			s.get(n)
			s.i32c(2)
			s.op(opI32Shl)
			s.op(0xfc, 10, 0, 0) // memory.copy
		}
		s.compare(m, opI32Sub, x)
		s.set(left)
		s.compare(y, opI32Sub, m)
		s.set(right)
		for _, l := range []int{left, right} {
			s.get(l)
			s.op(opI32Eqz)
			s.when(func() { s.op(opReturn) })
		}
		s.compare(x, opI32Add, right) // where the left part goes
		s.set(to)
		s.compare(right, opI32LtU, left)
		s.either(func() {
			copyTo(s.n, m, right)
			copyTo(to, x, left)
			copyTo(x, s.n, right)
		}, func() {
			copyTo(s.n, x, left)
			copyTo(x, m, right)
			copyTo(to, s.n, left)
		})
	})
}

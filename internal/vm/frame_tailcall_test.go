package vm

import (
	"math/rand"
	"testing"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// TestResetForTailCallMatchesZeroAllThenWrite: resetting a frame for a tail
// call must leave every register, up to the slab's capacity, exactly as the
// old sequence did: stash the arguments, zero the whole new slab, write the
// arguments, then the captures (M-VM-QUICK-WINS W4). Random slab sizes cover
// shrinking, growing within capacity, reallocating, and arguments that
// overlap their destination.
func TestResetForTailCallMatchesZeroAllThenWrite(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for iter := 0; iter < 5000; iter++ {
		oldLen := 1 + rng.Intn(20)
		oldCap := oldLen + rng.Intn(6)
		argc := rng.Intn(5)
		if argc > oldLen-1 {
			argc = oldLen - 1
		}
		argStart := 0
		if oldLen-argc > 0 {
			argStart = rng.Intn(oldLen - argc + 1)
		}
		ncaps := rng.Intn(3)
		numRegs := argc + ncaps + rng.Intn(12)
		if numRegs == 0 {
			numRegs = 1
		}

		backing := make([]bytecode.Value, oldCap)
		for i := range backing {
			backing[i] = bytecode.NewInt(int64(1000*iter + i + 1))
		}
		caps := make([]bytecode.Value, ncaps)
		for i := range caps {
			caps[i] = bytecode.NewInt(int64(-1 - i))
		}
		proto := &bytecode.FuncPrototype{Name: "callee", NumParams: uint8(argc), NumRegs: uint8(numRegs)}

		// Reference: the pre-W4 sequence on a copy of the same slab.
		refBacking := make([]bytecode.Value, oldCap) // exact capacity, unlike append
		copy(refBacking, backing)
		ref := &Frame{Regs: refBacking[:oldLen]}
		args := append([]bytecode.Value(nil), ref.Regs[argStart:argStart+argc]...)
		if numRegs > cap(ref.Regs) {
			ref.Regs = make([]bytecode.Value, numRegs)
		} else {
			ref.Regs = ref.Regs[:numRegs]
			for i := range ref.Regs {
				ref.Regs[i] = bytecode.Value{}
			}
		}
		copy(ref.Regs, args)
		for i, c := range caps {
			ref.Regs[argc+i] = c
		}

		got := &Frame{Regs: backing[:oldLen]}
		got.resetForTailCall(proto, argStart, argc, caps)

		if len(got.Regs) != len(ref.Regs) || cap(got.Regs) != cap(ref.Regs) {
			t.Fatalf("iter %d: len/cap %d/%d, want %d/%d", iter, len(got.Regs), cap(got.Regs), len(ref.Regs), cap(ref.Regs))
		}
		g, r := got.Regs[:cap(got.Regs)], ref.Regs[:cap(ref.Regs)]
		for i := range r {
			if g[i] != r[i] {
				t.Fatalf("iter %d (oldLen %d cap %d argStart %d argc %d caps %d numRegs %d): reg %d = %v, want %v",
					iter, oldLen, oldCap, argStart, argc, ncaps, numRegs, i, g[i], r[i])
			}
		}
		if got.Proto != proto || got.IP != 0 {
			t.Fatalf("iter %d: proto/IP not reset", iter)
		}
	}
}

// TST-GRID-04: a released frame must be zero over its whole capacity, whatever
// chain of tail calls ran in it, because acquireFrame hands it out without
// clearing. Every register each function owns is written before the next call.
func TestReleasedFrameIsFullyZeroAfterTailCalls(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	sized := func() *bytecode.FuncPrototype {
		return &bytecode.FuncPrototype{Name: "f", NumRegs: uint8(1 + rng.Intn(40))}
	}
	vm := &VM{MaxStack: 4}
	shrank := 0
	for iter := 0; iter < 5000; iter++ {
		f := vm.acquireFrame(sized(), 0, nil)
		for calls := rng.Intn(5); ; calls-- {
			for i := range f.Regs {
				if f.Regs[i] != (bytecode.Value{}) {
					t.Fatalf("iter %d: register %d arrived as %v", iter, i, f.Regs[i])
				}
				f.Regs[i] = bytecode.NewInt(int64(i + 1))
			}
			if calls <= 0 {
				break
			}
			before := len(f.Regs)
			f.resetForTailCall(sized(), 0, 0, nil)
			if len(f.Regs) < before {
				shrank++
			}
		}
		slab := f.Regs[:cap(f.Regs)]
		vm.releaseFrame(f)
		for i, v := range slab {
			if v != (bytecode.Value{}) {
				t.Fatalf("iter %d: register %d of %d still holds %v after release", iter, i, len(slab), v)
			}
		}
	}
	if shrank == 0 {
		t.Fatal("no tail call shrank the slab; the test exercised nothing")
	}
}

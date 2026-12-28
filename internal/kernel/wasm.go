package kernel

import (
	"encoding/binary"
	"fmt"
	"math"
)

// WebAssembly value types.
const (
	i32 byte = 0x7f
	i64 byte = 0x7e
	f64 byte = 0x7c
)

// The opcodes used in more than one place, or not obvious where they are.
const (
	opUnreachable = 0x00
	opNop         = 0x01
	opBlock       = 0x02
	opLoop        = 0x03
	opIf          = 0x04
	opElse        = 0x05
	opEnd         = 0x0b
	opBr          = 0x0c
	opBrIf        = 0x0d
	opReturn      = 0x0f
	opCall        = 0x10
	opSelect      = 0x1b
	opMemSize     = 0x3f
	opMemGrow     = 0x40
	opI32Eqz      = 0x45
	opI32Eq       = 0x46
	opI32Ne       = 0x47
	opI32GtS      = 0x4a
	opI32LtU      = 0x49
	opI32GtU      = 0x4b
	opI32GeU      = 0x4f
	opI64Eqz      = 0x50
	opI64Eq       = 0x51
	opI64LtS      = 0x53
	opI64GtS      = 0x55
	opI64GtU      = 0x56
	opI64GeS      = 0x59
	opI64GeU      = 0x5a
	opF64Lt       = 0x63
	opF64Ge       = 0x66
	opI32Add      = 0x6a
	opI32Sub      = 0x6b
	opI32Mul      = 0x6c
	opI64Add      = 0x7c
	opI64Sub      = 0x7d
	opI64Mul      = 0x7e
	opI64DivS     = 0x7f
	opI64And      = 0x83
	opI64Xor      = 0x85
	opI64Shl      = 0x86
	opI64ShrS     = 0x87
	opI64ShrU     = 0x88
	opF64Neg      = 0x9a
	opI32Wrap     = 0xa7
	opI64ExtendU  = 0xad // i64.extend_i32_u

	blockVoid = 0x40
)

// buf is WebAssembly being written.
type buf struct{ b []byte }

func (b *buf) op(x ...byte) { b.b = append(b.b, x...) }
func (b *buf) u(n int)      { b.b = binary.AppendUvarint(b.b, uint64(n)) }

// s appends n in signed LEB128, which is not Go's signed varint.
func (b *buf) s(n int64) {
	for {
		c := byte(n & 0x7f)
		n >>= 7
		if (n == 0 && c&0x40 == 0) || (n == -1 && c&0x40 != 0) {
			b.b = append(b.b, c)
			return
		}
		b.b = append(b.b, c|0x80)
	}
}
func (b *buf) i32c(n int)   { b.op(0x41); b.s(int64(n)) }
func (b *buf) i64c(n int64) { b.op(0x42); b.s(n) }
func (b *buf) f64c(x float64) {
	b.op(0x44)
	b.b = binary.LittleEndian.AppendUint64(b.b, math.Float64bits(x))
}
func (b *buf) get(l int)  { b.op(0x20); b.u(l) }
func (b *buf) set(l int)  { b.op(0x21); b.u(l) }
func (b *buf) tee(l int)  { b.op(0x22); b.u(l) }
func (b *buf) gget(g int) { b.op(0x23); b.u(g) }
func (b *buf) gset(g int) { b.op(0x24); b.u(g) }
func (b *buf) name(s string) {
	b.u(len(s))
	b.op([]byte(s)...)
}
func (b *buf) types(ts []byte) {
	b.u(len(ts))
	b.op(ts...)
}
func (b *buf) section(id byte, body buf) {
	b.op(id)
	b.u(len(body.b))
	b.op(body.b...)
}

// The globals of every module.
const (
	gHP     = iota // the first free byte of memory
	gDepth         // live frames, the VM's below this call included
	gLimit         // the most live frames
	gCode          // why the code trapped, see fail
	gSite          // the source line where
	gPinLow        // see pin
	gPinHigh
	gTick  // loop turns and calls so far
	gAlloc // bytes of memory taken so far, see freeReturn
	gDue   // the gAlloc from which a return may free again
	gPaid  // the gAlloc up to which copies by cons are paid for
	gCheap // how much of gTick is comparing elements, see Worthwhile
	nGlobals
)

// Why compiled code trapped.
const (
	trapFault = iota + 1 // the program has an error here, which the VM will report
	trapLimit            // a limit the VM may not have, or not at the same point
	trapStop             // the run's context is done
)

const pageBytes = 1 << 16

// encode writes the module: the host's functions first, then fs. entered says
// which of fs the host may call.
func encode(fs []*fn, hs []*helper, maxPages int) []byte {
	var types, imports, funcs, mem, globals, exports, code buf
	types.u(len(hostFuncs) + len(fs) + len(hs))
	imports.u(len(hostFuncs))
	for i, h := range hostFuncs {
		types.op(0x60)
		types.types(h.params)
		types.types(h.results)
		imports.name("host")
		imports.name(h.name)
		imports.op(0)
		imports.u(i)
	}
	funcs.u(len(fs) + len(hs))
	code.u(len(fs) + len(hs))
	exports.u(len(fs) + nGlobals + 1)
	for i, f := range fs {
		var params []byte
		f.each(func(_, slot int, wasm byte, _ bool) {
			if !f.thin[slot] {
				params = append(params, wasm)
			}
		})
		types.op(0x60)
		types.types(params)
		types.types(f.res.slots)
		funcs.u(len(hostFuncs) + i)
		exports.name(fmt.Sprint("f", i))
		exports.op(0)
		exports.u(len(hostFuncs) + i)
		code.u(len(f.code))
		code.op(f.code...)
	}
	for i, h := range hs {
		types.op(0x60)
		types.types(h.params)
		types.types(h.results)
		funcs.u(len(hostFuncs) + len(fs) + i)
		code.u(len(h.code))
		code.op(h.code...)
	}
	mem.op(1, 1, 1)
	mem.u(maxPages)
	globals.u(nGlobals)
	for g := range nGlobals {
		if g >= gTick {
			globals.op(i64, 1, 0x42, 0, opEnd)
		} else {
			globals.op(i32, 1, 0x41, 0, opEnd)
		}
		exports.name(fmt.Sprint("g", g))
		exports.op(3)
		exports.u(g)
	}
	exports.name("mem")
	exports.op(2, 0)
	out := buf{[]byte("\x00asm\x01\x00\x00\x00")}
	out.section(1, types)
	out.section(2, imports)
	out.section(3, funcs)
	out.section(5, mem)
	out.section(6, globals)
	out.section(7, exports)
	out.section(10, code)
	return out.b
}

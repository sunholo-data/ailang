package kernel

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Outcome says how a call of a compiled function ended.
type Outcome int

const (
	Done    Outcome = iota
	Skipped         // not entered, and never worth entering again
	Fault           // the program has an error in this call
	Limit           // a limit of compiled code, which the program may not have
	Stopped         // the context is done
)

// limitMargin is taken off the recursion limit. The VM pushes a frame for a
// library function that is written in place here, so near the limit only the VM
// knows which call is one too many.
const limitMargin = 8

// maxPages is all that WebAssembly can address, less one page so that the end
// of memory still fits in 32 bits.
const maxPages = 1<<16 - 1

// Options change what Compile makes. The zero value is what programs get.
type Options struct {
	Keep     func(name string) bool // the functions to consider; nil is all
	All      bool                   // enter functions without a loop too
	MaxPages int                    // of memory; 0 is maxPages
	Types    []*bytecode.ADTType    // the image's, for the values compiled code makes; nil makes them anew
}

// Module holds the compiled functions of one program and their memory. One VM
// uses it, from one goroutine at a time.
type Module struct {
	Funcs   map[string]*Func // those worth entering from the VM
	Refused map[string]string
	rt      wazero.Runtime
	mem     api.Memory
	globals [nGlobals]api.MutableGlobal
}

// Func is one compiled function.
type Func struct {
	m      *Module
	f      *fn
	enter  api.Function
	stack  []uint64
	copied uint64 // words moved in and out, see worthwhile
	worked uint64
}

// Available reports why this platform cannot run compiled code, or nil.
var Available = sync.OnceValue(func() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("compiled code is not available on this platform: %v", r)
		}
	}()
	ctx := context.Background()
	return wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler()).Close(ctx)
})

// Explain says for every function of p why it is not compiled, "" if it is.
func Explain(p *stmt.Program) map[string]string {
	fs, why := selectFuncs(p, func(string) bool { return true }, ownTypes(p))
	for _, f := range fs {
		why[f.name] = ""
	}
	return why
}

// Compile compiles what it can of p. A program with nothing to compile gives a
// Module without functions.
func Compile(p *stmt.Program, o Options) (*Module, error) {
	if o.Keep == nil {
		o.Keep = func(string) bool { return true }
	}
	if o.MaxPages == 0 {
		o.MaxPages = maxPages
	}
	adts := ownTypes(p)
	if o.Types != nil {
		adts = func(module, name string) *bytecode.ADTType {
			i := slices.IndexFunc(o.Types, func(t *bytecode.ADTType) bool { return t.Module == module && t.Name == name })
			if i < 0 {
				return nil
			}
			return o.Types[i]
		}
	}
	fs, why := selectFuncs(p, o.Keep, adts)
	m := &Module{Funcs: map[string]*Func{}, Refused: why}
	enter := false
	for _, f := range fs {
		enter = enter || f.heavy || o.All
	}
	if !enter {
		return m, nil
	}
	if err := Available(); err != nil {
		return nil, err
	}
	ctx := context.Background()
	m.rt = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	if err := m.load(ctx, fs, o); err != nil {
		m.Close()
		return nil, fmt.Errorf("compiling %d functions to machine code: %w", len(fs), err)
	}
	return m, nil
}

func (m *Module) load(ctx context.Context, fs []*fn, o Options) error {
	host := m.rt.NewHostModuleBuilder("host")
	for _, h := range hostFuncs {
		host = host.NewFunctionBuilder().WithGoFunction(api.GoFunc(h.call), h.params, h.results).Export(h.name)
	}
	if _, err := host.Instantiate(ctx); err != nil {
		return err
	}
	inst, err := m.rt.Instantiate(ctx, encode(fs, o.MaxPages))
	if err != nil {
		return err
	}
	m.mem = inst.ExportedMemory("mem")
	for g := range m.globals {
		m.globals[g] = inst.ExportedGlobal(fmt.Sprint("g", g)).(api.MutableGlobal)
	}
	for _, f := range fs {
		if f.heavy || o.All {
			width := len(f.res.slots)
			for i, n := 0, 0; i < len(f.params); i++ {
				n += len(f.params[i].slots)
				width = max(width, n)
			}
			m.Funcs[f.name] = &Func{m: m, f: f, enter: inst.ExportedFunction(fmt.Sprint("f", f.idx)), stack: make([]uint64, width)}
		}
	}
	return nil
}

// Close frees the machine code and the memory.
func (m *Module) Close() {
	if m != nil && m.rt != nil {
		_ = m.rt.Close(context.Background())
	}
}

// Call runs the function. depth is the live frames, this call's included, and
// limit the most there may be. The error is the context's for Stopped, and a
// bug in this package if there is one with Fault.
func (f *Func) Call(ctx context.Context, args []bytecode.Value, depth, limit int) (bytecode.Value, Outcome, error) {
	m := f.m
	if limit = min(limit, math.MaxInt32) - limitMargin; depth > limit {
		return bytecode.Value{}, Limit, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	in := entry{m: m, end: 8, stack: f.stack[:0]}
	for i, t := range f.f.params {
		if out := in.add(&args[i], t); out != Done {
			return bytecode.Value{}, out, nil
		}
	}
	m.globals[gHP].Set(uint64(in.end))
	m.globals[gDepth].Set(uint64(depth))
	m.globals[gLimit].Set(uint64(uint32(limit)))
	m.globals[gCode].Set(0)
	before := m.globals[gTick].Get()
	if err := f.enter.CallWithStack(ctx, f.stack); err != nil {
		switch m.globals[gCode].Get() {
		case trapFault:
			return bytecode.Value{}, Fault, nil
		case trapLimit:
			return bytecode.Value{}, Limit, nil
		case trapStop:
			return bytecode.Value{}, Stopped, ctx.Err()
		}
		if strings.Contains(err.Error(), "stack overflow") { // the machine stack, before our own limit
			return bytecode.Value{}, Limit, nil
		}
		return bytecode.Value{}, Fault, fmt.Errorf("internal error in compiled code of %s: %w (set AILANG_COMPILE=off, and please report it)", f.f.name, err)
	}
	v, _ := m.value(f.stack, f.f.res)
	f.copied += in.end / 8
	if f.f.res.seqs > 0 {
		f.copied += uint64(m.globals[gHP].Get()) / 8
	}
	f.worked += m.globals[gTick].Get() - before
	return v, Done, nil
}

// Params is the number of arguments Call wants.
func (f *Func) Params() int { return len(f.f.params) }

// Worthwhile is false once a function has moved far more data than it did work.
// The VM passes a list as a pointer, so a short loop over part of a long list
// is slower here. A call that turns out so is still right, only not repeated.
func (f *Func) Worthwhile() bool { return f.copied < 1<<20+16*f.worked }

// Work is the loop turns and calls so far, of all functions.
func (m *Module) Work() uint64 { return m.globals[gTick].Get() }

// entry puts the arguments of one call in place.
type entry struct {
	m     *Module
	end   uint64 // of the memory used
	stack []uint64
}

// room is n words of memory. They are valid until memory grows again.
func (e *entry) room(n int) ([]uint64, uint64, bool) {
	at := e.end
	if n > maxPages*pageBytes/8 {
		return nil, 0, false
	}
	need := at + uint64(n)*8
	if size := uint64(e.m.mem.Size()); need > size {
		if _, ok := e.m.mem.Grow(uint32((need - size + pageBytes - 1) / pageBytes)); !ok {
			return nil, 0, false
		}
	}
	e.end = need
	b, ok := e.m.mem.Read(uint32(at), uint32(n)*8)
	return words(b), at, ok
}

// words views memory as numbers. Every platform with a wazero compiler is
// little-endian, as WebAssembly is.
func words(b []byte) []uint64 {
	if len(b) == 0 {
		return nil
	}
	return unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(b))), len(b)/8)
}

func (e *entry) add(v *bytecode.Value, t *typ) Outcome {
	switch {
	case t.k == kRec && t.seqs > 0:
		for i := range t.elems {
			p := part(v, t, i)
			if p == nil {
				return Skipped
			}
			if out := e.add(p, t.elems[i]); out != Done {
				return out
			}
		}
		return Done
	case t.isSeq():
		return e.addSeq(v, t)
	}
	st, ok := flatten(e.stack, v, t)
	if !ok {
		return Skipped
	}
	e.stack = st
	return Done
}

func (e *entry) addSeq(v *bytecode.Value, t *typ) Outcome {
	var elems []bytecode.Value
	var packed []uint64
	switch {
	case t.k == kList && v.Tag == bytecode.TagList:
		elems = v.AsList()
	case t.k == kArray && v.Tag == bytecode.TagArray:
		a := v.AsArray()
		switch {
		case a.Ints != nil && t.elem() == tInt:
			packed = unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(a.Ints))), len(a.Ints))
		case a.Floats != nil && t.elem() == tFloat:
			packed = unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(a.Floats))), len(a.Floats))
		case a.Ints != nil || a.Floats != nil:
			return Skipped
		}
		elems = a.Elems
	default:
		return Skipped
	}
	width, n := len(t.elem().slots), len(elems)
	if packed != nil {
		n = len(packed)
	}
	dst, at, ok := e.room(n * width)
	if !ok {
		return Limit
	}
	copy(dst, packed)
	for i := range elems {
		if _, ok := flatten(dst[i*width:i*width:(i+1)*width], &elems[i], t.elem()); !ok {
			return Skipped
		}
	}
	e.stack = append(e.stack, at, uint64(n))
	return Done
}

// part is field i of a record or tuple, or nil if v is not what t says.
func part(v *bytecode.Value, t *typ, i int) *bytecode.Value {
	switch o := v.Obj.(type) {
	case *bytecode.RecordObj:
		if len(o.Fields) == len(t.names) && o.Fields[i].Name == t.names[i] {
			return &o.Fields[i].Value
		}
	case *bytecode.TupleObj:
		if t.isTuple() && len(o.Elems) == len(t.elems) {
			return &o.Elems[i]
		}
	}
	return nil
}

// flatten appends the numbers of v to dst.
func flatten(dst []uint64, v *bytecode.Value, t *typ) ([]uint64, bool) {
	switch t.k {
	case kInt:
		return append(dst, uint64(v.Int)), v.Tag == bytecode.TagInt
	case kFloat:
		return append(dst, uint64(v.Int)), v.Tag == bytecode.TagFloat
	case kBool:
		n := uint64(0)
		if v.Bool {
			n = 1
		}
		return append(dst, n), v.Tag == bytecode.TagBool
	case kADT:
		o, ok := v.Obj.(*bytecode.ADTObj)
		if !ok || o.Type == nil || o.Type.Module != t.adt.value.Module || o.Type.Name != t.adt.value.Name ||
			o.Tag < 0 || o.Tag >= len(t.adt.arity) || len(o.Fields) != t.adt.arity[o.Tag] {
			return dst, false
		}
		dst = append(dst, uint64(o.Tag))
		for i, e := range t.elems {
			if i >= len(o.Fields) {
				dst = append(dst, make([]uint64, len(e.slots))...)
			} else if dst, ok = flatten(dst, &o.Fields[i], e); !ok {
				return dst, false
			}
		}
		return dst, true
	}
	for i, e := range t.elems {
		p := part(v, t, i)
		if p == nil {
			return dst, false
		}
		var ok bool
		if dst, ok = flatten(dst, p, e); !ok {
			return dst, false
		}
	}
	return dst, true
}

// value reads a value of type t off the front of st, and returns the rest.
func (m *Module) value(st []uint64, t *typ) (bytecode.Value, []uint64) {
	switch t.k {
	case kInt:
		return bytecode.NewInt(int64(st[0])), st[1:]
	case kFloat:
		return bytecode.NewFloat(math.Float64frombits(st[0])), st[1:]
	case kBool:
		return bytecode.NewBool(uint32(st[0]) != 0), st[1:]
	case kADT:
		tag := int(uint32(st[0]))
		st = st[1:]
		var vs []bytecode.Value
		for i, e := range t.elems {
			var v bytecode.Value
			if v, st = m.value(st, e); i < t.adt.arity[tag] {
				vs = append(vs, v)
			}
		}
		return bytecode.NewADT(t.adt.value, tag, vs...), st
	case kRec:
		vs := make([]bytecode.Value, len(t.elems))
		for i, e := range t.elems {
			vs[i], st = m.value(st, e)
		}
		if t.isTuple() {
			return bytecode.Value{Tag: bytecode.TagTuple, Obj: &bytecode.TupleObj{Elems: vs}}, st
		}
		fields := make([]bytecode.RecordField, len(vs))
		for i := range vs {
			fields[i] = bytecode.RecordField{Name: t.names[i], Value: vs[i]}
		}
		return bytecode.Value{Tag: bytecode.TagRecord, Obj: &bytecode.RecordObj{Fields: fields}}, st
	}
	n := int(uint32(st[1]))
	b, _ := m.mem.Read(uint32(st[0]), uint32(n*t.elem().stride()))
	src, rest := words(b), st[2:]
	if t.k == kArray && t.elem() == tInt {
		ints := make([]int64, n)
		copy(unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(ints))), n), src)
		return bytecode.NewIntArray(ints), rest
	}
	if t.k == kArray && t.elem() == tFloat {
		floats := make([]float64, n)
		copy(unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(floats))), n), src)
		return bytecode.NewFloatArray(floats), rest
	}
	elems, width := make([]bytecode.Value, n), len(t.elem().slots)
	for i := range elems {
		elems[i], _ = m.value(src[i*width:(i+1)*width], t.elem())
	}
	if t.k == kArray {
		return bytecode.NewArray(elems), rest
	}
	return bytecode.NewWholeList(elems), rest
}

// ownTypes describes p's types when there is no image to take that from.
func ownTypes(p *stmt.Program) func(module, name string) *bytecode.ADTType {
	return func(module, name string) *bytecode.ADTType {
		for _, d := range p.TypeDecls {
			if a, ok := d.Kind.(stmt.ADTDecl); ok && d.Module == module && d.Name == name {
				var ctors []string
				for _, v := range a.Variants {
					ctors = append(ctors, v.Tag)
				}
				return bytecode.NewADTType(module, name, ctors...)
			}
		}
		return nil
	}
}

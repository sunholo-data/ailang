package kernel

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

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

// The VM pushes a frame for a library function that is written in place here, and
// for a function argument. So near the limit only the VM knows which call is one
// too many, and compiled code must reach the limit before it: then the VM does the
// call again. It counts framesInPlace for each function argument around a call,
// which is more than the VM pushes. limitMargin is taken off the limit for those
// that have no call in them, of which at most maxInPlace are nested.
const (
	framesInPlace = 2
	maxInPlace    = 16
	limitMargin   = framesInPlace*maxInPlace + 8
)

// maxPages is all that WebAssembly can address, less one page so that the end
// of memory still fits in 32 bits.
const maxPages = 1<<16 - 1

// Options change what Compile makes. The zero value is what programs get.
type Options struct {
	Keep     func(name string) bool // the functions to consider; nil is all
	All      bool                   // enter functions without a loop too
	MaxPages int                    // of memory; 0 is maxPages
	Stress   bool                   // free at every chance and overwrite what was freed, for tests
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
	strs    []bytecode.Value // the literals, then the strings that came in with this call
	texts   int              // the number of literals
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

// Available reports why this platform cannot run compiled code, or nil. It runs
// a function, because a system may also forbid executable memory.
var Available = sync.OnceValue(func() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("compiled code is not available on this platform: %v", r)
		}
	}()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer rt.Close(ctx)
	inst, err := rt.Instantiate(ctx, probe)
	if err == nil {
		_, err = inst.ExportedFunction("f").Call(ctx)
	}
	if err != nil {
		return fmt.Errorf("compiled code is not available on this system: %w", err)
	}
	return nil
})

// probe is a module with one function, f, that does nothing.
var probe = []byte("\x00asm\x01\x00\x00\x00" + // magic, version
	"\x01\x04\x01\x60\x00\x00" + // types: () -> ()
	"\x03\x02\x01\x00" + // functions: one, of type 0
	"\x07\x05\x01\x01f\x00\x00" + // exports: f
	"\x0a\x04\x01\x02\x00\x0b") // code: no locals, end

// Explain says for every function of p why it is not compiled, "" if it is.
func Explain(p *stmt.Program) map[string]string {
	c := NewCompiler(p, Options{})
	names := slices.Collect(maps.Keys(c.a.decls))
	for _, f := range c.a.choose(names) {
		c.a.why[f.name] = ""
	}
	return c.a.why
}

// Compiler compiles functions of one program when they are asked for. It keeps
// what it learned about a function for the next time.
type Compiler struct {
	a *analysis
	o Options
}

// NewCompiler returns a Compiler for p. It looks at no function yet.
func NewCompiler(p *stmt.Program, o Options) *Compiler {
	if o.MaxPages == 0 {
		o.MaxPages = maxPages
	}
	return &Compiler{analyse(p, o), o}
}

// Worth reports whether Compile would make a function that is worth entering
// from the VM. It makes no machine code.
func (c *Compiler) Worth(name string) bool {
	return slices.ContainsFunc(c.a.choose([]string{name}), func(f *fn) bool {
		return f.name == name && (f.heavy || c.o.All)
	})
}

// Size is how many functions Compile would compile for names.
func (c *Compiler) Size(names []string) int { return len(c.a.choose(names)) }

// Refused is why the functions looked at so far are not compiled.
func (c *Compiler) Refused() map[string]string { return c.a.why }

// Compile compiles what it can of p. A program with nothing to compile gives a
// Module without functions.
func Compile(p *stmt.Program, o Options) (*Module, error) {
	return NewCompiler(p, o).CompileAll()
}

// CompileAll compiles every function that it can.
func (c *Compiler) CompileAll() (*Module, error) {
	return c.Compile(slices.Collect(maps.Keys(c.a.decls)))
}

// Compile compiles those of names that it can, with the functions they call.
func (c *Compiler) Compile(names []string) (*Module, error) {
	fs, o := c.a.choose(names), c.o
	m := &Module{Funcs: map[string]*Func{}, Refused: c.a.why}
	if !slices.ContainsFunc(fs, func(f *fn) bool { return f.heavy || o.All }) {
		return m, nil
	}
	if err := Available(); err != nil {
		return nil, err
	}
	hs := c.a.write(fs, o.Stress)
	m.texts = len(c.a.ts.texts)
	for _, s := range c.a.ts.texts {
		m.strs = append(m.strs, bytecode.NewString(s))
	}
	ctx := context.Background()
	m.rt = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	if err := m.load(ctx, fs, hs.list, o); err != nil {
		m.Close()
		return nil, fmt.Errorf("compiling %d functions to machine code: %w", len(fs), err)
	}
	return m, nil
}

func (m *Module) load(ctx context.Context, fs []*fn, hs []*helper, o Options) error {
	host := m.rt.NewHostModuleBuilder("host")
	for _, h := range hostFuncs {
		call := h.call
		switch h.name {
		case "sameString":
			call = m.sameString
		case "findString":
			call = m.findString
		}
		host = host.NewFunctionBuilder().WithGoFunction(api.GoFunc(call), h.params, h.results).Export(h.name)
	}
	if _, err := host.Instantiate(ctx); err != nil {
		return err
	}
	inst, err := m.rt.Instantiate(ctx, encode(fs, hs, o.MaxPages))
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

// sameString compares two strings by their places in strs.
func (m *Module) sameString(_ context.Context, stack []uint64) {
	a, b := m.strs[stack[0]].AsString(), m.strs[stack[1]].AsString()
	stack[0] = 0
	if a == b {
		stack[0] = 1
	}
}

// findString is whether the list of strings at an address, of a length, has one
// that equals the string at a place in strs. One trip to Go for all of a list is
// what makes contains no slower than on the VM.
func (m *Module) findString(_ context.Context, stack []uint64) {
	want := m.strs[stack[2]].AsString()
	b, _ := m.mem.Read(uint32(stack[0]), uint32(stack[1])*8)
	stack[0] = 0
	for _, place := range words(b) {
		if m.strs[place].AsString() == want {
			stack[0] = 1
			return
		}
	}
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
	defer func() {
		clear(m.strs[m.texts:])
		m.strs = m.strs[:m.texts]
	}()
	in := entry{m: m, end: hdrSize}
	if out := in.lists(args, f.f.params); out != Done {
		return bytecode.Value{}, out, nil
	}
	st := f.stack[:0]
	for i, t := range f.f.params {
		var ok bool
		if st, ok = in.flatten(st, &args[i], t); !ok {
			return bytecode.Value{}, Skipped, nil
		}
	}
	if len(f.f.thin) > 0 {
		n := 0
		for slot, x := range st {
			if !f.f.thin[slot] {
				f.stack[n] = x
				n++
			}
		}
	}
	m.globals[gHP].Set(uint64(in.end))
	m.globals[gPinLow].Set(math.MaxUint32)
	m.globals[gPinHigh].Set(0)
	m.globals[gDepth].Set(uint64(depth))
	m.globals[gLimit].Set(uint64(uint32(limit)))
	m.globals[gCode].Set(0)
	before := m.globals[gTick].Get() - m.globals[gCheap].Get()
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
	res := exit{m: m}
	v, _ := res.value(f.stack, f.f.res)
	f.copied += in.end/8 + res.words
	f.worked += m.globals[gTick].Get() - m.globals[gCheap].Get() - before
	return v, Done, nil
}

// Params is the number of arguments Call wants.
func (f *Func) Params() int { return len(f.f.params) }

// Worthwhile is false once a function has moved far more data than it did work.
// The VM passes a list as a pointer, so a short loop over part of a long list
// is slower here. A call that turns out so is still right, only not repeated.
// Comparing elements is no work in this sense: the VM does it in Go, as fast.
func (f *Func) Worthwhile() bool { return f.copied < 1<<20+16*f.worked }

// Work is the loop turns and calls so far, of all functions.
func (m *Module) Work() uint64 { return m.globals[gTick].Get() }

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

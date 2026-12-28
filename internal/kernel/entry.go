package kernel

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"unsafe"

	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Lists share storage on the VM: a tail, a take or an older accumulator is a
// view of the same elements. Copying each view would make n of them cost n
// squared, so both directions copy storage, once, and then point into it.

// entry puts the arguments of one call in memory.
type entry struct {
	m      *Module
	end    uint64 // of the memory used
	groups []*group
}

// group is all lists or arrays of one type in the arguments.
type group struct {
	t    *typ
	runs []run // by address, once merged
}

// run is storage on the VM: elements, or the numbers of an array of numbers.
type run struct {
	elems  []bytecode.Value
	packed []uint64
	block  uint64 // its place in memory
}

const valueSize = unsafe.Sizeof(bytecode.Value{})

func (r *run) len() int { return len(r.elems) + len(r.packed) }

func (r *run) at() uintptr {
	if r.packed != nil {
		return uintptr(unsafe.Pointer(unsafe.SliceData(r.packed)))
	}
	return uintptr(unsafe.Pointer(unsafe.SliceData(r.elems)))
}

func (r *run) size() uintptr {
	if r.packed != nil {
		return 8
	}
	return valueSize
}

func (r *run) end() uintptr { return r.at() + uintptr(r.len())*r.size() }

// storage is the elements of a list or array, unless v is not what t says.
func storage(v *bytecode.Value, t *typ) (run, bool) {
	switch {
	case t.k == kList && v.Tag == bytecode.TagList:
		return run{elems: v.AsList()}, true
	case t.k == kArray && v.Tag == bytecode.TagArray:
		a := v.AsArray()
		switch {
		case a.Ints != nil && t.elem() == tInt:
			return run{packed: unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(a.Ints))), len(a.Ints))}, true
		case a.Floats != nil && t.elem() == tFloat:
			return run{packed: unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(a.Floats))), len(a.Floats))}, true
		}
		return run{elems: a.Elems}, a.Ints == nil && a.Floats == nil
	}
	return run{}, false
}

func (e *entry) group(t *typ) *group {
	for _, g := range e.groups {
		if g.t == t {
			return g
		}
	}
	g := &group{t: t}
	e.groups = append(e.groups, g)
	return g
}

// nesting is how deep lists lie in a type.
func (t *typ) nesting() int {
	if t.seqs == 0 {
		return 0
	}
	n := 0
	for _, x := range t.elems {
		n = max(n, x.nesting())
	}
	if t.isSeq() {
		n++
	}
	return n
}

// lists copies every list and array in the arguments.
func (e *entry) lists(args []bytecode.Value, params []*typ) Outcome {
	deepest := 0
	for i, t := range params {
		deepest = max(deepest, t.nesting())
		if !e.gather(&args[i], t) {
			return Skipped
		}
	}
	// Outer lists first, so that all lists of a type are known when they merge.
	for d := deepest; d > 1; d-- {
		for i := 0; i < len(e.groups); i++ { // it grows, by lists of less depth
			g := e.groups[i]
			if g.t.nesting() != d {
				continue
			}
			g.merge()
			if g.t.elem().seqs == 0 {
				continue
			}
			for _, r := range g.runs {
				for j := range r.elems {
					if !e.gather(&r.elems[j], g.t.elem()) {
						return Skipped
					}
				}
			}
		}
	}
	for d := 1; d <= deepest; d++ { // inner lists first: the outer hold their places
		for _, g := range e.groups {
			if g.t.nesting() != d {
				continue
			}
			if d == 1 {
				g.merge()
			}
			for i := range g.runs {
				if out := e.place(&g.runs[i], g.t.elem()); out != Done {
					return out
				}
			}
		}
	}
	return Done
}

// gather notes the outermost lists in v.
func (e *entry) gather(v *bytecode.Value, t *typ) bool {
	if t.seqs == 0 {
		return true
	}
	if t.k == kADT {
		o, ok := made(v, t)
		if !ok {
			return false
		}
		for i, place := range t.adt.place[o.Tag] {
			if !e.gather(&o.Fields[i], t.elems[place]) {
				return false
			}
		}
		return true
	}
	if !t.isSeq() {
		for i, x := range t.elems {
			if p := part(v, t, i); p == nil || !e.gather(p, x) {
				return false
			}
		}
		return true
	}
	r, ok := storage(v, t)
	if !ok || r.len() == 0 {
		return ok
	}
	g := e.group(t)
	if n := len(g.runs); n > 0 && g.runs[n-1].at() == r.at() && g.runs[n-1].len() >= r.len() {
		return true
	}
	g.runs = append(g.runs, r)
	return true
}

// merge sorts the runs and joins those that overlap: these are one allocation,
// and all between their ends is elements of the list they were cut from.
func (g *group) merge() {
	if len(g.runs) < 2 {
		return
	}
	slices.SortFunc(g.runs, func(a, b run) int { return cmp.Compare(a.at(), b.at()) })
	out := g.runs[:1]
	for _, r := range g.runs[1:] {
		last := &out[len(out)-1]
		if r.at() >= last.end() {
			out = append(out, r)
		} else if r.end() > last.end() {
			n := int((r.end() - last.at()) / r.size())
			if r.packed != nil {
				last.packed = unsafe.Slice(unsafe.SliceData(last.packed), n)
			} else {
				last.elems = unsafe.Slice(unsafe.SliceData(last.elems), n)
			}
		}
	}
	g.runs = out
}

// place copies r to memory. The lists in its elements are there already.
func (e *entry) place(r *run, t *typ) Outcome {
	width := len(t.slots)
	dst, block, ok := e.room(r.len()*width + hdrSize/8)
	if !ok {
		return Limit
	}
	r.block = block
	at := block + hdrSize
	dst[0], dst[1] = at|e.end<<32, at
	dst = dst[hdrSize/8:]
	copy(dst, r.packed)
	for i := range r.elems {
		if _, ok := e.flatten(dst[i*width:i*width:(i+1)*width], &r.elems[i], t); !ok {
			return Skipped
		}
	}
	return Done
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

// made is v if a constructor of t made it.
func made(v *bytecode.Value, t *typ) (*bytecode.ADTObj, bool) {
	o, ok := v.Obj.(*bytecode.ADTObj)
	return o, ok && o.Type != nil && o.Type.Module == t.adt.value.Module && o.Type.Name == t.adt.value.Name &&
		o.Tag >= 0 && o.Tag < len(t.adt.arity) && len(o.Fields) == t.adt.arity[o.Tag]
}

// flatten appends the numbers of v to dst.
func (e *entry) flatten(dst []uint64, v *bytecode.Value, t *typ) ([]uint64, bool) {
	switch t.k {
	case kList, kArray:
		r, ok := storage(v, t)
		if !ok || r.len() == 0 {
			return append(dst, 0, 0, 0), ok
		}
		runs := e.group(t).runs
		in := &runs[sort.Search(len(runs), func(i int) bool { return runs[i].at() > r.at() })-1]
		first := uint64((r.at() - in.at()) / r.size())
		return append(dst, in.block+hdrSize+first*uint64(t.elem().stride()), uint64(r.len()), in.block), true
	case kInt:
		return append(dst, uint64(v.Int)), v.Tag == bytecode.TagInt
	case kString:
		e.m.strs = append(e.m.strs, *v)
		return append(dst, uint64(len(e.m.strs)-1)), v.Tag == bytecode.TagString
	case kFloat:
		return append(dst, uint64(v.Int)), v.Tag == bytecode.TagFloat
	case kBool:
		n := uint64(0)
		if v.Bool {
			n = 1
		}
		return append(dst, n), v.Tag == bytecode.TagBool
	case kUnit:
		return dst, v.Tag == bytecode.TagUnit
	case kADT:
		o, ok := made(v, t)
		if !ok {
			return dst, false
		}
		dst = append(dst, uint64(o.Tag))
		for k, x := range t.elems {
			i := t.adt.fieldAt(o.Tag, k)
			if i < 0 {
				dst = append(dst, make([]uint64, len(x.slots))...)
			} else if dst, ok = e.flatten(dst, &o.Fields[i], x); !ok {
				return dst, false
			}
		}
		return dst, true
	}
	for i, x := range t.elems {
		p := part(v, t, i)
		if p == nil {
			return dst, false
		}
		var ok bool
		if dst, ok = e.flatten(dst, p, x); !ok {
			return dst, false
		}
	}
	return dst, true
}

// exit makes the VM's value of a result.
type exit struct {
	m      *Module
	words  uint64 // read from memory
	arrays map[listAt]bytecode.Value
	blocks map[blockAt]*copied
}

// listAt says which array in memory a result holds.
type listAt struct {
	at, n uint32
	t     *typ
}

type blockAt struct {
	block uint32
	t     *typ
}

// copied is the part of a block, by address, that was turned into elements.
type copied struct {
	from, to uint32
	elems    []bytecode.Value
}

// value reads a value of type t off the front of st, and returns the rest.
func (x *exit) value(st []uint64, t *typ) (bytecode.Value, []uint64) {
	switch t.k {
	case kInt:
		return bytecode.NewInt(int64(st[0])), st[1:]
	case kString:
		return x.m.strs[st[0]], st[1:]
	case kFloat:
		return bytecode.NewFloat(math.Float64frombits(st[0])), st[1:]
	case kBool:
		return bytecode.NewBool(uint32(st[0]) != 0), st[1:]
	case kADT:
		tag := int(uint32(st[0]))
		st = st[1:]
		vs := make([]bytecode.Value, t.adt.arity[tag])
		for k, e := range t.elems {
			if i := t.adt.fieldAt(tag, k); i >= 0 {
				vs[i], _ = x.value(st, e)
			}
			st = st[len(e.slots):]
		}
		return bytecode.NewADT(t.adt.value, tag, vs...), st
	case kRec:
		vs := make([]bytecode.Value, len(t.elems))
		for i, e := range t.elems {
			vs[i], st = x.value(st, e)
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
	at, n, block := uint32(st[0]), uint32(st[1]), uint32(st[2])
	if t.k == kList {
		return x.list(at, n, block, t), st[3:]
	}
	key := listAt{at, n, t}
	v, ok := x.arrays[key]
	if !ok {
		v = x.array(at, n, t)
		if x.arrays == nil {
			x.arrays = map[listAt]bytecode.Value{}
		}
		x.arrays[key] = v
	}
	return v, st[3:]
}

// list is n elements from at. The first list of a block copies its own elements,
// and one that reaches further copies the block, so no element is copied more
// than twice however many lists share it.
func (x *exit) list(at, n, block uint32, t *typ) bytecode.Value {
	if n == 0 {
		return bytecode.NewWholeList(nil)
	}
	stride := uint32(t.elem().stride())
	to, key := at+n*stride, blockAt{block, t}
	c := x.blocks[key]
	if c == nil {
		c = &copied{from: at, to: to, elems: x.elems(at, n, t.elem())}
		if x.blocks == nil {
			x.blocks = map[blockAt]*copied{}
		}
		x.blocks[key] = c
		return bytecode.NewWholeList(c.elems)
	}
	if at < c.from || to > c.to {
		c.from, _ = x.m.mem.ReadUint32Le(block + hLow)
		c.to, _ = x.m.mem.ReadUint32Le(block + hEnd)
		c.elems = x.elems(c.from, (c.to-c.from)/stride, t.elem())
	}
	i, j := (at-c.from)/stride, (to-c.from)/stride
	return bytecode.NewList(c.elems[i:j:j])
}

func (x *exit) read(at, n uint32, elem *typ) []uint64 {
	x.words += uint64(n) * uint64(len(elem.slots))
	b, _ := x.m.mem.Read(at, n*uint32(elem.stride()))
	return words(b)
}

func (x *exit) elems(at, n uint32, elem *typ) []bytecode.Value {
	src, out, width := x.read(at, n, elem), make([]bytecode.Value, n), len(elem.slots)
	for i := range out {
		out[i], _ = x.value(src[i*width:(i+1)*width], elem)
	}
	return out
}

func (x *exit) array(at, n uint32, t *typ) bytecode.Value {
	switch t.elem() {
	case tInt:
		ints := make([]int64, n)
		copy(unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(ints))), n), x.read(at, n, tInt))
		return bytecode.NewIntArray(ints)
	case tFloat:
		floats := make([]float64, n)
		copy(unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(floats))), n), x.read(at, n, tFloat))
		return bytecode.NewFloatArray(floats)
	}
	return bytecode.NewArray(x.elems(at, n, t.elem()))
}

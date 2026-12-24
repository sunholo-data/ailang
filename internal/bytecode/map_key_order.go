package bytecode

import (
	"cmp"
	"encoding/binary"
	"hash/maphash"
	"math"
	"math/bits"
	"strings"
)

// Hash, equality and order of map keys, taken from the values themselves.
// internal/pcoll defines what they must agree with: two keys are equal when
// their canonical strings are, and sort as those strings sort. The evaluator
// and the tree a map falls back to still use the strings.

// The seed differs in each process, so that nobody can prepare keys that
// collide. No result may depend on it.
var (
	keySeed = maphash.MakeSeed()
	mixSeed = maphash.String(keySeed, "int")
)

func mix(x uint64) uint64 {
	hi, lo := bits.Mul64(x^mixSeed, 0x9e3779b97f4a7c15)
	return hi ^ lo
}

// hashKey hashes a key. ok is false for a value that cannot be a key. The
// caller then asks MapKey for the error.
func hashKey(v *Value) (h uint64, ok bool) {
	switch v.Tag {
	case TagInt:
		return mix(uint64(v.Int)), true
	case TagString:
		return maphash.String(keySeed, v.Obj.(*StringObj).S), true
	case TagBool:
		if v.Bool {
			return mix(1), true
		}
		return mix(2), true
	case TagUnit:
		return mix(3), true
	case TagFloat:
		f := v.Float()
		if math.IsNaN(f) {
			return 0, false
		}
		if f == 0 {
			f = 0 // -0.0 equals 0.0, so it must hash alike
		}
		return mix(math.Float64bits(f)), true
	case TagTuple:
		return hashKeys(4, v.Obj.(*TupleObj).Elems)
	case TagADT:
		a := v.Obj.(*ADTObj)
		return hashKeys(maphash.String(keySeed, a.Ctor()), a.Fields)
	case TagRecord:
		// Field names are left out: the keys of one map have the same ones.
		fields := v.Obj.(*RecordObj).Fields
		h = 5
		for i := range fields {
			e, ok := hashKey(&fields[i].Value)
			if !ok {
				return 0, false
			}
			h = mix(h*31 + e)
		}
		return h, true
	}
	return 0, false
}

func hashKeys(h uint64, vs []Value) (uint64, bool) {
	for i := range vs {
		e, ok := hashKey(&vs[i])
		if !ok {
			return 0, false
		}
		h = mix(h*31 + e)
	}
	return h, true
}

// equalKeys reports whether a and b are the same key.
func equalKeys(a, b *Value) bool {
	if a.Tag == TagInt && b.Tag == TagInt {
		return a.Int == b.Int
	}
	if a.Tag == TagString && b.Tag == TagString {
		return a.Obj.(*StringObj).S == b.Obj.(*StringObj).S
	}
	return compareKeys(a, b) == 0
}

// printAlike tells whether two equal keys are also shown alike. Only 0.0 and
// -0.0 are not, alone or inside another key.
func printAlike(a, b *Value) bool {
	switch a.Tag {
	case TagFloat:
		return a.Int == b.Int // the bits of the number
	case TagTuple:
		return allPrintAlike(a.Obj.(*TupleObj).Elems, b.Obj.(*TupleObj).Elems)
	case TagADT:
		return allPrintAlike(a.Obj.(*ADTObj).Fields, b.Obj.(*ADTObj).Fields)
	case TagRecord:
		x, y := a.Obj.(*RecordObj).Fields, b.Obj.(*RecordObj).Fields
		for i := range x {
			if !printAlike(&x[i].Value, &y[i].Value) {
				return false
			}
		}
	}
	return true
}

func allPrintAlike(a, b []Value) bool {
	for i := range a {
		if !printAlike(&a[i], &b[i]) {
			return false
		}
	}
	return true
}

// kindLetter is the first letter of a canonical string. It orders keys of
// different kinds. A program cannot mix them in one map, a Go caller can.
var kindLetter = [...]byte{
	TagBool: 'b', TagADT: 'c', TagFloat: 'f', TagInt: 'i', TagRecord: 'r',
	TagString: 's', TagTuple: 't', TagUnit: 'u',
}

// compareKeys is strings.Compare of the canonical strings, without them.
func compareKeys(a, b *Value) int {
	if a.Tag != b.Tag {
		return cmp.Compare(kindLetter[a.Tag], kindLetter[b.Tag])
	}
	switch a.Tag {
	case TagInt:
		return compareDecimals(a.Int, b.Int)
	case TagString:
		return strings.Compare(a.Obj.(*StringObj).S, b.Obj.(*StringObj).S)
	case TagBool:
		switch {
		case a.Bool == b.Bool:
			return 0
		case a.Bool:
			return 1
		}
		return -1
	case TagFloat:
		return cmp.Compare(a.Float(), b.Float())
	case TagTuple:
		return compareAll(a.Obj.(*TupleObj).Elems, b.Obj.(*TupleObj).Elems)
	case TagADT:
		x, y := a.Obj.(*ADTObj), b.Obj.(*ADTObj)
		if c := strings.Compare(x.Ctor(), y.Ctor()); c != 0 {
			return c
		}
		return compareAll(x.Fields, y.Fields)
	case TagRecord:
		x, y := a.Obj.(*RecordObj).Fields, b.Obj.(*RecordObj).Fields
		for i := 0; i < len(x) && i < len(y); i++ {
			if c := strings.Compare(x[i].Name, y[i].Name); c != 0 {
				return c
			}
			if c := compareKeys(&x[i].Value, &y[i].Value); c != 0 {
				return c
			}
		}
		return cmp.Compare(len(x), len(y))
	}
	return 0
}

func compareAll(a, b []Value) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if c := compareKeys(&a[i], &b[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// compareDecimals orders ints as their decimal text: -1, -10, -2, 0, 1, 10, 2.
func compareDecimals(a, b int64) int {
	if (a < 0) != (b < 0) {
		return cmp.Compare(a, b) // '-' sorts before every digit
	}
	pa, da := digitsOf(a)
	pb, db := digitsOf(b)
	if c := cmp.Compare(pa, pb); c != 0 {
		return c
	}
	return cmp.Compare(da, db)
}

var pow10 = func() (p [20]uint64) {
	p[0] = 1
	for i := 1; i < len(p); i++ {
		p[i] = p[i-1] * 10
	}
	return p
}()

// digitsOf fills the digits of n, without its sign, up with zeros to 19
// places, and counts them.
func digitsOf(n int64) (filled uint64, count int) {
	u := uint64(n)
	if n < 0 {
		u = -u
	}
	count = 1
	if u > 0 {
		count = (bits.Len64(u) * 1233) >> 12 // log10, exact or one too low
		if u >= pow10[count] {
			count++
		}
	}
	return u * pow10[19-count], count
}

// rankKey is a number that sorts as the key does, as far as 64 bits can tell.
// It never contradicts compareKeys. Equal ranks decide nothing.
func rankKey(v *Value) uint64 {
	kind := strings.IndexByte("bcfirstu", kindLetter[v.Tag])
	return uint64(kind)<<61 | rankInKind(v)>>3
}

func rankInKind(v *Value) uint64 {
	switch v.Tag {
	case TagInt:
		filled, _ := digitsOf(v.Int)
		if v.Int < 0 {
			return filled >> 1
		}
		return filled>>1 | 1<<63
	case TagFloat:
		b := uint64(v.Int)
		switch {
		case v.Float() == 0:
			return 1 << 63
		case b>>63 != 0:
			return ^b
		}
		return b | 1<<63
	case TagString:
		return firstBytes(v.Obj.(*StringObj).S)
	case TagADT:
		return firstBytes(v.Obj.(*ADTObj).Ctor())
	case TagTuple:
		return rankTuple(v.Obj.(*TupleObj).Elems)
	}
	// A record sorts by the name of its first field before that field's value,
	// so the value may not decide here.
	return 0
}

// rankTuple starts with the first element. If that is an int of up to four
// digits, as in a grid, 21 bits hold all of it and the second element follows.
// Without that, sorting the cells of a grid compares nearly every pair in full.
func rankTuple(e []Value) uint64 {
	if len(e) == 0 {
		return 0
	}
	first := rankKey(&e[0])
	if e[0].Tag != TagInt {
		return first
	}
	const short, rest = 4, 1e15 // digits kept, and what stands for the others
	filled, count := digitsOf(e[0].Int)
	r := first>>60<<17 | filled/rest<<3 | uint64(min(count, short+1)) // kind and sign, digits, how many
	switch {
	case count > short:
		return r<<43 | filled%rest>>7
	case len(e) > 1:
		return r<<43 | rankKey(&e[1])>>21
	}
	return r << 43
}

func firstBytes(s string) uint64 {
	var b [8]byte
	copy(b[:], s)
	return binary.BigEndian.Uint64(b[:])
}

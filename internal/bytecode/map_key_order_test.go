package bytecode

import (
	"cmp"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// keyGen makes random keys that are often equal, or differ only at an edge.
type keyGen struct{ *rand.Rand }

var (
	edgeInts    = []int64{0, 1, -1, 9, 10, -10, 99, 100, 1e18, -1e18, math.MaxInt64, math.MinInt64, math.MinInt64 + 1}
	edgeFloats  = []float64{0, math.Copysign(0, -1), 1, -1, 1.5, math.Inf(1), math.Inf(-1), 5e-324, -5e-324, math.MaxFloat64}
	edgeStrings = []string{"", "a", "a\x00", "a\x00b", "a\x01", "b", "é", "\xff",
		// The rank of a key ends near its eighth byte.
		"abcdefg", "abcdefg\x00", "abcdefg\x01", "abcdefga", "abcdefgh", "abcdefgi", "abcdefghi", "abcdefghj", "abcdefgp", "abcdefgpa"}
	edgeType = NewADTType("test", "Edge", "A", "AB", "B", "LongName1", "LongName2")
)

const keyKinds = 10

func (g keyGen) key(kind int) Value {
	switch kind {
	case 0:
		if g.Intn(2) == 0 {
			return NewInt(edgeInts[g.Intn(len(edgeInts))])
		}
		return NewInt(int64(g.Uint64()) >> g.Intn(64))
	case 1:
		return NewString(edgeStrings[g.Intn(len(edgeStrings))])
	case 2:
		return NewFloat(edgeFloats[g.Intn(len(edgeFloats))])
	case 3:
		return NewBool(g.Intn(2) == 0)
	case 4:
		return Unit()
	case 5:
		return NewTuple([]Value{g.key(1), g.key(0)})
	case 6:
		tag := g.Intn(len(edgeType.Ctors))
		if tag == 0 {
			return NewADT(edgeType, 0)
		}
		return NewADT(edgeType, tag, g.key(1), g.key(2))
	case 8: // as in a grid
		first := NewInt(int64((g.Intn(25_000) - 3000) / []int{1, 10, 100, 3000}[g.Intn(4)]))
		return NewTuple([]Value{first, g.key(g.Intn(2)), Unit()}[:1+g.Intn(3)])
	case 7:
		return NewRecord([]RecordField{{"x", g.key(2)}, {"y", g.key(5)}})
	}
	// Keys no program can put in one map: other names, other lengths.
	if g.Intn(2) == 0 {
		return NewRecord([]RecordField{{[]string{"a", "x"}[g.Intn(2)], g.key(0)}})
	}
	return NewTuple([]Value{g.key(g.Intn(5)), g.key(g.Intn(8)), g.key(3)}[:1+g.Intn(3)])
}

// TST-FASTMAP-02: keys compare, rank and hash as their canonical strings do.
func TestKeysAgreeWithTheirCanonicalStrings(t *testing.T) {
	g := keyGen{rand.New(rand.NewSource(1))}
	for i := 0; i < 400_000; i++ {
		kind := g.Intn(keyKinds)
		a, b := g.key(kind), g.key(kind)
		if i%10 == 0 {
			b = g.key(g.Intn(keyKinds))
		}
		want := strings.Compare(canonicalKey(&a), canonicalKey(&b))
		if got := compareKeys(&a, &b); got != want {
			t.Fatalf("%v against %v: %d, want %d", a, b, got, want)
		}
		if equalKeys(&a, &b) != (want == 0) {
			t.Fatalf("%v and %v: equal is wrong", a, b)
		}
		if ra, rb := rankKey(&a), rankKey(&b); ra != rb && cmp.Compare(ra, rb) != want {
			t.Fatalf("%v against %v: ranks %x and %x, want %d", a, b, ra, rb, want)
		}
		if want != 0 {
			continue
		}
		ha, _ := hashKey(&a)
		hb, _ := hashKey(&b)
		if ha != hb {
			t.Fatalf("%v and %v are equal but hash apart", a, b)
		}
		if printAlike(&a, &b) != (a.String() == b.String()) {
			t.Fatalf("%v and %v: printAlike is wrong", a, b)
		}
	}
}

// Whatever MapKey refuses, hashKey refuses, so that MapKey gives the error.
func TestBadKeysDoNotHash(t *testing.T) {
	nan := NewFloat(math.NaN())
	for _, bad := range []Value{nan, NewList(nil), NewMap(nil), NewClosure(nil, nil), NewBytes(&BytesObj{}), NewArray(nil)} {
		for _, k := range []Value{
			bad,
			NewTuple([]Value{NewInt(1), bad}),
			NewADT(edgeType, 1, bad),
			NewRecord([]RecordField{{"x", bad}}),
		} {
			if _, ok := hashKey(&k); ok {
				t.Errorf("%v hashes", k)
			}
			if _, err := MapKey(k); err == nil {
				t.Errorf("%v has a canonical key", k)
			}
		}
	}
}

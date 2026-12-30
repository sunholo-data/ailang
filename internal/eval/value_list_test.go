package eval

import (
	"fmt"
	"slices"
	"testing"
)

func TestListAccessor(t *testing.T) {
	for _, n := range []int{0, 1, 2, 47, 1000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			want := make([]Value, n)
			for i := range want {
				want[i] = &IntValue{Value: i}
			}
			l := NewList(slices.Clone(want))
			if l.Len() != n || !slices.Equal(slices.Collect(l.All()), want) {
				t.Fatal("length or iteration")
			}
			for _, i := range []int{-1, n, n + 1} {
				if v, ok := l.At(i); ok || v != nil {
					t.Fatalf("At(%d)", i)
				}
				if rest, ok := l.DropPrefix(i); i != n && (ok || rest != nil) {
					t.Fatalf("DropPrefix(%d)", i)
				}
			}
			for i := range want {
				if v, ok := l.At(i); !ok || v != want[i] {
					t.Fatalf("At(%d)", i)
				}
			}
			for i := 0; i <= n; i++ {
				rest, ok := l.DropPrefix(i)
				if !ok || !slices.Equal(rest.ToSlice(), want[i:]) {
					t.Fatalf("prefix %d", i)
				}
			}
			head, tail, ok := l.Uncons()
			if n == 0 {
				if ok || head != nil || tail != nil {
					t.Fatal("empty uncons")
				}
			} else {
				if !ok || head != want[0] || !slices.Equal(tail.ToSlice(), want[1:]) {
					t.Fatal("uncons")
				}
				for v := range l.All() {
					if v != want[0] {
						t.Fatal("early stop")
					}
					break
				}
				out := l.ToSlice()
				out[0] = nil
				if !slices.Equal(l.ToSlice(), want) {
					t.Fatal("slice aliases list")
				}
			}
			unit := &UnitValue{}
			if !slices.Equal(Cons(unit, l).ToSlice(), append([]Value{unit}, want...)) || !slices.Equal(l.ToSlice(), want) {
				t.Fatal("prepend")
			}
		})
	}
	empty1, empty2 := EmptyList(), EmptyList()
	if empty1 == empty2 || empty1.Len() != 0 {
		t.Fatal("expected fresh empty list")
	}
}

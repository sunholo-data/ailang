package format

import (
	"reflect"

	"github.com/sunholo-data/ailang/internal/ast"
)

var (
	astPosType  = reflect.TypeOf(ast.Pos{})
	astSpanType = reflect.TypeOf(ast.Span{})
)

type ptrPair struct {
	a, b uintptr
	typ  reflect.Type
}

// ASTEqualIgnoringPos reports whether a and b are structurally equal while
// ignoring ast.Pos and ast.Span values.
//
// Unlike go-cmp's cmp.Diff / cmp.Equal — which runs diff.Difference on every
// slice field and therefore takes exponential time O(2^n) on deeply nested
// slice-backed AST nodes such as right-associated cons chains (`::` desugars
// to FuncCall{Args: [head, tail]}) — this comparator compares slice elements
// index-by-index in O(n) linear time.
func ASTEqualIgnoringPos(a, b any) bool {
	seen := make(map[ptrPair]bool)
	return equalIgnoringPos(reflect.ValueOf(a), reflect.ValueOf(b), seen)
}

func equalIgnoringPos(vx, vy reflect.Value, seen map[ptrPair]bool) bool {
	if !vx.IsValid() || !vy.IsValid() {
		return vx.IsValid() == vy.IsValid()
	}
	if vx.Type() != vy.Type() {
		return false
	}
	t := vx.Type()
	if t == astPosType || t == astSpanType {
		return true
	}

	switch t.Kind() {
	case reflect.Bool:
		return vx.Bool() == vy.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return vx.Int() == vy.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return vx.Uint() == vy.Uint()
	case reflect.Float32, reflect.Float64:
		return vx.Float() == vy.Float()
	case reflect.Complex64, reflect.Complex128:
		return vx.Complex() == vy.Complex()
	case reflect.String:
		return vx.String() == vy.String()
	case reflect.Chan, reflect.UnsafePointer:
		return vx.Pointer() == vy.Pointer()
	case reflect.Func:
		return vx.IsNil() && vy.IsNil()
	case reflect.Ptr:
		if vx.IsNil() || vy.IsNil() {
			return vx.IsNil() && vy.IsNil()
		}
		if vx.Pointer() == vy.Pointer() {
			return true
		}
		key := ptrPair{a: vx.Pointer(), b: vy.Pointer(), typ: t}
		if seen[key] {
			return true
		}
		seen[key] = true
		return equalIgnoringPos(vx.Elem(), vy.Elem(), seen)
	case reflect.Interface:
		if vx.IsNil() || vy.IsNil() {
			return vx.IsNil() && vy.IsNil()
		}
		return equalIgnoringPos(vx.Elem(), vy.Elem(), seen)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if !t.Field(i).IsExported() {
				continue
			}
			if !equalIgnoringPos(vx.Field(i), vy.Field(i), seen) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if vx.IsNil() != vy.IsNil() || vx.Len() != vy.Len() {
			return false
		}
		for i := 0; i < vx.Len(); i++ {
			if !equalIgnoringPos(vx.Index(i), vy.Index(i), seen) {
				return false
			}
		}
		return true
	case reflect.Array:
		for i := 0; i < vx.Len(); i++ {
			if !equalIgnoringPos(vx.Index(i), vy.Index(i), seen) {
				return false
			}
		}
		return true
	case reflect.Map:
		if vx.IsNil() != vy.IsNil() || vx.Len() != vy.Len() {
			return false
		}
		iter := vx.MapRange()
		for iter.Next() {
			yv := vy.MapIndex(iter.Key())
			if !yv.IsValid() || !equalIgnoringPos(iter.Value(), yv, seen) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

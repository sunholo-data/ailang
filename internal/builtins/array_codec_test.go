package builtins

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func unwrapResultOk(t *testing.T, v eval.Value) eval.Value {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Ok" || len(tv.Fields) != 1 {
		t.Fatalf("expected Ok(val), got %v", v)
	}
	return tv.Fields[0]
}

func unwrapResultErr(t *testing.T, v eval.Value) string {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Err" || len(tv.Fields) != 1 {
		t.Fatalf("expected Err(msg), got %v", v)
	}
	sv, ok := tv.Fields[0].(*eval.StringValue)
	if !ok {
		t.Fatalf("expected Err string payload, got %T", tv.Fields[0])
	}
	return sv.Value
}

func callBuiltin(t *testing.T, name string, args ...eval.Value) eval.Value {
	t.Helper()
	spec, ok := GetSpec(name)
	if !ok {
		t.Fatalf("builtin %s not registered", name)
	}
	got, err := spec.Impl(nil, args)
	if err != nil {
		t.Fatalf("%s returned unexpected error: %v", name, err)
	}
	return got
}

func encodeI64(xs ...int64) []byte {
	buf := make([]byte, len(xs)*8)
	for i, x := range xs {
		binary.LittleEndian.PutUint64(buf[i*8:], uint64(x))
	}
	return buf
}

func encodeU32(xs ...uint32) []byte {
	buf := make([]byte, len(xs)*4)
	for i, x := range xs {
		binary.LittleEndian.PutUint32(buf[i*4:], x)
	}
	return buf
}

func assertIntArray(t *testing.T, v eval.Value, want ...int64) {
	t.Helper()
	arr, ok := v.(*eval.ArrayValue)
	if !ok {
		t.Fatalf("expected ArrayValue, got %T", v)
	}
	if arr.Len() != len(want) {
		t.Fatalf("len = %d, want %d (got %v)", arr.Len(), len(want), arr)
	}
	for i, w := range want {
		e, ok := arr.Get(int64(i))
		if !ok {
			t.Fatalf("Get(%d) failed", i)
		}
		got := int64(e.(*eval.IntValue).Value)
		if got != w {
			t.Errorf("arr[%d] = %d, want %d", i, got, w)
		}
	}
}

func assertFloatArrayPacked(t *testing.T, v eval.Value, want ...float64) {
	t.Helper()
	arr, ok := v.(*eval.ArrayValue)
	if !ok {
		t.Fatalf("expected ArrayValue, got %T", v)
	}
	xs, packed := arr.Floats()
	if len(want) > 0 && !packed {
		t.Fatalf("expected packed float array, got boxed")
	}
	if len(xs) != len(want) {
		t.Fatalf("len = %d, want %d (got %v)", len(xs), len(want), xs)
	}
	for i, w := range want {
		if xs[i] != w {
			t.Errorf("arr[%d] = %v, want %v", i, xs[i], w)
		}
	}
}

func TestArrayDecodeI64LE(t *testing.T) {
	in := []int64{0, 1, -1, 42, math.MaxInt64, math.MinInt64}
	res := callBuiltin(t, "_array_decode_i64le", &eval.BytesValue{Value: encodeI64(in...)})
	assertIntArray(t, unwrapResultOk(t, res), in...)

	empty := callBuiltin(t, "_array_decode_i64le", &eval.BytesValue{Value: nil})
	assertIntArray(t, unwrapResultOk(t, empty))

	errMsg := unwrapResultErr(t, callBuiltin(t, "_array_decode_i64le", &eval.BytesValue{Value: make([]byte, 9)}))
	if !strings.Contains(errMsg, "9 bytes") {
		t.Errorf("errMsg = %q, want mention of 9 bytes", errMsg)
	}
}

func TestArrayDecodeU32LE(t *testing.T) {
	in := []uint32{0, 1, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFF}
	want := []int64{0, 1, 2147483647, 2147483648, 4294967295}
	res := callBuiltin(t, "_array_decode_u32le", &eval.BytesValue{Value: encodeU32(in...)})
	assertIntArray(t, unwrapResultOk(t, res), want...)

	empty := callBuiltin(t, "_array_decode_u32le", &eval.BytesValue{Value: []byte{}})
	assertIntArray(t, unwrapResultOk(t, empty))

	errMsg := unwrapResultErr(t, callBuiltin(t, "_array_decode_u32le", &eval.BytesValue{Value: make([]byte, 6)}))
	if !strings.Contains(errMsg, "6 bytes") {
		t.Errorf("errMsg = %q, want mention of 6 bytes", errMsg)
	}
}

func TestArrayDecodeStridedValid(t *testing.T) {
	// 3 interleaved records of 16 bytes each:
	// [0..8):  f64 (also tested with offset=0)
	// [8..12): f32
	// [12..16): u32
	buf := make([]byte, 4+3*16) // 4-byte leading header
	f64Vals := []float64{1.25, -2.5, 3.75}
	f32Vals := []float32{0.5, -1.5, 2.5}
	u32Vals := []uint32{7, 0x80000001, 0xFFFFFFFF}
	for i := 0; i < 3; i++ {
		base := 4 + i*16
		binary.LittleEndian.PutUint64(buf[base:], math.Float64bits(f64Vals[i]))
		binary.LittleEndian.PutUint32(buf[base+8:], math.Float32bits(f32Vals[i]))
		binary.LittleEndian.PutUint32(buf[base+12:], u32Vals[i])
	}
	bv := &eval.BytesValue{Value: buf}

	gotF64 := callBuiltin(t, "_array_decode_f64le_strided", bv, &eval.IntValue{Value: 4}, &eval.IntValue{Value: 16}, &eval.IntValue{Value: 3})
	assertFloatArrayPacked(t, unwrapResultOk(t, gotF64), f64Vals...)

	gotF32 := callBuiltin(t, "_array_decode_f32le_strided", bv, &eval.IntValue{Value: 12}, &eval.IntValue{Value: 16}, &eval.IntValue{Value: 3})
	assertFloatArrayPacked(t, unwrapResultOk(t, gotF32), 0.5, -1.5, 2.5)

	gotU32 := callBuiltin(t, "_array_decode_u32le_strided", bv, &eval.IntValue{Value: 16}, &eval.IntValue{Value: 16}, &eval.IntValue{Value: 3})
	assertIntArray(t, unwrapResultOk(t, gotU32), 7, 2147483649, 4294967295)

	// i64 strided with 2-byte header and 12-byte stride (8-byte value + 4-byte tag)
	ibuf := make([]byte, 2+2*12)
	minI64 := int64(math.MinInt64)
	binary.LittleEndian.PutUint64(ibuf[2:], uint64(minI64))
	binary.LittleEndian.PutUint64(ibuf[14:], 999999999999)
	gotI64 := callBuiltin(t, "_array_decode_i64le_strided", &eval.BytesValue{Value: ibuf}, &eval.IntValue{Value: 2}, &eval.IntValue{Value: 12}, &eval.IntValue{Value: 2})
	assertIntArray(t, unwrapResultOk(t, gotI64), math.MinInt64, 999999999999)

	// count == 0 at offset == len(b) succeeds with empty array
	gotEmpty := callBuiltin(t, "_array_decode_u32le_strided", bv, &eval.IntValue{Value: len(buf)}, &eval.IntValue{Value: 4}, &eval.IntValue{Value: 0})
	assertIntArray(t, unwrapResultOk(t, gotEmpty))

	// count == 1 with stride > len(b) succeeds (stride only separates consecutive elements)
	gotOne := callBuiltin(t, "_array_decode_u32le_strided", bv, &eval.IntValue{Value: 16}, &eval.IntValue{Value: 1000}, &eval.IntValue{Value: 1})
	assertIntArray(t, unwrapResultOk(t, gotOne), 7)

	// Exact end boundary for tight stride == width
	tight := encodeU32(10, 20, 30)
	gotTight := callBuiltin(t, "_array_decode_u32le_strided", &eval.BytesValue{Value: tight}, &eval.IntValue{Value: 4}, &eval.IntValue{Value: 4}, &eval.IntValue{Value: 2})
	assertIntArray(t, unwrapResultOk(t, gotTight), 20, 30)
}

func TestArrayDecodeStridedBoundsErrors(t *testing.T) {
	bv := &eval.BytesValue{Value: make([]byte, 16)}
	builtinsToCheck := []struct {
		name  string
		width int
	}{
		{"_array_decode_f64le_strided", 8},
		{"_array_decode_f32le_strided", 4},
		{"_array_decode_i64le_strided", 8},
		{"_array_decode_u32le_strided", 4},
	}

	for _, b := range builtinsToCheck {
		t.Run(b.name, func(t *testing.T) {
			badCases := []struct {
				desc   string
				offset int
				stride int
				count  int
			}{
				{"negative offset", -1, b.width, 1},
				{"negative count", 0, b.width, -1},
				{"stride less than width", 0, b.width - 1, 1},
				{"zero stride", 0, 0, 0},
				{"offset past end with zero count", 17, b.width, 0},
				{"single element exceeds end", 16 - b.width + 1, b.width, 1},
				{"strided end exceeds buffer", 0, b.width, (16 / b.width) + 1},
				{"overflowing span", 0, math.MaxInt/2 + 1, 4},
				{"overflowing count", 0, b.width, math.MaxInt},
			}
			for _, tc := range badCases {
				res := callBuiltin(t, b.name, bv, &eval.IntValue{Value: tc.offset}, &eval.IntValue{Value: tc.stride}, &eval.IntValue{Value: tc.count})
				msg := unwrapResultErr(t, res)
				if msg == "" {
					t.Errorf("%s: expected non-empty Err message", tc.desc)
				}
			}
		})
	}
}

func TestArrayEncodeIntRoundTripAndRangeErrors(t *testing.T) {
	i64In := eval.NewArray([]eval.Value{
		&eval.IntValue{Value: math.MinInt64},
		&eval.IntValue{Value: -42},
		&eval.IntValue{Value: 0},
		&eval.IntValue{Value: 1234567890123},
		&eval.IntValue{Value: math.MaxInt64},
	})
	i64Bytes := callBuiltin(t, "_array_encode_i64le", i64In).(*eval.BytesValue)
	if len(i64Bytes.Value) != 40 {
		t.Fatalf("encodeI64LE len = %d, want 40", len(i64Bytes.Value))
	}
	i64Decoded := unwrapResultOk(t, callBuiltin(t, "_array_decode_i64le", i64Bytes))
	assertIntArray(t, i64Decoded, math.MinInt64, -42, 0, 1234567890123, math.MaxInt64)

	u32In := eval.NewArray([]eval.Value{
		&eval.IntValue{Value: 0},
		&eval.IntValue{Value: 7},
		&eval.IntValue{Value: math.MaxUint32},
	})
	u32Bytes := callBuiltin(t, "_array_encode_u32le", u32In).(*eval.BytesValue)
	if len(u32Bytes.Value) != 12 {
		t.Fatalf("encodeU32LE len = %d, want 12", len(u32Bytes.Value))
	}
	u32Decoded := unwrapResultOk(t, callBuiltin(t, "_array_decode_u32le", u32Bytes))
	assertIntArray(t, u32Decoded, 0, 7, math.MaxUint32)

	// Out-of-range uint32 values must fail loudly with index and value.
	spec, _ := GetSpec("_array_encode_u32le")
	for _, bad := range []int{-1, math.MaxUint32 + 1} {
		_, err := spec.Impl(nil, []eval.Value{eval.NewArray([]eval.Value{&eval.IntValue{Value: 5}, &eval.IntValue{Value: bad}})})
		if err == nil || !strings.Contains(err.Error(), "element 1") || !strings.Contains(err.Error(), "uint32") {
			t.Errorf("encodeU32LE(%d): want range error naming element 1, got %v", bad, err)
		}
	}

	// Empty arrays round-trip to zero bytes.
	if b := callBuiltin(t, "_array_encode_i64le", eval.NewArray([]eval.Value{})).(*eval.BytesValue); len(b.Value) != 0 {
		t.Errorf("empty encodeI64LE len = %d, want 0", len(b.Value))
	}
	if b := callBuiltin(t, "_array_encode_u32le", eval.NewArray([]eval.Value{})).(*eval.BytesValue); len(b.Value) != 0 {
		t.Errorf("empty encodeU32LE len = %d, want 0", len(b.Value))
	}
}

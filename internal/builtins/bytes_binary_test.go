package builtins

import (
	"bytes"
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func callCore3Builtin(t *testing.T, name string, args ...eval.Value) eval.Value {
	t.Helper()
	spec, ok := GetSpec(name)
	if !ok {
		t.Fatalf("builtin %q not registered", name)
	}
	if !spec.IsPure {
		t.Fatalf("builtin %q should be pure", name)
	}
	if spec.Metadata == nil || spec.Metadata.Since != "v1.7.0" || spec.Metadata.Stability != StabilityExperimental {
		t.Fatalf("builtin %q metadata mismatch: %+v", name, spec.Metadata)
	}
	got, err := spec.Impl(nil, args)
	if err != nil {
		t.Fatalf("%s returned error: %v", name, err)
	}
	return got
}

func callExistingBuiltin(t *testing.T, name string, args ...eval.Value) eval.Value {
	t.Helper()
	spec, ok := GetSpec(name)
	if !ok {
		t.Fatalf("builtin %q not registered", name)
	}
	got, err := spec.Impl(nil, args)
	if err != nil {
		t.Fatalf("%s returned error: %v", name, err)
	}
	return got
}

func assertOptionNone(t *testing.T, v eval.Value) {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "None" {
		t.Fatalf("expected None, got %v", v)
	}
}

func assertOptionSomeInt(t *testing.T, v eval.Value, want int) {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Some" || len(tv.Fields) != 1 {
		t.Fatalf("expected Some(%d), got %v", want, v)
	}
	iv, ok := tv.Fields[0].(*eval.IntValue)
	if !ok || iv.Value != want {
		t.Fatalf("expected Some(%d), got %v", want, tv.Fields[0])
	}
}

func assertOptionSomeFloat(t *testing.T, v eval.Value, want float64) {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	if !ok || tv.CtorName != "Some" || len(tv.Fields) != 1 {
		t.Fatalf("expected Some(%g), got %v", want, v)
	}
	fv, ok := tv.Fields[0].(*eval.FloatValue)
	if !ok {
		t.Fatalf("expected FloatValue, got %T", tv.Fields[0])
	}
	if math.IsNaN(want) {
		if !math.IsNaN(fv.Value) {
			t.Fatalf("expected NaN, got %g", fv.Value)
		}
		return
	}
	if math.Float64bits(fv.Value) != math.Float64bits(want) {
		t.Fatalf("expected %g (bits %x), got %g (bits %x)", want, math.Float64bits(want), fv.Value, math.Float64bits(fv.Value))
	}
}

func TestBytesBinary_FromHex(t *testing.T) {
	// Valid lowercase, uppercase, mixed, empty
	cases := []struct {
		in   string
		want []byte
	}{
		{"", []byte{}},
		{"4142", []byte("AB")},
		{"000fff", []byte{0x00, 0x0f, 0xff}},
		{"DEadBEef", []byte{0xde, 0xad, 0xbe, 0xef}},
	}
	for _, tc := range cases {
		res := callCore3Builtin(t, "_bytes_from_hex", &eval.StringValue{Value: tc.in})
		tv, ok := res.(*eval.TaggedValue)
		if !ok || tv.CtorName != "Ok" {
			t.Fatalf("fromHex(%q): expected Ok, got %v", tc.in, res)
		}
		got := tv.Fields[0].(*eval.BytesValue).Value
		if !bytes.Equal(got, tc.want) {
			t.Fatalf("fromHex(%q): got %x, want %x", tc.in, got, tc.want)
		}
		// Round-trip through toHex for lowercase inputs
		if tc.in != "DEadBEef" {
			hexRes := callExistingBuiltin(t, "_bytes_to_hex", &eval.BytesValue{Value: got})
			if hexRes.(*eval.StringValue).Value != tc.in {
				t.Fatalf("toHex(fromHex(%q)): got %q", tc.in, hexRes.(*eval.StringValue).Value)
			}
		}
	}

	// Invalid inputs -> Err
	for _, bad := range []string{"0", "zz", "abc"} {
		res := callCore3Builtin(t, "_bytes_from_hex", &eval.StringValue{Value: bad})
		tv, ok := res.(*eval.TaggedValue)
		if !ok || tv.CtorName != "Err" {
			t.Fatalf("fromHex(%q): expected Err, got %v", bad, res)
		}
	}
}

func TestBytesBinary_IntRoundTripsAndEndianness(t *testing.T) {
	intTests := []struct {
		read  string
		write string
		val   int
		want  []byte
	}{
		{"_bytes_read_u16le", "_bytes_write_u16le", 0x1234, []byte{0x34, 0x12}},
		{"_bytes_read_u16be", "_bytes_write_u16be", 0x1234, []byte{0x12, 0x34}},
		{"_bytes_read_u16le", "_bytes_write_u16le", 0xFFFF, []byte{0xFF, 0xFF}},
		{"_bytes_read_u16be", "_bytes_write_u16be", 0x0000, []byte{0x00, 0x00}},
		{"_bytes_read_i32le", "_bytes_write_i32le", -1, []byte{0xFF, 0xFF, 0xFF, 0xFF}},
		{"_bytes_read_i32be", "_bytes_write_i32be", -2147483648, []byte{0x80, 0x00, 0x00, 0x00}},
		{"_bytes_read_i32le", "_bytes_write_i32le", 0x12345678, []byte{0x78, 0x56, 0x34, 0x12}},
		{"_bytes_read_i32be", "_bytes_write_i32be", 0x12345678, []byte{0x12, 0x34, 0x56, 0x78}},
		{"_bytes_read_u32le", "_bytes_write_u32le", 0x80000000, []byte{0x00, 0x00, 0x00, 0x80}},
		{"_bytes_read_u32be", "_bytes_write_u32be", 0x80000000, []byte{0x80, 0x00, 0x00, 0x00}},
		{"_bytes_read_u32be", "_bytes_write_u32be", 0xFFFFFFFF, []byte{0xFF, 0xFF, 0xFF, 0xFF}},
		{"_bytes_read_i64le", "_bytes_write_i64le", -1, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}},
		{"_bytes_read_i64be", "_bytes_write_i64be", math.MinInt64, []byte{0x80, 0, 0, 0, 0, 0, 0, 0}},
		{"_bytes_read_i64le", "_bytes_write_i64le", 0x0102030405060708, []byte{8, 7, 6, 5, 4, 3, 2, 1}},
		{"_bytes_read_i64be", "_bytes_write_i64be", 0x0102030405060708, []byte{1, 2, 3, 4, 5, 6, 7, 8}},
	}
	for _, tc := range intTests {
		raw := callCore3Builtin(t, tc.write, &eval.IntValue{Value: tc.val}).(*eval.BytesValue).Value
		if !bytes.Equal(raw, tc.want) {
			t.Fatalf("%s(%d): got %x, want %x", tc.write, tc.val, raw, tc.want)
		}
		got := callCore3Builtin(t, tc.read, &eval.BytesValue{Value: raw}, &eval.IntValue{Value: 0})
		assertOptionSomeInt(t, got, tc.val)

		// Non-zero offset test with prefix padding
		padded := append([]byte{0xAA, 0xBB, 0xCC}, raw...)
		gotOff := callCore3Builtin(t, tc.read, &eval.BytesValue{Value: padded}, &eval.IntValue{Value: 3})
		assertOptionSomeInt(t, gotOff, tc.val)
	}

	// Truncating writer check
	trunc := callCore3Builtin(t, "_bytes_write_u16be", &eval.IntValue{Value: 0x123456}).(*eval.BytesValue).Value
	if !bytes.Equal(trunc, []byte{0x34, 0x56}) {
		t.Fatalf("writeU16BE truncation: got %x, want 3456", trunc)
	}
}

func TestBytesBinary_FloatRoundTripsAndBounds(t *testing.T) {
	f32Val := 1.5
	f64Val := -math.Pi
	for _, pair := range []struct {
		read, write string
		val         float64
		width       int
	}{
		{"_bytes_read_f32le", "_bytes_write_f32le", f32Val, 4},
		{"_bytes_read_f32be", "_bytes_write_f32be", f32Val, 4},
		{"_bytes_read_f64le", "_bytes_write_f64le", f64Val, 8},
		{"_bytes_read_f64be", "_bytes_write_f64be", f64Val, 8},
	} {
		raw := callCore3Builtin(t, pair.write, &eval.FloatValue{Value: pair.val}).(*eval.BytesValue).Value
		if len(raw) != pair.width {
			t.Fatalf("%s: got len %d, want %d", pair.write, len(raw), pair.width)
		}
		assertOptionSomeFloat(t, callCore3Builtin(t, pair.read, &eval.BytesValue{Value: raw}, &eval.IntValue{Value: 0}), pair.val)

		// Bounds checks: negative, short buffer, offset past end, MaxInt overflow
		assertOptionNone(t, callCore3Builtin(t, pair.read, &eval.BytesValue{Value: raw}, &eval.IntValue{Value: -1}))
		assertOptionNone(t, callCore3Builtin(t, pair.read, &eval.BytesValue{Value: raw[:pair.width-1]}, &eval.IntValue{Value: 0}))
		assertOptionNone(t, callCore3Builtin(t, pair.read, &eval.BytesValue{Value: raw}, &eval.IntValue{Value: 1}))
		assertOptionNone(t, callCore3Builtin(t, pair.read, &eval.BytesValue{Value: raw}, &eval.IntValue{Value: math.MaxInt}))
	}

	// Check negative/overflow bounds on int readers too
	buf := &eval.BytesValue{Value: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
	for _, s := range bytesIntCodecs {
		assertOptionNone(t, callCore3Builtin(t, s.readName, buf, &eval.IntValue{Value: -1}))
		assertOptionNone(t, callCore3Builtin(t, s.readName, buf, &eval.IntValue{Value: len(buf.Value) - s.width + 1}))
		assertOptionNone(t, callCore3Builtin(t, s.readName, buf, &eval.IntValue{Value: math.MaxInt}))
	}
}

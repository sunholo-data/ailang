package builtins

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestArrayIntCodecPackedGoldensAndBoundaries(t *testing.T) {
	// Golden byte patterns: 0x12345678 in both byte orders, plus sign/zero
	// extension boundaries (-1, INT_MIN, 2^31 as u32, 65535 as u16).
	tests := []struct {
		name    string
		builtin string
		width   int
		bytes   []byte
		want    []int64
	}{
		{
			name:    "i64be goldens and extremes",
			builtin: "_array_decode_i64be",
			width:   8,
			bytes: func() []byte {
				vals := []int64{0, 1, -1, 0x0102030405060708, math.MaxInt64, math.MinInt64}
				buf := make([]byte, len(vals)*8)
				for i, v := range vals {
					binary.BigEndian.PutUint64(buf[i*8:], uint64(v))
				}
				return buf
			}(),
			want: []int64{0, 1, -1, 0x0102030405060708, math.MaxInt64, math.MinInt64},
		},
		{
			name:    "i32le sign extension and byte order",
			builtin: "_array_decode_i32le",
			width:   4,
			bytes: []byte{
				0x78, 0x56, 0x34, 0x12, // 0x12345678
				0xFF, 0xFF, 0xFF, 0xFF, // -1
				0x00, 0x00, 0x00, 0x80, // -2147483648 (MinInt32)
				0xFF, 0xFF, 0xFF, 0x7F, // 2147483647 (MaxInt32)
				0x00, 0x00, 0x00, 0x00, // 0
			},
			want: []int64{0x12345678, -1, math.MinInt32, math.MaxInt32, 0},
		},
		{
			name:    "i32be sign extension and byte order",
			builtin: "_array_decode_i32be",
			width:   4,
			bytes: []byte{
				0x12, 0x34, 0x56, 0x78, // 0x12345678
				0xFF, 0xFF, 0xFF, 0xFF, // -1
				0x80, 0x00, 0x00, 0x00, // -2147483648 (MinInt32)
				0x7F, 0xFF, 0xFF, 0xFF, // 2147483647 (MaxInt32)
				0x00, 0x00, 0x00, 0x00, // 0
			},
			want: []int64{0x12345678, -1, math.MinInt32, math.MaxInt32, 0},
		},
		{
			name:    "u32be zero extension and byte order",
			builtin: "_array_decode_u32be",
			width:   4,
			bytes: []byte{
				0x12, 0x34, 0x56, 0x78, // 0x12345678
				0x80, 0x00, 0x00, 0x00, // 2147483648 (2^31)
				0xFF, 0xFF, 0xFF, 0xFF, // 4294967295 (MaxUint32)
				0x00, 0x00, 0x00, 0x00, // 0
			},
			want: []int64{0x12345678, 2147483648, 4294967295, 0},
		},
		{
			name:    "u16le zero extension and byte order",
			builtin: "_array_decode_u16le",
			width:   2,
			bytes: []byte{
				0x34, 0x12, // 0x1234 = 4660
				0x00, 0x80, // 32768
				0xFF, 0xFF, // 65535
				0x00, 0x00, // 0
			},
			want: []int64{0x1234, 32768, 65535, 0},
		},
		{
			name:    "u16be zero extension and byte order",
			builtin: "_array_decode_u16be",
			width:   2,
			bytes: []byte{
				0x12, 0x34, // 0x1234 = 4660
				0x80, 0x00, // 32768
				0xFF, 0xFF, // 65535
				0x00, 0x00, // 0
			},
			want: []int64{0x1234, 32768, 65535, 0},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := callBuiltin(t, tc.builtin, &eval.BytesValue{Value: tc.bytes})
			assertIntArray(t, unwrapResultOk(t, res), tc.want...)

			// Empty buffer -> Ok(#[])
			empty := callBuiltin(t, tc.builtin, &eval.BytesValue{Value: []byte{}})
			assertIntArray(t, unwrapResultOk(t, empty))

			// Non-multiple of width -> Err naming byte count
			badLen := tc.width + 1
			errMsg := unwrapResultErr(t, callBuiltin(t, tc.builtin, &eval.BytesValue{Value: make([]byte, badLen)}))
			if !strings.Contains(errMsg, "bytes") {
				t.Errorf("%s(%d bytes): errMsg = %q, want mention of bytes", tc.builtin, badLen, errMsg)
			}
		})
	}
}

func TestArrayIntCodecStridedValidAndBoundsErrors(t *testing.T) {
	// 3 interleaved 28-byte rows after a 3-byte header:
	//   [0..8):   i64be
	//   [8..12):  i32le
	//   [12..16): i32be
	//   [16..20): u32be
	//   [20..22): u16le
	//   [22..24): u16be
	//   [24..28): padding
	const hdr = 3
	const stride = 28
	const rows = 3
	buf := make([]byte, hdr+rows*stride)

	wantI64BE := []int64{math.MinInt64, -42, math.MaxInt64}
	wantI32LE := []int64{-1, math.MinInt32, 0x12345678}
	wantI32BE := []int64{math.MinInt32, -1, 0x12345678}
	wantU32BE := []int64{0, 2147483648, 4294967295}
	wantU16LE := []int64{0, 0x1234, 65535}
	wantU16BE := []int64{65535, 0x1234, 0}

	for i := 0; i < rows; i++ {
		base := hdr + i*stride
		binary.BigEndian.PutUint64(buf[base:], uint64(wantI64BE[i]))
		binary.LittleEndian.PutUint32(buf[base+8:], uint32(int32(wantI32LE[i])))
		binary.BigEndian.PutUint32(buf[base+12:], uint32(int32(wantI32BE[i])))
		binary.BigEndian.PutUint32(buf[base+16:], uint32(wantU32BE[i]))
		binary.LittleEndian.PutUint16(buf[base+20:], uint16(wantU16LE[i]))
		binary.BigEndian.PutUint16(buf[base+22:], uint16(wantU16BE[i]))
	}
	bv := &eval.BytesValue{Value: buf}

	cases := []struct {
		builtin string
		offset  int
		width   int
		want    []int64
	}{
		{"_array_decode_i64be_strided", hdr + 0, 8, wantI64BE},
		{"_array_decode_i32le_strided", hdr + 8, 4, wantI32LE},
		{"_array_decode_i32be_strided", hdr + 12, 4, wantI32BE},
		{"_array_decode_u32be_strided", hdr + 16, 4, wantU32BE},
		{"_array_decode_u16le_strided", hdr + 20, 2, wantU16LE},
		{"_array_decode_u16be_strided", hdr + 22, 2, wantU16BE},
	}

	for _, tc := range cases {
		t.Run(tc.builtin, func(t *testing.T) {
			got := callBuiltin(t, tc.builtin, bv, &eval.IntValue{Value: tc.offset}, &eval.IntValue{Value: stride}, &eval.IntValue{Value: rows})
			assertIntArray(t, unwrapResultOk(t, got), tc.want...)

			// count == 0 at offset == len(b) succeeds with empty array
			empty := callBuiltin(t, tc.builtin, bv, &eval.IntValue{Value: len(buf)}, &eval.IntValue{Value: tc.width}, &eval.IntValue{Value: 0})
			assertIntArray(t, unwrapResultOk(t, empty))

			// All 5 validation error classes + overflow safety
			badCases := []struct {
				desc   string
				offset int
				stride int
				count  int
			}{
				{"negative offset", -1, tc.width, 1},
				{"stride < width", 0, tc.width - 1, 1},
				{"negative count", 0, tc.width, -1},
				{"offset past end with zero count", len(buf) + 1, tc.width, 0},
				{"range exceeds buffer", len(buf) - tc.width + 1, tc.width, 1},
				{"overflowing span", 0, math.MaxInt/2 + 1, 4},
				{"overflowing count", 0, tc.width, math.MaxInt},
			}
			for _, bc := range badCases {
				res := callBuiltin(t, tc.builtin, bv, &eval.IntValue{Value: bc.offset}, &eval.IntValue{Value: bc.stride}, &eval.IntValue{Value: bc.count})
				if msg := unwrapResultErr(t, res); msg == "" {
					t.Errorf("%s (%s): expected non-empty Err", tc.builtin, bc.desc)
				}
			}
		})
	}
}

func TestArrayIntCodecLaws(t *testing.T) {
	// Law 1: decodeW(b) == decodeWStrided(b, 0, width, len(b)/width)
	// Law 2: readW(b, i) == Some(elem 0 of decodeWStrided(b, i, width, 1))
	sample := []byte{
		0x80, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
		0xFF, 0xFE, 0xFD, 0xFC, 0xFB, 0xFA, 0xF9, 0xF8,
	}
	bv := &eval.BytesValue{Value: sample}

	specs := []struct {
		packed  string
		strided string
		scalar  string
		width   int
	}{
		{"_array_decode_i64le", "_array_decode_i64le_strided", "_bytes_read_i64le", 8},
		{"_array_decode_i64be", "_array_decode_i64be_strided", "_bytes_read_i64be", 8},
		{"_array_decode_i32le", "_array_decode_i32le_strided", "_bytes_read_i32le", 4},
		{"_array_decode_i32be", "_array_decode_i32be_strided", "_bytes_read_i32be", 4},
		{"_array_decode_u32le", "_array_decode_u32le_strided", "_bytes_read_u32le", 4},
		{"_array_decode_u32be", "_array_decode_u32be_strided", "_bytes_read_u32be", 4},
		{"_array_decode_u16le", "_array_decode_u16le_strided", "_bytes_read_u16le", 2},
		{"_array_decode_u16be", "_array_decode_u16be_strided", "_bytes_read_u16be", 2},
	}

	for _, s := range specs {
		t.Run(s.packed, func(t *testing.T) {
			count := len(sample) / s.width
			pArr := unwrapResultOk(t, callBuiltin(t, s.packed, bv)).(*eval.ArrayValue)
			sArr := unwrapResultOk(t, callBuiltin(t, s.strided, bv, &eval.IntValue{Value: 0}, &eval.IntValue{Value: s.width}, &eval.IntValue{Value: count})).(*eval.ArrayValue)
			if pArr.Len() != sArr.Len() {
				t.Fatalf("Law 1 length mismatch: packed=%d strided=%d", pArr.Len(), sArr.Len())
			}
			for i := 0; i < pArr.Len(); i++ {
				pv, _ := pArr.Get(int64(i))
				sv, _ := sArr.Get(int64(i))
				if pv.(*eval.IntValue).Value != sv.(*eval.IntValue).Value {
					t.Errorf("Law 1 mismatch at [%d]: packed=%v strided=%v", i, pv, sv)
				}
			}

			// Law 2 across every valid byte offset
			for off := 0; off+s.width <= len(sample); off++ {
				scalarRes := callBuiltin(t, s.scalar, bv, &eval.IntValue{Value: off}).(*eval.TaggedValue)
				if scalarRes.CtorName != "Some" || len(scalarRes.Fields) != 1 {
					t.Fatalf("Law 2 offset %d: expected Some, got %v", off, scalarRes)
				}
				oneArr := unwrapResultOk(t, callBuiltin(t, s.strided, bv, &eval.IntValue{Value: off}, &eval.IntValue{Value: s.width}, &eval.IntValue{Value: 1})).(*eval.ArrayValue)
				elem0, _ := oneArr.Get(0)
				if scalarRes.Fields[0].(*eval.IntValue).Value != elem0.(*eval.IntValue).Value {
					t.Errorf("Law 2 mismatch at offset %d: scalar=%v strided[0]=%v", off, scalarRes.Fields[0], elem0)
				}
			}
		})
	}
}

func BenchmarkDecodeI64LEStrided_2592(b *testing.B) {
	// Issue #2592 workload shape: 302,239 rows x 48 bytes, int64 id at offset 0.
	const rows = 302239
	const stride = 48
	buf := make([]byte, rows*stride)
	for i := 0; i < rows; i++ {
		binary.LittleEndian.PutUint64(buf[i*stride:], uint64(int64(i)-1000))
	}
	bv := &eval.BytesValue{Value: buf}
	spec, ok := GetSpec("_array_decode_i64le_strided")
	if !ok {
		b.Fatal("_array_decode_i64le_strided not registered")
	}
	args := []eval.Value{bv, &eval.IntValue{Value: 0}, &eval.IntValue{Value: stride}, &eval.IntValue{Value: rows}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := spec.Impl(nil, args)
		if err != nil {
			b.Fatal(err)
		}
		if res.(*eval.TaggedValue).CtorName != "Ok" {
			b.Fatalf("expected Ok, got %v", res)
		}
	}
}

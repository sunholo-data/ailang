package vm

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/bytecode/compiler"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

func TestArrayCodecBuiltinsVMParity(t *testing.T) {
	names := []string{
		"__array_encode_i64le",
		"__array_encode_u32le",
		"__array_decode_i64le",
		"__array_decode_i64be",
		"__array_decode_i32le",
		"__array_decode_i32be",
		"__array_decode_u32le",
		"__array_decode_u32be",
		"__array_decode_u16le",
		"__array_decode_u16be",
		"__array_decode_f64le_strided",
		"__array_decode_f32le_strided",
		"__array_decode_i64le_strided",
		"__array_decode_i64be_strided",
		"__array_decode_i32le_strided",
		"__array_decode_i32be_strided",
		"__array_decode_u32le_strided",
		"__array_decode_u32be_strided",
		"__array_decode_u16le_strided",
		"__array_decode_u16be_strided",
		"__array_f_matvec",
		"__array_f_matmul",
	}

	adaptedIdx := map[string]int{}
	for i, n := range bytecode.AdaptedBuiltinNames {
		adaptedIdx[n] = nativeBuiltinCount + i
	}
	for _, ir := range names {
		if _, ok := adaptedIdx[ir]; !ok {
			t.Fatalf("%s missing from bytecode.AdaptedBuiltinNames", ir)
		}
		// Ensure bytecode compiler compiles calls without EvalOnly fallback (via OpBuiltinCall or OpBuiltinCallExt).
		var args []stmt.Expr
		switch ir {
		case "__array_encode_i64le", "__array_encode_u32le",
			"__array_decode_i64le", "__array_decode_i64be",
			"__array_decode_i32le", "__array_decode_i32be",
			"__array_decode_u32le", "__array_decode_u32be",
			"__array_decode_u16le", "__array_decode_u16be":
			args = []stmt.Expr{stmt.LitString{Value: ""}}
		case "__array_f_matvec":
			args = []stmt.Expr{stmt.LitString{Value: ""}, stmt.LitInt{Value: 0}, stmt.LitInt{Value: 0}, stmt.LitString{Value: ""}}
		case "__array_f_matmul":
			args = []stmt.Expr{stmt.LitString{Value: ""}, stmt.LitInt{Value: 0}, stmt.LitInt{Value: 0}, stmt.LitString{Value: ""}, stmt.LitInt{Value: 0}}
		default:
			args = []stmt.Expr{stmt.LitString{Value: ""}, stmt.LitInt{Value: 0}, stmt.LitInt{Value: 8}, stmt.LitInt{Value: 0}}
		}
		img, err := compiler.Compile(&stmt.Program{FuncDecls: []stmt.FuncDecl{{
			Name:   "fn_" + ir,
			Return: stmt.BuiltinCall{Name: ir, Args: args},
		}}})
		if err != nil {
			t.Fatalf("compile %s: %v", ir, err)
		}
		if img.Prototypes[0].EvalOnly {
			t.Fatalf("%s compiled as EvalOnly", ir)
		}
	}

	buf := make([]byte, 24)
	binary.LittleEndian.PutUint64(buf[0:], math.Float64bits(3.5))
	neg42 := int64(-42)
	binary.LittleEndian.PutUint64(buf[8:], uint64(neg42))
	binary.LittleEndian.PutUint32(buf[16:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(buf[20:], math.Float32bits(1.25))
	bcBuf := bytecode.NewBytes(&bytecode.BytesObj{B: buf})

	cases := []struct {
		ir   string
		args []bytecode.Value
	}{
		{"__array_encode_i64le", []bytecode.Value{bytecode.NewIntArray([]int64{-42, 0, 12345})}},
		{"__array_encode_u32le", []bytecode.Value{bytecode.NewIntArray([]int64{0, 7, 4294967295})}},
		{"__array_decode_i64le", []bytecode.Value{bcBuf}},
		{"__array_decode_i64le", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:5]})}},
		{"__array_decode_i64be", []bytecode.Value{bcBuf}},
		{"__array_decode_i64be", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:5]})}},
		{"__array_decode_i32le", []bytecode.Value{bcBuf}},
		{"__array_decode_i32le", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:3]})}},
		{"__array_decode_i32be", []bytecode.Value{bcBuf}},
		{"__array_decode_i32be", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:3]})}},
		{"__array_decode_u32le", []bytecode.Value{bcBuf}},
		{"__array_decode_u32le", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:3]})}},
		{"__array_decode_u32be", []bytecode.Value{bcBuf}},
		{"__array_decode_u32be", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:3]})}},
		{"__array_decode_u16le", []bytecode.Value{bcBuf}},
		{"__array_decode_u16le", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:1]})}},
		{"__array_decode_u16be", []bytecode.Value{bcBuf}},
		{"__array_decode_u16be", []bytecode.Value{bytecode.NewBytes(&bytecode.BytesObj{B: buf[:1]})}},
		{"__array_decode_f64le_strided", []bytecode.Value{bcBuf, i64(0), i64(16), i64(1)}},
		{"__array_decode_f64le_strided", []bytecode.Value{bcBuf, i64(-1), i64(8), i64(1)}},
		{"__array_decode_f32le_strided", []bytecode.Value{bcBuf, i64(20), i64(4), i64(1)}},
		{"__array_decode_f32le_strided", []bytecode.Value{bcBuf, i64(0), i64(2), i64(1)}},
		{"__array_decode_i64le_strided", []bytecode.Value{bcBuf, i64(8), i64(8), i64(2)}},
		{"__array_decode_i64be_strided", []bytecode.Value{bcBuf, i64(8), i64(8), i64(2)}},
		{"__array_decode_i64be_strided", []bytecode.Value{bcBuf, i64(8), i64(4), i64(2)}},
		{"__array_decode_i32le_strided", []bytecode.Value{bcBuf, i64(8), i64(4), i64(4)}},
		{"__array_decode_i32be_strided", []bytecode.Value{bcBuf, i64(8), i64(4), i64(4)}},
		{"__array_decode_u32le_strided", []bytecode.Value{bcBuf, i64(16), i64(4), i64(2)}},
		{"__array_decode_u32le_strided", []bytecode.Value{bcBuf, i64(16), i64(4), i64(5)}},
		{"__array_decode_u32be_strided", []bytecode.Value{bcBuf, i64(16), i64(4), i64(2)}},
		{"__array_decode_u16le_strided", []bytecode.Value{bcBuf, i64(16), i64(2), i64(4)}},
		{"__array_decode_u16be_strided", []bytecode.Value{bcBuf, i64(16), i64(2), i64(4)}},
		{"__array_f_matvec", []bytecode.Value{bytecode.NewFloatArray([]float64{1, 2, 3, 4, 5, 6}), i64(2), i64(3), bytecode.NewFloatArray([]float64{10, 20, 30})}},
		{"__array_f_matmul", []bytecode.Value{bytecode.NewFloatArray([]float64{1, 2, 3, 4, 5, 6}), i64(2), i64(3), bytecode.NewFloatArray([]float64{7, 8, 9, 10, 11, 12}), i64(2)}},
	}

	for _, c := range cases {
		got, vmErr := BuiltinTable[adaptedIdx[c.ir]](c.args)
		if vmErr != nil {
			t.Fatalf("%s%v: vm err = %v", c.ir, c.args, vmErr)
		}
		spec, ok := builtins.GetSpec(c.ir[1:])
		if !ok {
			t.Fatalf("%s: missing spec", c.ir)
		}
		evArgs := make([]eval.Value, len(c.args))
		for i, a := range c.args {
			ev, err := BytecodeToEval(a)
			if err != nil {
				t.Fatalf("convert arg %d: %v", i, err)
			}
			evArgs[i] = ev
		}
		wantEv, evErr := spec.Impl(nil, evArgs)
		if evErr != nil {
			t.Fatalf("%s%v: eval err = %v", c.ir, c.args, evErr)
		}
		wantBC, err := EvalToBytecode(wantEv)
		if err != nil {
			t.Fatalf("convert result: %v", err)
		}
		if !runtimeEq(got, wantBC) {
			t.Errorf("%s%v: vm=%s, eval=%s", c.ir, c.args, got, wantBC)
		}
	}
}

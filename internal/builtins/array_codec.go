package builtins

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Int64/UInt32 and strided little-endian binary decoders for std/array (#2592).
//
// All bounds and alignment violations return Result.Err with a clear message
// instead of panicking or silently truncating. Strided decoders validate
// offset >= 0, count >= 0, stride >= width, offset <= len(b), and overflow-safe
// end bounds offset + (count-1)*stride + width <= len(b).

func init() {
	registerArrayEncodeI64LE()
	registerArrayEncodeU32LE()
	registerArrayDecodeI64LE()
	registerArrayDecodeU32LE()
	registerArrayDecodeF64LEStrided()
	registerArrayDecodeF32LEStrided()
	registerArrayDecodeI64LEStrided()
	registerArrayDecodeU32LEStrided()
}

func intArrayType() types.Type {
	return &types.TArray{Element: types.NewBuilder().Int()}
}

func arrayInts(name string, v eval.Value, pos int) ([]int, error) {
	arr, ok := v.(*eval.ArrayValue)
	if !ok {
		return nil, fmt.Errorf("%s: arg %d must be an Array[int], got %T", name, pos, v)
	}
	n := arr.Len()
	out := make([]int, n)
	for i := 0; i < n; i++ {
		e, _ := arr.Get(int64(i))
		iv, ok := e.(*eval.IntValue)
		if !ok {
			return nil, fmt.Errorf("%s: arg %d element %d must be int, got %T", name, pos, i, e)
		}
		out[i] = iv.Value
	}
	return out, nil
}

func registerArrayEncodeI64LE() {
	registerArrayCodecBuiltinSince("_array_encode_i64le",
		"Pack an Array[int] as little-endian signed 64-bit integer bytes (8 bytes per int)",
		"v1.7.0",
		1,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(intArrayType()).Returns(T.Bytes()).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			xs, err := arrayInts("encodeI64LE", args[0], 0)
			if err != nil {
				return nil, err
			}
			buf := make([]byte, len(xs)*8)
			for i, x := range xs {
				binary.LittleEndian.PutUint64(buf[i*8:], uint64(int64(x)))
			}
			return &eval.BytesValue{Value: buf}, nil
		})
}

func registerArrayEncodeU32LE() {
	registerArrayCodecBuiltinSince("_array_encode_u32le",
		"Pack an Array[int] as little-endian unsigned 32-bit integer bytes (4 bytes per int; errors outside 0..4294967295)",
		"v1.7.0",
		1,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(intArrayType()).Returns(T.Bytes()).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			xs, err := arrayInts("encodeU32LE", args[0], 0)
			if err != nil {
				return nil, err
			}
			buf := make([]byte, len(xs)*4)
			for i, x := range xs {
				if x < 0 || int64(x) > math.MaxUint32 {
					return nil, fmt.Errorf("encodeU32LE: element %d value %d out of uint32 range [0, %d]", i, x, uint64(math.MaxUint32))
				}
				binary.LittleEndian.PutUint32(buf[i*4:], uint32(x))
			}
			return &eval.BytesValue{Value: buf}, nil
		})
}

func registerArrayCodecBuiltinSince(name, desc, since string, nargs int, typ func() types.Type, impl func(*effects.EffContext, []eval.Value) (eval.Value, error)) {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/array",
		Name:    name,
		NumArgs: nargs,
		IsPure:  true,
		Effect:  "",
		Type:    typ,
		Impl:    impl,
		Metadata: &BuiltinMetadata{
			Description: desc,
			Since:       since,
			Stability:   StabilityExperimental,
			Tags:        []string{"array", "binary", "decode"},
			Category:    "array",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register %s: %v", name, err))
	}
}

func registerArrayCodecBuiltin(name, desc string, nargs int, typ func() types.Type, impl func(*effects.EffContext, []eval.Value) (eval.Value, error)) {
	registerArrayCodecBuiltinSince(name, desc, "v1.2.0", nargs, typ, impl)
}

func stridedArgs(name string, args []eval.Value) ([]byte, int, int, int, error) {
	b, ok := args[0].(*eval.BytesValue)
	if !ok {
		return nil, 0, 0, 0, fmt.Errorf("%s: arg 0 must be bytes, got %T", name, args[0])
	}
	offset, ok := args[1].(*eval.IntValue)
	if !ok {
		return nil, 0, 0, 0, fmt.Errorf("%s: arg 1 (offset) must be int, got %T", name, args[1])
	}
	stride, ok := args[2].(*eval.IntValue)
	if !ok {
		return nil, 0, 0, 0, fmt.Errorf("%s: arg 2 (stride) must be int, got %T", name, args[2])
	}
	count, ok := args[3].(*eval.IntValue)
	if !ok {
		return nil, 0, 0, 0, fmt.Errorf("%s: arg 3 (count) must be int, got %T", name, args[3])
	}
	return b.Value, offset.Value, stride.Value, count.Value, nil
}

// validateStridedDecode validates strided decode bounds without integer overflow.
func validateStridedDecode(pub string, byteLen, offset, stride, count, width int) error {
	if offset < 0 {
		return fmt.Errorf("%s: offset %d must be non-negative", pub, offset)
	}
	if count < 0 {
		return fmt.Errorf("%s: count %d must be non-negative", pub, count)
	}
	if stride < width {
		return fmt.Errorf("%s: stride %d is less than element width %d", pub, stride, width)
	}
	if offset > byteLen {
		return fmt.Errorf("%s: offset %d out of bounds for %d bytes", pub, offset, byteLen)
	}
	if count == 0 {
		return nil
	}
	rem := byteLen - offset
	if rem < width {
		return fmt.Errorf("%s: range (offset=%d, stride=%d, count=%d, width=%d) exceeds %d bytes", pub, offset, stride, count, width, byteLen)
	}
	if count-1 > (rem-width)/stride {
		return fmt.Errorf("%s: range (offset=%d, stride=%d, count=%d, width=%d) exceeds %d bytes", pub, offset, stride, count, width, byteLen)
	}
	return nil
}

func decodeIntsI64LEStrided(pub string, b []byte, offset, stride, count int) ([]eval.Value, error) {
	if err := validateStridedDecode(pub, len(b), offset, stride, count, 8); err != nil {
		return nil, err
	}
	out := make([]eval.Value, count)
	for i := 0; i < count; i++ {
		pos := offset + i*stride
		out[i] = &eval.IntValue{Value: int(int64(binary.LittleEndian.Uint64(b[pos:])))}
	}
	return out, nil
}

func decodeIntsU32LEStrided(pub string, b []byte, offset, stride, count int) ([]eval.Value, error) {
	if err := validateStridedDecode(pub, len(b), offset, stride, count, 4); err != nil {
		return nil, err
	}
	out := make([]eval.Value, count)
	for i := 0; i < count; i++ {
		pos := offset + i*stride
		out[i] = &eval.IntValue{Value: int(binary.LittleEndian.Uint32(b[pos:]))}
	}
	return out, nil
}

func decodeFloatsLEStrided(pub string, b []byte, offset, stride, count, width int) ([]float64, error) {
	if err := validateStridedDecode(pub, len(b), offset, stride, count, width); err != nil {
		return nil, err
	}
	out := make([]float64, count)
	for i := 0; i < count; i++ {
		pos := offset + i*stride
		if width == 4 {
			out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[pos:])))
		} else {
			out[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[pos:]))
		}
	}
	return out, nil
}

func registerArrayDecodeI64LE() {
	registerArrayCodecBuiltin("_array_decode_i64le",
		"Unpack little-endian signed 64-bit integer bytes into an Array[int]; Err if length is not a multiple of 8",
		1,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.App("Result", intArrayType(), T.String())).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_array_decode_i64le: expected bytes, got %T", args[0])
			}
			if len(b.Value)%8 != 0 {
				return resultErr(fmt.Sprintf("decodeI64LE: %d bytes is not a whole number of 8-byte ints", len(b.Value))), nil
			}
			n := len(b.Value) / 8
			out := make([]eval.Value, n)
			for i := 0; i < n; i++ {
				out[i] = &eval.IntValue{Value: int(int64(binary.LittleEndian.Uint64(b.Value[i*8:])))}
			}
			return resultOk(eval.NewArray(out)), nil
		})
}

func registerArrayDecodeU32LE() {
	registerArrayCodecBuiltin("_array_decode_u32le",
		"Unpack little-endian unsigned 32-bit integer bytes into an Array[int]; Err if length is not a multiple of 4",
		1,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.App("Result", intArrayType(), T.String())).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_array_decode_u32le: expected bytes, got %T", args[0])
			}
			if len(b.Value)%4 != 0 {
				return resultErr(fmt.Sprintf("decodeU32LE: %d bytes is not a whole number of 4-byte uint32s", len(b.Value))), nil
			}
			n := len(b.Value) / 4
			out := make([]eval.Value, n)
			for i := 0; i < n; i++ {
				out[i] = &eval.IntValue{Value: int(binary.LittleEndian.Uint32(b.Value[i*4:]))}
			}
			return resultOk(eval.NewArray(out)), nil
		})
}

func registerArrayDecodeF64LEStrided() {
	registerArrayCodecBuiltin("_array_decode_f64le_strided",
		"Unpack count little-endian float64 values at offset with byte stride into a packed Array[float]",
		4,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Int(), T.Int(), T.Int()).Returns(T.App("Result", floatArrayType(), T.String())).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, offset, stride, count, err := stridedArgs("_array_decode_f64le_strided", args)
			if err != nil {
				return nil, err
			}
			xs, err := decodeFloatsLEStrided("decodeF64LEStrided", b, offset, stride, count, 8)
			if err != nil {
				return resultErr(err.Error()), nil
			}
			return resultOk(eval.NewFloatArray(xs)), nil
		})
}

func registerArrayDecodeF32LEStrided() {
	registerArrayCodecBuiltin("_array_decode_f32le_strided",
		"Unpack count little-endian float32 values at offset with byte stride into a packed Array[float]",
		4,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Int(), T.Int(), T.Int()).Returns(T.App("Result", floatArrayType(), T.String())).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, offset, stride, count, err := stridedArgs("_array_decode_f32le_strided", args)
			if err != nil {
				return nil, err
			}
			xs, err := decodeFloatsLEStrided("decodeF32LEStrided", b, offset, stride, count, 4)
			if err != nil {
				return resultErr(err.Error()), nil
			}
			return resultOk(eval.NewFloatArray(xs)), nil
		})
}

func registerArrayDecodeI64LEStrided() {
	registerArrayCodecBuiltin("_array_decode_i64le_strided",
		"Unpack count little-endian signed int64 values at offset with byte stride into an Array[int]",
		4,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Int(), T.Int(), T.Int()).Returns(T.App("Result", intArrayType(), T.String())).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, offset, stride, count, err := stridedArgs("_array_decode_i64le_strided", args)
			if err != nil {
				return nil, err
			}
			xs, err := decodeIntsI64LEStrided("decodeI64LEStrided", b, offset, stride, count)
			if err != nil {
				return resultErr(err.Error()), nil
			}
			return resultOk(eval.NewArray(xs)), nil
		})
}

func registerArrayDecodeU32LEStrided() {
	registerArrayCodecBuiltin("_array_decode_u32le_strided",
		"Unpack count little-endian unsigned uint32 values at offset with byte stride into an Array[int]",
		4,
		func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Int(), T.Int(), T.Int()).Returns(T.App("Result", intArrayType(), T.String())).Build()
		},
		func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			b, offset, stride, count, err := stridedArgs("_array_decode_u32le_strided", args)
			if err != nil {
				return nil, err
			}
			xs, err := decodeIntsU32LEStrided("decodeU32LEStrided", b, offset, stride, count)
			if err != nil {
				return resultErr(err.Error()), nil
			}
			return resultOk(eval.NewArray(xs)), nil
		})
}

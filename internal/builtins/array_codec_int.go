package builtins

import (
	"encoding/binary"
	"fmt"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Remaining packed and strided fixed-width integer binary decoders for std/array
// (M-BINARY-INTEGER-READERS): i64 BE, i32 LE/BE, u32 BE, u16 LE/BE.
//
// The initial four little-endian decoders (i64le, u32le packed and strided) live
// in array_codec.go with their v1.2.0 metadata preserved unchanged.

const arrayIntCodecSince = "v1.10.3"

type arrayIntDecodeSpec struct {
	packedBuiltin  string
	stridedBuiltin string
	packedPub      string
	stridedPub     string
	width          int
	orderLabel     string
	typeLabel      string
	pluralLabel    string
	read           func([]byte) int
}

var arrayIntDecodeSpecs = []arrayIntDecodeSpec{
	{
		packedBuiltin:  "_array_decode_i64be",
		stridedBuiltin: "_array_decode_i64be_strided",
		packedPub:      "decodeI64BE",
		stridedPub:     "decodeI64BEStrided",
		width:          8,
		orderLabel:     "big-endian signed 64-bit integer",
		typeLabel:      "i64",
		pluralLabel:    "i64s",
		read:           func(b []byte) int { return int(int64(binary.BigEndian.Uint64(b))) },
	},
	{
		packedBuiltin:  "_array_decode_i32le",
		stridedBuiltin: "_array_decode_i32le_strided",
		packedPub:      "decodeI32LE",
		stridedPub:     "decodeI32LEStrided",
		width:          4,
		orderLabel:     "little-endian signed 32-bit integer",
		typeLabel:      "i32",
		pluralLabel:    "i32s",
		read:           func(b []byte) int { return int(int32(binary.LittleEndian.Uint32(b))) },
	},
	{
		packedBuiltin:  "_array_decode_i32be",
		stridedBuiltin: "_array_decode_i32be_strided",
		packedPub:      "decodeI32BE",
		stridedPub:     "decodeI32BEStrided",
		width:          4,
		orderLabel:     "big-endian signed 32-bit integer",
		typeLabel:      "i32",
		pluralLabel:    "i32s",
		read:           func(b []byte) int { return int(int32(binary.BigEndian.Uint32(b))) },
	},
	{
		packedBuiltin:  "_array_decode_u32be",
		stridedBuiltin: "_array_decode_u32be_strided",
		packedPub:      "decodeU32BE",
		stridedPub:     "decodeU32BEStrided",
		width:          4,
		orderLabel:     "big-endian unsigned 32-bit integer",
		typeLabel:      "u32",
		pluralLabel:    "u32s",
		read:           func(b []byte) int { return int(uint64(binary.BigEndian.Uint32(b))) },
	},
	{
		packedBuiltin:  "_array_decode_u16le",
		stridedBuiltin: "_array_decode_u16le_strided",
		packedPub:      "decodeU16LE",
		stridedPub:     "decodeU16LEStrided",
		width:          2,
		orderLabel:     "little-endian unsigned 16-bit integer",
		typeLabel:      "u16",
		pluralLabel:    "u16s",
		read:           func(b []byte) int { return int(binary.LittleEndian.Uint16(b)) },
	},
	{
		packedBuiltin:  "_array_decode_u16be",
		stridedBuiltin: "_array_decode_u16be_strided",
		packedPub:      "decodeU16BE",
		stridedPub:     "decodeU16BEStrided",
		width:          2,
		orderLabel:     "big-endian unsigned 16-bit integer",
		typeLabel:      "u16",
		pluralLabel:    "u16s",
		read:           func(b []byte) int { return int(binary.BigEndian.Uint16(b)) },
	},
}

func init() {
	registerArrayIntDecoders()
}

func registerArrayIntDecoders() {
	for _, spec := range arrayIntDecodeSpecs {
		s := spec
		registerArrayCodecBuiltinSince(
			s.packedBuiltin,
			fmt.Sprintf("Unpack %s bytes into an Array[int]; Err if length is not a multiple of %d", s.orderLabel, s.width),
			arrayIntCodecSince,
			1,
			func() types.Type {
				T := types.NewBuilder()
				return T.Func(T.Bytes()).Returns(T.App("Result", intArrayType(), T.String())).Build()
			},
			func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
				b, ok := args[0].(*eval.BytesValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected bytes, got %T", s.packedBuiltin, args[0])
				}
				if len(b.Value)%s.width != 0 {
					return resultErr(fmt.Sprintf("%s: %d bytes is not a whole number of %d-byte %s", s.packedPub, len(b.Value), s.width, s.pluralLabel)), nil
				}
				n := len(b.Value) / s.width
				out := make([]eval.Value, n)
				for i := 0; i < n; i++ {
					out[i] = &eval.IntValue{Value: s.read(b.Value[i*s.width:])}
				}
				return resultOk(eval.NewArray(out)), nil
			},
		)

		registerArrayCodecBuiltinSince(
			s.stridedBuiltin,
			fmt.Sprintf("Unpack count %s (%s) values at offset with byte stride into an Array[int]", s.orderLabel, s.typeLabel),
			arrayIntCodecSince,
			4,
			func() types.Type {
				T := types.NewBuilder()
				return T.Func(T.Bytes(), T.Int(), T.Int(), T.Int()).Returns(T.App("Result", intArrayType(), T.String())).Build()
			},
			func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
				b, offset, stride, count, err := stridedArgs(s.stridedBuiltin, args)
				if err != nil {
					return nil, err
				}
				if err := validateStridedDecode(s.stridedPub, len(b), offset, stride, count, s.width); err != nil {
					return resultErr(err.Error()), nil
				}
				out := make([]eval.Value, count)
				for i := 0; i < count; i++ {
					pos := offset + i*stride
					out[i] = &eval.IntValue{Value: s.read(b[pos:])}
				}
				return resultOk(eval.NewArray(out)), nil
			},
		)
	}
}

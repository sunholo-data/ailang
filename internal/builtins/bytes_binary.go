package builtins

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Scalar fixed-width endian readers/writers and hex decoding for std/bytes
// (Core-3, v1.8.0).
//
// Readers return Option[int] or Option[float] and return None whenever
// offset < 0, offset > len(b), or len(b)-offset < width (overflow-safe).
//
// Writers are total and never panic: integer writers truncate to the low bits
// of the target width (two's complement), and float32 writers round float64 to
// IEEE-754 binary32.

const bytesBinarySince = "v1.8.0"

func init() {
	registerBytesFromHex()
	registerBytesToStringChecked()
	registerBytesScalarIntReaders()
	registerBytesScalarFloatReaders()
	registerBytesScalarIntWriters()
	registerBytesScalarFloatWriters()
}

func optionNone() eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/option",
		TypeName:   "Option",
		CtorName:   "None",
		Fields:     []eval.Value{},
	}
}

func optionSome(v eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/option",
		TypeName:   "Option",
		CtorName:   "Some",
		Fields:     []eval.Value{v},
	}
}

func bytesInBounds(b []byte, offset, width int) bool {
	return offset >= 0 && offset <= len(b) && len(b)-offset >= width
}

// ============================================================================
// _bytes_from_hex: string -> Result[bytes, string]
// ============================================================================

func registerBytesFromHex() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/bytes",
		Name:    "_bytes_from_hex",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.String()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: bytesFromHexImpl,
		Metadata: &BuiltinMetadata{
			Description: "Decode a hexadecimal string into bytes",
			LongDesc:    "Decodes an even-length hexadecimal string (accepts both lowercase 0-9a-f and uppercase 0-9A-F) into raw bytes. Returns Err on odd length or invalid hex characters. Exact inverse of _bytes_to_hex on lowercase hex.",
			Params: []ParamDoc{
				{Name: "s", Description: "Hexadecimal string to decode"},
			},
			Returns: "Result[bytes, string]: Ok(decoded bytes) or Err(message)",
			Examples: []Example{
				{Code: `_bytes_from_hex("4142")`, Description: "Returns Ok(bytes for \"AB\")"},
				{Code: `_bytes_from_hex("000fff")`, Description: "Returns Ok(bytes [0, 15, 255])"},
				{Code: `_bytes_from_hex("xyz")`, Description: "Returns Err(invalid byte message)"},
			},
			SeeAlso:   []string{"_bytes_to_hex", "_bytes_from_base64"},
			Since:     bytesBinarySince,
			Stability: StabilityExperimental,
			Tags:      []string{"bytes", "hex", "decoding", "result"},
			Category:  "bytes",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _bytes_from_hex: %v", err))
	}
}

func bytesFromHexImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	strVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_bytes_from_hex: expected String, got %T", args[0])
	}
	decoded, err := hex.DecodeString(strVal.Value)
	if err != nil {
		return resultErr(fmt.Sprintf("fromHex: %v", err)), nil
	}
	return resultOk(&eval.BytesValue{Value: decoded}), nil
}

// ============================================================================
// _bytes_to_string_checked: bytes -> Result[string, string]
// ============================================================================

func registerBytesToStringChecked() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/bytes",
		Name:    "_bytes_to_string_checked",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.App("Result", T.String(), T.String())).Build()
		},
		Impl: bytesToStringCheckedImpl,
		Metadata: &BuiltinMetadata{
			Description: "Decode bytes as UTF-8, refusing bytes that are not valid UTF-8",
			LongDesc:    "Returns Ok(text) when b is well-formed UTF-8 (RFC 3629: no overlong forms, no surrogates, nothing above U+10FFFF), else Err naming the offset and value of the first offending byte. _bytes_to_string does not check.",
			Params: []ParamDoc{
				{Name: "b", Description: "The bytes to decode"},
			},
			Returns: "Result[string, string]: Ok(text) or Err(message)",
			Examples: []Example{
				{Code: `_bytes_to_string_checked(_bytes_from_string("hi"))`, Description: `Returns Ok("hi")`},
				{Code: `_bytes_to_string_checked(_bytes_from_ints([104, 255]))`, Description: `Returns Err("toStringChecked: invalid UTF-8 at byte offset 1 (0xff)")`},
			},
			SeeAlso:   []string{"_bytes_to_string", "_bytes_from_string"},
			Since:     "v1.9.0",
			Stability: StabilityExperimental,
			Tags:      []string{"bytes", "string", "decoding", "utf8", "result"},
			Category:  "bytes",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _bytes_to_string_checked: %v", err))
	}
}

func bytesToStringCheckedImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	bytesVal, ok := args[0].(*eval.BytesValue)
	if !ok {
		return nil, fmt.Errorf("_bytes_to_string_checked: expected Bytes, got %T", args[0])
	}
	b := bytesVal.Value
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size <= 1 {
			return resultErr(fmt.Sprintf("toStringChecked: invalid UTF-8 at byte offset %d (0x%02x)", i, b[i])), nil
		}
		i += size
	}
	return resultOk(&eval.StringValue{Value: string(b)}), nil
}

// ============================================================================
// Scalar integer readers: (bytes, int) -> Option[int]
// ============================================================================

type bytesIntCodecSpec struct {
	readName   string
	writeName  string
	width      int
	signed     bool
	order      binary.ByteOrder
	orderLabel string
	typeLabel  string
	read       func([]byte) int
	write      func(int) []byte
}

var bytesIntCodecs = []bytesIntCodecSpec{
	{
		readName: "_bytes_read_u16le", writeName: "_bytes_write_u16le", width: 2, signed: false,
		order: binary.LittleEndian, orderLabel: "little-endian", typeLabel: "u16",
		read:  func(b []byte) int { return int(binary.LittleEndian.Uint16(b)) },
		write: func(v int) []byte { var buf [2]byte; binary.LittleEndian.PutUint16(buf[:], uint16(v)); return buf[:] },
	},
	{
		readName: "_bytes_read_u16be", writeName: "_bytes_write_u16be", width: 2, signed: false,
		order: binary.BigEndian, orderLabel: "big-endian", typeLabel: "u16",
		read:  func(b []byte) int { return int(binary.BigEndian.Uint16(b)) },
		write: func(v int) []byte { var buf [2]byte; binary.BigEndian.PutUint16(buf[:], uint16(v)); return buf[:] },
	},
	{
		readName: "_bytes_read_i32le", writeName: "_bytes_write_i32le", width: 4, signed: true,
		order: binary.LittleEndian, orderLabel: "little-endian", typeLabel: "i32",
		read: func(b []byte) int { return int(int32(binary.LittleEndian.Uint32(b))) },
		write: func(v int) []byte {
			var buf [4]byte
			binary.LittleEndian.PutUint32(buf[:], uint32(int32(v)))
			return buf[:]
		},
	},
	{
		readName: "_bytes_read_i32be", writeName: "_bytes_write_i32be", width: 4, signed: true,
		order: binary.BigEndian, orderLabel: "big-endian", typeLabel: "i32",
		read: func(b []byte) int { return int(int32(binary.BigEndian.Uint32(b))) },
		write: func(v int) []byte {
			var buf [4]byte
			binary.BigEndian.PutUint32(buf[:], uint32(int32(v)))
			return buf[:]
		},
	},
	{
		readName: "_bytes_read_u32le", writeName: "_bytes_write_u32le", width: 4, signed: false,
		order: binary.LittleEndian, orderLabel: "little-endian", typeLabel: "u32",
		read:  func(b []byte) int { return int(uint64(binary.LittleEndian.Uint32(b))) },
		write: func(v int) []byte { var buf [4]byte; binary.LittleEndian.PutUint32(buf[:], uint32(v)); return buf[:] },
	},
	{
		readName: "_bytes_read_u32be", writeName: "_bytes_write_u32be", width: 4, signed: false,
		order: binary.BigEndian, orderLabel: "big-endian", typeLabel: "u32",
		read:  func(b []byte) int { return int(uint64(binary.BigEndian.Uint32(b))) },
		write: func(v int) []byte { var buf [4]byte; binary.BigEndian.PutUint32(buf[:], uint32(v)); return buf[:] },
	},
	{
		readName: "_bytes_read_i64le", writeName: "_bytes_write_i64le", width: 8, signed: true,
		order: binary.LittleEndian, orderLabel: "little-endian", typeLabel: "i64",
		read: func(b []byte) int { return int(int64(binary.LittleEndian.Uint64(b))) },
		write: func(v int) []byte {
			var buf [8]byte
			binary.LittleEndian.PutUint64(buf[:], uint64(int64(v)))
			return buf[:]
		},
	},
	{
		readName: "_bytes_read_i64be", writeName: "_bytes_write_i64be", width: 8, signed: true,
		order: binary.BigEndian, orderLabel: "big-endian", typeLabel: "i64",
		read: func(b []byte) int { return int(int64(binary.BigEndian.Uint64(b))) },
		write: func(v int) []byte {
			var buf [8]byte
			binary.BigEndian.PutUint64(buf[:], uint64(int64(v)))
			return buf[:]
		},
	},
}

func registerBytesScalarIntReaders() {
	for _, spec := range bytesIntCodecs {
		s := spec
		err := RegisterEffectBuiltin(BuiltinSpec{
			Module:  "std/bytes",
			Name:    s.readName,
			NumArgs: 2,
			IsPure:  true,
			Effect:  "",
			Type: func() types.Type {
				T := types.NewBuilder()
				return T.Func(T.Bytes(), T.Int()).Returns(T.App("Option", T.Int())).Build()
			},
			Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
				bv, ok := args[0].(*eval.BytesValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected Bytes, got %T", s.readName, args[0])
				}
				ov, ok := args[1].(*eval.IntValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected Int for offset, got %T", s.readName, args[1])
				}
				if !bytesInBounds(bv.Value, ov.Value, s.width) {
					return optionNone(), nil
				}
				return optionSome(&eval.IntValue{Value: s.read(bv.Value[ov.Value : ov.Value+s.width])}), nil
			},
			Metadata: &BuiltinMetadata{
				Description: fmt.Sprintf("Read a %s %s integer at byte offset (returns None if out of bounds)", s.orderLabel, s.typeLabel),
				Params: []ParamDoc{
					{Name: "b", Description: "Source byte slice"},
					{Name: "offset", Description: "Zero-based byte offset (must be >= 0)"},
				},
				Returns:   "Option[int]: Some(value) if in bounds, None otherwise",
				SeeAlso:   []string{s.writeName, "_bytes_byte_at"},
				Since:     bytesBinarySince,
				Stability: StabilityExperimental,
				Tags:      []string{"bytes", "binary", "read", s.typeLabel},
				Category:  "bytes",
			},
		})
		if err != nil {
			panic(fmt.Sprintf("failed to register %s: %v", s.readName, err))
		}
	}
}

func registerBytesScalarIntWriters() {
	for _, spec := range bytesIntCodecs {
		s := spec
		err := RegisterEffectBuiltin(BuiltinSpec{
			Module:  "std/bytes",
			Name:    s.writeName,
			NumArgs: 1,
			IsPure:  true,
			Effect:  "",
			Type: func() types.Type {
				T := types.NewBuilder()
				return T.Func(T.Int()).Returns(T.Bytes()).Build()
			},
			Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
				iv, ok := args[0].(*eval.IntValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected Int, got %T", s.writeName, args[0])
				}
				return &eval.BytesValue{Value: s.write(iv.Value)}, nil
			},
			Metadata: &BuiltinMetadata{
				Description: fmt.Sprintf("Encode an integer as %d-byte %s %s bytes (truncates to low %d bits)", s.width, s.orderLabel, s.typeLabel, s.width*8),
				Params: []ParamDoc{
					{Name: "v", Description: "Integer value to encode (two's-complement truncation to target width)"},
				},
				Returns:   fmt.Sprintf("bytes of length %d", s.width),
				SeeAlso:   []string{s.readName, "_bytes_from_ints"},
				Since:     bytesBinarySince,
				Stability: StabilityExperimental,
				Tags:      []string{"bytes", "binary", "write", s.typeLabel},
				Category:  "bytes",
			},
		})
		if err != nil {
			panic(fmt.Sprintf("failed to register %s: %v", s.writeName, err))
		}
	}
}

// ============================================================================
// Scalar float readers & writers
// ============================================================================

type bytesFloatCodecSpec struct {
	readName   string
	writeName  string
	width      int
	orderLabel string
	typeLabel  string
	read       func([]byte) float64
	write      func(float64) []byte
}

var bytesFloatCodecs = []bytesFloatCodecSpec{
	{
		readName: "_bytes_read_f32le", writeName: "_bytes_write_f32le", width: 4,
		orderLabel: "little-endian", typeLabel: "f32",
		read: func(b []byte) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))) },
		write: func(v float64) []byte {
			var buf [4]byte
			binary.LittleEndian.PutUint32(buf[:], math.Float32bits(float32(v)))
			return buf[:]
		},
	},
	{
		readName: "_bytes_read_f32be", writeName: "_bytes_write_f32be", width: 4,
		orderLabel: "big-endian", typeLabel: "f32",
		read: func(b []byte) float64 { return float64(math.Float32frombits(binary.BigEndian.Uint32(b))) },
		write: func(v float64) []byte {
			var buf [4]byte
			binary.BigEndian.PutUint32(buf[:], math.Float32bits(float32(v)))
			return buf[:]
		},
	},
	{
		readName: "_bytes_read_f64le", writeName: "_bytes_write_f64le", width: 8,
		orderLabel: "little-endian", typeLabel: "f64",
		read: func(b []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b)) },
		write: func(v float64) []byte {
			var buf [8]byte
			binary.LittleEndian.PutUint64(buf[:], math.Float64bits(v))
			return buf[:]
		},
	},
	{
		readName: "_bytes_read_f64be", writeName: "_bytes_write_f64be", width: 8,
		orderLabel: "big-endian", typeLabel: "f64",
		read: func(b []byte) float64 { return math.Float64frombits(binary.BigEndian.Uint64(b)) },
		write: func(v float64) []byte {
			var buf [8]byte
			binary.BigEndian.PutUint64(buf[:], math.Float64bits(v))
			return buf[:]
		},
	},
}

func registerBytesScalarFloatReaders() {
	for _, spec := range bytesFloatCodecs {
		s := spec
		err := RegisterEffectBuiltin(BuiltinSpec{
			Module:  "std/bytes",
			Name:    s.readName,
			NumArgs: 2,
			IsPure:  true,
			Effect:  "",
			Type: func() types.Type {
				T := types.NewBuilder()
				return T.Func(T.Bytes(), T.Int()).Returns(T.App("Option", T.Float())).Build()
			},
			Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
				bv, ok := args[0].(*eval.BytesValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected Bytes, got %T", s.readName, args[0])
				}
				ov, ok := args[1].(*eval.IntValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected Int for offset, got %T", s.readName, args[1])
				}
				if !bytesInBounds(bv.Value, ov.Value, s.width) {
					return optionNone(), nil
				}
				return optionSome(&eval.FloatValue{Value: s.read(bv.Value[ov.Value : ov.Value+s.width])}), nil
			},
			Metadata: &BuiltinMetadata{
				Description: fmt.Sprintf("Read a %s IEEE-754 %s float at byte offset (returns None if out of bounds)", s.orderLabel, s.typeLabel),
				Params: []ParamDoc{
					{Name: "b", Description: "Source byte slice"},
					{Name: "offset", Description: "Zero-based byte offset (must be >= 0)"},
				},
				Returns:   "Option[float]: Some(value) if in bounds, None otherwise",
				SeeAlso:   []string{s.writeName, "_bytes_byte_at"},
				Since:     bytesBinarySince,
				Stability: StabilityExperimental,
				Tags:      []string{"bytes", "binary", "read", s.typeLabel, "float"},
				Category:  "bytes",
			},
		})
		if err != nil {
			panic(fmt.Sprintf("failed to register %s: %v", s.readName, err))
		}
	}
}

func registerBytesScalarFloatWriters() {
	for _, spec := range bytesFloatCodecs {
		s := spec
		err := RegisterEffectBuiltin(BuiltinSpec{
			Module:  "std/bytes",
			Name:    s.writeName,
			NumArgs: 1,
			IsPure:  true,
			Effect:  "",
			Type: func() types.Type {
				T := types.NewBuilder()
				return T.Func(T.Float()).Returns(T.Bytes()).Build()
			},
			Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
				fv, ok := args[0].(*eval.FloatValue)
				if !ok {
					return nil, fmt.Errorf("%s: expected Float, got %T", s.writeName, args[0])
				}
				return &eval.BytesValue{Value: s.write(fv.Value)}, nil
			},
			Metadata: &BuiltinMetadata{
				Description: fmt.Sprintf("Encode a float as %d-byte %s IEEE-754 %s bytes", s.width, s.orderLabel, s.typeLabel),
				Params: []ParamDoc{
					{Name: "v", Description: "Float value to encode (float32 rounds from float64)"},
				},
				Returns:   fmt.Sprintf("bytes of length %d", s.width),
				SeeAlso:   []string{s.readName, "_bytes_from_ints"},
				Since:     bytesBinarySince,
				Stability: StabilityExperimental,
				Tags:      []string{"bytes", "binary", "write", s.typeLabel, "float"},
				Category:  "bytes",
			},
		})
		if err != nil {
			panic(fmt.Sprintf("failed to register %s: %v", s.writeName, err))
		}
	}
}

package vm

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"

	"github.com/sunholo-data/ailang/internal/builtins"
	"github.com/sunholo-data/ailang/internal/bytecode"
)

// Native VM handlers for Core-3 (v1.8.0):
//   - std/bytes: fromHex + scalar endian readers/writers (u16, i32, u32, i64, f32, f64)
//   - std/gzip: compressBytes, decompressBytes
//   - std/deflate: compressBytes, decompressBytes, zlibCompressBytes, zlibDecompressBytes
//   - std/zip: listEntriesFromBytes, readEntryFromBytes, createArchiveBytes
//
// Registered into bytecode.BuiltinNames and vm.BuiltinTable by @core-integrator.

func vmBytesArg(name string, args []bytecode.Value, i int) ([]byte, error) {
	if args[i].Tag != bytecode.TagBytes {
		return nil, fmt.Errorf("%s: arg %d must be bytes, got %s", name, i, args[i].Tag)
	}
	return args[i].AsBytes().B, nil
}

func vmOptionNone() bytecode.Value {
	return bytecode.NewADT(bytecode.OptionType, optionTagNone)
}

func vmOptionSome(v bytecode.Value) bytecode.Value {
	return bytecode.NewADT(bytecode.OptionType, optionTagSome, v)
}

func vmBytesVal(b []byte) bytecode.Value {
	return bytecode.NewBytes(&bytecode.BytesObj{B: b})
}

func vmBytesInBounds(b []byte, offset, width int) bool {
	return offset >= 0 && offset <= len(b) && len(b)-offset >= width
}

// ============================================================================
// std/bytes: fromHex
// ============================================================================

func builtinBytesFromHex(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("__bytes_from_hex", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	if args[0].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("__bytes_from_hex: expected string, got %s", args[0].Tag)
	}
	decoded, err := hex.DecodeString(args[0].AsString())
	if err != nil {
		return vmResultErr(fmt.Sprintf("fromHex: %v", err)), nil
	}
	return vmResultOk(vmBytesVal(decoded)), nil
}

// ============================================================================
// std/bytes: scalar endian readers
// ============================================================================

func vmReadIntAt(name string, args []bytecode.Value, width int, decode func([]byte) int64) (bytecode.Value, error) {
	if err := arity(name, args, 2); err != nil {
		return bytecode.Value{}, err
	}
	b, err := vmBytesArg(name, args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	off, err := intArg(name, args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	if !vmBytesInBounds(b, off, width) {
		return vmOptionNone(), nil
	}
	return vmOptionSome(bytecode.NewInt(decode(b[off : off+width]))), nil
}

func vmReadFloatAt(name string, args []bytecode.Value, width int, decode func([]byte) float64) (bytecode.Value, error) {
	if err := arity(name, args, 2); err != nil {
		return bytecode.Value{}, err
	}
	b, err := vmBytesArg(name, args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	off, err := intArg(name, args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	if !vmBytesInBounds(b, off, width) {
		return vmOptionNone(), nil
	}
	return vmOptionSome(bytecode.NewFloat(decode(b[off : off+width]))), nil
}

func builtinBytesReadU16LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_u16le", args, 2, func(b []byte) int64 { return int64(binary.LittleEndian.Uint16(b)) })
}

func builtinBytesReadU16BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_u16be", args, 2, func(b []byte) int64 { return int64(binary.BigEndian.Uint16(b)) })
}

func builtinBytesReadI32LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_i32le", args, 4, func(b []byte) int64 { return int64(int32(binary.LittleEndian.Uint32(b))) })
}

func builtinBytesReadI32BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_i32be", args, 4, func(b []byte) int64 { return int64(int32(binary.BigEndian.Uint32(b))) })
}

func builtinBytesReadU32LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_u32le", args, 4, func(b []byte) int64 { return int64(binary.LittleEndian.Uint32(b)) })
}

func builtinBytesReadU32BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_u32be", args, 4, func(b []byte) int64 { return int64(binary.BigEndian.Uint32(b)) })
}

func builtinBytesReadI64LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_i64le", args, 8, func(b []byte) int64 { return int64(binary.LittleEndian.Uint64(b)) })
}

func builtinBytesReadI64BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadIntAt("__bytes_read_i64be", args, 8, func(b []byte) int64 { return int64(binary.BigEndian.Uint64(b)) })
}

func builtinBytesReadF32LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadFloatAt("__bytes_read_f32le", args, 4, func(b []byte) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))) })
}

func builtinBytesReadF32BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadFloatAt("__bytes_read_f32be", args, 4, func(b []byte) float64 { return float64(math.Float32frombits(binary.BigEndian.Uint32(b))) })
}

func builtinBytesReadF64LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadFloatAt("__bytes_read_f64le", args, 8, func(b []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b)) })
}

func builtinBytesReadF64BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmReadFloatAt("__bytes_read_f64be", args, 8, func(b []byte) float64 { return math.Float64frombits(binary.BigEndian.Uint64(b)) })
}

// ============================================================================
// std/bytes: scalar endian writers
// ============================================================================

func vmWriteInt(name string, args []bytecode.Value, encode func(int64) []byte) (bytecode.Value, error) {
	if err := arity(name, args, 1); err != nil {
		return bytecode.Value{}, err
	}
	if args[0].Tag != bytecode.TagInt {
		return bytecode.Value{}, fmt.Errorf("%s: expected int, got %s", name, args[0].Tag)
	}
	return vmBytesVal(encode(args[0].Int)), nil
}

func vmWriteFloat(name string, args []bytecode.Value, encode func(float64) []byte) (bytecode.Value, error) {
	if err := arity(name, args, 1); err != nil {
		return bytecode.Value{}, err
	}
	if args[0].Tag != bytecode.TagFloat {
		return bytecode.Value{}, fmt.Errorf("%s: expected float, got %s", name, args[0].Tag)
	}
	return vmBytesVal(encode(args[0].Float())), nil
}

func builtinBytesWriteU16LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_u16le", args, func(v int64) []byte { var b [2]byte; binary.LittleEndian.PutUint16(b[:], uint16(v)); return b[:] })
}

func builtinBytesWriteU16BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_u16be", args, func(v int64) []byte { var b [2]byte; binary.BigEndian.PutUint16(b[:], uint16(v)); return b[:] })
}

func builtinBytesWriteI32LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_i32le", args, func(v int64) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(int32(v)))
		return b[:]
	})
}

func builtinBytesWriteI32BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_i32be", args, func(v int64) []byte { var b [4]byte; binary.BigEndian.PutUint32(b[:], uint32(int32(v))); return b[:] })
}

func builtinBytesWriteU32LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_u32le", args, func(v int64) []byte { var b [4]byte; binary.LittleEndian.PutUint32(b[:], uint32(v)); return b[:] })
}

func builtinBytesWriteU32BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_u32be", args, func(v int64) []byte { var b [4]byte; binary.BigEndian.PutUint32(b[:], uint32(v)); return b[:] })
}

func builtinBytesWriteI64LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_i64le", args, func(v int64) []byte { var b [8]byte; binary.LittleEndian.PutUint64(b[:], uint64(v)); return b[:] })
}

func builtinBytesWriteI64BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteInt("__bytes_write_i64be", args, func(v int64) []byte { var b [8]byte; binary.BigEndian.PutUint64(b[:], uint64(v)); return b[:] })
}

func builtinBytesWriteF32LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteFloat("__bytes_write_f32le", args, func(v float64) []byte {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], math.Float32bits(float32(v)))
		return b[:]
	})
}

func builtinBytesWriteF32BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteFloat("__bytes_write_f32be", args, func(v float64) []byte {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], math.Float32bits(float32(v)))
		return b[:]
	})
}

func builtinBytesWriteF64LE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteFloat("__bytes_write_f64le", args, func(v float64) []byte {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
		return b[:]
	})
}

func builtinBytesWriteF64BE(args []bytecode.Value) (bytecode.Value, error) {
	return vmWriteFloat("__bytes_write_f64be", args, func(v float64) []byte {
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], math.Float64bits(v))
		return b[:]
	})
}

// ============================================================================
// std/gzip, std/deflate, std/zip bytes-native handlers
// ============================================================================

func vmCompressBytes(name string, args []bytecode.Value, fn func([]byte, int) ([]byte, error)) (bytecode.Value, error) {
	if err := arity(name, args, 2); err != nil {
		return bytecode.Value{}, err
	}
	b, err := vmBytesArg(name, args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	level, err := intArg(name, args, 1)
	if err != nil {
		return bytecode.Value{}, err
	}
	out, cerr := fn(b, level)
	if cerr != nil {
		return vmResultErr(cerr.Error()), nil
	}
	return vmResultOk(vmBytesVal(out)), nil
}

func vmDecompressBytes(name string, args []bytecode.Value, fn func([]byte) ([]byte, error)) (bytecode.Value, error) {
	if err := arity(name, args, 1); err != nil {
		return bytecode.Value{}, err
	}
	b, err := vmBytesArg(name, args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	out, derr := fn(b)
	if derr != nil {
		return vmResultErr(derr.Error()), nil
	}
	return vmResultOk(vmBytesVal(out)), nil
}

func builtinGzipCompressBytes(args []bytecode.Value) (bytecode.Value, error) {
	return vmCompressBytes("__gzip_compress_bytes", args, builtins.GzipCompressBytes)
}

func builtinGzipDecompressBytes(args []bytecode.Value) (bytecode.Value, error) {
	return vmDecompressBytes("__gzip_decompress_bytes", args, builtins.GzipDecompressBytes)
}

func builtinDeflateCompressBytes(args []bytecode.Value) (bytecode.Value, error) {
	return vmCompressBytes("__deflate_compress_bytes", args, builtins.DeflateCompressBytes)
}

func builtinDeflateDecompressBytes(args []bytecode.Value) (bytecode.Value, error) {
	return vmDecompressBytes("__deflate_decompress_bytes", args, builtins.DeflateDecompressBytes)
}

func builtinDeflateZlibCompressBytes(args []bytecode.Value) (bytecode.Value, error) {
	return vmCompressBytes("__deflate_zlib_compress_bytes", args, builtins.ZlibCompressBytes)
}

func builtinDeflateZlibDecompressBytes(args []bytecode.Value) (bytecode.Value, error) {
	return vmDecompressBytes("__deflate_zlib_decompress_bytes", args, builtins.ZlibDecompressBytes)
}

func builtinZipListEntriesFromBytes(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("__zip_list_entries_from_bytes", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	b, err := vmBytesArg("__zip_list_entries_from_bytes", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	names, zerr := builtins.ZipListEntriesBytes(b)
	if zerr != nil {
		return vmResultErr(zerr.Error()), nil
	}
	elems := make([]bytecode.Value, len(names))
	for i, n := range names {
		elems[i] = bytecode.NewString(n)
	}
	return vmResultOk(bytecode.NewList(elems)), nil
}

func builtinZipReadEntryFromBytes(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("__zip_read_entry_from_bytes", args, 2); err != nil {
		return bytecode.Value{}, err
	}
	b, err := vmBytesArg("__zip_read_entry_from_bytes", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	if args[1].Tag != bytecode.TagString {
		return bytecode.Value{}, fmt.Errorf("__zip_read_entry_from_bytes: arg 1 must be string, got %s", args[1].Tag)
	}
	out, zerr := builtins.ZipReadEntryBytes(b, args[1].AsString())
	if zerr != nil {
		return vmResultErr(zerr.Error()), nil
	}
	return vmResultOk(vmBytesVal(out)), nil
}

func builtinZipCreateArchiveBytes(args []bytecode.Value) (bytecode.Value, error) {
	if err := arity("__zip_create_archive_bytes", args, 1); err != nil {
		return bytecode.Value{}, err
	}
	list, err := listArg("__zip_create_archive_bytes", args, 0)
	if err != nil {
		return bytecode.Value{}, err
	}
	entries := make([]builtins.ZipRawEntry, len(list))
	for i, elem := range list {
		if elem.Tag != bytecode.TagRecord {
			return vmResultErr(fmt.Sprintf("entry %d: expected record, got %s", i, elem.Tag)), nil
		}
		var name string
		var data []byte
		var hasName, hasData bool
		for _, f := range elem.AsRecord() {
			switch f.Name {
			case "name":
				if f.Value.Tag != bytecode.TagString {
					return vmResultErr(fmt.Sprintf("entry %d: 'name' field must be string", i)), nil
				}
				name = f.Value.AsString()
				hasName = true
			case "data":
				if f.Value.Tag != bytecode.TagBytes {
					return vmResultErr(fmt.Sprintf("entry %d: 'data' field must be bytes", i)), nil
				}
				data = f.Value.AsBytes().B
				hasData = true
			}
		}
		if !hasName {
			return vmResultErr(fmt.Sprintf("entry %d: 'name' field must be string", i)), nil
		}
		if !hasData {
			return vmResultErr(fmt.Sprintf("entry %d: 'data' field must be bytes", i)), nil
		}
		entries[i] = builtins.ZipRawEntry{Name: name, Data: data}
	}
	out, zerr := builtins.ZipCreateArchiveBytes(entries)
	if zerr != nil {
		return vmResultErr(zerr.Error()), nil
	}
	return vmResultOk(vmBytesVal(out)), nil
}

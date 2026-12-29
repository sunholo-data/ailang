package builtins

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Bytes-native pure compression and in-memory ZIP helpers (Core-3, v1.7.0).
//
// Unlike the legacy base64-in/base64-out helpers in gzip.go, deflate.go,
// zip_memory.go, and zip_read_memory.go, these accept and return raw `bytes`
// directly. All safety limits (100 MB decompression cap, 10,000 entry limit,
// 100 MB total archive budget, path traversal rejection) match the existing
// implementations verbatim.
//
// Exported Go helpers (GzipCompressBytes, etc.) are shared with
// internal/vm/builtins_bytes_binary.go so the evaluator and bytecode VM have
// identical behavior and safety bounds.

const compressionBytesSince = "v1.7.0"

// ZipRawEntry is one in-memory ZIP archive entry with raw bytes payload.
type ZipRawEntry struct {
	Name string
	Data []byte
}

func init() {
	registerGzipCompressBytes()
	registerGzipDecompressBytes()
	registerDeflateCompressBytes()
	registerDeflateDecompressBytes()
	registerDeflateZlibCompressBytes()
	registerDeflateZlibDecompressBytes()
	registerZipListEntriesFromBytes()
	registerZipReadEntryFromBytes()
	registerZipCreateArchiveBytes()
}

// ============================================================================
// Shared pure Go helpers (used by evaluator builtins AND native VM handlers)
// ============================================================================

// GzipCompressBytes compresses raw bytes with gzip (RFC 1952) at level [-1..9].
func GzipCompressBytes(raw []byte, level int) ([]byte, error) {
	if err := validateDeflateLevel(level); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		return nil, fmt.Errorf("gzip writer error: %v", err)
	}
	if _, err := gw.Write(raw); err != nil {
		_ = gw.Close()
		return nil, fmt.Errorf("gzip write error: %v", err)
	}
	if err := gw.Close(); err != nil {
		return nil, fmt.Errorf("gzip close error: %v", err)
	}
	return buf.Bytes(), nil
}

// GzipDecompressBytes decompresses gzip (RFC 1952) bytes with the 100 MB cap.
func GzipDecompressBytes(data []byte) ([]byte, error) {
	return gunzipBounded(data)
}

// DeflateCompressBytes compresses raw bytes with raw deflate (RFC 1951) at level [-1..9].
func DeflateCompressBytes(raw []byte, level int) ([]byte, error) {
	if err := validateDeflateLevel(level); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	fw, err := flate.NewWriter(&buf, level)
	if err != nil {
		return nil, fmt.Errorf("deflate writer error: %v", err)
	}
	if _, err := fw.Write(raw); err != nil {
		_ = fw.Close()
		return nil, fmt.Errorf("deflate write error: %v", err)
	}
	if err := fw.Close(); err != nil {
		return nil, fmt.Errorf("deflate close error: %v", err)
	}
	return buf.Bytes(), nil
}

// DeflateDecompressBytes inflates raw deflate (RFC 1951) bytes with the 100 MB cap.
func DeflateDecompressBytes(data []byte) ([]byte, error) {
	fr := flate.NewReader(bytes.NewReader(data))
	defer fr.Close()
	return readBounded(fr, "deflate read error")
}

// ZlibCompressBytes compresses raw bytes with zlib (RFC 1950) framing at level [-1..9].
func ZlibCompressBytes(raw []byte, level int) ([]byte, error) {
	if err := validateDeflateLevel(level); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, level)
	if err != nil {
		return nil, fmt.Errorf("zlib writer error: %v", err)
	}
	if _, err := zw.Write(raw); err != nil {
		_ = zw.Close()
		return nil, fmt.Errorf("zlib write error: %v", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zlib close error: %v", err)
	}
	return buf.Bytes(), nil
}

// ZlibDecompressBytes inflates zlib (RFC 1950) bytes with the 100 MB cap.
func ZlibDecompressBytes(data []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid zlib stream: %v (input may be raw deflate — use std/deflate.decompressBytes instead)", err)
	}
	defer zr.Close()
	return readBounded(zr, "zlib read error")
}

func openZipRawBytesReader(raw []byte) (*zip.Reader, error) {
	if zipMaxArchiveContentSize > 0 && len(raw) > zipMaxArchiveContentSize {
		return nil, fmt.Errorf("archive too large: %d bytes (max %d)", len(raw), zipMaxArchiveContentSize)
	}
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("cannot open ZIP: %v", err)
	}
	return r, nil
}

// ZipListEntriesBytes returns all entry names in an in-memory ZIP byte slice.
func ZipListEntriesBytes(raw []byte) ([]string, error) {
	r, err := openZipRawBytesReader(raw)
	if err != nil {
		return nil, err
	}
	if len(r.File) > zipMaxEntries {
		return nil, fmt.Errorf("too many entries: %d (max %d)", len(r.File), zipMaxEntries)
	}
	names := make([]string, len(r.File))
	for i, f := range r.File {
		names[i] = f.Name
	}
	return names, nil
}

// ZipReadEntryBytes reads a single named entry as raw bytes from an in-memory ZIP byte slice.
func ZipReadEntryBytes(raw []byte, entryName string) ([]byte, error) {
	if strings.Contains(entryName, "..") {
		return nil, fmt.Errorf("path traversal rejected: %s", entryName)
	}
	r, err := openZipRawBytesReader(raw)
	if err != nil {
		return nil, err
	}
	return readZipEntryByName(r, entryName)
}

// ZipCreateArchiveBytes builds a deterministic in-memory ZIP archive from raw byte entries.
// Entries carry the zero time.Time (MS-DOS epoch), matching buildArchiveWithBytes.
func ZipCreateArchiveBytes(entries []ZipRawEntry) ([]byte, error) {
	if len(entries) > zipMaxEntries {
		return nil, fmt.Errorf("too many entries: %d (max %d)", len(entries), zipMaxEntries)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	total := 0
	var writeErr error
	for i, e := range entries {
		if strings.Contains(e.Name, "..") {
			writeErr = fmt.Errorf("entry %d: path traversal rejected: %s", i, e.Name)
			break
		}
		if len(e.Data) > zipMaxDecompressedSize {
			writeErr = fmt.Errorf("entry %d: data too large: %d bytes (max %d)", i, len(e.Data), zipMaxDecompressedSize)
			break
		}
		if zipMaxArchiveContentSize > 0 {
			total += len(e.Data)
			if total > zipMaxArchiveContentSize {
				writeErr = fmt.Errorf("createArchiveBytes: archive contents too large: %d bytes (max %d)", total, zipMaxArchiveContentSize)
				break
			}
		}
		ew, err := w.Create(e.Name)
		if err != nil {
			writeErr = fmt.Errorf("entry %d: cannot create: %v", i, err)
			break
		}
		if _, err := ew.Write(e.Data); err != nil {
			writeErr = fmt.Errorf("entry %d: write error: %v", i, err)
			break
		}
	}
	if cerr := w.Close(); cerr != nil && writeErr == nil {
		writeErr = fmt.Errorf("close archive: %v", cerr)
	}
	if writeErr != nil {
		return nil, writeErr
	}
	return buf.Bytes(), nil
}

// ============================================================================
// std/gzip bytes-native registrations
// ============================================================================

func registerGzipCompressBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/gzip",
		Name:    "_gzip_compress_bytes",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Int()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			bv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_gzip_compress_bytes: expected Bytes for data, got %T", args[0])
			}
			lv, ok := args[1].(*eval.IntValue)
			if !ok {
				return nil, fmt.Errorf("_gzip_compress_bytes: expected Int for level, got %T", args[1])
			}
			out, err := GzipCompressBytes(bv.Value, lv.Value)
			if err != nil {
				return gzipMakeErr(err.Error()), nil
			}
			return gzipMakeOk(&eval.BytesValue{Value: out}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Gzip-compress raw bytes at level [-1..9] (bytes in, bytes out)",
			Params: []ParamDoc{
				{Name: "data", Description: "Raw bytes to compress"},
				{Name: "level", Description: "Compression level: 0 (none) to 9 (best), or -1 for default (6)"},
			},
			Returns:   "Result[bytes, string]",
			SeeAlso:   []string{"_gzip_decompress_bytes", "_gzip_compress"},
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"gzip", "compress", "bytes", "pure"},
			Category:  "gzip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _gzip_compress_bytes: %v", err))
	}
}

func registerGzipDecompressBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/gzip",
		Name:    "_gzip_decompress_bytes",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			bv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_gzip_decompress_bytes: expected Bytes, got %T", args[0])
			}
			out, err := GzipDecompressBytes(bv.Value)
			if err != nil {
				return gzipMakeErr(err.Error()), nil
			}
			return gzipMakeOk(&eval.BytesValue{Value: out}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Decompress gzip bytes with a 100 MB safety cap (bytes in, bytes out)",
			Params: []ParamDoc{
				{Name: "data", Description: "Gzip-compressed bytes"},
			},
			Returns:   "Result[bytes, string]",
			SeeAlso:   []string{"_gzip_compress_bytes", "_gzip_decompress"},
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"gzip", "decompress", "bytes", "pure"},
			Category:  "gzip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _gzip_decompress_bytes: %v", err))
	}
}

// ============================================================================
// std/deflate bytes-native registrations (raw RFC 1951 & zlib RFC 1950)
// ============================================================================

func registerDeflateCompressBytes() {
	registerDeflateBytesPair("_deflate_compress_bytes",
		"Compress raw bytes to a raw deflate (RFC 1951) stream at level [-1..9]",
		[]string{"_deflate_decompress_bytes", "_deflate_zlib_compress_bytes"},
		DeflateCompressBytes)
}

func registerDeflateZlibCompressBytes() {
	registerDeflateBytesPair("_deflate_zlib_compress_bytes",
		"Compress raw bytes to a zlib (RFC 1950) stream (PNG/PDF/HTTP) at level [-1..9]",
		[]string{"_deflate_zlib_decompress_bytes", "_deflate_compress_bytes"},
		ZlibCompressBytes)
}

func registerDeflateBytesPair(name, desc string, seeAlso []string, fn func([]byte, int) ([]byte, error)) {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  deflateModule,
		Name:    name,
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.Int()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			bv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("%s: expected Bytes for data, got %T", name, args[0])
			}
			lv, ok := args[1].(*eval.IntValue)
			if !ok {
				return nil, fmt.Errorf("%s: expected Int for level, got %T", name, args[1])
			}
			out, err := fn(bv.Value, lv.Value)
			if err != nil {
				return deflateMakeErr(err.Error()), nil
			}
			return deflateMakeOk(&eval.BytesValue{Value: out}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: desc,
			Params: []ParamDoc{
				{Name: "data", Description: "Raw bytes to compress"},
				{Name: "level", Description: "Compression level: 0 (none) to 9 (best), or -1 for default (6)"},
			},
			Returns:   "Result[bytes, string]",
			SeeAlso:   seeAlso,
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"deflate", "compress", "bytes", "pure"},
			Category:  "deflate",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register %s: %v", name, err))
	}
}

func registerDeflateDecompressBytes() {
	registerDeflateBytesSingle("_deflate_decompress_bytes",
		"Inflate raw deflate (RFC 1951) bytes with a 100 MB safety cap",
		[]string{"_deflate_compress_bytes", "_deflate_zlib_decompress_bytes"},
		DeflateDecompressBytes)
}

func registerDeflateZlibDecompressBytes() {
	registerDeflateBytesSingle("_deflate_zlib_decompress_bytes",
		"Inflate zlib (RFC 1950) bytes (PNG/PDF/HTTP) with a 100 MB safety cap",
		[]string{"_deflate_zlib_compress_bytes", "_deflate_decompress_bytes"},
		ZlibDecompressBytes)
}

func registerDeflateBytesSingle(name, desc string, seeAlso []string, fn func([]byte) ([]byte, error)) {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  deflateModule,
		Name:    name,
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			bv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("%s: expected Bytes, got %T", name, args[0])
			}
			out, err := fn(bv.Value)
			if err != nil {
				return deflateMakeErr(err.Error()), nil
			}
			return deflateMakeOk(&eval.BytesValue{Value: out}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: desc,
			Params: []ParamDoc{
				{Name: "data", Description: "Compressed bytes"},
			},
			Returns:   "Result[bytes, string]",
			SeeAlso:   seeAlso,
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"deflate", "decompress", "bytes", "pure"},
			Category:  "deflate",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register %s: %v", name, err))
	}
}

// ============================================================================
// std/zip bytes-native pure in-memory registrations
// ============================================================================

func registerZipListEntriesFromBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_list_entries_from_bytes",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes()).Returns(T.App("Result", T.List(T.String()), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			bv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_zip_list_entries_from_bytes: expected Bytes, got %T", args[0])
			}
			names, err := ZipListEntriesBytes(bv.Value)
			if err != nil {
				return zipMakeErr(err.Error()), nil
			}
			elems := make([]eval.Value, len(names))
			for i, n := range names {
				elems[i] = &eval.StringValue{Value: n}
			}
			return zipMakeOk(&eval.ListValue{Elements: elems}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "List entry names in an in-memory ZIP archive held as raw bytes (pure, no FS)",
			Params: []ParamDoc{
				{Name: "data", Description: "Raw ZIP archive bytes"},
			},
			Returns:   "Result[[string], string]",
			SeeAlso:   []string{"_zip_read_entry_from_bytes", "_zip_create_archive_bytes", "_zip_listEntriesBytes"},
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"zip", "archive", "list", "bytes", "pure"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_list_entries_from_bytes: %v", err))
	}
}

func registerZipReadEntryFromBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_read_entry_from_bytes",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			return T.Func(T.Bytes(), T.String()).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			bv, ok := args[0].(*eval.BytesValue)
			if !ok {
				return nil, fmt.Errorf("_zip_read_entry_from_bytes: expected Bytes for data, got %T", args[0])
			}
			ev, ok := args[1].(*eval.StringValue)
			if !ok {
				return nil, fmt.Errorf("_zip_read_entry_from_bytes: expected String for entry, got %T", args[1])
			}
			out, err := ZipReadEntryBytes(bv.Value, ev.Value)
			if err != nil {
				return zipMakeErr(err.Error()), nil
			}
			return zipMakeOk(&eval.BytesValue{Value: out}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Read a binary entry as raw bytes from an in-memory ZIP archive (pure, no FS)",
			Params: []ParamDoc{
				{Name: "data", Description: "Raw ZIP archive bytes"},
				{Name: "entry", Description: "Entry path within the archive"},
			},
			Returns:   "Result[bytes, string]",
			SeeAlso:   []string{"_zip_list_entries_from_bytes", "_zip_create_archive_bytes", "_zip_readEntryBytesFrom"},
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"zip", "archive", "read", "bytes", "pure"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_read_entry_from_bytes: %v", err))
	}
}

func registerZipCreateArchiveBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_create_archive_bytes",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type: func() types.Type {
			T := types.NewBuilder()
			entryType := T.Record(
				types.Field("name", T.String()),
				types.Field("data", T.Bytes()),
			)
			return T.Func(T.List(entryType)).Returns(T.App("Result", T.Bytes(), T.String())).Build()
		},
		Impl: func(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
			lv, ok := args[0].(*eval.ListValue)
			if !ok {
				return nil, fmt.Errorf("_zip_create_archive_bytes: expected List for entries, got %T", args[0])
			}
			entries := make([]ZipRawEntry, len(lv.Elements))
			for i, elem := range lv.Elements {
				rec, ok := elem.(*eval.RecordValue)
				if !ok {
					return zipMakeErr(fmt.Sprintf("entry %d: expected record, got %T", i, elem)), nil
				}
				nv, ok := rec.Fields["name"].(*eval.StringValue)
				if !ok {
					return zipMakeErr(fmt.Sprintf("entry %d: 'name' field must be string", i)), nil
				}
				dv, ok := rec.Fields["data"].(*eval.BytesValue)
				if !ok {
					return zipMakeErr(fmt.Sprintf("entry %d: 'data' field must be bytes", i)), nil
				}
				entries[i] = ZipRawEntry{Name: nv.Value, Data: dv.Value}
			}
			out, err := ZipCreateArchiveBytes(entries)
			if err != nil {
				return zipMakeErr(err.Error()), nil
			}
			return zipMakeOk(&eval.BytesValue{Value: out}), nil
		},
		Metadata: &BuiltinMetadata{
			Description: "Build a deterministic in-memory ZIP archive from raw byte entries (pure, no FS)",
			Params: []ParamDoc{
				{Name: "entries", Description: "List of {name: string, data: bytes} records"},
			},
			Returns:   "Result[bytes, string]",
			SeeAlso:   []string{"_zip_read_entry_from_bytes", "_zip_list_entries_from_bytes", "_zip_buildArchiveWithBytes"},
			Since:     compressionBytesSince,
			Stability: StabilityExperimental,
			Tags:      []string{"zip", "archive", "create", "build", "bytes", "pure"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_create_archive_bytes: %v", err))
	}
}

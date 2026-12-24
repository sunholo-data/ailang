package builtins

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// ZIP archive builtins for AILANG
// These provide read-only ZIP archive access with capability-based security
// Part of M-STDLIB-ZIP (v0.7.3)

const (
	zipMaxEntries          = 10000
	zipMaxDecompressedSize = 100 * 1024 * 1024 // 100MB
)

func init() {
	registerZipListEntries()
	registerZipReadEntry()
	registerZipReadEntryBytes()
	registerZipCreateArchive()
	registerZipCreateArchiveWithBytes()
}

// Result helpers for Ok/Err return values

func zipMakeOk(val eval.Value) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Ok",
		Fields:     []eval.Value{val},
	}
}

func zipMakeErr(msg string) eval.Value {
	return &eval.TaggedValue{
		ModulePath: "std/result",
		TypeName:   "Result",
		CtorName:   "Err",
		Fields:     []eval.Value{&eval.StringValue{Value: msg}},
	}
}

// ============================================================================
// _zip_listEntries: string -> Result[[string], string] ! {FS}
// ============================================================================

func registerZipListEntries() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_listEntries",
		NumArgs: 1,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipListEntriesType,
		Impl:    zipListEntriesImpl,
		Metadata: &BuiltinMetadata{
			Description: "List all file paths in a ZIP archive",
			LongDesc:    "Opens a ZIP archive and returns a list of all entry names (file paths within the archive). Respects AILANG_FS_SANDBOX. Rejects archives with more than 10,000 entries.",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to the ZIP archive"},
			},
			Returns: "Result[[string], string] - Ok(list of entry names) or Err(error message)",
			Examples: []Example{
				{Code: `_zip_listEntries("doc.docx")`, Description: `Returns Ok(["word/document.xml", "[Content_Types].xml", ...])`},
			},
			SeeAlso:   []string{"_zip_readEntry", "_zip_readEntryBytes"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "list", "fs"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_listEntries: %v", err))
	}
}

func makeZipListEntriesType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String()).Returns(
		T.App("Result", T.List(T.String()), T.String()),
	).Effects("FS")
}

func zipListEntriesImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_listEntries: expected String, got %T", args[0])
	}

	r, closeZip, err := openZipReader(ctx, pathVal.Value)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot open ZIP: %v", err)), nil
	}
	defer closeZip()

	return listZipEntries(r), nil
}

// ============================================================================
// _zip_readEntry: string -> string -> Result[string, string] ! {FS}
// ============================================================================

func registerZipReadEntry() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_readEntry",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipReadEntryType,
		Impl:    zipReadEntryImpl,
		Metadata: &BuiltinMetadata{
			Description: "Read a text entry from a ZIP archive as a UTF-8 string",
			LongDesc:    "Opens a ZIP archive and reads the specified entry as a UTF-8 string. Rejects entry names containing path traversal (../). Limits decompressed size to 100MB. Respects AILANG_FS_SANDBOX.",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to the ZIP archive"},
				{Name: "entryName", Description: "Name of the entry within the archive"},
			},
			Returns: "Result[string, string] - Ok(entry contents) or Err(error message)",
			Examples: []Example{
				{Code: `_zip_readEntry("doc.docx", "word/document.xml")`, Description: `Returns Ok("<w:document>...")`},
			},
			SeeAlso:   []string{"_zip_listEntries", "_zip_readEntryBytes"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "read", "text", "fs"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_readEntry: %v", err))
	}
}

func makeZipReadEntryType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String()).Returns(
		T.App("Result", T.String(), T.String()),
	).Effects("FS")
}

func zipReadEntryImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntry: expected String for path, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntry: expected String for entryName, got %T", args[1])
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	r, closeZip, err := openZipReader(ctx, pathVal.Value)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot open ZIP: %v", err)), nil
	}
	defer closeZip()

	data, err := readZipEntryByName(r, entryName)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	return zipMakeOk(&eval.StringValue{Value: string(data)}), nil
}

// ============================================================================
// _zip_readEntryBytes: string -> string -> Result[string, string] ! {FS}
// ============================================================================

func registerZipReadEntryBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_readEntryBytes",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipReadEntryBytesType,
		Impl:    zipReadEntryBytesImpl,
		Metadata: &BuiltinMetadata{
			Description: "Read a binary entry from a ZIP archive as a base64-encoded string",
			LongDesc:    "Opens a ZIP archive and reads the specified entry, returning the content as a base64-encoded string. Use _bytes_from_base64 to decode. Rejects path traversal. Limits decompressed size to 100MB. Respects AILANG_FS_SANDBOX.",
			Params: []ParamDoc{
				{Name: "path", Description: "Path to the ZIP archive"},
				{Name: "entryName", Description: "Name of the entry within the archive"},
			},
			Returns: "Result[string, string] - Ok(base64 encoded content) or Err(error message)",
			Examples: []Example{
				{Code: `_zip_readEntryBytes("doc.docx", "word/media/image1.png")`, Description: `Returns Ok("iVBORw0KGgo...")`},
			},
			SeeAlso:   []string{"_zip_listEntries", "_zip_readEntry", "_bytes_from_base64"},
			Since:     "v0.7.3",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "read", "binary", "base64", "fs"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_readEntryBytes: %v", err))
	}
}

func makeZipReadEntryBytesType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String()).Returns(
		T.App("Result", T.String(), T.String()),
	).Effects("FS")
}

func zipReadEntryBytesImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntryBytes: expected String for path, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntryBytes: expected String for entryName, got %T", args[1])
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	r, closeZip, err := openZipReader(ctx, pathVal.Value)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot open ZIP: %v", err)), nil
	}
	defer closeZip()

	data, err := readZipEntryByName(r, entryName)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	return zipMakeOk(&eval.StringValue{Value: encoded}), nil
}

// ============================================================================
// _zip_createArchive: string -> [{name: string, content: string}] -> Result[(), string] ! {FS}
// ============================================================================
// M-DOCPARSE-DX M4: Functional batch ZIP write — creates entire archive atomically

func registerZipCreateArchive() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_createArchive",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipCreateArchiveType,
		Impl:    zipCreateArchiveImpl,
		Metadata: &BuiltinMetadata{
			Description: "Create a ZIP archive from a list of entries",
			LongDesc:    "Creates a complete ZIP archive atomically. Each entry is a record with {name: string, content: string}. Archive is properly flushed and closed. Respects AILANG_FS_SANDBOX.",
			Params: []ParamDoc{
				{Name: "path", Description: "Output path for the ZIP archive"},
				{Name: "entries", Description: "List of {name: string, content: string} records"},
			},
			Returns: "Result[(), string] - Ok(()) on success or Err(error message)",
			Examples: []Example{
				{Code: `_zip_createArchive("out.zip", [{name: "hello.txt", content: "Hello!"}])`, Description: "Creates archive with one text entry"},
			},
			SeeAlso:   []string{"_zip_listEntries", "_zip_readEntry"},
			Since:     "v0.9.3",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "write", "create", "fs"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_createArchive: %v", err))
	}
}

func makeZipCreateArchiveType() types.Type {
	T := types.NewBuilder()
	entryType := T.Record(
		types.Field("name", T.String()),
		types.Field("content", T.String()),
	)
	return T.Func(T.String(), T.List(entryType)).Returns(
		T.App("Result", T.Unit(), T.String()),
	).Effects("FS")
}

func zipCreateArchiveImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_createArchive: expected String for path, got %T", args[0])
	}
	entriesVal, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("_zip_createArchive: expected List for entries, got %T", args[1])
	}

	if len(entriesVal.Elements) > zipMaxEntries {
		return zipMakeErr(fmt.Sprintf("too many entries: %d (max %d)", len(entriesVal.Elements), zipMaxEntries)), nil
	}

	path := pathVal.Value
	f, err := ctx.FSCreate(path)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot create file: %v", err)), nil
	}

	w := zip.NewWriter(f)
	writeErr := writeZipEntries(w, "_zip_createArchive", entriesVal.Elements, zipEntryText, 0)

	// Always close the writer and file
	if cerr := w.Close(); cerr != nil && writeErr == nil {
		writeErr = fmt.Errorf("close archive: %v", cerr)
	}
	if cerr := f.Close(); cerr != nil && writeErr == nil {
		writeErr = fmt.Errorf("close file: %v", cerr)
	}

	if writeErr != nil {
		// Clean up on error
		_ = ctx.FSRemove(path)
		return zipMakeErr(writeErr.Error()), nil
	}

	return zipMakeOk(&eval.UnitValue{}), nil
}

// ============================================================================
// _zip_createArchiveWithBytes: string -> [{name: string, data: string}] -> Result[(), string] ! {FS}
// ============================================================================
// M-STDLIB-XML-V2: Create ZIP archive with binary entries (base64-encoded data)

func registerZipCreateArchiveWithBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_createArchiveWithBytes",
		NumArgs: 2,
		IsPure:  false,
		Effect:  "FS",
		Type:    makeZipCreateArchiveWithBytesType,
		Impl:    zipCreateArchiveWithBytesImpl,
		Metadata: &BuiltinMetadata{
			Description: "Create a ZIP archive with binary entries from base64-encoded data",
			LongDesc:    "Creates a ZIP archive where each entry's data is a base64-encoded string. Use for embedding images, fonts, or other binary content in DOCX/PPTX archives. Rejects path traversal. Respects AILANG_FS_SANDBOX.",
			Params: []ParamDoc{
				{Name: "path", Description: "Path for the output ZIP archive"},
				{Name: "entries", Description: "List of {name: string, data: string} where data is base64-encoded"},
			},
			Returns: "Result[(), string] - Ok(()) on success, Err(message) on failure",
			Examples: []Example{
				{Code: `_zip_createArchiveWithBytes("out.zip", [{name: "image.png", data: "iVBORw0KGgo..."}])`, Description: "Creates archive with binary entry"},
			},
			SeeAlso:   []string{"_zip_createArchive", "_zip_readEntryBytes"},
			Since:     "v0.9.4",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "write", "binary", "base64", "fs"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_createArchiveWithBytes: %v", err))
	}
}

func makeZipCreateArchiveWithBytesType() types.Type {
	T := types.NewBuilder()
	entryType := T.Record(
		types.Field("name", T.String()),
		types.Field("data", T.String()),
	)
	return T.Func(T.String(), T.List(entryType)).Returns(
		T.App("Result", T.Unit(), T.String()),
	).Effects("FS")
}

func zipCreateArchiveWithBytesImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	pathVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_createArchiveWithBytes: expected String for path, got %T", args[0])
	}
	entriesVal, ok := args[1].(*eval.ListValue)
	if !ok {
		return nil, fmt.Errorf("_zip_createArchiveWithBytes: expected List for entries, got %T", args[1])
	}

	if len(entriesVal.Elements) > zipMaxEntries {
		return zipMakeErr(fmt.Sprintf("too many entries: %d (max %d)", len(entriesVal.Elements), zipMaxEntries)), nil
	}

	path := pathVal.Value
	f, err := ctx.FSCreate(path)
	if err != nil {
		return zipMakeErr(fmt.Sprintf("cannot create file: %v", err)), nil
	}

	w := zip.NewWriter(f)
	writeErr := writeZipEntries(w, "_zip_createArchiveWithBytes", entriesVal.Elements, zipEntryBase64, 0)

	if cerr := w.Close(); cerr != nil && writeErr == nil {
		writeErr = fmt.Errorf("close archive: %v", cerr)
	}
	if cerr := f.Close(); cerr != nil && writeErr == nil {
		writeErr = fmt.Errorf("close file: %v", cerr)
	}

	if writeErr != nil {
		_ = ctx.FSRemove(path)
		return zipMakeErr(writeErr.Error()), nil
	}

	return zipMakeOk(&eval.UnitValue{}), nil
}

// openZipReader opens the archive through the context's filesystem backend
// (the confined root when sandboxed — M-EXECUTOR-POLICY-HARDENING M1) and
// returns the reader plus a close func for the underlying file.
func openZipReader(ctx *effects.EffContext, path string) (*zip.Reader, func(), error) {
	f, err := ctx.FSOpen(path)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	r, err := zip.NewReader(f, st.Size())
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return r, func() { _ = f.Close() }, nil
}

// ============================================================================
// Shared helpers
// ============================================================================

// zipEntryEncoding selects how an entry record's payload field is interpreted.
type zipEntryEncoding int

const (
	// zipEntryText reads the "content" field and writes it verbatim.
	zipEntryText zipEntryEncoding = iota
	// zipEntryBase64 reads the "data" field and writes its base64 decoding.
	zipEntryBase64
)

func (e zipEntryEncoding) field() string {
	if e == zipEntryBase64 {
		return "data"
	}
	return "content"
}

// writeZipEntries is the single serialisation path shared by every archive
// builder — the FS-writing pair and the in-memory pair alike. Keeping one
// implementation is what makes the entry cap, the path-traversal rejection and
// the per-entry size cap identical across all four; a second copy is how those
// drift apart.
//
// budget, when > 0, caps the total number of payload bytes written across all
// entries. The FS builders pass 0 (unbounded, as they always have — the archive
// lands on disk, not in the process); the in-memory builders pass a real budget
// because their output is retained in memory and then base64-expanded.
func writeZipEntries(w *zip.Writer, fn string, entries []eval.Value, enc zipEntryEncoding, budget int) error {
	payloadField := enc.field()
	total := 0

	for i, entry := range entries {
		rec, ok := entry.(*eval.RecordValue)
		if !ok {
			return fmt.Errorf("entry %d: expected record, got %T", i, entry)
		}
		nameVal, ok := rec.Fields["name"].(*eval.StringValue)
		if !ok {
			return fmt.Errorf("entry %d: 'name' field must be string", i)
		}
		payloadVal, ok := rec.Fields[payloadField].(*eval.StringValue)
		if !ok {
			if enc == zipEntryBase64 {
				return fmt.Errorf("entry %d: 'data' field must be string (base64-encoded)", i)
			}
			return fmt.Errorf("entry %d: 'content' field must be string", i)
		}

		if strings.Contains(nameVal.Value, "..") {
			return fmt.Errorf("entry %d: path traversal rejected: %s", i, nameVal.Value)
		}

		payload := []byte(payloadVal.Value)
		if enc == zipEntryBase64 {
			decoded, err := base64.StdEncoding.DecodeString(payloadVal.Value)
			if err != nil {
				return fmt.Errorf("entry %d: invalid base64: %v", i, err)
			}
			payload = decoded
		}

		if len(payload) > zipMaxDecompressedSize {
			return fmt.Errorf("entry %d: data too large: %d bytes (max %d)", i, len(payload), zipMaxDecompressedSize)
		}
		if budget > 0 {
			total += len(payload)
			if total > budget {
				return fmt.Errorf("%s: archive contents too large: %d bytes (max %d)", fn, total, budget)
			}
		}

		ew, err := w.Create(nameVal.Value)
		if err != nil {
			return fmt.Errorf("entry %d: cannot create: %v", i, err)
		}
		if _, err := ew.Write(payload); err != nil {
			return fmt.Errorf("entry %d: write error: %v", i, err)
		}
	}

	return nil
}

// readZipEntry reads a zip file entry with size limits
func readZipEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > uint64(zipMaxDecompressedSize) {
		return nil, fmt.Errorf("entry too large: %d bytes (max %d)", f.UncompressedSize64, zipMaxDecompressedSize)
	}

	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("cannot read entry: %v", err)
	}
	defer rc.Close()

	// Use LimitReader as defense-in-depth even if header says it's small.
	// The buffer is sized from the header up front: io.ReadAll grows by
	// doubling, which for a 45 MB sheet allocated ~90 MB of dead
	// intermediates on top of the result (M-V1-MEMORY-FOOTPRINT F10).
	limited := io.LimitReader(rc, int64(zipMaxDecompressedSize)+1)
	buf := bytes.NewBuffer(make([]byte, 0, f.UncompressedSize64+1))
	if _, err := buf.ReadFrom(limited); err != nil {
		return nil, fmt.Errorf("read error: %v", err)
	}
	data := buf.Bytes()
	if len(data) > zipMaxDecompressedSize {
		return nil, fmt.Errorf("entry too large: exceeded %d bytes", zipMaxDecompressedSize)
	}

	return data, nil
}

// listZipEntries returns Ok([string]) with entry names from r, enforcing
// zipMaxEntries so both FS and in-memory readers share one guard.
func listZipEntries(r *zip.Reader) eval.Value {
	if len(r.File) > zipMaxEntries {
		return zipMakeErr(fmt.Sprintf("too many entries: %d (max %d)", len(r.File), zipMaxEntries))
	}
	entries := make([]eval.Value, len(r.File))
	for i, f := range r.File {
		entries[i] = &eval.StringValue{Value: f.Name}
	}
	return zipMakeOk(&eval.ListValue{Elements: entries})
}

// findZipEntry locates entryName inside r or returns an error.
func findZipEntry(r *zip.Reader, entryName string) (*zip.File, error) {
	for _, f := range r.File {
		if f.Name == entryName {
			return f, nil
		}
	}
	return nil, fmt.Errorf("entry not found: %s", entryName)
}

// readZipEntryByName locates entryName inside r and reads it with size limits.
func readZipEntryByName(r *zip.Reader, entryName string) ([]byte, error) {
	f, err := findZipEntry(r, entryName)
	if err != nil {
		return nil, err
	}
	return readZipEntry(f)
}

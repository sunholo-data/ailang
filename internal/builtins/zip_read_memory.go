package builtins

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

// Pure in-memory ZIP archive readers and streaming XML folds for AILANG.
//
// Counterpart to zip_memory.go (ailang#644): callers holding a base64-encoded
// ZIP archive in memory (e.g. an .xlsx or .docx extracted via readEntryBytes
// from an outer submission .zip, or in WASM/browser hosts) can list, read, and
// XML-stream entries purely with no scratch files and no FS effect.

func init() {
	registerZipListEntriesBytes()
	registerZipReadEntryFrom()
	registerZipReadEntryBytesFrom()
	registerZipXmlScanFoldFrom()
	registerZipXmlScanFoldStepFrom()
}

// openZipBytesReader decodes a base64-encoded ZIP archive held in memory,
// enforces zipMaxArchiveContentSize on the decoded archive size, and returns a
// *zip.Reader without touching the filesystem.
func openZipBytesReader(dataB64 string) (*zip.Reader, error) {
	if zipMaxArchiveContentSize > 0 && len(dataB64) > zipMaxArchiveContentSize*2 {
		return nil, fmt.Errorf("archive too large: encoded size %d bytes exceeds limit for %d byte max", len(dataB64), zipMaxArchiveContentSize)
	}
	raw, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return nil, fmt.Errorf("invalid base64: %v", err)
	}
	if zipMaxArchiveContentSize > 0 && len(raw) > zipMaxArchiveContentSize {
		return nil, fmt.Errorf("archive too large: %d bytes (max %d)", len(raw), zipMaxArchiveContentSize)
	}
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("cannot open ZIP: %v", err)
	}
	return r, nil
}

// ============================================================================
// _zip_listEntriesBytes: string -> Result[[string], string]   (pure)
// ============================================================================

func registerZipListEntriesBytes() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_listEntriesBytes",
		NumArgs: 1,
		IsPure:  true,
		Effect:  "",
		Type:    makeZipListEntriesBytesType,
		Impl:    zipListEntriesBytesImpl,
		Metadata: &BuiltinMetadata{
			Description: "List all entry paths in a base64-encoded ZIP archive in memory (pure, no FS)",
			LongDesc:    "Decodes a base64-encoded ZIP archive held in memory and returns a list of all entry names. Enforces the 100MB decoded archive limit and the 10,000 entry limit. Returns Err on invalid base64 or corrupt archives.",
			Params: []ParamDoc{
				{Name: "data", Description: "Base64-encoded ZIP archive"},
			},
			Returns: "Result[[string], string] - Ok(list of entry names) or Err(error message)",
			Examples: []Example{
				{Code: `_zip_listEntriesBytes(archiveB64)`, Description: `Returns Ok(["word/document.xml", "[Content_Types].xml", ...])`},
			},
			SeeAlso:   []string{"_zip_listEntries", "_zip_readEntryFrom", "_zip_readEntryBytesFrom"},
			Since:     "v1.6.0",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "list", "memory", "base64", "pure", "wasm"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_listEntriesBytes: %v", err))
	}
}

func makeZipListEntriesBytesType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String()).Returns(
		T.App("Result", T.List(T.String()), T.String()),
	).Build()
}

func zipListEntriesBytesImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	dataVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_listEntriesBytes: expected String, got %T", args[0])
	}
	r, err := openZipBytesReader(dataVal.Value)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	return listZipEntries(r), nil
}

// ============================================================================
// _zip_readEntryFrom: (string, string) -> Result[string, string]   (pure)
// ============================================================================

func registerZipReadEntryFrom() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_readEntryFrom",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeZipReadEntryFromType,
		Impl:    zipReadEntryFromImpl,
		Metadata: &BuiltinMetadata{
			Description: "Read a UTF-8 text entry from a base64-encoded ZIP archive in memory (pure, no FS)",
			LongDesc:    "Decodes a base64-encoded ZIP archive held in memory and reads the specified entry as a UTF-8 string. Rejects path traversal (..). Enforces 100MB decoded archive and decompressed entry size limits.",
			Params: []ParamDoc{
				{Name: "data", Description: "Base64-encoded ZIP archive"},
				{Name: "entryName", Description: "Name of the entry within the archive"},
			},
			Returns: "Result[string, string] - Ok(entry contents) or Err(error message)",
			Examples: []Example{
				{Code: `_zip_readEntryFrom(docxB64, "word/document.xml")`, Description: `Returns Ok("<w:document>...")`},
			},
			SeeAlso:   []string{"_zip_readEntry", "_zip_readEntryBytesFrom", "_zip_listEntriesBytes"},
			Since:     "v1.6.0",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "read", "text", "memory", "base64", "pure", "wasm"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_readEntryFrom: %v", err))
	}
}

func makeZipReadEntryFromType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String()).Returns(
		T.App("Result", T.String(), T.String()),
	).Build()
}

func zipReadEntryFromImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	dataVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntryFrom: expected String for data, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntryFrom: expected String for entryName, got %T", args[1])
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	r, err := openZipBytesReader(dataVal.Value)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}

	data, err := readZipEntryByName(r, entryName)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	return zipMakeOk(&eval.StringValue{Value: string(data)}), nil
}

// ============================================================================
// _zip_readEntryBytesFrom: (string, string) -> Result[string, string]   (pure)
// ============================================================================

func registerZipReadEntryBytesFrom() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_readEntryBytesFrom",
		NumArgs: 2,
		IsPure:  true,
		Effect:  "",
		Type:    makeZipReadEntryBytesFromType,
		Impl:    zipReadEntryBytesFromImpl,
		Metadata: &BuiltinMetadata{
			Description: "Read a binary entry as base64 from a base64-encoded ZIP archive in memory (pure, no FS)",
			LongDesc:    "Decodes a base64-encoded ZIP archive held in memory and reads the specified entry, returning its contents base64-encoded. Enables nested zip-in-zip chaining without scratch files. Rejects path traversal (..). Enforces 100MB decoded archive and decompressed entry size limits.",
			Params: []ParamDoc{
				{Name: "data", Description: "Base64-encoded ZIP archive"},
				{Name: "entryName", Description: "Name of the entry within the archive"},
			},
			Returns: "Result[string, string] - Ok(base64 encoded entry content) or Err(error message)",
			Examples: []Example{
				{Code: `_zip_readEntryBytesFrom(outerB64, "docs/report.xlsx")`, Description: `Returns Ok("UEsDBB...")`},
			},
			SeeAlso:   []string{"_zip_readEntryBytes", "_zip_readEntryFrom", "_zip_listEntriesBytes"},
			Since:     "v1.6.0",
			Stability: StabilityStable,
			Tags:      []string{"zip", "archive", "read", "binary", "memory", "base64", "pure", "wasm"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_readEntryBytesFrom: %v", err))
	}
}

func makeZipReadEntryBytesFromType() types.Type {
	T := types.NewBuilder()
	return T.Func(T.String(), T.String()).Returns(
		T.App("Result", T.String(), T.String()),
	).Build()
}

func zipReadEntryBytesFromImpl(_ *effects.EffContext, args []eval.Value) (eval.Value, error) {
	dataVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntryBytesFrom: expected String for data, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_readEntryBytesFrom: expected String for entryName, got %T", args[1])
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	r, err := openZipBytesReader(dataVal.Value)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}

	data, err := readZipEntryByName(r, entryName)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	return zipMakeOk(&eval.StringValue{Value: base64.StdEncoding.EncodeToString(data)}), nil
}

// ============================================================================
// _zip_xml_scanFoldFrom: Pure streaming XML fold over an in-memory ZIP archive
// ============================================================================

func registerZipXmlScanFoldFrom() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_xml_scanFoldFrom",
		NumArgs: 5,
		IsPure:  true,
		Effect:  "",
		Type:    makeZipXmlScanFoldFromType,
		Impl:    zipXmlScanFoldFromImpl,
		Metadata: &BuiltinMetadata{
			Description: "Stream an XML entry from a base64-encoded ZIP archive in memory, folding over matching elements (pure)",
			LongDesc:    "Pure in-memory counterpart of _zip_xml_scanFold. Decodes a base64-encoded ZIP archive, opens the entry's decompressed stream directly into an XML decoder, and folds over elements matching tagName. Rejects path traversal (..) and enforces the 100MB decoded archive limit.",
			Params: []ParamDoc{
				{Name: "data", Description: "Base64-encoded ZIP archive"},
				{Name: "entryName", Description: "Name of the XML entry within the archive"},
				{Name: "tagName", Description: "XML tag name to match"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Fold function: (acc, XmlNode) -> acc"},
			},
			Returns:   "Result[a, string] - Ok(final accumulator) or Err(message)",
			SeeAlso:   []string{"_zip_xml_scanFold", "_zip_xml_scanFoldStepFrom", "_xml_parseFold"},
			Since:     "v1.6.0",
			Stability: StabilityStable,
			Tags:      []string{"zip", "xml", "fold", "streaming", "memory", "base64", "pure"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_xml_scanFoldFrom: %v", err))
	}
}

func makeZipXmlScanFoldFromType() types.Type {
	T := types.NewBuilder()
	a := T.Var("a")
	xmlNodeType := T.Con("XmlNode")
	fn := T.Func(a, xmlNodeType).Returns(a).Build()
	return T.Func(T.String(), T.String(), T.String(), a, fn).Returns(
		T.App("Result", a, T.String()),
	).Build()
}

func zipXmlScanFoldFromImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	dataVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldFrom: expected String for data, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldFrom: expected String for entryName, got %T", args[1])
	}
	tagVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldFrom: expected String for tagName, got %T", args[2])
	}
	acc := args[3]
	handler := args[4]

	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_zip_xml_scanFoldFrom: FnCallerN not set (evaluator not wired)")
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	archive, err := openZipBytesReader(dataVal.Value)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	return scanZipEntryFold(ctx, archive, entryName, tagVal.Value, acc, handler), nil
}

// ============================================================================
// _zip_xml_scanFoldStepFrom: Pure bounded streaming XML fold over in-memory ZIP
// ============================================================================

func registerZipXmlScanFoldStepFrom() {
	err := RegisterEffectBuiltin(BuiltinSpec{
		Module:  "std/zip",
		Name:    "_zip_xml_scanFoldStepFrom",
		NumArgs: 5,
		IsPure:  true,
		Effect:  "",
		Type:    makeZipXmlScanFoldStepFromType,
		Impl:    zipXmlScanFoldStepFromImpl,
		Metadata: &BuiltinMetadata{
			Description: "Bounded streaming XML fold over a base64-encoded ZIP archive in memory (pure)",
			LongDesc:    "Pure in-memory counterpart of _zip_xml_scanFoldStep. Handler returns FoldStep[a] = Continue(a) | Stop(a); returning Stop(acc') halts the scan without reading the rest of the entry.",
			Params: []ParamDoc{
				{Name: "data", Description: "Base64-encoded ZIP archive"},
				{Name: "entryName", Description: "Name of the XML entry within the archive"},
				{Name: "tagName", Description: "XML tag name to match"},
				{Name: "init", Description: "Initial accumulator value"},
				{Name: "handler", Description: "Fold function: (acc, XmlNode) -> FoldStep[acc]"},
			},
			Returns:   "Result[a, string] - Ok(final accumulator) or Err(message)",
			SeeAlso:   []string{"_zip_xml_scanFoldStep", "_zip_xml_scanFoldFrom", "_xml_parseFoldStep"},
			Since:     "v1.6.0",
			Stability: StabilityStable,
			Tags:      []string{"zip", "xml", "fold", "streaming", "bounded", "memory", "base64", "pure"},
			Category:  "zip",
		},
	})
	if err != nil {
		panic(fmt.Sprintf("failed to register _zip_xml_scanFoldStepFrom: %v", err))
	}
}

func makeZipXmlScanFoldStepFromType() types.Type {
	T := types.NewBuilder()
	a := T.Var("a")
	xmlNodeType := T.Con("XmlNode")
	stepType := T.App("FoldStep", a)
	fn := T.Func(a, xmlNodeType).Returns(stepType).Build()
	return T.Func(T.String(), T.String(), T.String(), a, fn).Returns(
		T.App("Result", a, T.String()),
	).Build()
}

func zipXmlScanFoldStepFromImpl(ctx *effects.EffContext, args []eval.Value) (eval.Value, error) {
	dataVal, ok := args[0].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldStepFrom: expected String for data, got %T", args[0])
	}
	entryVal, ok := args[1].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldStepFrom: expected String for entryName, got %T", args[1])
	}
	tagVal, ok := args[2].(*eval.StringValue)
	if !ok {
		return nil, fmt.Errorf("_zip_xml_scanFoldStepFrom: expected String for tagName, got %T", args[2])
	}
	acc := args[3]
	handler := args[4]

	if ctx == nil || ctx.FnCallerN == nil {
		return nil, fmt.Errorf("_zip_xml_scanFoldStepFrom: FnCallerN not set (evaluator not wired)")
	}

	entryName := entryVal.Value
	if strings.Contains(entryName, "..") {
		return zipMakeErr(fmt.Sprintf("path traversal rejected: %s", entryName)), nil
	}

	archive, err := openZipBytesReader(dataVal.Value)
	if err != nil {
		return zipMakeErr(err.Error()), nil
	}
	return scanZipEntryFoldStep(ctx, archive, entryName, tagVal.Value, acc, handler), nil
}

// ScanZipBytesXMLElements opens entryName from a base64-encoded ZIP archive in
// memory and streams matching outermost XML elements to visit one at a time.
// Shared by the bytecode VM's native HOF implementations of
// __zip_xml_scanFoldFrom and __zip_xml_scanFoldStepFrom.
func ScanZipBytesXMLElements(dataB64, entryName, tagName string, visit func(node eval.Value) (stop bool, err error)) (errMsg string) {
	if strings.Contains(entryName, "..") {
		return fmt.Sprintf("path traversal rejected: %s", entryName)
	}
	archive, err := openZipBytesReader(dataB64)
	if err != nil {
		return err.Error()
	}
	entry, err := findZipEntry(archive, entryName)
	if err != nil {
		return err.Error()
	}
	rc, err := entry.Open()
	if err != nil {
		return fmt.Sprintf("cannot read entry: %v", err)
	}
	defer rc.Close()

	decoder := xml.NewDecoder(rc)
	if _, err := scanElements(decoder, parseXmlTagQuery(tagName), nil, visit); err != nil {
		return "fold handler error: " + eval.ErrorText(err)
	}
	return ""
}
